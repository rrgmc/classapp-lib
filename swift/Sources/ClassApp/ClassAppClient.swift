import Foundation
import os

/// A GraphQL document together with the name it declares.
struct GraphQLOperation: Sendable {
    let name: String
    let document: String
}

/// Client for the GraphQL endpoint of the ClassApp web app, which docs/API.md of this
/// repository describes. It is safe for concurrent use.
///
/// Every call throws a ``ClassAppError``, or a `CancellationError` when its task is canceled.
public final class ClassAppClient: Sendable {
    /// What each request carries besides the call itself. The defaults are those of the web app.
    public struct Configuration: Sendable {
        public var endpoint = URL(string: "https://web.classapp.com.br/graphql")!
        public var clientID = "ZmYyYWM3M2JmYjkxY2IwZWJhNzlhZjcw"
        /// The language of the error messages, such as "pt" or "en".
        public var locale = "pt"
        /// Minutes from UTC.
        public var timeZoneOffset = -180
        public var userAgent = "classapp-lib-swift"

        public init() {}
    }

    /// The session used by default: each request may take 30 seconds, and it keeps no cookies
    /// and no cache.
    public static let defaultSession: URLSession = {
        let configuration = URLSessionConfiguration.ephemeral
        configuration.timeoutIntervalForRequest = 30
        configuration.timeoutIntervalForResource = 30
        configuration.httpShouldSetCookies = false
        configuration.httpCookieAcceptPolicy = .never
        configuration.urlCache = nil
        return URLSession(configuration: configuration)
    }()

    private let token: String?
    private let configuration: Configuration
    private let session: URLSession
    private let requestURL: URL

    /// Whether the server still accepts the undocumented fields of a message list.
    private let richMessages = OSAllocatedUnfairLock(initialState: true)

    /// Creates a client. `token` is the bearer access token; only the login calls work
    /// without one.
    public init(
        token: String? = nil, configuration: Configuration = Configuration(), session: URLSession = defaultSession
    ) {
        self.token = token
        self.configuration = configuration
        self.session = session
        requestURL = configuration.endpoint.appending(queryItems: [
            URLQueryItem(name: "client_id", value: configuration.clientID),
            URLQueryItem(name: "tz_offset", value: String(configuration.timeZoneOffset)),
            URLQueryItem(name: "locale", value: configuration.locale),
        ])
    }

    /// Returns a client with the same configuration, authenticated with `token`.
    public func withToken(_ token: String) -> ClassAppClient {
        ClassAppClient(token: token, configuration: configuration, session: session)
    }

    // MARK: - Requests

    private struct Request: Encodable {
        let operationName: String
        let query: String
        let variables: [String: JSONValue]
    }

    private struct Envelope<Payload: Decodable>: Decodable {
        var errors: [GraphQLError] = []
        /// Nil when it is missing or null. A failure is kept, because the errors and the HTTP
        /// status count first.
        var data: Result<Payload, any Error>?

        private enum CodingKeys: CodingKey { case errors, data }

        init(from decoder: any Decoder) throws {
            let container = try decoder.container(keyedBy: CodingKeys.self)
            try container.read(.errors, into: &errors)
            if errors.isEmpty, container.contains(.data), try !container.decodeNil(forKey: .data) {
                data = Result { try container.decode(Payload.self, forKey: .data) }
            }
        }
    }

