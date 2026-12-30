import Foundation
import Testing

@testable import ClassApp

/// What the shared cases of `SpecCasesTests` can't express.
struct ClassAppClientTests {
    private func page(_ ids: ClosedRange<Int>, more: Bool) -> StubServer.Response {
        let nodes = ids.map { #"{"id":\#($0)}"# }.joined(separator: ",")
        return .http(#"{"data":{"node":{"messages":{"nodes":[\#(nodes)],"pageInfo":{"hasNextPage":\#(more)}}}}}"#)
    }

    private func variables(_ request: StubServer.Request) throws -> [String: JSONValue] {
        struct Body: Decodable { let variables: [String: JSONValue] }
        return try JSONDecoder().decode(Body.self, from: request.body).variables
    }

    @Test func configuration() async throws {
        let server = StubServer(.http(#"{"data":{"viewer":{"id":1}}}"#))
        let client = server.client(token: nil) {
            $0.endpoint.append(queryItems: [URLQueryItem(name: "extra", value: "1")])
            $0.clientID = "id"
            $0.locale = "en"
            $0.timeZoneOffset = 60
            $0.userAgent = "test-agent"
        }
        _ = try await client.withToken("other").viewer()
        let request = try #require(server.takeRequests().first)
        #expect(request.url.path() == "/graphql")
        #expect(request.url.query() == "extra=1&client_id=id&tz_offset=60&locale=en")
        #expect(request.headers["User-Agent"] == "test-agent")
        #expect(request.headers["Authorization"] == "Bearer other")
    }

    @Test(arguments: [nil, ""]) func callsNeedAToken(_ token: String?) async {
        let server = StubServer()
        await #expect {
            try await server.client(token: token).viewer()
        } throws: {
            if case ClassAppError.invalidArgument = $0 { true } else { false }
        }
        #expect(server.takeRequests().isEmpty)
    }

    /// A network failure says nothing about whether the server accepts the extra fields.
    @Test func networkFailureKeepsTheExtraFields() async throws {
        let server = StubServer(.failure(.notConnectedToInternet), page(1...1, more: false))
        let client = server.client()
        await #expect {
            try await client.messagesPage(entityID: 7)
        } throws: {
            if case ClassAppError.network(let cause as URLError) = $0 {
                cause.code == .notConnectedToInternet
            } else {
                false
            }
        }
        _ = try await client.messagesPage(entityID: 7)
        let bodies = server.takeRequests().map { String(decoding: $0.body, as: UTF8.self) }
        #expect(bodies.count == 2)
        #expect(bodies.allSatisfy { $0.contains("surveysCount") })
    }

    /// The default session goes to a real, closed port here.
    @Test func refusedConnection() async {
        var configuration = ClassAppClient.Configuration()
        configuration.endpoint = URL(string: "https://127.0.0.1:1/graphql")!
        let client = ClassAppClient(token: "tok-test", configuration: configuration)
        await #expect {
            try await client.viewer()
        } throws: {
            if case ClassAppError.network = $0 { true } else { false }
        }
    }

    @Test(.timeLimit(.minutes(1))) func cancelingTheTaskCancelsTheCall() async throws {
        let server = StubServer(.silence)
        let client = server.client()
        let task = Task { try await client.message(id: 42, entityID: 5) }
        while server.takeRequests().isEmpty { try await Task.sleep(for: .milliseconds(5)) }
        task.cancel()
        await #expect(throws: CancellationError.self) { try await task.value }
        #expect(server.takeRequests().isEmpty, "it must not fall back to the plain query")
    }

    @Test func recentMessagesStopsAtMax() async throws {
        let server = StubServer(page(1...2, more: true), page(3...3, more: true))
        let result = try await server.client().recentMessages(entityID: 7, max: 3, pageSize: 2)
        #expect(result.messages.map(\.id) == [1, 2, 3])
        #expect(result.pageInfo.hasNextPage)
        let limits = try server.takeRequests().map { try variables($0)["limit"] }
        #expect(limits == [2, 1])
    }

    @Test func loopReadsOnlyThePagesItNeeds() async throws {
        let server = StubServer(page(1...2, more: true))
        for try await message in server.client().messages(entityID: 7, pageSize: 2) where message.id == 2 { break }
        #expect(server.takeRequests().count == 1)
    }

    @Test func eachLoopStartsOver() async throws {
        let server = StubServer(page(1...1, more: false), page(2...2, more: false))
        let messages = server.client().messages(entityID: 7)
        var ids: [Int] = []
        for try await message in messages { ids.append(message.id) }
        for try await message in messages { ids.append(message.id) }
        #expect(ids == [1, 2])
        #expect(try server.takeRequests().map { try variables($0)["offset"] } == [0, 0])
    }

    @Test func anErrorEndsTheSequence() async throws {
        let server = StubServer(page(1...1, more: true), .http(status: 502, ""))
        var messages = server.client().messages(entityID: 7, pageSize: 1).makeAsyncIterator()
        #expect(try await messages.next()?.id == 1)
        await #expect(throws: ClassAppError.self) { try await messages.next() }
        #expect(try await messages.next() == nil)
    }

    @Test func momentsFollowThePages() async throws {
        func moments(_ id: Int, more: Bool) -> StubServer.Response {
            .http(#"{"data":{"node":{"moments":{"nodes":[{"id":\#(id)}],"pageInfo":{"hasNextPage":\#(more)}}}}}"#)
        }
        let server = StubServer(moments(1, more: true), moments(2, more: false))
        var ids: [Int] = []
        for try await moment in server.client().moments(entityID: 7, pageSize: 1) { ids.append(moment.id) }
        #expect(ids == [1, 2])
        #expect(try server.takeRequests().map { try variables($0)["offset"] } == [0, 1])
    }

    @Test func pageSizesMustBePositive() async {
        let client = StubServer().client()
        await #expect(throws: ClassAppError.self) { try await client.messagesPage(entityID: 7, limit: 0) }
        await #expect(throws: ClassAppError.self) { try await client.momentsPage(entityID: 7, offset: -1) }
        await #expect(throws: ClassAppError.self) {
            try await client.setMessagesStatus(entityID: 7, ids: [1], status: .read, batchSize: 0)
        }
    }

    @Test func errorDescriptions() {
        let errors = [GraphQLError(message: "first"), GraphQLError(message: "second")]
        #expect(ClassAppError.graphQL(errors, httpStatus: 400).localizedDescription == "first (and 1 more)")
        #expect(ClassAppError.unauthorized([]).localizedDescription == "the session has expired")
    }

    @Test func webURLs() {
        let message = ClassAppClient.messageWebURL(entityID: 7, messageID: 42)
        #expect(message.absoluteString == "https://classapp.com.br/entities/7/messages/42")
        #expect(
            ClassAppClient.momentsWebURL(entityID: 7).absoluteString == "https://classapp.com.br/entities/7/moments")
    }
}

