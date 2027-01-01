# 82 · Dividing wide tables

Two tables have grown with every feature, and have things in them that do not belong together:

- **`users`, 30 columns:** who someone is (name, password, administrator, locked), how they like it (language, theme, time zone, conversations, formatting, birthdays and about ten more), and what the
  reminders have got to (`reminders_since`, `reminders_checked_at`).
- **`drafts`, 29 columns:** what the user has written, and how the copy on the mail server is doing (`version`, `copied`, `copy_digest`, `copy_at`, `superseded_by`, `superseded_at`, `notice`).

Each new setting is another column next to the password, and whoever changes the sync of drafts touches the table with the only copy of the text. Nothing is wrong with it today. So **this task makes
things tidier, and nobody may notice it**.

Needs task 77, and goes into the same version as 81. Read [The database](../database.md), and "Drafts on the mail server" in [Writing](../architecture/writing.md) first.

## The rule for dividing

A table is divided where its parts are **written by other code at other times**, and not because it is long. What is always read and written together stays together.

- `users` keeps who someone is. **Settings** get a table with one row for each user, and the state of the reminders goes where the reminders are.
- `drafts` keeps what was written. **The copy** gets a table with a row for each draft that has one, or is to have one.
- **Look at `mail_settings` (23 columns) and `outbox` (18), too.** The plan says for both whether the rule applies. "No" is a good answer.
- **No table of names and values** for settings: each has a column with a type and a `CHECK`, as now.

## What must not get worse

- **Creating a user** writes both rows in one transaction, also from the command line (`scrinium user add`) and with an invitation. There is no user without settings, and a query does not have to
  think of that case.
- **Storing a draft** stays one transaction: the text and "the copy is old now" belong together. A power cut in between must not leave a copy that counts as new.
- Who may see what is asked as before. The password is in no query that reads settings.
- The number of queries for opening Scrinium does not grow.

## The update

- At best the same migration as task 81. `drafts` has texts that exist nowhere else, so its rows are counted before and after, and the update stops if one is missing.
- **An older backup** can still be restored, and `export --from` still reads one.
- `everything` in `internal/auth/users_test.go` and `filling` in `internal/db/dbtest` get a row for each new table, and `docs/database.md` a line and its place in the diagram.

## Out of scope

Other names for columns or for fields of the API. New settings. A file of its own for the copy of the mail.

## New dependencies allowed

None.

## Tests

- `TestUpdateLosesNothing`, with users who have changed every setting and none, and with drafts in every state of their copy, also one that was superseded and one that is being stored right now.
- After the update, no copy of a draft is uploaded a second time, and none is deleted.
- Deleting a user and deleting a draft leave no rows.
- The answers of the routes for preferences, drafts and users are the same before and after.

## After this task

The decision log has the rule for dividing, so that the next wide table does not need this talk again.