    /// Runs a GraphQL operation and decodes its `data`. ClassApp reports GraphQL errors with
    /// other HTTP statuses than 200, so the errors are read before the status.
    ///
    /// The login calls pass `authenticated: false`: they never carry the token.
    private func execute<Payload: Decodable>(
        _ operation: GraphQLOperation, _ variables: [String: JSONValue] = [:], as type: Payload.Type = Payload.self,
        authenticated: Bool = true
    ) async throws -> Payload {
        var request = URLRequest(url: requestURL)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.setValue("*/*", forHTTPHeaderField: "Accept")
        request.setValue(configuration.userAgent, forHTTPHeaderField: "User-Agent")
        if authenticated {
            guard let token, !token.isEmpty else { throw ClassAppError.invalidArgument("an access token is required") }
            request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }
        request.httpBody = try JSONEncoder().encode(
            Request(operationName: operation.name, query: operation.document, variables: variables))

        let (body, response): (Data, URLResponse)
        do {
            (body, response) = try await session.data(for: request)
        } catch {
            if Task.isCancelled { throw CancellationError() }
            throw ClassAppError.network(error)
        }
        guard let status = (response as? HTTPURLResponse)?.statusCode else {
            throw ClassAppError.invalidResponse("the response is not HTTP")
        }

        let envelope = try? Self.decoder.decode(Envelope<Payload>.self, from: body)
        let errors = envelope?.errors ?? []
        if status == 401, authenticated { throw ClassAppError.unauthorized(errors) }
        if !errors.isEmpty { throw ClassAppError.graphQL(errors, httpStatus: status) }
        if status != 200 { throw ClassAppError.httpStatus(status) }
        guard let envelope else { throw ClassAppError.invalidResponse("the response is not a GraphQL response") }
        guard let data = envelope.data else { throw ClassAppError.invalidResponse("the response has no data") }
        do {
            return try data.get()
        } catch {
            throw ClassAppError.decoding(error)
        }
    }

    private static let decoder = {
        let decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .custom { decoder in
            let container = try decoder.singleValueContainer()
            guard let date = parseTimestamp(try container.decode(String.self)) else {
                throw DecodingError.dataCorruptedError(
                    in: container, debugDescription: "expected an ISO-8601 timestamp")
            }
            return date
        }
        return decoder
    }()

    /// The result of a mutation that returns nothing of use.
    private struct Ignored: Decodable {
        init(from decoder: any Decoder) {}
    }

    /// The `node` of a query, which is null when it does not exist.
    private struct NodeData<Node: Decodable>: Decodable {
        let node: Node?
    }

    private func requireEntity(_ id: Int) throws {
        if id == 0 { throw ClassAppError.invalidArgument("the entity id is required") }
    }

    private func requirePage(limit: Int, offset: Int) throws {
        if limit <= 0 { throw ClassAppError.invalidArgument("the page size must be positive") }
        if offset < 0 { throw ClassAppError.invalidArgument("the offset must not be negative") }
    }

    // MARK: - Viewer

    private struct ViewerData: Decodable {
        let viewer: Viewer.Node
    }

    /// Returns the logged-in user and the entities (inboxes) linked to it.
    public func viewer() async throws -> Viewer {
        try await execute(.viewer, as: ViewerData.self).viewer.viewer
    }

    private struct LabelsNode: Decodable {
        struct Organization: Decodable {
            let labels: Connection<MessageLabel>?
        }
        let organization: Organization?
    }

    /// Returns the message labels of the organization that the entity belongs to.
    public func labels(entityID: Int) async throws -> [MessageLabel] {
        try requireEntity(entityID)
        let data = try await execute(
            .entityLabels, ["entityId": .int(entityID), "limit": 100], as: NodeData<LabelsNode>.self)
        guard let node = data.node else { throw ClassAppError.notFound("entity \(entityID) not found") }
        return node.organization?.labels?.nodes ?? []
    }

    // MARK: - Messages

    private struct MessagesNode: Decodable {
        let messages: Connection<Message>?
    }

