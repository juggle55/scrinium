# 78 · Reading while something is written

There is one connection to the database, so everything waits for everything. Usually that is a few milliseconds. But deleting a user with 40,000 messages takes 1.7 seconds, and meanwhile nobody
sees a list. SQLite could read at the same time (WAL): one connection that writes, and a few that only read.

**This task begins with measuring, and may end there.** If nobody would notice, the numbers go into `docs/database.md`, and one connection stays.

Read [The database](../database.md) and "SQLite connection" in [Mail](../architecture/mail.md) first.

## Measuring

With 100,000 messages, on a computer with a slow disk or a small processor if there is one, and with the race that hurts: someone scrolls through a list and searches while

- an account with 20,000 messages is synced for the first time,
- a user is deleted, and an account,
- the nightly backup runs,
- a large attachment is stored.

Show the median, the 99th percentile and the longest wait of the lists, with one connection and with a quick trial of several. **Worth it** if the longest wait is over 200 ms in everyday use, so
not only when a user is deleted, and becomes at least five times shorter. For deleting alone, smaller steps are the cheaper answer.

## If it is worth it

- **One writer and a few readers** in `internal/db`. The readers have `query_only`, so a mistake is an error and never a write.
- **Who gets which:** a transaction and everything that writes go to the writer. What sqlc makes for `INSERT … RETURNING` looks like reading, and is not. The compiler should know the difference
  where it can, not only a comment.
- **Reading one's own change:** after a commit, every reader sees it. In a transaction, everything goes through that transaction, as today.
- **Several queries that belong together** can see two different states now. Go through the places that ask twice and compare, above all `internal/access`: a right that was checked
  must not be about something else than what is then shown.
- **What needs the file alone** goes on working: `Shrink`, migrations, `Reserve`, restoring a backup, and closing.
- A reader that stays open keeps the `-wal` file from getting smaller. No list keeps its rows open while it waits for a server or a browser.
- Memory: each connection has a cache of its own. The plan says how many, and what they cost.

## Out of scope

More than one writer, another driver, another database, and a file of its own for the copy of the mail.

## New dependencies allowed

None.

## Tests

- The measurements stay as benchmarks, to be run again.
- A query that writes and goes to a reader fails in a test, for all queries of all packages.
- Lists go on while a transaction is held open. All tests with `-race`, several times.
- Backup, restore and an update with readers open.
