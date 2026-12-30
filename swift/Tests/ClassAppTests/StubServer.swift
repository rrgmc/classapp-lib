import Foundation
import os

@testable import ClassApp

/// Answers the requests of one test without a network.
///
/// Each stub has a host name of its own, by which `StubProtocol` finds it, so the tests can run
/// at the same time.
final class StubServer: Sendable {
    enum Response: Sendable {
        case http(status: Int = 200, String)
        case failure(URLError.Code)
        /// Never answers.
        case silence
    }

    struct Request: Sendable {
        let method: String?
        let url: URL
        let headers: [String: String]
        let body: Data
    }

    let endpoint: URL
    private let host: String
    private let state = OSAllocatedUnfairLock(initialState: (responses: [Response](), requests: [Request]()))

    init(_ responses: Response...) {
        host = "stub-\(UUID().uuidString.lowercased()).example.com"
        endpoint = URL(string: "https://\(host)/graphql")!
        enqueue(responses)
        StubProtocol.stubs.withLock { $0[host] = self }
    }

    func enqueue(_ responses: [Response]) { state.withLock { $0.responses += responses } }

    /// Forgets the responses that no request took, and returns how many there were.
    func discardResponses() -> Int {
        state.withLock { state in
            defer { state.responses = [] }
            return state.responses.count
        }
    }

    /// The requests since the last call.
    func takeRequests() -> [Request] {
        state.withLock { state in
            defer { state.requests = [] }
            return state.requests
        }
    }

    /// Records a request and returns its response. A request that no test expects gets a status
    /// that no test expects.
    fileprivate func answer(_ request: Request) -> Response {
        state.withLock {
            $0.requests.append(request)
            return $0.responses.isEmpty ? .http(status: 418, "unexpected request") : $0.responses.removeFirst()
        }
    }

    func client(token: String? = "tok-test", _ change: (inout ClassAppClient.Configuration) -> Void = { _ in })
        -> ClassAppClient
    {
        var configuration = ClassAppClient.Configuration()
        configuration.endpoint = endpoint
        change(&configuration)
        return ClassAppClient(token: token, configuration: configuration, session: Self.session)
    }

    private static let session = {
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [StubProtocol.self]
        return URLSession(configuration: configuration)
    }()
}

/// Hands the requests of a session to the `StubServer` that their host names.
private final class StubProtocol: URLProtocol {
    static let stubs = OSAllocatedUnfairLock(initialState: [String: StubServer]())

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        guard let url = request.url, let stub = Self.stubs.withLock({ $0[url.host() ?? ""] }) else {
            client?.urlProtocol(self, didFailWithError: URLError(.cannotFindHost))
            return
        }
        let recorded = StubServer.Request(
            method: request.httpMethod, url: url, headers: request.allHTTPHeaderFields ?? [:], body: request.bodyData)
        switch stub.answer(recorded) {
        case .http(let status, let text):
            let response = HTTPURLResponse(url: url, statusCode: status, httpVersion: nil, headerFields: nil)!
            client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
            client?.urlProtocol(self, didLoad: Data(text.utf8))
            client?.urlProtocolDidFinishLoading(self)
        case .failure(let code):
            client?.urlProtocol(self, didFailWithError: URLError(code))
        case .silence:
            break
        }
    }

    override func stopLoading() {}
}

extension URLRequest {
    /// The body, which a session hands to a protocol as a stream.
    var bodyData: Data {
        if let httpBody { return httpBody }
        guard let stream = httpBodyStream else { return Data() }
        stream.open()
        defer { stream.close() }
        var data = Data()
        var buffer = [UInt8](repeating: 0, count: 4096)
        while case let count = stream.read(&buffer, maxLength: buffer.count), count > 0 { data += buffer[..<count] }
        return data
    }
}
