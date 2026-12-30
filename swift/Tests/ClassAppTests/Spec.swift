import Foundation
import Testing

@testable import ClassApp

/// The files of spec/ and their format, which spec/README.md describes.
enum Spec {
    static let directory = URL(filePath: #filePath).appending(path: "../../../../spec").standardized

    static let loginCalls = ["authenticationMethod", "loginWithPassword", "sendCode", "loginWithCode"]

    struct Case: Decodable, CustomTestStringConvertible {
        let name: String
        let token: String?
        let batchSize: Int?
        let steps: [Step]
        var testDescription: String { name }
    }

    struct Step: Decodable {
        let call: String
        let args: Args?
        let exchanges: [Exchange]
        let result: JSONValue?
        let error: Failure?
    }

    struct Exchange: Decodable {
        let operation: String
        let variables: JSONValue?
        let response: Response
    }

    struct Response: Decodable {
        let status: Int?
        let body: JSONValue?
        let text: String?
        var stub: StubServer.Response { .http(status: status ?? 200, body?.text ?? text ?? "") }
    }

    struct Failure: Decodable {
        let kind: String
        let message: String?
        let status: Int?
    }

    struct Args: Decodable {
        var entityId, id, limit, offset, messageId, pollId, optionId, momentId: Int?
        var ids, labelIds, recipientIds: [Int]?
        var search, password, code: String?
        var status: MessageStatus?
        var folder: MessageFolder?
        var liked: Bool?
        var contact: ContactArgs?
    }

    struct ContactArgs: Decodable {
        let email: String?
        let phone: String?
    }

    static func cases() throws -> [Case] {
        let files = try FileManager.default.contentsOfDirectory(
            at: directory.appending(path: "cases"), includingPropertiesForKeys: nil)
        return try files.filter { $0.pathExtension == "json" }
            .sorted { $0.path < $1.path }
            .flatMap { file in
                let data = try Data(contentsOf: file)
                try checkKeys(try JSONDecoder().decode(JSONValue.self, from: data))
                return try JSONDecoder().decode([Case].self, from: data)
            }
    }

    struct UnknownKey: Error {
        let path: String
    }

    /// Rejects a key that the runner does not know, so that a misspelled one does not weaken a
    /// case.
    private static func checkKeys(_ cases: JSONValue) throws {
        func check(_ value: JSONValue, _ path: String) throws {
            switch value {
            case .array(let items):
                for item in items { try check(item, path) }
            case .object(let object):
                // Without a list of keys, the value is data for the test.
                guard let known = keys[path] else { return }
                for (key, value) in object {
                    guard known.contains(key) else { throw UnknownKey(path: "\(path).\(key)") }
                    try check(value, "\(path).\(key)")
                }
            default: break
            }
        }
        try check(cases, "case")
    }

    private static let keys: [String: Set<String>] = [
        "case": ["name", "token", "batchSize", "steps"],
        "case.steps": ["call", "args", "exchanges", "result", "error"],
        "case.steps.args": [
            "entityId", "id", "ids", "status", "limit", "offset", "folder", "search", "labelIds", "recipientIds",
            "messageId", "pollId", "optionId", "momentId", "liked", "password", "code", "contact",
        ],
        "case.steps.args.contact": ["email", "phone"],
        "case.steps.exchanges": ["operation", "variables", "response"],
        "case.steps.exchanges.response": ["status", "body", "text"],
        "case.steps.error": ["kind", "message", "status"],
    ]

    /// Reads a document of spec/operations, without its leading comment, and its operation name.
    static func operation(_ file: String) throws -> (name: String, document: String) {
        let text = try String(contentsOf: directory.appending(path: "operations/\(file).graphql"), encoding: .utf8)
        let document = text.split(separator: "\n", omittingEmptySubsequences: false)
            .drop { $0.hasPrefix("#") }
            .joined(separator: "\n")
            .trimmingCharacters(in: .whitespacesAndNewlines)
        let name = document.drop { $0 != " " }.dropFirst().prefix { $0.isLetter || $0.isNumber || $0 == "_" }
        return (String(name), document)
    }

    /// A result as JSON, with extra fields.
    static func json(_ value: some Encodable, adding extra: [String: JSONValue] = [:]) throws -> JSONValue {
        let encoder = JSONEncoder()
        encoder.dateEncodingStrategy = .iso8601
        let json = try JSONDecoder().decode(JSONValue.self, from: encoder.encode(value))
        guard case .object(let object) = json else { return json }
        return .object(object.merging(extra) { _, new in new })
    }

    /// Compares as spec/README.md says: objects by the listed fields, lists whole, null as
    /// "absent" and timestamps as instants.
    static func differences(_ path: String, _ want: JSONValue, _ got: JSONValue?) -> [String] {
        switch (want, got) {
        case (.null, _):
            return [nil, .null, "", false, 0, []].contains(got) ? [] : ["\(path) = \(got!), want nothing"]
        case (.object(let want), .object(let got)):
            return want.sorted { $0.key < $1.key }
                .flatMap { differences("\(path).\($0.key)", $0.value, got[$0.key]) }
        case (.array(let want), .array(let got)) where want.count == got.count:
            return zip(want, got).enumerated()
                .flatMap { differences("\(path)[\($0.offset)]", $0.element.0, $0.element.1) }
        case (.string(let want), .string(let got)):
            if want == got { return [] }
            if let instant = parseTimestamp(want), instant == parseTimestamp(got) { return [] }
        default:
            if want == got { return [] }
        }
        return ["\(path) = \(got.map { "\($0)" } ?? "nothing"), want \(want)"]
    }
}
