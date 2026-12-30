# CLAUDE.md

Client libraries for the undocumented ClassApp (classapp.com.br) GraphQL API, one
folder per language, all built on the same specification.

- `docs/API.md`: the API. `docs/TRIAGE.md`: the triage rules and their JSON format.
- `spec/`: the GraphQL documents and the shared test cases (see `spec/README.md`).
- `tools/gen`: copies the documents into each library.
- `go/`: `classapp` (client) and `triage`. The Go module is the repository root, so that
  one `vX.Y.Z` tag versions every language.
- `kotlin/`: a Gradle build of its own with the JVM libraries `classapp` and
  `classapp-triage`. `jitpack.yml` must stay in the repository root.
- `swift/`: the Swift modules `ClassApp` and `ClassAppTriage`, for macOS 13 and iOS 16.
  `Package.swift` must stay in the repository root: Swift Package Manager does not find it
  elsewhere.

## Commands

```sh
go run ./tools/gen    # after a change in spec/operations; commit the result
gofmt -l go tools
go vet ./...
go test -race ./...
(cd kotlin && ./gradlew build)
swift test    # on a Mac
go run ./go/cmd/classapp-check    # read-only check with a real account; the user runs it
```

## Conventions

- Change behavior in this order: `docs/`, then `spec/`, then every library. A library's own
  tests cover only what the shared cases can't express.
- Record what you find out about the API in `docs/API.md` §10, marked live, schema-only or
  web client only.
- Never commit credentials, tokens or personal data: no real names, schools, ids, emails or
  phone numbers. Use placeholders such as `123456789` and `ana@example.com`. The web
  `client_id` is ClassApp's public one and is committed on purpose.
- Checks against the real server, in any language, read the access token from
  `local/classapp-token`: one line of text, ignored by git. `classapp-check` logs in and
  writes it. Never print or commit it, and never send mutations in such a check.
- Never hard-code entity or label ids: they differ per account.
- Go: errors start with `classapp:` or `triage:` and wrap with `%w`. Tests use
  `gotest.tools/v3`: `assert.NilError` and `assert.Assert` for preconditions, `assert.Check`
  for the rest.
- Kotlin: every failure is a `ClassAppException`. No Android dependencies. A new `suspend`
  call also goes into `BlockingClassAppClient`, which is for Java. JUnit 4 tests.
- Swift: every failure is a `ClassAppError`, except `CancellationError`. No dependencies, and no
  API newer than the minimum systems of `Package.swift`. Types are `Sendable`. No public type
  may have the name of a common SwiftUI or standard type (hence `MessageLabel`). Tests use Swift
  Testing.
