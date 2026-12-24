# 17 · Search everything

One search finds messages, events and contacts.

Read "Search" in `docs/architecture.md` first.

## Behaviour

- **One page,** the existing one, opened with `/` from mail and calendar. On the
  contacts page, `/` stays the filter, and a link from there searches
  everywhere.
- **Sections:** contacts, events, then messages. The first two show their best
  three, with a link to all. A choice above the results limits them to one kind.
- **Words** work as in mail: all must occur, parts of words match, case and
  accents do not matter, and `"in quotes"` is a phrase.
- **Contacts** are found by name, nickname, organisation, email address, phone
  number and note. Phone numbers are compared by their digits, without zeros at
  the start of the search: `0170 1` finds `+49 170 1…`. For this, neighbouring
  words of digits and signs count as one number; they still match as ordinary
  words, too.
- **Events** are found by title, place, description and participants.
  - A series is one result, with its next date, or its last one if it is over.
  - An occurrence that was changed on its own is found by its own text, too.
  - Order: today and later first, the nearest first; then the past, the latest
    first.
- **Hidden** calendars and address books are left out.
- **Filters:** `before:` and `after:` also apply to events; contacts have no
  date and are then left out. All other filters only make sense for mail, so a
  search with one of them shows only messages. `from:` and `to:` do not search
  participants.
- **Opening** an event or contact shows it in its page. Going back returns to
  the results.
- Searching message texts (Enter) stays as it is.

## Index

- FTS5 tables with trigrams like `message_search`; the row id is that of the
  object. Unlike there, they keep their texts: words of one and two characters
  use `LIKE`, and reading every iCalendar or vCard for that is too slow.
- The text comes from the iCalendar or vCard, so Go fills the index in the
  transaction that stores the object. Deleting is a trigger, because of the
  cascades.
- Existing objects must get into the index without the user doing anything.
- Photos and other encoded data are never indexed.
- User input never becomes FTS5 syntax: quote every term.

## API

`POST /api/v1/search/calendar` and `POST /api/v1/search/contacts`, separate from
`POST /api/v1/search`, so that a slow one holds up no other. They are POSTs so
that search terms stay out of logs and addresses.

## Out of scope

Attachments, searching on the server, typo tolerance, sorting by relevance,
highlighting matches, filters of their own for events and contacts.

## New dependencies allowed

None.

## Tests

- The index after creating, changing, moving, deleting and undoing on both
  sides, after deleting a calendar, an address book and the login, and after the
  migration of a database that already has events. FTS5's `integrity-check`
  passes.
- Series: next date, over, without an end, and with changed or deleted
  occurrences.
- Phone numbers in several spellings, umlauts, short words, and FTS5 syntax as
  input.
- Users only find their own.
- Measure with 100,000 messages, 10,000 events (1000 of them series) and 5000
  contacts, and put the numbers in the PR: each kind should take less than 50
  ms.
- Search terms never appear in the log or in an address.
- Manual test in the browser in English and German, also at phone width: find
  one of each kind, open it, and go back.

## After this task

M5 is complete. Update the roadmap and status in the README, and add `v0.5.0` to
`CHANGELOG.md`. The user merges and tags the release.
