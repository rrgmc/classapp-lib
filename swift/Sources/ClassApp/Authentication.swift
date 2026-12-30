import Foundation

/// Identifies a user for the login calls.
public enum Contact: Hashable, Sendable {
    case email(String)
    case phone(String)

    /// Reads what a user typed: an email address if it contains `@`, or else a phone number.
    public init(parsing input: String) {
        let text = input.trimmingCharacters(in: .whitespacesAndNewlines)
        self = text.contains("@") ? .email(text) : .phone(text)
    }

    /// Takes exactly one of the two. Neither or both is an
    /// ``ClassAppError/invalidArgument(_:)`` error.
    public init(email: String?, phone: String?) throws {
        switch (email, phone) {
        case (let email?, nil): self = .email(email)
        case (nil, let phone?): self = .phone(phone)
        default: throw ClassAppError.invalidArgument("exactly one of email or phone is required")
        }
    }

    /// The email address or phone number, which a one-time code is bound to.
    public var address: String {
        switch self {
        case .email(let address), .phone(let address): address
        }
    }

    /// The contact as the login mutations expect it.
    func variables() throws -> [String: JSONValue] {
        if address.allSatisfy(\.isWhitespace) {
            throw ClassAppError.invalidArgument("the email or phone number is empty")
        }
        switch self {
        case .email(let email): return ["email": .string(email)]
        case .phone(let phone): return ["phone": .string(phone)]
        }
    }
}

/// How a contact is expected to log in.
public struct AuthMethod: Hashable, Sendable {
    /// "password", or a method that uses a one-time code.
    public var method: String
    /// The contact has no account yet.
    public var isNewUser: Bool

    public init(method: String, isNewUser: Bool) {
        self.method = method
        self.isNewUser = isNewUser
    }
}

/// The outcome of a login step.
public struct AuthResult: Hashable, Sendable {
    /// The access token for ``ClassAppClient/withToken(_:)``. It is nil while a one-time code is
    /// still required.
    public var token: String?
    public var refreshToken: String?
    /// The password was accepted, but a one-time code is still required.
    public var requiresOTP: Bool
    public var userID: Int

    public init(token: String?, refreshToken: String?, requiresOTP: Bool, userID: Int) {
        self.token = token
        self.refreshToken = refreshToken
        self.requiresOTP = requiresOTP
        self.userID = userID
    }
}
