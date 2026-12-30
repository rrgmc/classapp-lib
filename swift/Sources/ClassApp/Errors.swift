import Foundation

/// A single entry of the GraphQL `errors` list.
public struct GraphQLError: Hashable, Sendable, Decodable {
    /// Readable text, in the language of ``ClassAppClient/Configuration/locale``.
    public var message = ""
    /// The error class, such as "GraphQLError".
    public var name: String?

    public init(message: String, name: String? = nil) {
        self.message = message
        self.name = name
    }

    private enum CodingKeys: CodingKey { case message, name }

    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        try container.read(.message, into: &message)
        try container.read(.name, into: &name)
    }
}

/// What the calls of ``ClassAppClient`` throw. The only other error is `CancellationError`,
/// when the task is canceled.
public enum ClassAppError: Error {
    /// An argument is missing or wrong. Nothing was sent.
    case invalidArgument(String)
    /// The request got no response, for example without a connection. The cause is usually
    /// a `URLError`.
    case network(any Error)
    /// The session has expired: log in again. A login never throws this; there, a rejected
    /// credential is a ``graphQL(_:httpStatus:)`` error.
    case unauthorized([GraphQLError])
    /// The server rejected the request. It usually does so with another HTTP status than
    /// 200, so the status is informational only.
    case graphQL([GraphQLError], httpStatus: Int)
    /// Another HTTP status than 200 without GraphQL errors, such as a gateway error.
    case httpStatus(Int)
    /// A successful response that is not from the API, such as the sign-in page of a public
    /// network.
    case invalidResponse(String)
    /// The data of the response has an unexpected shape.
    case decoding(any Error)
    /// The entity or message does not exist, or the user has no access to it.
    case notFound(String)

    /// Whether the server rejected an optional form of a query (undocumented fields, an
    /// unknown shape), so that the documented one is worth a try. Any other failure says
    /// nothing about the query.
    var rejectsQuery: Bool {
        switch self {
        case .graphQL, .decoding: true
        default: false
        }
    }
}

extension ClassAppError: LocalizedError {
    public var errorDescription: String? {
        switch self {
        case .invalidArgument(let message), .invalidResponse(let message), .notFound(let message): message
        case .network(let error): "request failed: \(error.localizedDescription)"
        case .unauthorized(let errors): Self.describe(errors) ?? "the session has expired"
        case .graphQL(let errors, _): Self.describe(errors) ?? "graphql error"
        case .httpStatus(let status): "unexpected HTTP status \(status)"
        case .decoding(let error): "decode response: \(error)"
        }
    }

    private static func describe(_ errors: [GraphQLError]) -> String? {
        guard let first = errors.first else { return nil }
        return errors.count == 1 ? first.message : "\(first.message) (and \(errors.count - 1) more)"
    }
}
