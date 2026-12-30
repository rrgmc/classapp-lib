import ClassApp
import Foundation

// Rule-based triage as specified in docs/TRIAGE.md. The JSON shape of TriageConfig is the
// portable rules format described there; keep this file and the document in sync.

/// The result of classifying a message.
public enum TriageCategory: String, Hashable, Sendable, Codable, CaseIterable {
    case important
    case routine
}

/// The classification of a single message.
public struct TriageResult: Hashable, Sendable {
    public var category: TriageCategory
    /// The name of the rule that decided the category, or nil when no rule matched.
    public var rule: String?

    public init(category: TriageCategory, rule: String? = nil) {
        self.category = category
        self.rule = rule
    }
}

/// Matches messages by label, sender and summary text.
///
/// Every list that is not empty must match. A list matches when any of its values does. A rule
/// whose lists are all empty never matches. Text comparisons ignore case and accents.
public struct TriageRule: Hashable, Sendable {
    public var name: String
    /// Matches the title of the message label exactly.
    public var labels: [String]
    /// Matches the id of the message label.
    public var labelIDs: [Int]
    /// Matches if the name of the sender contains any value.
    public var senders: [String]
    /// Matches the id of the sender.
    public var senderIDs: [Int]
    /// Matches if the summary starts with any value.
    public var summaryPrefixes: [String]
    /// Matches if the summary contains any value.
    public var summaryContains: [String]

    public init(
        name: String = "", labels: [String] = [], labelIDs: [Int] = [], senders: [String] = [], senderIDs: [Int] = [],
        summaryPrefixes: [String] = [], summaryContains: [String] = []
    ) {
        self.name = name
        self.labels = labels
        self.labelIDs = labelIDs
        self.senders = senders
        self.senderIDs = senderIDs
        self.summaryPrefixes = summaryPrefixes
        self.summaryContains = summaryContains
    }

    /// Whether every list is empty, so that the rule never matches.
    public var isEmpty: Bool {
        labels.isEmpty && labelIDs.isEmpty && senders.isEmpty && senderIDs.isEmpty && summaryPrefixes.isEmpty
            && summaryContains.isEmpty
    }

    public func matches(_ message: Message) -> Bool {
        if isEmpty { return false }
        let label = normalize(message.label?.title ?? "")
        let sender = normalize(message.entity?.fullname ?? "")
        let summary = normalize(message.summary)
        return (labels.isEmpty || labels.contains { normalize($0) == label })
            && (labelIDs.isEmpty || labelIDs.contains(message.label?.id ?? 0))
            && (senders.isEmpty || senders.contains { sender.contains(normalize($0)) })
            && (senderIDs.isEmpty || senderIDs.contains(message.entity?.id ?? 0))
            && (summaryPrefixes.isEmpty || summaryPrefixes.contains { summary.starts(with: normalize($0)) })
            && (summaryContains.isEmpty || summaryContains.contains { summary.contains(normalize($0)) })
    }
}

/// The rules that split an inbox into Important and Routine messages.
public struct TriageConfig: Hashable, Sendable {
    /// These rules win over the routine ones.
    public var important: [TriageRule]
    /// These rules mark a message as Routine.
    public var routine: [TriageRule]

    public init(important: [TriageRule] = [], routine: [TriageRule] = []) {
        self.important = important
        self.routine = routine
    }

    /// The default rules of docs/TRIAGE.md.
    public static let `default` = TriageConfig(
        important: [TriageRule(name: "marked urgent", summaryContains: ["urgente", "importante", "atenção"])],
        routine: [
            TriageRule(name: "meals", labels: ["Alimentação"]),
            TriageRule(name: "menu", summaryContains: ["cardápio"]),
            TriageRule(name: "daily routine", summaryPrefixes: ["Rotina", "Relatório"]),
        ])

    /// Classifies a message. One that no rule matches is Important, so nothing unknown is
    /// hidden.
    public func classify(_ message: Message) -> TriageResult {
        if let rule = important.first(where: { $0.matches(message) }) {
            return TriageResult(category: .important, rule: rule.name)
        }
        if let rule = routine.first(where: { $0.matches(message) }) {
            return TriageResult(category: .routine, rule: rule.name)
        }
        return TriageResult(category: .important)
    }