struct ModelTests {
    @Test func contactParsing() {
        #expect(Contact(parsing: " ana@example.com ") == .email("ana@example.com"))
        #expect(Contact(parsing: "+55 11 99999-0000") == .phone("+55 11 99999-0000"))
    }

    @Test func anEmptyContactIsRejected() async {
        let server = StubServer()
        await #expect(throws: ClassAppError.self) {
            try await server.client(token: nil).sendCode(Contact(parsing: " "))
        }
        #expect(server.takeRequests().isEmpty)
    }

    @Test func pollChoices() {
        var poll = Poll(id: 1, name: "Class?", options: [], maxChoices: 2, chosen: [11])
        #expect(poll.canChoose(12))
        #expect(!poll.canChoose(11), "already chosen")
        poll.expired = true
        #expect(!poll.canChoose(12))
        poll.expired = false
        poll.deleted = true
        #expect(!poll.canChoose(12))
        poll.deleted = false
        poll.chosen = [11, 12]
        #expect(!poll.canChoose(13), "no choice left")
    }

    @Test func displayURI() {
        #expect(Media(type: "IMAGE", uri: "low", original: "wide").displayURI == "wide")
        #expect(Media(type: "IMAGE", uri: "low").displayURI == "low")
        #expect(Media(type: "FILE", uri: "doc", original: "wide").displayURI == "doc")
        #expect(MomentMedia(mimetype: "image/jpeg", uri: "low", original: "wide").displayURI == "wide")
        #expect(MomentMedia(mimetype: "video/mp4", uri: "video", original: "wide").displayURI == "video")
    }

    @Test func timestamps() {
        let instant = Date(timeIntervalSince1970: 1_767_348_000)  // 2026-01-02T10:00:00Z
        #expect(parseTimestamp("2026-01-02T10:00:00Z") == instant)
        #expect(parseTimestamp("2026-01-02T10:00:00.000Z") == instant)
        #expect(parseTimestamp("2026-01-02T07:00:00-03:00") == instant)
        #expect(parseTimestamp("2026-01-02T10:00:00.250Z") == instant.addingTimeInterval(0.25))
        #expect(parseTimestamp("yesterday") == nil)
    }

    /// Apps keep the models on the device, with an encoder of their own.
    @Test func modelsCanBeStored() throws {
        let entity = Entity(id: 7, fullname: "School", picture: Picture(id: 8, uri: "p"))
        let viewer = Viewer(
            id: 1, fullname: "Ana", created: Date(timeIntervalSince1970: 0.5),
            entities: [ViewerEntity(id: 7, fullname: "Student", organization: Organization(id: 5, fullname: "School"))])
        let page = MessagesPage(
            messages: [Message(id: 1, sentAt: Date(), public: true, unread: true, entity: entity)],
            pageInfo: PageInfo(hasNextPage: true))
        let detail = MessageDetail(
            id: 1, content: "c", public: true, label: MessageLabel(id: 1, title: "Avisos"), tags: [Tag(id: 1, name: "4B")],
            medias: [Media(id: 9, type: "IMAGE", size: 1234)],
            reports: [Report(id: 3, results: [ReportResult(reportFieldID: 1, entityID: 5, value: ["a", "[b]"])])])
        let poll = Poll(id: 1, name: "Class?", options: [PollOption(id: 11, value: "Yes")], chosen: [11])
        let moments = MomentsPage(
            moments: [Moment(id: 1, liked: true, likes: 2, medias: [MomentMedia(id: 1)])], pageInfo: PageInfo())

        func expectStored<T: Codable & Equatable>(_ value: T) throws {
            #expect(try JSONDecoder().decode(T.self, from: JSONEncoder().encode(value)) == value)
        }
        try expectStored(viewer)
        try expectStored(page)
        try expectStored(detail)
        try expectStored(poll)
        try expectStored(moments)
    }
}
