# 07 · Instant search

Find a message by subject, people or preview while typing, across all accounts
or in one folder. Everything needed is in the cache already; this task adds an
index and the interface. Message texts follow in task 08.

Read "Search" in `docs/architecture.md` first.

## Behaviour

- **What is searched:** subject, names and addresses of sender, To and Cc, and
  the snippet (only messages that were opened have one).
- **Words:** all of them must occur, in any field. `"in quotes"` is a phrase.
  Parts of words match ("nummer" finds "Versicherungsnummer"); case and
  accents do not matter ("muller" finds "Müller"). "ß" and "ss" stay different.
- **Filters:** `from:`, `to:` (also Cc), `subject:`, `in:` (role or folder
  name), `is:unread`, `is:read`, `is:flagged`, `has:attachment`, `before:` and
  `after:` with `YYYY-MM-DD`. Values may be quoted, `-` in front of a word or
  filter excludes. An unknown filter is searched as ordinary text; a known one
  with an invalid value is explained to the user.
- **Dates** are days in the browser's time zone. `after:` includes the day,
  `before:` does not.
- **Scope:** all enabled accounts of the user, without Trash and Junk unless
  `in:` names them, or the folder the user is in.
- **Order:** newest first, with the same keyset pagination as message lists.

## Index

- An FTS5 table with the `trigram` tokenizer and `remove_diacritics 1`,
  contentless with `contentless_delete=1`. The row id is the message id, which
  stays the same when a message moves and is never used again.
- Trigrams need three characters. Shorter words fall back to `LIKE`, combined
  with the other conditions.
- Every way a message enters, changes or leaves the cache must reach the index:
  `Save`, `SetSnippet`, `Move`, `Delete`, `Clear`, and the cascade when a folder
  or account is deleted. Changed flags must not write to it. If you use
  triggers, note that `INSERT OR REPLACE`, as in `Move`, only fires delete
  triggers with `recursive_triggers` on.
- The migration fills the index from the messages already cached.
- User input never becomes FTS5 syntax: quote every term.

## API

`POST /api/v1/search` with `{query, mailboxId?, timeZone, before?, limit?}`
returns the same page as `GET /api/v1/messages`. It is a POST so that search
terms do not end up in the logs of reverse proxies. They are not logged by
Scrinium either.

## Frontend

- A search field above the message list, focused with `/`. Results appear while
  typing (debounced; an outdated answer never replaces a newer one).
- A choice between "Everywhere" and the current folder.
- Results are an ordinary message list: open, `j`/`k`, selection, all actions
  and undo. Each row also shows its folder.
- `Esc` leaves the search and returns to the list from before. The page has an
  address of its own, but the search terms are not in it: keep them in
  `history.state`, so that going back and reloading still work.
- Live updates reload the results like any other list.
- The filters are listed below the empty field; `/` is added to the shortcut
  overview.

## Out of scope

Message texts (task 08), attachment contents, saved searches, sorting by
relevance, typo tolerance, highlighting matches.

## New dependencies allowed

None. `time/tzdata` is part of the standard library, if the container image
has no time zone data.

## Tests

- Table tests for the query parser: quotes, filters, exclusion, invalid
  values, and FTS5 syntax as input (`"`, `*`, `NEAR`, `AND`, `:`).
- The index after each operation listed above, and after the migration of a
  database with existing messages. FTS5's `integrity-check` passes.
- Users only find their own messages. Paused accounts, Trash and Junk are
  left out as described.
- Umlauts, parts of words, words of one and two characters.
- Measure with 100,000 messages and put the numbers in the PR: a search should
  take less than 50 ms, including words that occur in almost every message and
  short words. Also measure what the index costs during a first sync.
- Manual test in the browser with GreenMail: search the unified inbox, archive
  a result and undo it.