    /// Fetches one page of the inbox of an entity.
    ///
    /// It first asks for undocumented fields that the official app uses. If the server rejects
    /// them, this client asks for the documented ones from then on.
    ///
    /// - Parameters:
    ///   - folder: Restricts the list to a folder.
    ///   - search: Restricts the list with a free text.
    ///   - labelIDs: Restricts the list to messages with any of these labels.
    ///   - recipientIDs: Restricts the list to these recipients.
    public func messagesPage(
        entityID: Int, limit: Int = 25, offset: Int = 0, folder: MessageFolder? = nil, search: String = "",
        labelIDs: [Int] = [], recipientIDs: [Int]? = nil
    ) async throws -> MessagesPage {
        try requireEntity(entityID)
        try requirePage(limit: limit, offset: offset)
        var variables: [String: JSONValue] = [
            "entityId": .int(entityID), "limit": .int(limit), "offset": .int(offset), "labelIds": .ids(labelIDs),
            "search": .string(search),
        ]
        if let folder { variables["folder"] = .string(folder.rawValue) }
        if let recipientIDs { variables["recipientIds"] = .ids(recipientIDs) }

        if richMessages.withLock({ $0 }) {
            do {
                return try await messagesPage(.entityMessagesRich, entityID, variables)
            } catch let error as ClassAppError where error.rejectsQuery {
                richMessages.withLock { $0 = false }
            }
        }
        return try await messagesPage(.entityMessages, entityID, variables)
    }

    private func messagesPage(
        _ operation: GraphQLOperation, _ entityID: Int, _ variables: [String: JSONValue]
    ) async throws -> MessagesPage {
        let data = try await execute(operation, variables, as: NodeData<MessagesNode>.self)
        guard let node = data.node else { throw ClassAppError.notFound("entity \(entityID) not found") }
        let messages = node.messages ?? Connection()
        return MessagesPage(messages: messages.nodes, pageInfo: messages.pageInfo)
    }

    /// Returns every message from `offset` on, and fetches pages of `pageSize` as a loop gets to
    /// them. The other arguments are those of
    /// ``messagesPage(entityID:limit:offset:folder:search:labelIDs:recipientIDs:)``.
    public func messages(
        entityID: Int, pageSize: Int = 25, offset: Int = 0, folder: MessageFolder? = nil, search: String = "",
        labelIDs: [Int] = [], recipientIDs: [Int]? = nil
    ) -> PagedSequence<Message> {
        PagedSequence(offset: offset, pageSize: pageSize) { next in
            let page = try await self.messagesPage(
                entityID: entityID, limit: pageSize, offset: next, folder: folder, search: search, labelIDs: labelIDs,
                recipientIDs: recipientIDs)
            return (page.messages, page.pageInfo)
        }
    }

    /// Fetches up to `max` messages from `offset` on, following the pages. The page information
    /// of the result is that of the last page read.
    public func recentMessages(
        entityID: Int, max: Int, pageSize: Int = 50, offset: Int = 0, folder: MessageFolder? = nil
    ) async throws -> MessagesPage {
        try requireEntity(entityID)
        try requirePage(limit: pageSize, offset: offset)
        var result = MessagesPage(messages: [], pageInfo: PageInfo())
        var next = offset
        while result.messages.count < max {
            let limit = min(pageSize, max - result.messages.count)
            let page = try await messagesPage(entityID: entityID, limit: limit, offset: next, folder: folder)
            result.messages += page.messages
            result.pageInfo = page.pageInfo
            if !page.pageInfo.hasNextPage || page.messages.isEmpty { break }
            next += limit
        }
        return result
    }

    /// The ids of the messages of an inbox that the logged-in user has not read.
    ///
    /// This is the only reliable read state: ``Message/statusText``, ``Message/status`` and
    /// ``Message/unread`` are shared by every guardian of a student. `max` limits how many are
    /// looked up.
    public func unreadMessageIDs(entityID: Int, max: Int = .max) async throws -> Set<Int> {
        Set(try await recentMessages(entityID: entityID, max: max, folder: .unread).messages.map(\.id))
    }

    // MARK: - Message detail

    private struct EntityMessageNode: Decodable {
        let message: MessageDetail.Node?
    }

