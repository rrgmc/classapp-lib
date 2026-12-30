# ClassApp for Kotlin and Java

Two plain JVM libraries (Java 17 bytecode), for Android apps and other programs:

- `classapp`: a typed client for the ClassApp API, on OkHttp, coroutines and
  kotlinx.serialization.
- `classapp-triage`: rules that split messages into Important and Routine, as
  specified in [`docs/TRIAGE.md`](../docs/TRIAGE.md).

## Installation

[JitPack](https://jitpack.io) builds the libraries from a
[release](https://github.com/rrgmc/classapp-lib/releases) tag. Replace `<tag>` with
one, such as `v0.1.0`:

```kotlin
repositories {
    maven("https://jitpack.io") { content { includeGroupByRegex("com\\.github\\..*") } }
}
dependencies {
    implementation("com.github.rrgmc.classapp-lib:classapp:<tag>")
    implementation("com.github.rrgmc.classapp-lib:classapp-triage:<tag>") // optional
}
```

To try a version that is not released, run
`./gradlew -PlibVersion=0.0.0-dev publishToMavenLocal` in this folder and use
`mavenLocal()` as the repository, with `0.0.0-dev` as the tag.

## Usage

```kotlin
suspend fun example(token: String, id: Long) {
    val client = ClassAppClient(token)

    // Who am I, and which entities (inboxes) am I linked to?
    val inbox = client.viewer().entities.first().id

    // Every message, page after page.
    client.messages(inbox).collect { println("${it.id} ${it.summary}") }

    // One message as its recipient sees it, with attachments and reports.
    val detail = client.message(id, entityId = inbox)
    println(detail.body)
    for (report in detail.reports) {
        for (result in report.results) println("${result.name}: ${result.displayValue}")
    }

    // What the user has not read yet, and marking it read.
    val unread = client.unreadMessageIds(inbox)
    client.setMessagesStatus(inbox, unread, MessageStatus.READ)
}
```

There are also `labels`, `polls`, `votePoll`, `moments` and `setMomentLiked`.

To log in, create a client without a token and call `loginWithPassword`. If the
result has `requiresOtp`, call `sendCode` and then `loginWithCode`. Then use
`client.withToken(token)`. The library stores no credentials.

### Java

`BlockingClassAppClient` has the same calls without coroutines. Each one blocks its
thread, so don't use it on the main thread of an Android app.

```java
BlockingClassAppClient client = new BlockingClassAppClient(token);
long inbox = client.viewer().getEntities().get(0).getId();
for (Message message : client.recentMessages(inbox, 100).getMessages()) {
    System.out.println(message.getSummary());
}
```

## Errors

Every failure is a `ClassAppException`, except a wrong argument, which is an
`IllegalArgumentException`.

| Exception | Meaning |
| --- | --- |
| `UnauthorizedException` | The session has expired: log in again. It is also a `GraphQLException`, so catch it first. |
| `GraphQLException` | The server rejected the request. |
| `NotFoundException` | No such entity or message, or no access to it. |
| `HttpStatusException` | Another HTTP status than 200. |
| `InvalidResponseException` | The response is not from the API, such as a network's sign-in page. |
| `DecodeException` | The data has an unexpected shape. |
| `ClassAppException` itself | A network failure. Its cause is the `IOException`. |

## What the API does not make obvious

- **The read state of the user is not on the message.** `statusText`, `status` and
  `unread` belong to the recipient entity, so all guardians of a student share
  them. Use `unreadMessageIds`.
- **`uri` of an image is a low-resolution version.** Use `displayUri`.
- **Pictures can be inside the text.** They are `<img>` elements in `body`, not in
  `medias`, so an HTML-to-text conversion loses them. See
  [`docs/API.md`](../docs/API.md) §10.4 for how to load them.
- **A message may have no body.** One that carries only a report, such as a menu,
  has an empty `body`: show its `reports`.
- **Status changes are sent in batches of 50.** When one fails, the earlier ones
  stay applied.
- **An answer to a poll is final.** Ask the user before calling `votePoll`.

## Development

```sh
./gradlew build
```

The build needs JDK 17 or later. The tests run the shared cases of
[`spec/`](../spec/README.md). `Operations.kt` is generated: change `spec/operations`
and run `go run ./tools/gen` in the repository root.

To also test the read operations against the real server, first log in with
[`classapp-check`](../go/README.md#checking-against-the-real-server), which saves the
token. The test changes nothing and opens only messages that are already read.

```sh
./gradlew :classapp:test --tests '*LiveServerTest' -PtokenFile=../local/classapp-token
```

## Changes from `classapptriage`

- The packages are `com.rrgmc.classapp` and `com.rrgmc.classapp.triage`.
- An unknown entity or message raises `NotFoundException`. A response that is not
  from the API raises `InvalidResponseException`.
- The value of a report result is a list of strings instead of JSON.
- `unreadMessageIds` has no limit by default; it was 500.
- The `chunkSize` argument of `setMessagesStatus` is now `batchSize`.
- Each client remembers on its own whether the server rejects the undocumented
  message fields.

## License

[MIT](../LICENSE)

## Author

Rangel Reale <realerangel@gmail.com>
