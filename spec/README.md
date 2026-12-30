# Shared specification

Everything here is language-neutral. Each client library sends the documents of
`operations/` and must pass the test cases of `cases/` and `triage/`. The API
itself is described in [`docs/API.md`](../docs/API.md).

## `operations/`

One `.graphql` file per operation. The comment above the document says what it
does; the document below it is what the server receives. Two files may share an
operation name, such as `entity-messages` and `entity-messages-rich`.

`go run ./tools/gen` copies the documents into the source code of each library.
Commit what it writes: users of a library then need no build step.
`go test ./tools/gen` fails while a generated file is outdated.

## `cases/`

Each file is a list of cases. A case creates one client and makes one or more
calls against a stub server.

```json
{
  "name": "labels of an organization",
  "token": "tok-test",
  "batchSize": 50,
  "steps": [
    {
      "call": "labels",
      "args": { "entityId": 5 },
      "exchanges": [
        {
          "operation": "entity-labels",
          "variables": { "entityId": 5, "limit": 100 },
          "response": { "status": 200, "body": { "data": {} } }
        }
      ],
      "error": { "kind": "notFound" }
    }
  ]
}
```

| Field | Meaning |
| --- | --- |
| `token` | The access token of the client. Without it, the case tests a login call. A login call does not use it. |
| `batchSize` | How many message ids one request may carry. Optional; the default is 50. |
| `call`, `args` | The method to call and its arguments (see "Calls"). |
| `exchanges` | The requests that the call must send, in order, and the response to each. No other request may arrive. |
| `operation` | A file of `operations/`. The request must carry exactly its document and operation name. |
| `variables` | The exact variables of the request. Variables that are absent count as `{}`. |
| `response` | `status` (default 200) with either `body` (JSON) or `text` (sent as it is). |
| `result` or `error` | What the call returns. A case with neither only checks that the call succeeds. |

On every request the runner also checks:

- the method `POST` and the header `Content-Type: application/json`;
- the query parameters `client_id`, `tz_offset=-180` and `locale=pt`;
- the header `Authorization: Bearer <token>`, or its absence without a `token` and on
  the login calls: `authenticationMethod`, `loginWithPassword`, `sendCode` and
  `loginWithCode`.

### Comparing results

A `result` uses the field names of `docs/API.md` §7, with lists in place of
connections.

- Objects: only the listed fields are compared.
- Lists: the length and the order must match.
- `null` stands for "absent", in whatever way the language says it: `null`, zero
  or an empty string.
- Timestamps are equal when they are the same instant.

### Calls

| Call | Arguments | Result |
| --- | --- | --- |
| `viewer` | | Viewer |
| `labels` | `entityId` | list of Label |
| `messagesPage` | `entityId`, `limit`, `offset`, `folder`, `search`, `labelIds`, `recipientIds` | `messages`, `pageInfo` |
| `messages` | as `messagesPage` | list of Message, from every page |
| `unreadMessageIds` | `entityId` | list of ids, in any order |
| `message` | `id`, `entityId` (optional) | MessageDetail |
| `setMessagesStatus` | `entityId`, `ids`, `status` | |
| `polls` | `entityId`, `messageId` | list of Poll |
| `votePoll` | `entityId`, `pollId`, `optionId` | |
| `momentsPage` | `entityId`, `limit`, `offset`, `search` | `moments`, `pageInfo` |
| `setMomentLiked` | `entityId`, `momentId`, `liked` | |
| `authenticationMethod` | `contact` | `method`, `isNewUser` |
| `loginWithPassword` | `contact`, `password` | AuthResult |
| `sendCode` | `contact` | |
| `loginWithCode` | `contact`, `code` | AuthResult |

Some results are not plain copies of a response:

- **Message:** `unread` is a boolean, read loosely: `null`, `0`, `""`, `"0"`,
  `"false"` and `"no"` are false. So are `expired` and `deleted` of a poll.
- **MessageDetail:** `body` is `rendered`, or `content` when that is empty. In
  `reports`, `value` is a list of strings: a string that holds a valid JSON list
  is read as that list, and empty values are left out. The results are those of the inbox
  entity and the shared ones, or all of them when none belongs to that entity.
- **Poll:** `id`, `name`, `options` (sorted by id), `maxChoices`, `deadline`,
  `expired`, `deleted`, `chosen` (the ids that this inbox chose) and `remaining`
  (how many more it can choose).
- **Moment:** `liked` and `likes` in place of `reaction` and `reactions`.
- **AuthResult:** `token`, `refreshToken`, `requiresOtp` and `userId`. `token` is
  absent while a one-time code is still required.

### Error kinds

| Kind | When | Extra fields |
| --- | --- | --- |
| `invalidArgument` | An argument is missing or wrong. Nothing is sent. | |
| `unauthorized` | HTTP 401 on a request with a token: the session has expired. | |
| `graphql` | The response has a non-empty `errors` list, with any HTTP status. | `message` of the first error |
| `httpStatus` | Another status than 200, without an `errors` list. | `status` |
| `invalidResponse` | Status 200, but no JSON or no `data`. | |
| `decode` | `data` does not have the expected shape. | |
| `notFound` | The entity or the message is `null`. | |

The first kind that applies counts, from top to bottom. During a login there is
no session, so a 401 is `graphql` or `httpStatus`.

### Falling back

`entity-messages-rich` and `entity-message` have a plainer document to fall back
to. Only `graphql` and `decode` errors do that; every other error is returned.
For `entity-message`, an entity or a message that is `null` falls back too. Once
`entity-messages-rich` has failed that way, the same client no longer asks for it.

## `triage/`

`default-rules.json` holds the default rules of
[`docs/TRIAGE.md`](../docs/TRIAGE.md). `cases.json` lists messages, the rules to
apply (the default ones without `rules`), and the expected `category` and `rule`.
`invalid-rules.json` lists rules files that must be rejected.
