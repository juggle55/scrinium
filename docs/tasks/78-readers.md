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

## What was measured

On 2027-01-02, with 160,000 messages of two users, in ms: the median and the longest wait for a page of the list of all inboxes, while someone also searches and the menu is loaded. "Fast" is a computer with 8 processors and an SSD. "Small" is an
imitation: a fifth of one processor, and a disk that writes 10 MB a second and takes 20 ms each time it has to be sure. A real memory card may be slower. Measure again with `TestMeasureWaiting` in `internal/server/waiting_test.go`.

| Meanwhile | Fast, one connection | Fast, and 3 readers | Small, one connection | Small, and 3 readers |
|---|---|---|---|---|
| nothing | 5 / 18 | 5 / 8 | 19 / 102 | 16 / 63 |
| three new messages and 50 flags, five times a second | 4 / 34 | 4 / 13 | 10 / 262 | 8 / 87 |
| the first sync of 20,000 messages | 31 / 109 | 5 / 6 | 289 / 5,235 | 25 / 94 |
| the same, if the search index were filled once for each 200 messages | 16 / 51 | 5 / 8 | 99 / 1,024 | 30 / 174 |
| storing attachments of 20 MB | 5 / 51 | 5 / 9 | 21 / 4,350 | 23 / 73 |
| a backup | 4 / 13 | 4 / 6 | 10 / 111 | 11 / 89 |
| deleting an account with 20,000 messages | all of 850 | 4 / 6 | all of 13,300 | 17 / 82 |
| deleting a user with 40,000 messages | all of 1,700 | 4 / 8 | all of 23,800 | 25 / 190 |

- **It is worth it on a small server,** where the first sync and a large attachment hold up everyone for seconds. On a fast one, nobody would notice but while something is deleted.
- **The search index writes 14 times as much as everything else.** The trigger adds each message by itself, and 20,000 messages write 728 MB, of which 49 MB are not for the index. Filled once for each batch, it is 110 MB in all, the sync takes 1.2
  instead of 2.0 seconds, and the index is the same. That is a small change, and it also helps those who write: readers do not make it shorter that marking something as read waits for a batch.
- **A backup hurts nobody,** because it has a connection of its own already.
- **Who writes still waits for who writes,** above all while something is deleted. Only smaller steps help there.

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