    /// Reads a JSON rules file. An unknown key is a `DecodingError`, so that a typing mistake
    /// can't silently drop a rule.
    public init(json: Data) throws {
        self = try JSONDecoder().decode(TriageConfig.self, from: json)
    }

    /// Writes a JSON rules file, which the libraries for the other languages can read.
    public func jsonData() throws -> Data {
        let encoder = JSONEncoder()
        encoder.outputFormatting = [.prettyPrinted, .sortedKeys, .withoutEscapingSlashes]
        return try encoder.encode(self)
    }
}

// MARK: - JSON format

extension TriageRule: Codable {
    private enum CodingKeys: String, CodingKey, CaseIterable {
        case name, labels, senders, summaryPrefixes, summaryContains
        case labelIDs = "labelIds"
        case senderIDs = "senderIds"
    }

    public init(from decoder: any Decoder) throws {
        try rejectUnknownKeys(in: decoder, known: CodingKeys.allCases.map(\.stringValue))
        let container = try decoder.container(keyedBy: CodingKeys.self)
        self.init(
            name: try container.value(.name, default: ""),
            labels: try container.value(.labels, default: []),
            labelIDs: try container.value(.labelIDs, default: []),
            senders: try container.value(.senders, default: []),
            senderIDs: try container.value(.senderIDs, default: []),
            summaryPrefixes: try container.value(.summaryPrefixes, default: []),
            summaryContains: try container.value(.summaryContains, default: []))
    }

    /// Leaves out the empty lists.
    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: CodingKeys.self)
        try container.encode(name, forKey: .name)
        for (key, values) in [
            (CodingKeys.labels, labels), (.senders, senders), (.summaryPrefixes, summaryPrefixes),
            (.summaryContains, summaryContains),
        ] where !values.isEmpty {
            try container.encode(values, forKey: key)
        }
        for (key, values) in [(CodingKeys.labelIDs, labelIDs), (.senderIDs, senderIDs)] where !values.isEmpty {
            try container.encode(values, forKey: key)
        }
    }
}

extension TriageConfig: Codable {
    private enum CodingKeys: CodingKey, CaseIterable { case important, routine }

    public init(from decoder: any Decoder) throws {
        try rejectUnknownKeys(in: decoder, known: CodingKeys.allCases.map(\.stringValue))
        let container = try decoder.container(keyedBy: CodingKeys.self)
        self.init(
            important: try container.value(.important, default: []),
            routine: try container.value(.routine, default: []))
    }
}

private struct AnyKey: CodingKey {
    let stringValue: String
    var intValue: Int? { nil }
    init(stringValue: String) { self.stringValue = stringValue }
    init?(intValue: Int) { nil }
}

private func rejectUnknownKeys(in decoder: any Decoder, known: [String]) throws {
    let container = try decoder.container(keyedBy: AnyKey.self)
    if let key = container.allKeys.first(where: { !known.contains($0.stringValue) }) {
        throw DecodingError.dataCorruptedError(
            forKey: key, in: container, debugDescription: "unknown key \"\(key.stringValue)\"")
    }
}

extension KeyedDecodingContainer {
    /// Unlike `decodeIfPresent`, it does not accept null.
    fileprivate func value<T: Decodable>(_ key: Key, default fallback: T) throws -> T {
        contains(key) ? try decode(T.self, forKey: key) : fallback
    }
}

// MARK: - Text

private let accents: [Unicode.Scalar: Unicode.Scalar] = {
    var map: [Unicode.Scalar: Unicode.Scalar] = [:]
    let groups: [(String, Unicode.Scalar)] = [
        ("áàâãä", "a"), ("éèêë", "e"), ("íìîï", "i"), ("óòôõö", "o"), ("úùûü", "u"), ("ç", "c"), ("ñ", "n"),
    ]
    for (accented, base) in groups {
        for scalar in accented.unicodeScalars { map[scalar] = base }
    }
    return map
}()

/// Trims `text`, lowercases it and removes the accents of docs/TRIAGE.md.
///
/// The result is a list of code points because `String` compares whole characters: it does not
/// find a base letter or an emoji that is followed by a combining code point. The other
/// languages do.
func normalize(_ text: String) -> [Unicode.Scalar] {
    text.trimmingCharacters(in: .whitespacesAndNewlines).lowercased().unicodeScalars.map { accents[$0] ?? $0 }
}
