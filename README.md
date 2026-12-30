<img src="docs/icon.svg" alt="classapp-lib icon: a message bubble with code braces around three dots, one per language" width="96" align="right">

# classapp-lib

Client libraries for the [ClassApp](https://www.classapp.com.br)
school-communication API, in several programming languages.

| Language | Status | Source |
| --- | --- | --- |
| Go | Available | [`go/`](go) ([README](go/README.md)) |
| Java/Kotlin | Available | [`kotlin/`](kotlin) ([README](kotlin/README.md)) |
| Swift | Planned | |
| C++ | Maybe later | |

> **Unofficial.** This project is not affiliated with, endorsed by or supported
> by ClassApp. It uses the undocumented GraphQL endpoint of the ClassApp web app,
> which can change or break at any time.

## Documentation

- [`docs/API.md`](docs/API.md): the API, with everything found out about it so
  far and how each finding was established.
- [`docs/TRIAGE.md`](docs/TRIAGE.md): the rules that split an inbox into
  Important and Routine messages, and their portable JSON format.
- [`spec/`](spec/README.md): the queries that every library sends, and the test
  cases that every library must pass.

## Development

```sh
go run ./tools/gen    # after a change in spec/operations
go vet ./...
go test -race ./...
(cd kotlin && ./gradlew build)
```

## License

[MIT](LICENSE)

## Author

Rangel Reale <realerangel@gmail.com>