    /// Fetches the full contents of a message.
    ///
    /// With the inbox `entityID`, it reads the message as the web app does for a recipient, with
    /// the rendered body and the reports. It falls back to the plain query when the server
    /// rejects that. The reports then hold only the answers of that entity and the shared ones,
    /// if there are any.
    public func message(id: Int, entityID: Int? = nil) async throws -> MessageDetail {
        if let entityID {
            try requireEntity(entityID)
            do {
                let data = try await execute(
                    .entityMessage, ["entityId": .int(entityID), "id": .int(id)], as: NodeData<EntityMessageNode>.self)
                if var message = data.node?.message?.message {
                    for i in message.reports.indices { message.reports[i].narrow(to: entityID) }
                    return message
                }
            } catch let error as ClassAppError where error.rejectsQuery {
                // The plain query below may still work.
            }
        }
        let data = try await execute(.message, ["id": .int(id)], as: NodeData<MessageDetail.Node>.self)
        guard let node = data.node else { throw ClassAppError.notFound("message \(id) not found") }
        return node.message
    }

    // MARK: - Status

    /// Applies a status to messages of an inbox. Nothing is sent when `ids` is empty.
    ///
    /// One request carries at most `batchSize` ids, as in the web app. The requests are not a
    /// transaction: when one fails, the earlier ones stay applied.
    public func setMessagesStatus(
        entityID: Int, ids: some Collection<Int>, status: MessageStatus, batchSize: Int = 50
    ) async throws {
        if ids.isEmpty { return }
        try requireEntity(entityID)
        if batchSize <= 0 { throw ClassAppError.invalidArgument("the batch size must be positive") }

        // The two mutations do not overlap (docs/API.md §5.5): the first rejects READ and
        // UNREAD, and the second has no DELETED.
        let operation: GraphQLOperation
        var input: [String: JSONValue] = ["entityId": .int(entityID)]
        if status == .deleted {
            operation = .createMessageStatusInBatch
            input["status"] = .string(status.rawValue)
        } else {
            operation = .updateRecipientInBatch
            input["status"] = .string(status == .unread ? "AS_UNREAD" : status.rawValue)
            input["deleteNotification"] = true
            input["legacyMode"] = false
        }
        let all = Array(ids)
        for start in stride(from: 0, to: all.count, by: batchSize) {
            input["messagesId"] = .ids(all[start...].prefix(batchSize))
            _ = try await execute(operation, ["input": .object(input)], as: Ignored.self)
        }
    }

    // MARK: - Polls

    private struct SurveysNode: Decodable {
        struct Message: Decodable {
            let surveys: Connection<Survey>?
        }
        let message: Message?
    }

    /// A poll as the server sends it.
    private struct Survey: Decodable {
        struct Result: Decodable {
            let entityId: Int?
            let surveyOptionId: Int
        }

        var id = 0
        var name = ""
        var optionNumber = 1
        var dateLimit: Date?
        let expired: Bool
        let deleted: Bool
        let options: [PollOption]
        let results: [Result]

        private enum CodingKeys: CodingKey { case id, name, optionNumber, dateLimit, expired, deleted, summary, results }

        init(from decoder: any Decoder) throws {
            let container = try decoder.container(keyedBy: CodingKeys.self)
            expired = try container.flag(.expired) ?? false
            deleted = try container.flag(.deleted) ?? false
            options = try container.nodes(.summary)
            results = try container.nodes(.results)
            try container.read(.id, into: &id)
            try container.read(.name, into: &name)
            try container.read(.optionNumber, into: &optionNumber)
            try container.read(.dateLimit, into: &dateLimit)
        }

        func poll(entityID: Int) -> Poll {
            Poll(
                id: id, name: name, options: options.sorted { $0.id < $1.id }, maxChoices: optionNumber,
                deadline: dateLimit, expired: expired, deleted: deleted,
                chosen: results.filter { $0.entityId == nil || $0.entityId == entityID }.map(\.surveyOptionId))
        }
    }

