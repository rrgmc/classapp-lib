# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/).

## [0.2.1] - 2026-12-30

### Fixed

- Swift: the tests of the package also compile with Xcode 26. The libraries are the same as in 0.2.0,
  which has a tag but no GitHub release.

## [0.2.0] - 2026-12-30

### Added

- Swift client with the same functions (`ClassApp`), for macOS 13 and iOS 16 or later. It uses
  `async`/`await` and has no dependencies. Swift Package Manager installs it from this repository.
- Triage rules for Swift (`ClassAppTriage`), which read and write the same JSON rules files as the
  other languages.

### Fixed

- Kotlin and Java: the login calls of a client that already has a token no longer send it. A wrong
  password there is now a `GraphQLException` instead of an `UnauthorizedException`.

## [0.1.0] - 2026-12-30

### Added

- Go client for the ClassApp API (`go/classapp`): log in, read messages, labels, polls and
  moments, mark messages as read, answer polls and like moments.
- Kotlin and Java client with the same functions (`classapp`), for Android apps and other JVM
  programs. Java programs can use `BlockingClassAppClient`, which needs no coroutines.
- Triage rules that split messages into Important and Routine, for Go (`go/triage`) and for
  Kotlin and Java (`classapp-triage`). Both read and write the same JSON rules files.
- `classapp-check`, a command that tests the read operations with your own account. Apart from
  logging in, it changes nothing.
