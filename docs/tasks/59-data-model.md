# 59 · Data structures and database

Look at the database and the data structures in Go and TypeScript as if they were new. They have
grown over 14 milestones and more than 36 migrations. Repair what is wrong, and write down why the rest is
right.

Needs task 58. Read "Mail: data model and sync", "Calendar and contacts", "Typed routes and queries", "Sharing" and
"Backup" in `docs/architecture.md` first.

## First a look at everything

A document, `docs/database.md`: each table with what it is for, whether it is a **cache** (can be thrown away
and loaded again) or **the only copy** (drafts, outbox, settings, users, shares, what was put away, reminders),
who owns its rows, how large it gets, and how it is cleaned up. With a diagram. It stays, and new tables get a
line there.

For each table and each important type:

- **Can it say something that cannot be true?** Columns that exclude or need each other, states as free
  text, empty strings next to `NULL`, times in different forms. A `CHECK`, `NOT NULL`, `UNIQUE` or a
  foreign key is better than a rule in Go.
- **Is something in two places,** and can they disagree?
- **Do rows stay behind** when a user, an account, a folder or a collection goes?
- **Indexes:** those that no query uses, and queries that read a whole table. `EXPLAIN QUERY PLAN` for all
  queries, with a large mailbox.
- **Types:** the same thing under several names, one type for several things, ids that can be mixed up, and
  fields of the API that no page reads.
- **How it runs:** pragmas, WAL, one writer, long transactions, `VACUUM`, the size after deleting, and how
  the cache behaves when the disk is full.

Show the findings with a suggestion for each: change, leave, or later. **Ask before every change that
touches a table with the only copy of something.**

## Then the changes

- Only new migrations at the end. Those that were released are never edited or put together, because
  existing installations have to update.
- A migration of a table with the only copy keeps every row, or stops with a message and changes nothing.
  What does not fit the new rules is repaired in the migration, and counted in the log. Never silently lost.
- Caches may be emptied and loaded again if that is simpler. Say how long that takes with 50,000 messages, and
  that Scrinium can be used meanwhile.
- One topic per migration, each with its queries, its code and its test.

## Out of scope

Another database, an ORM, full message bodies in SQLite, other features. The accounts, their logins and the
login to the calendar server: task 62 rebuilds them right after this one. Write down in `docs/database.md` what
it should know, and leave the tables to it.

## New dependencies allowed

None.

## Tests

- **Updating:** databases made with the released versions `v0.10.0` or later, as far as there are any, and
  with this version before the change, filled with everything there is. After the update nothing is missing,
  compared row by row. With 50,000 messages, and with the time it takes.
- An update that is interrupted at each step, and one with a full disk: the old state or the new one.
- A backup from before the change can be restored with the new version.
- `foreign_key_check` and `integrity_check` after all tests of the server.
- The slowest queries before and after.
- Manual test in English and German.
