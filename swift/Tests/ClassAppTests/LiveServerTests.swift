import Foundation
import Testing
import os

@testable import ClassApp

private let tokenFile = ProcessInfo.processInfo.environment["CLASSAPP_TOKEN_FILE"]

/// Runs the read operations against the real server, with the token file that the environment
/// variable `CLASSAPP_TOKEN_FILE` names. Without it, these tests are skipped.
///
/// They must not change anything, and their messages must not contain names, ids or message text.
@Suite(.enabled(if: tokenFile != nil), .serialized)
struct LiveServerTests {
    private let client: ClassAppClient

    init() throws {
        let token = try String(contentsOfFile: #require(tokenFile), encoding: .utf8)
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [OnlyQueries.self]
        client = ClassAppClient(
            token: token.trimmingCharacters(in: .whitespacesAndNewlines),
            session: URLSession(configuration: configuration))
    }

    @Test func mutationsAreRefused() async {
        await #expect {
            try await client.setMessagesStatus(entityID: 1, ids: [1], status: .read)
        } throws: {
            if case ClassAppError.network(let cause as URLError) = $0 { cause.code == OnlyQueries.refused } else { false }
        }
    }

    @Test func readOperations() async throws {
        let viewer = try await client.viewer()
        try #require(!viewer.entities.isEmpty, "the user has no inbox")
        for inbox in viewer.entities.map(\.id) {
            let labels = try await client.labels(entityID: inbox)
            let labelsAreComplete = labels.allSatisfy { $0.id != 0 && !$0.title.isEmpty }
            #expect(labelsAreComplete)

            let unread = try await client.unreadMessageIDs(entityID: inbox)
            var messages: [Message] = []
            for try await message in client.messages(entityID: inbox, pageSize: 50) {
                messages.append(message)
                if messages.count == 200 { break }
            }
            let messagesAreComplete = messages.allSatisfy { $0.id != 0 && $0.created != nil }
            #expect(messagesAreComplete)
            let distinct = Set(messages.map(\.id)).count
            #expect(distinct == messages.count, "a message is repeated")
            for folder in MessageFolder.allCases {
                _ = try await client.messagesPage(entityID: inbox, limit: 1, folder: folder)
            }

            // Only messages that are already read, so that opening one can't change its state.
            let read = messages.filter { !unread.contains($0.id) }
            let samples = Set(
                [
                    read.first, read.first { $0.imagesCount > 0 }, read.first { $0.filesCount > 0 },
                    read.first { $0.reportsCount > 0 }, read.first { $0.surveysCount > 0 },
                ].compactMap { $0 })
            for listed in samples {
                let detail = try await client.message(id: listed.id, entityID: inbox)
                let isSame = detail.id == listed.id
                #expect(isSame, "another message was opened")
                let attachments = detail.medias.count
                #expect(attachments >= listed.imagesCount + listed.filesCount, "an attachment is missing")
                let haveAddresses = detail.medias.allSatisfy { $0.displayURI?.isEmpty == false }
                #expect(haveAddresses, "an attachment has no address")
                let hasReport = listed.reportsCount == 0 || detail.reports.contains { !$0.results.isEmpty }
                #expect(hasReport, "a report is missing")
            }

            let withPolls = read.filter { $0.surveysCount > 0 }.prefix(5)
            for message in withPolls {
                let polls = try await client.polls(entityID: inbox, messageID: message.id)
                #expect(polls.count > 0, "a poll is missing")
                let pollsAreComplete = polls.allSatisfy { poll in
                    !poll.name.isEmpty && !poll.options.isEmpty
                        && Set(poll.chosen).isSubset(of: poll.options.map(\.id))
                }
                #expect(pollsAreComplete)
            }

            let moments = try await client.momentsPage(entityID: inbox, limit: 40).moments
            let momentsAreComplete = moments.allSatisfy { moment in
                moment.id != 0 && moment.medias.allSatisfy { $0.displayURI?.isEmpty == false }
            }
            #expect(momentsAreComplete)

            let stillUnread = try await client.unreadMessageIDs(entityID: inbox).isSuperset(of: unread)
            #expect(stillUnread, "a message is no longer unread")
            print(
                "live: \(messages.count) messages, \(unread.count) unread, \(samples.count) opened,",
                "\(withPolls.count) with a poll, \(moments.count) moments")
        }
        let fellBack = OnlyQueries.documents.withLock { $0.contains(GraphQLOperation.entityMessages.document) }
        #expect(!fellBack, "the server rejected the extra message fields")
    }
}

/// Forwards the queries to the network, and refuses everything else.
private final class OnlyQueries: URLProtocol {
    static let refused = URLError.Code.userAuthenticationRequired
    static let documents = OSAllocatedUnfairLock(initialState: Set<String>())

    private var forwarded: URLSessionDataTask?

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        struct Body: Decodable { let query: String }
        var request = request
        request.httpBody = request.bodyData
        guard let body = request.httpBody, let query = try? JSONDecoder().decode(Body.self, from: body).query,
            query.hasPrefix("query "), !query.contains("mutation")
        else {
            client?.urlProtocol(self, didFailWithError: URLError(Self.refused))
            return
        }
        Self.documents.withLock { _ = $0.insert(query) }
        // The completion handler runs on another thread. Nothing else uses the protocol
        // meanwhile.
        nonisolated(unsafe) let this = self
        forwarded = ClassAppClient.defaultSession.dataTask(with: request) { data, response, error in
            if let data, let response {
                this.client?.urlProtocol(this, didReceive: response, cacheStoragePolicy: .notAllowed)
                this.client?.urlProtocol(this, didLoad: data)
                this.client?.urlProtocolDidFinishLoading(this)
            } else {
                this.client?.urlProtocol(this, didFailWithError: error ?? URLError(.unknown))
            }
        }
        forwarded?.resume()
    }

    override func stopLoading() { forwarded?.cancel() }
}
