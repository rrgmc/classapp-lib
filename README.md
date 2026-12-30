# <img src="docs/icon.svg" alt="classapp-lib icon: a message bubble with code braces around three dots, one per language" width="48" align="absmiddle"> classapp-lib

Unofficial Go, Kotlin, Java and Swift client libraries for
[ClassApp](https://www.classapp.com.br), the app that Brazilian schools use to
send messages, polls and photos to families.

With them, a program can read a guardian's or student's inbox and act on it: for
example, a different inbox app, a daily summary, or a notifier that skips the
cafeteria menu.

> **Unofficial.** This project is not affiliated with, endorsed by or supported
> by ClassApp. It uses the undocumented GraphQL endpoint of the ClassApp web app,
> which can change or break at any time.

## What it does

- **Log in** with a password or a one-time code, by email or phone number.
- **Read messages:** list, search and filter an inbox, and open a message with its
  attachments and reports.
- **Change messages:** mark them as read or unread, or delete them.
- **Answer polls** attached to messages.
- **Browse moments,** the school's photo and video feed, and like them.
- **Triage an inbox** into Important and Routine with your own rules. This part is
  optional. A message that no rule recognizes is Important, so nothing new is hidden.

The libraries talk only to ClassApp. They don't store passwords or tokens: your
program decides where to keep the token.

## Languages

| Language | Status | Source |
| --- | --- | --- |
| Go | Available | [`go/`](go) ([README](go/README.md)) |
| Kotlin and Java | Available, for Android and other JVM programs | [`kotlin/`](kotlin) ([README](kotlin/README.md)) |
| Swift | Available, for macOS 13 and iOS 16 or later | [`swift/`](swift) ([README](swift/README.md)) |
| C++ | Maybe later | |

Every library has the same functions, sends the same queries and passes the same
test cases. One version number covers them all: see the
[changelog](CHANGELOG.md) and the
[releases](https://github.com/rrgmc/classapp-lib/releases).

## Quick start

The examples print the important messages of the first inbox. They need an access
token, which the login functions return. The README of each library describes
logging in, errors and the behavior of the API that is easy to miss.

### Go

```sh
go get github.com/rrgmc/classapp-lib@latest
```

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/rrgmc/classapp-lib/go/classapp"
	"github.com/rrgmc/classapp-lib/go/triage"
)

func main() {
	ctx := context.Background()
	client, err := classapp.New(os.Getenv("CLASSAPP_TOKEN"))
	if err != nil {
		log.Fatal(err)
	}
	viewer, err := client.Viewer(ctx)
	if err != nil {
		log.Fatal(err)
	}
	if len(viewer.Entities) == 0 {
		log.Fatal("this account has no inbox")
	}

	rules := triage.DefaultConfig()
	inbox := viewer.Entities[0].ID
	for msg, err := range client.Messages(ctx, classapp.ListOptions{EntityID: inbox}) {
		if err != nil {
			log.Fatal(err)
		}
		if rules.Classify(msg).Category == triage.Important {
			fmt.Println(msg.ID, msg.Summary)
		}
	}
}
```

### Kotlin

```kotlin
repositories {
    mavenCentral()
    maven("https://jitpack.io") { content { includeGroupByRegex("com\\.github\\..*") } }
}
dependencies {
    implementation("com.github.rrgmc.classapp-lib:classapp:v0.1.0")
    implementation("com.github.rrgmc.classapp-lib:classapp-triage:v0.1.0") // optional
}
```

```kotlin
import com.rrgmc.classapp.ClassAppClient
import com.rrgmc.classapp.triage.Category
import com.rrgmc.classapp.triage.Config

suspend fun printImportant(token: String) {
    val client = ClassAppClient(token)
    val inbox = client.viewer().entities.first().id
    val rules = Config.default()
    client.messages(inbox).collect { msg ->
        if (rules.classify(msg).category == Category.IMPORTANT) {
            println("${msg.id} ${msg.summary}")
        }
    }
}
```

Java programs use [`BlockingClassAppClient`](kotlin/README.md#java), which needs no
coroutines.

### Swift

Add the package `https://github.com/rrgmc/classapp-lib` with the products `ClassApp`
and, optionally, `ClassAppTriage`.

```swift
import ClassApp
import ClassAppTriage

func printImportant(token: String) async throws {
    let client = ClassAppClient(token: token)
    guard let inbox = try await client.viewer().entities.first?.id else { return }
    let rules = TriageConfig.default
    for try await message in client.messages(entityID: inbox)
    where rules.classify(message).category == .important {
        print(message.id, message.summary)
    }
}
```

## Documentation

- [`docs/API.md`](docs/API.md): the API, with everything found out about it so
  far and how each finding was established.
- [`docs/TRIAGE.md`](docs/TRIAGE.md): the rules that split an inbox into
  Important and Routine messages, and their portable JSON format.
- [`spec/`](spec/README.md): the queries that every library sends, and the test
  cases that every library must pass.

To add a library for another language, start with `docs/API.md` and `spec/`.

## Development

The Go module is the repository root. The Kotlin libraries have a Gradle build of
their own in `kotlin/`, which needs JDK 17 or later. The Swift package is also the
repository root; it needs a Mac with Swift 6.0 or later. The tests use a stub server,
so they need no ClassApp account.

```sh
go run ./tools/gen    # after a change in spec/operations
go vet ./...
go test -race ./...
(cd kotlin && ./gradlew build)
swift test
```

## License

[MIT](LICENSE)

## Author

Rangel Reale <realerangel@gmail.com>
