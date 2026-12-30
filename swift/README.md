# ClassApp for Swift

Two libraries for macOS 13 and iOS 16 or later, without dependencies:

- `ClassApp`: a typed client for the ClassApp API, on `URLSession` and Swift
  concurrency.
- `ClassAppTriage`: rules that split messages into Important and Routine, as
  specified in [`docs/TRIAGE.md`](../docs/TRIAGE.md).

## Installation

In Xcode, choose File > Add Package Dependencies and enter
`https://github.com/rrgmc/classapp-lib`. In a `Package.swift`, replace `<version>`
with a [release](https://github.com/rrgmc/classapp-lib/releases) without its `v`,
such as `0.2.0`:

```swift
dependencies: [
    .package(url: "https://github.com/rrgmc/classapp-lib", .upToNextMinor(from: "<version>")),
],
targets: [
    .target(
        name: "MyApp",
        dependencies: [
            .product(name: "ClassApp", package: "classapp-lib"),
            .product(name: "ClassAppTriage", package: "classapp-lib"),  // optional
        ]),
]
```

The package needs Swift 6.0 or later. Your own code can use the Swift 5 language
mode.

A Mac app in the App Sandbox needs the entitlement `com.apple.security.network.client`
(Outgoing Connections).

## Usage

```swift
import ClassApp

func example(token: String, id: Int) async throws {
    let client = ClassAppClient(token: token)

    // Who am I, and which entities (inboxes) am I linked to?
    guard let inbox = try await client.viewer().entities.first?.id else { return }

    // Every message, page after page.
    for try await message in client.messages(entityID: inbox) {
        print(message.id, message.summary)
    }

    // One message as its recipient sees it, with attachments and reports.
    let detail = try await client.message(id: id, entityID: inbox)
    print(detail.body)
    for report in detail.reports {
        for result in report.results { print("\(result.name): \(result.displayValue)") }
    }

    // What the user has not read yet, and marking it read.
    let unread = try await client.unreadMessageIDs(entityID: inbox)
    try await client.setMessagesStatus(entityID: inbox, ids: unread, status: .read)
}
```

There are also `labels`, `messagesPage`, `recentMessages`, `polls`, `votePoll`,
`momentsPage`, `moments` and `setMomentLiked`.

To log in, create a client without a token:

```swift
func logIn(_ input: String, password: String, code: () async -> String) async throws -> ClassAppClient? {
    let client = ClassAppClient()
    let contact = Contact(parsing: input)  // an email address or a phone number
    var result = try await client.logIn(contact, password: password)
    if result.requiresOTP {
        try await client.sendCode(contact)
        result = try await client.logIn(contact, code: await code())
    }
    return result.token.map(client.withToken)
}
```

The library stores no credentials. Keep the token in the Keychain.

`ClassAppClient.Configuration` sets the endpoint, client id, locale, time zone offset
and user agent. Pass a `URLSession` of your own to change timeouts or proxies.

The models are `Codable`, so an app can keep them on the device. They are also
`Sendable`, `Hashable` and, except for `ReportResult` and the pages, `Identifiable`.

### Triage

```swift
import ClassApp
import ClassAppTriage
import Foundation

func important(_ messages: [Message], rulesFile: Data?) throws -> [Message] {
    let rules = try rulesFile.map { try TriageConfig(json: $0) } ?? .default
    return messages.filter { rules.classify($0).category == .important }
}
```

`TriageConfig.jsonData()` writes a rules file that the Go and Kotlin libraries can
read, and the other way around.

## Errors

Every failure is a `ClassAppError`, except a canceled task, which throws
`CancellationError`.

| Case | Meaning |
| --- | --- |
| `unauthorized` | The session has expired: log in again. |
| `graphQL` | The server rejected the request. |
| `notFound` | No such entity or message, or no access to it. |
| `httpStatus` | Another HTTP status than 200. |
| `invalidResponse` | The response is not from the API, such as a network's sign-in page. |
| `decoding` | The data has an unexpected shape. |
| `network` | No response, for example without a connection. It carries the `URLError`. |
| `invalidArgument` | An argument is missing or wrong. Nothing was sent. |

## What the API does not make obvious

- **The read state of the user is not on the message.** `statusText`, `status` and
  `unread` belong to the recipient entity, so all guardians of a student share
  them. Use `unreadMessageIDs`.
- **`uri` of an image is a low-resolution version.** Use `displayURI`.
- **Pictures can be inside the text.** They are `<img>` elements in `body`, not in
  `medias`, so an HTML-to-text conversion loses them. See
  [`docs/API.md`](../docs/API.md) §10.4 for how to load them.
- **A message may have no body.** One that carries only a report, such as a menu,
  has an empty `body`: show its `reports`.
- **Status changes are sent in batches of 50.** When one fails, the earlier ones
  stay applied.
- **The deadline of a poll is not in the time zone of the device.** Format it in UTC.
- **An answer to a poll is final.** Ask the user before calling `votePoll`.

## Development

`Package.swift` is in the repository root, because Swift Package Manager does not
find it elsewhere. Run these commands there:

```sh
swift build
swift test
```

The tests run the shared cases of [`spec/`](../spec/README.md) and need no account.
`Operations.swift` is generated: change `spec/operations` and run
`go run ./tools/gen`.

To also test the read operations against the real server, first log in with
[`classapp-check`](../go/README.md#checking-against-the-real-server), which saves the
token. The test changes nothing and opens only messages that are already read.

```sh
CLASSAPP_TOKEN_FILE=local/classapp-token swift test --filter LiveServerTests
```

## License

[MIT](../LICENSE)

## Author

Rangel Reale <realerangel@gmail.com>
