- Go client for the ClassApp API (`go/classapp`): log in, read messages, labels, polls and
  moments, mark messages as read, answer polls and like moments.
- Kotlin and Java client with the same functions (`classapp`), for Android apps and other JVM
  programs. Java programs can use `BlockingClassAppClient`, which needs no coroutines.
- Triage rules that split messages into Important and Routine, for Go (`go/triage`) and for
  Kotlin and Java (`classapp-triage`). Both read and write the same JSON rules files.
- `classapp-check`, a command that tests the read operations with your own account. Apart from
  logging in, it changes nothing.
