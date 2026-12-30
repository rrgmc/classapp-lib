# ClassApp for Go

Two packages:

- `classapp`: a typed client for the ClassApp API.
- `triage`: rules that split messages into Important and Routine, as specified in
  [`docs/TRIAGE.md`](../docs/TRIAGE.md).

```sh
go get github.com/rrgmc/classapp-lib/go/classapp
```

While the repository is private, set `GOPRIVATE=github.com/rrgmc/*` first.

## Usage

```go
client, err := classapp.New(os.Getenv("CLASSAPP_TOKEN"))
if err != nil {
    log.Fatal(err)
}
ctx := context.Background()

// Who am I, and which entities (inboxes) am I linked to?
viewer, err := client.Viewer(ctx)
inbox := viewer.Entities[0].ID

// Every message, page after page.
for msg, err := range client.Messages(ctx, classapp.ListOptions{EntityID: inbox}) {
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(msg.ID, msg.Summary)
}

// One message as its recipient sees it, with attachments and reports.
detail, err := client.MessageForEntity(ctx, inbox, id)
fmt.Println(detail.Body())
for _, report := range detail.Reports {
    for _, result := range report.ResultsForEntity(inbox) {
        fmt.Printf("%s: %s\n", result.Name, result.Value)
    }
}

// What the user has not read yet, and marking it read.
unread, err := client.UnreadMessageIDs(ctx, inbox)
err = client.MarkMessagesRead(ctx, inbox, unread)
```

There are also `Labels`, `Polls`, `VotePoll`, `Moments` and `SetMomentLiked`.
`Login` and `Authenticator` obtain a token from an email or phone number; the
package examples show both ways. The library stores no credentials.

## Errors

| Check | Meaning |
| --- | --- |
| `errors.Is(err, classapp.ErrUnauthorized)` | The session has expired: log in again. |
| `errors.As(err, &graphQLErrors)` | The server rejected the request. The type is `classapp.GraphQLErrors`. |
| `errors.Is(err, classapp.ErrNotFound)` | No such entity or message, or no access to it. |
| `errors.As(err, &statusError)` | Another HTTP status than 200. The type is `*classapp.HTTPStatusError`. |
| `errors.Is(err, classapp.ErrInvalidResponse)` | The response is not from the API, such as a network's sign-in page. |
| `errors.As(err, &decodeError)` | The data has an unexpected shape. The type is `*classapp.DecodeError`. |

## What the API does not make obvious

- **The read state of the user is not on the message.** `StatusText`, `Status` and
  `Unread` belong to the recipient entity, so all guardians of a student share
  them. Use `UnreadMessageIDs`.
- **`URI` of an image is a low-resolution version.** Use `DisplayURI`.
- **Pictures can be inside the text.** They are `<img>` elements in `Body()`, not in
  `Medias`, so an HTML-to-text conversion loses them. See
  [`docs/API.md`](../docs/API.md) §10.4 for how to load them.
- **A message may have no body.** One that carries only a report, such as a menu,
  has an empty `Body()`: show its `Reports`.
- **A report can hold the answers of other recipients.** Narrow them with
  `ResultsForEntity`.
- **Status changes are sent in batches of 50.** When one fails, the earlier ones
  stay applied.
- **An answer to a poll is final.** Ask the user before calling `VotePoll`.

## Options

| Option | Purpose |
| --- | --- |
| `WithHTTPClient` | supply a custom `*http.Client` (timeouts, transport, proxy) |
| `WithEndpoint` | override the GraphQL endpoint URL |
| `WithClientID` | override the `client_id` query parameter |
| `WithLocale` | override the `locale` query parameter |
| `WithTimezoneOffset` | override the `tz_offset` query parameter (minutes) |
| `WithUserAgent` | override the `User-Agent` header |
| `WithBatchSize` | override how many message IDs one status mutation carries (50) |

## Checking against the real server

`classapp-check` runs the read operations with your account and reports what works.
Run it in the repository root, in a macOS or Linux terminal:

```sh
go run ./go/cmd/classapp-check
```

It asks for your email and password, and for the code that ClassApp sends by email
when the account needs one. It saves only the access token, as one line of text in
`local/classapp-token`, and uses it until it expires. Git ignores that folder, and
only you can read the file. The token gives access to your account, so do not share
it. To forget it, delete the file. `-token-file` sets another place.

Apart from logging in, the command changes nothing: it refuses to send mutations,
opens only messages that are already read, and compares the unread messages before
and after. The report has no names, ids or message text. `-scan` sets how many
messages of each inbox it looks at (200).

## Changes from `classapputil`

- Every id is an `int64`.
- The inbox is always required: there is no default entity, and the constants with
  account ids are gone.
- An unknown entity returns `ErrNotFound` instead of an empty list.

## License

[MIT](../LICENSE)

## Author

Rangel Reale <realerangel@gmail.com>