    /// Fetches the polls of a message as an inbox sees them. Only closed polls have been seen on
    /// the real server.
    public func polls(entityID: Int, messageID: Int) async throws -> [Poll] {
        try requireEntity(entityID)
        let data = try await execute(
            .entityMessageSurveys, ["entityId": .int(entityID), "messageId": .int(messageID)],
            as: NodeData<SurveysNode>.self)
        guard let message = data.node?.message else { throw ClassAppError.notFound("message \(messageID) not found") }
        return message.surveys?.nodes.map { $0.poll(entityID: entityID) } ?? []
    }

    /// Answers a poll with one option, as an inbox.
    ///
    /// The answer can't be undone, so ask the user to confirm it first. When this fails, read the
    /// ``polls(entityID:messageID:)`` again before sending the answer once more: it may have
    /// arrived.
    public func votePoll(entityID: Int, pollID: Int, optionID: Int) async throws {
        try requireEntity(entityID)
        if pollID == 0 || optionID == 0 {
            throw ClassAppError.invalidArgument("the poll id and the option id are required")
        }
        let input: JSONValue = [
            "entityId": .int(entityID), "surveyId": .int(pollID), "surveyOptionId": .int(optionID),
        ]
        _ = try await execute(.createSurveyResult, ["input": input], as: Ignored.self)
    }

    // MARK: - Moments

    private struct MomentsNode: Decodable {
        let moments: Connection<MomentNode>?
    }

    /// A moment as the server sends it.
    private struct MomentNode: Decodable {
        struct Reaction: Decodable {
            let type: String?
        }
        struct Reactions: Decodable {
            let totalCount: Int?
        }
        let id: Int?
        let created: Date?
        let content: String?
        let entity: Entity?
        let reaction: Reaction?
        let reactions: Reactions?
        let medias: Connection<MomentMedia>?

        var moment: Moment {
            Moment(
                id: id ?? 0, created: created, content: content, entity: entity,
                liked: reaction?.type?.isEmpty == false, likes: reactions?.totalCount ?? 0, medias: medias?.nodes ?? [])
        }
    }

    /// Fetches one page of the moments feed of an entity, newest first. `search` filters by
    /// hashtag. Unlike the web app, this does not mark them read.
    public func momentsPage(
        entityID: Int, limit: Int = 20, offset: Int = 0, search: String = ""
    ) async throws -> MomentsPage {
        try requireEntity(entityID)
        try requirePage(limit: limit, offset: offset)
        let variables: [String: JSONValue] = [
            "entityId": .int(entityID), "limit": .int(limit), "offset": .int(offset), "search": .string(search),
            "orderBy": [["column": "CREATED", "direction": "DESC"]],
        ]
        let data = try await execute(.entityMoments, variables, as: NodeData<MomentsNode>.self)
        guard let node = data.node else { throw ClassAppError.notFound("entity \(entityID) not found") }
        let moments = node.moments ?? Connection()
        return MomentsPage(moments: moments.nodes.map(\.moment), pageInfo: moments.pageInfo)
    }

    /// Returns every moment from `offset` on, and fetches pages of `pageSize` as a loop gets to
    /// them.
    public func moments(
        entityID: Int, pageSize: Int = 20, offset: Int = 0, search: String = ""
    ) -> PagedSequence<Moment> {
        PagedSequence(offset: offset, pageSize: pageSize) { next in
            let page = try await self.momentsPage(entityID: entityID, limit: pageSize, offset: next, search: search)
            return (page.moments, page.pageInfo)
        }
    }

    /// Likes a moment as an inbox, or takes the like back. This has not been verified against the
    /// real server.
    public func setMomentLiked(entityID: Int, momentID: Int, liked: Bool) async throws {
        try requireEntity(entityID)
        if momentID == 0 { throw ClassAppError.invalidArgument("the moment id is required") }
        var input: [String: JSONValue] = ["messageId": .int(momentID), "entityId": .int(entityID)]
        if liked { input["type"] = "LIKE" }
        _ = try await execute(liked ? .createReaction : .deleteReaction, ["input": .object(input)], as: Ignored.self)
    }

