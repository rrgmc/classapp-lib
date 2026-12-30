import Foundation

/// Any JSON value. It carries the variables of a request, and the parts of a response
/// whose type varies.
enum JSONValue: Hashable, Sendable {
    case null
    case bool(Bool)
    case int(Int)
    case double(Double)
    case string(String)
    case array([JSONValue])
    case object([String: JSONValue])

    static func ids(_ values: some Sequence<Int>) -> JSONValue { .array(values.map { .int($0) }) }
}

extension JSONValue: Codable {
    init(from decoder: any Decoder) throws {
        let container = try decoder.singleValueContainer()
        if container.decodeNil() {
            self = .null
        } else if let value = try? container.decode(Bool.self) {
            self = .bool(value)
        } else if let value = try? container.decode(Int.self) {
            self = .int(value)
        } else if let value = try? container.decode(Double.self) {
            self = .double(value)
        } else if let value = try? container.decode(String.self) {
            self = .string(value)
        } else if let value = try? container.decode([JSONValue].self) {
            self = .array(value)
        } else {
            self = .object(try container.decode([String: JSONValue].self))
        }
    }

    func encode(to encoder: any Encoder) throws {
        var container = encoder.singleValueContainer()
        switch self {
        case .null: try container.encodeNil()
        case .bool(let value): try container.encode(value)
        case .int(let value): try container.encode(value)
        case .double(let value): try container.encode(value)
        case .string(let value): try container.encode(value)
        case .array(let value): try container.encode(value)
        case .object(let value): try container.encode(value)
        }
    }

    /// The value as JSON text.
    var text: String {
        let encoder = JSONEncoder()
        encoder.outputFormatting = [.sortedKeys, .withoutEscapingSlashes]
        return (try? encoder.encode(self)).map { String(decoding: $0, as: UTF8.self) } ?? ""
    }
}

extension JSONValue: ExpressibleByStringLiteral, ExpressibleByIntegerLiteral, ExpressibleByBooleanLiteral,
    ExpressibleByArrayLiteral, ExpressibleByDictionaryLiteral
{
    init(stringLiteral value: String) { self = .string(value) }
    init(integerLiteral value: Int) { self = .int(value) }
    init(booleanLiteral value: Bool) { self = .bool(value) }
    init(arrayLiteral elements: JSONValue...) { self = .array(elements) }
    init(dictionaryLiteral elements: (String, JSONValue)...) {
        self = .object(Dictionary(elements) { _, last in last })
    }
}

/// A Relay-style list: `{ nodes: [...], pageInfo: {...} }`. Both parts may be missing.
struct Connection<Node: Decodable>: Decodable {
    var nodes: [Node] = []
    var pageInfo = PageInfo()

    init() {}

    private enum CodingKeys: CodingKey { case nodes, pageInfo }

    init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        try container.read(.nodes, into: &nodes)
        try container.read(.pageInfo, into: &pageInfo)
    }
}

extension KeyedDecodingContainer {
    /// Replaces `value` when the key is there and is not null, so that a missing field
    /// keeps its default.
    func read<T: Decodable>(_ key: Key, into value: inout T) throws {
        if let decoded = try decodeIfPresent(T.self, forKey: key) { value = decoded }
    }

    /// The nodes of a connection, or an empty list without one.
    func nodes<T: Decodable>(_ key: Key, of type: T.Type = T.self) throws -> [T] {
        try decodeIfPresent(Connection<T>.self, forKey: key)?.nodes ?? []
    }

    /// Decodes a flag that the server may send as a boolean, a number or a string. False,
    /// zero and the strings "", "0", "false" and "no" are false. Everything else is true,
    /// such as the time at which something was deleted.
    func flag(_ key: Key) throws -> Bool? {
        switch try decodeIfPresent(JSONValue.self, forKey: key) {
        case nil, .null: return nil
        case .bool(let value): return value
        case .int(let value): return value != 0
        case .double(let value): return value != 0
        case .string(let value):
            let text = value.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            return !["", "0", "false", "no"].contains(text)
        case .array, .object:
            throw DecodingError.dataCorruptedError(
                forKey: key, in: self, debugDescription: "cannot decode a flag from an object or a list")
        }
    }

    /// Decodes a report answer. The server sends a plain string, a list of strings for
    /// SELECT and CHECK fields, or that same list JSON-encoded inside a string.
    func reportValue(_ key: Key) throws -> [String] {
        var answers: [String] = []
        if let value = try decodeIfPresent(JSONValue.self, forKey: key) { flatten(value, depth: 0, into: &answers) }
        return answers
    }
}

private func flatten(_ value: JSONValue, depth: Int, into answers: inout [String]) {
    let maxDepth = 3  // stops a value that keeps nesting encoded lists
    switch value {
    case .null:
        break
    case .array(let items) where depth < maxDepth:
        for item in items { flatten(item, depth: depth + 1, into: &answers) }
    case .string(let text):
        if depth < maxDepth, text.drop(while: \.isWhitespace).first == "[",
            let items = try? JSONDecoder().decode([JSONValue].self, from: Data(text.utf8))
        {
            flatten(.array(items), depth: depth + 1, into: &answers)
        } else if !text.isEmpty {
            answers.append(text)
        }
    default:
        answers.append(value.text)
    }
}

/// Reads an ISO-8601 timestamp, with or without fractions of a second.
func parseTimestamp(_ text: String) -> Date? {
    // Older systems need the exact format, so try both.
    (try? Date.ISO8601FormatStyle(includingFractionalSeconds: true).parse(text))
        ?? (try? Date.ISO8601FormatStyle().parse(text))
}
