# 08 · Searching message texts

Task 07 searches what is in the cache. This task adds the texts, which only the
mail servers have: on request, each server searches its own messages with
`UID SEARCH`.

Read "Search" in `docs/architecture.md` first.

## Behaviour

- **On request only:** the results of task 07 appear at once. "Search message
  texts" below them (or Enter in the search field) also asks the servers.
- **Same query, same meaning:** words and filters work as in task 07. The
  server only looks for the words in the text, with one command for each
  (`BODY`). A message matches if every word is in its text or in what is cached.
  Scrinium applies the filters itself, to the cached messages the server found.
  Dates may be sent along to narrow the search, but a day wider, because IMAP
  ignores time zones.
- A query with filters only needs no server.
- **Results as they come:** folders are searched one after another, the inbox
  first, accounts in parallel. New hits are merged into the list by date,
  without duplicates.
- **Partial failure is normal:** an account that cannot be reached or takes too
  long is named, and the others still show their results. Allow 60 seconds per
  folder.
- **Cancelling:** leaving the search, changing the query or closing the tab ends
  it on the servers too, by closing the connection.
- **Not cached yet:** during a first sync a server can find messages Scrinium
  does not know. Leave them out and say that older messages are still loading.

## Connections

A search can take many seconds, so it gets a connection of its own per account,
closed when the search ends. It must not block opening messages or syncing.
Folders are opened read-only. At most one text search per user runs at a time;
a new one replaces it. Servers limit connections per account, so a refused
connection is an ordinary error here and must not stop the sync worker.

## API

`POST /api/v1/search/texts` with `{query, mailboxId?, timeZone}`. The answer is
a stream with one JSON object per line (`application/x-ndjson`):

- `{"accounts": [1, 2]}`: first line, the accounts that are searched
- `{"accountId": 1, "ids": [...]}`: hits, for `keep` of `POST /api/v1/search`
- `{"accountId": 1, "done": true}`, or with `"error"`; `"incomplete": true` if
  messages are missing from the cache
- `{"stopped": "limit"}` or `"replaced"`: the search ended early

Closing the request cancels the search. Send something at least every 25
seconds, as the event stream does, so that proxies keep the connection.

## Frontend

- Progress per account ("Searching Work…"), errors, and a way to cancel.
- New hits must not move what the user is reading or change the selection.
- If nothing is found, say that some servers only find whole words.

## Known differences between servers

Checked on 2026-12-23 with single words; describe them in the README instead of
working around them:

| | Dovecot 2.4.5 | GreenMail 2.1.18 |
|---|---|---|
| "nummer" finds "Versicherungsnummer" | no | yes |
| "muller" finds "Müller" | no | no |
| Matches inside HTML tags | no | yes |
| Word split by a tag (`Rech<b>nung</b>`) | not found | not found |

Dovecot needed 5 seconds for the first search of 60 MB of mail and a few
milliseconds after that, because it builds its index then.

## Out of scope

Storing or indexing texts in SQLite, attachment contents, Gmail's own search
syntax (`X-GM-RAW`), highlighting matches.

## New dependencies allowed

None.

## Tests

- Integration tests against the in-memory IMAP server: hits in several folders
  and accounts, filters, excluded words, umlauts, a message that is not cached,
  Trash and Junk left out.
- One account fails or does not answer: the others still deliver.
- Cancelling closes the connection, and no goroutine is left. A new search
  replaces the running one. Run these with the race detector.
- Opening a message works while a search is running.
- The same tests with GreenMail and Dovecot where they can differ.
- Manual test in the browser with both servers, including one that is stopped.

## After this task

M2 is complete. Update the roadmap in the README and add `v0.2.0` to
`CHANGELOG.md`. The user merges and tags the release.
