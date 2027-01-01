# 81 · One form for times

The database has times in three forms, each with a reason of its time:

| Form | Where | Example |
|---|---|---|
| Text with milliseconds, from `db.Timestamp` | nearly 20 tables: `users`, `accounts`, `drafts`, `outbox`, `sessions`, `shares`, `later` and others | `2027-01-01T08:15:00.123Z` |
| Text without fractions, as IMAP has it | `messages.received_at` and `returned_at` | `2027-01-01T08:15:00Z` |
| Unix seconds | `events`, `tasks`, `shown_reminders`, `subscriptions`, and two columns of `users` | `1798791300` |

`docs/database.md` warns: "Never compare the two forms where a second matters." A rule that everybody has to remember is one that somebody will forget. No mistake is known that came from it, so
**this task makes things tidier, and nobody may notice it**. Above all, nothing may get lost.

Needs task 77. Read [The database](../database.md) first.

## The form

**Unix milliseconds in an `INTEGER`,** for every time: it sorts by itself, SQL can calculate with it, and it is smaller than the texts.

- **What is a day and not a time stays a text:** `reply_from` and `reply_until`, birthdays, and whatever the plan finds. A day has no time zone.
- **The API does not change.** The browser still gets ISO texts, and the types in `apiTypes.ts` are the same before and after. A test compares the answers of all routes from before and after the
  update, with the same data.
- **One type in Go** that reads and writes it, so that nobody passes seconds by mistake. sqlc uses it for these columns. `db.Timestamp` goes.
- A `CHECK` for each column that keeps out seconds and texts.

## Look first, and show it in the plan

- **Every column with a time,** with its form, who writes it and who compares it. The table above was made with a quick search.
- **`messages` is the largest table.** How long does the update take with 100,000 and with 500,000 messages, and how much room does it need meanwhile? If it is more than a minute, the plan says
  what there is instead: filling the cache anew is allowed there, and nowhere else.
- **Cursors** of lists have `received_at` in them (`cache/cache.go`), also the marks of long lists. A page that is open during the update has old ones: it loads the list again, and shows no error.
- **The indexes** on these columns, and the plans of their queries before and after.

## The update

- One migration for all of it, at best the same one as task 82, so that large tables are written once. Append-only, and with foreign keys off, as `docs/database.md` says.
- A text that is no time must not stop the update. What stands in its place is decided for each column, and what was repaired in a table with the only copy is counted in
  `internal/db/repairs.go`.
- **An older backup** can still be restored, and `export --from` still reads one.
- There is no way back to an older version, as with every migration. The changelog says to make a backup first.

## Out of scope

Times within iCalendar and vCard, which stay as the server has them. Time zones of users. `STRICT` tables, unless the table is written anew for this anyway and it costs nothing.

## New dependencies allowed

None.

## Tests

- `TestUpdateLosesNothing`, with times at the edges: with and without fractions, before 1970, 29 February, empty and `NULL`, and a text that is none.
- Two messages within the same second keep their order. So do lists across the update.
- What ends by time still does: sessions, invitations, reminders, what was put away, messages to be sent later. None of them goes off too early or a second time because of the update.
- No column with a time has another form: a test reads the schema and fails for a new one.

## After this task

`docs/database.md` has one sentence about times instead of three. The decision log gets a line.