    // MARK: - Authentication

    private struct AuthMethodData: Decodable {
        struct Payload: Decodable {
            let authenticationMethod: String?
            let isNewUser: Bool?
        }
        let getAuthenticationMethod: Payload
    }

    private struct AuthUser: Decodable {
        struct OAuthProvider: Decodable {
            let accessToken: String?
            let refreshToken: String?
        }
        let id: Int?
        let oauthProvider: OAuthProvider?
    }

    private struct PasswordData: Decodable {
        struct Payload: Decodable {
            let requiresOtp: Bool?
            let user: AuthUser?
        }
        let passwordAuthenticate: Payload
    }

    private struct CodeData: Decodable {
        struct Payload: Decodable {
            let user: AuthUser?
        }
        let codeAuthenticate: Payload
    }

    private func authResult(_ user: AuthUser?, requiresOTP: Bool) throws -> AuthResult {
        // The token of a login that still needs a code is not usable yet.
        let token = requiresOTP ? nil : user?.oauthProvider?.accessToken
        if !requiresOTP, token?.isEmpty != false {
            throw ClassAppError.decoding(
                DecodingError.dataCorrupted(
                    .init(codingPath: [], debugDescription: "the login returned no access token")))
        }
        return AuthResult(
            token: token, refreshToken: user?.oauthProvider?.refreshToken, requiresOTP: requiresOTP,
            userID: user?.id ?? 0)
    }

    /// Reports how a contact is expected to log in. Optional.
    public func authenticationMethod(_ contact: Contact) async throws -> AuthMethod {
        let data = try await execute(
            .getAuthenticationMethod, try contact.variables(), as: AuthMethodData.self, authenticated: false)
        let payload = data.getAuthenticationMethod
        return AuthMethod(method: payload.authenticationMethod ?? "", isNewUser: payload.isNewUser ?? false)
    }

    /// Logs in with a password. When the result has ``AuthResult/requiresOTP``, call
    /// ``sendCode(_:)`` and then ``logIn(_:code:)``.
    public func logIn(_ contact: Contact, password: String) async throws -> AuthResult {
        var input = try contact.variables()
        if password.isEmpty { throw ClassAppError.invalidArgument("the password is required") }
        input["password"] = .string(password)
        let data = try await execute(
            .passwordAuthenticate, ["input": .object(input)], as: PasswordData.self, authenticated: false)
        let payload = data.passwordAuthenticate
        return try authResult(payload.user, requiresOTP: payload.requiresOtp ?? false)
    }

    /// Requests a one-time code for a contact, by email or SMS. The code can have letters as well
    /// as digits.
    public func sendCode(_ contact: Contact) async throws {
        _ = try await execute(.sendCode, try contact.variables(), as: Ignored.self, authenticated: false)
    }

    /// Completes a login with the code received after ``sendCode(_:)``.
    public func logIn(_ contact: Contact, code: String) async throws -> AuthResult {
        _ = try contact.variables()
        if code.isEmpty { throw ClassAppError.invalidArgument("the code is required") }
        let input: JSONValue = ["code": .string(code), "address": .string(contact.address)]
        let data = try await execute(.codeAuthenticate, ["input": input], as: CodeData.self, authenticated: false)
        return try authResult(data.codeAuthenticate.user, requiresOTP: false)
    }

    // MARK: - Web app

    /// The base address of the ClassApp web app. It is not the endpoint of the API.
    public static let webAppURL = URL(string: "https://classapp.com.br")!

    /// The page of a message in the ClassApp web app, as seen from an inbox.
    public static func messageWebURL(entityID: Int, messageID: Int) -> URL {
        webAppURL.appending(path: "entities/\(entityID)/messages/\(messageID)")
    }

    /// The moments feed of an inbox in the ClassApp web app.
    public static func momentsWebURL(entityID: Int) -> URL {
        webAppURL.appending(path: "entities/\(entityID)/moments")
    }
}
