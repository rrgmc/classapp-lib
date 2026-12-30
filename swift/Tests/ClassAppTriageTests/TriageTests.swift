import ClassApp
import Foundation
import Testing

@testable import ClassAppTriage

/// Runs the shared rules and cases of spec/triage (see spec/README.md).
struct TriageTests {
    private static let directory = URL(filePath: #filePath).appending(path: "../../../../spec/triage").standardized

    private static func read(_ name: String) throws -> Data {
        try Data(contentsOf: directory.appending(path: name))
    }

    struct Case: Decodable, CustomTestStringConvertible {
        let name: String
        let rules: TriageConfig?
        let message: Message
        let category: TriageCategory
        let rule: String?
        var testDescription: String { name }
    }

    @Test(arguments: try JSONDecoder().decode([Case].self, from: read("cases.json")))
    func classifies(_ triageCase: Case) {
        let config = triageCase.rules ?? .default
        #expect(
            config.classify(triageCase.message) == TriageResult(category: triageCase.category, rule: triageCase.rule))
    }

    @Test func invalidRules() throws {
        struct Rules: Decodable {
            let name: String
            let error: (any Error)?

            enum CodingKeys: CodingKey { case name, rules }

            init(from decoder: any Decoder) throws {
                let container = try decoder.container(keyedBy: CodingKeys.self)
                name = try container.decode(String.self, forKey: .name)
                do {
                    _ = try container.decode(TriageConfig.self, forKey: .rules)
                    error = nil
                } catch {
                    self.error = error
                }
            }
        }
        let cases = try JSONDecoder().decode([Rules].self, from: Self.read("invalid-rules.json"))
        #expect(!cases.isEmpty)
        for rules in cases { #expect(rules.error is DecodingError, "\(rules.name)") }
    }

    @Test func defaultRulesMatchTheSpec() throws {
        let file = try Self.read("default-rules.json")
        #expect(try TriageConfig(json: file) == .default)
        let written = try JSONSerialization.jsonObject(with: TriageConfig.default.jsonData()) as? NSDictionary
        #expect(try written == JSONSerialization.jsonObject(with: file) as? NSDictionary)
    }

    @Test func emptyMatchersAreNotWritten() throws {
        let data = try JSONEncoder().encode(TriageConfig(routine: [TriageRule()]))
        let written = try JSONSerialization.jsonObject(with: data) as? NSDictionary
        #expect(written == ["important": [], "routine": [["name": ""]]])
    }

    @Test func everyMatcherIsWritten() throws {
        let rule = TriageRule(
            name: "r", labels: ["a"], labelIDs: [1], senders: ["b"], senderIDs: [2], summaryPrefixes: ["c"],
            summaryContains: ["d"])
        let config = TriageConfig(important: [rule], routine: [])
        #expect(try TriageConfig(json: config.jsonData()) == config)
        let text = String(decoding: try config.jsonData(), as: UTF8.self)
        #expect(text.contains(#""labelIds""#) && text.contains(#""senderIds""#))
    }

    /// `String` compares whole characters, and an emoji with a skin tone is a single one.
    @Test func textIsComparedByCodePoint() {
        let rule = TriageRule(name: "r", summaryContains: ["👍"])
        #expect(rule.matches(Message(summary: "Obrigado 👍🏽")))
    }
}
