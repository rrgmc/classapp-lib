import Foundation
import Testing

@testable import ClassApp

/// Runs the shared test cases of spec/cases. Their format is described in spec/README.md.
struct SpecCasesTests {
    @Test(arguments: try Spec.cases())
    func runs(_ specCase: Spec.Case) async throws {
        let server = StubServer()
        let client = server.client(token: specCase.token)
        for (i, step) in specCase.steps.enumerated() {
            server.enqueue(step.exchanges.map(\.response.stub))
            let outcome: Result<JSONValue, any Error>
            do {
                outcome = .success(try await call(client, step, batchSize: specCase.batchSize ?? 50))
            } catch {
                outcome = .failure(error)
            }

            let requests = server.takeRequests()
            _ = server.discardResponses()
            #expect(requests.count == step.exchanges.count, "step \(i): number of requests (\(outcome))")
            for (request, exchange) in zip(requests, step.exchanges) {
                let login = Spec.loginCalls.contains(step.call)
                try check(request, exchange, token: login ? nil : specCase.token)
            }

            switch (outcome, step.error) {
            case (.success, let want?):
                Issue.record("step \(i): want a \(want.kind) error")
            case (.failure(let error), let want?):
                #expect(kind(error) == want.kind, "step \(i): \(error)")
                if let message = want.message { #expect(error.localizedDescription == message) }
                if let status = want.status, case ClassAppError.httpStatus(let got) = error { #expect(got == status) }
            case (.failure(let error), nil):
                Issue.record("step \(i): \(error)")
            case (.success(let got), nil):
                if let want = step.result {
                    #expect(Spec.differences("result", want, got) == [], "step \(i)")
                }
            }
        }
    }

    private func check(_ request: StubServer.Request, _ want: Spec.Exchange, token: String?) throws {
        #expect(request.method == "POST")
        #expect(request.headers["Content-Type"] == "application/json")
        #expect(request.headers["Authorization"] == token.map { "Bearer \($0)" })
        let query = URLComponents(url: request.url, resolvingAgainstBaseURL: false)?.queryItems ?? []
        #expect(query.first { $0.name == "client_id" }?.value == ClassAppClient.Configuration().clientID)
        #expect(query.first { $0.name == "tz_offset" }?.value == "-180")
        #expect(query.first { $0.name == "locale" }?.value == "pt")

        struct Body: Decodable {
            let operationName: String
            let query: String
            let variables: JSONValue?
        }
        let body = try JSONDecoder().decode(Body.self, from: request.body)
        let operation = try Spec.operation(want.operation)
        #expect(body.operationName == operation.name)
        #expect(body.query == operation.document, "document of \(want.operation)")
        #expect(body.variables ?? .object([:]) == want.variables ?? .object([:]))
    }

    /// Makes one call and returns its result in the shape that spec/README.md describes.
    private func call(_ client: ClassAppClient, _ step: Spec.Step, batchSize: Int) async throws -> JSONValue {
        let args = step.args ?? Spec.Args()
        let entityID = args.entityId ?? 0
        func contact() throws -> Contact {
            try Contact(email: args.contact?.email, phone: args.contact?.phone)
        }
        switch step.call {
        case "viewer":
            return try Spec.json(await client.viewer())
        case "labels":
            return try Spec.json(await client.labels(entityID: entityID))
        case "messagesPage":
            return try Spec.json(
                await client.messagesPage(
                    entityID: entityID, limit: args.limit ?? 25, offset: args.offset ?? 0, folder: args.folder,
                    search: args.search ?? "", labelIDs: args.labelIds ?? [], recipientIDs: args.recipientIds))
        case "messages":
            var messages: [Message] = []
            for try await message in client.messages(
                entityID: entityID, pageSize: args.limit ?? 25, offset: args.offset ?? 0, folder: args.folder,
                search: args.search ?? "", labelIDs: args.labelIds ?? [], recipientIDs: args.recipientIds)
            {
                messages.append(message)
            }
            return try Spec.json(messages)
        case "unreadMessageIds":
            return .ids(try await client.unreadMessageIDs(entityID: entityID).sorted())
        case "message":
            let message = try await client.message(id: args.id ?? 0, entityID: args.entityId)
            return try Spec.json(message, adding: ["body": .string(message.body)])
        case "setMessagesStatus":
            try await client.setMessagesStatus(
                entityID: entityID, ids: args.ids ?? [], status: try #require(args.status), batchSize: batchSize)
        case "polls":
            let polls = try await client.polls(entityID: entityID, messageID: args.messageId ?? 0)
            return .array(try polls.map { try Spec.json($0, adding: ["remaining": .int($0.remaining)]) })
        case "votePoll":
            try await client.votePoll(entityID: entityID, pollID: args.pollId ?? 0, optionID: args.optionId ?? 0)
        case "momentsPage":
            return try Spec.json(
                await client.momentsPage(
                    entityID: entityID, limit: args.limit ?? 20, offset: args.offset ?? 0, search: args.search ?? ""))
        case "setMomentLiked":
            try await client.setMomentLiked(
                entityID: entityID, momentID: args.momentId ?? 0, liked: args.liked == true)
        case "authenticationMethod":
            let method = try await client.authenticationMethod(contact())
            return ["method": .string(method.method), "isNewUser": .bool(method.isNewUser)]
        case "loginWithPassword":
            return json(try await client.logIn(contact(), password: args.password ?? ""))
        case "sendCode":
            try await client.sendCode(contact())
        case "loginWithCode":
            return json(try await client.logIn(contact(), code: args.code ?? ""))
        default:
            Issue.record("the runner does not know the call \(step.call)")
        }
        return .null
    }

    private func json(_ result: AuthResult) -> JSONValue {
        [
            "token": result.token.map(JSONValue.string) ?? .null,
            "refreshToken": result.refreshToken.map(JSONValue.string) ?? .null,
            "requiresOtp": .bool(result.requiresOTP), "userId": .int(result.userID),
        ]
    }

    private func kind(_ error: any Error) -> String {
        switch error as? ClassAppError {
        case .invalidArgument: "invalidArgument"
        case .unauthorized: "unauthorized"
        case .graphQL: "graphql"
        case .httpStatus: "httpStatus"
        case .invalidResponse: "invalidResponse"
        case .decoding: "decode"
        case .notFound: "notFound"
        case .network, nil: "unexpected"
        }
    }
}

