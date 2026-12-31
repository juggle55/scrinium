# 77 · What users have chosen outlives the cache

The copy of the mail can be thrown away, because the server has everything. But two things hang from it that exist nowhere else: **who may see a folder** (`shares`) and
**what was read here** (`seen_here`), in accounts that are only read and in what others share. They go with the rows of the copy (`ON DELETE CASCADE`):

- Another program **renames a folder:** Scrinium deletes it and finds a new one. Its shares are gone, and everything in it is loaded again.
- The server gives a folder a **new `UIDVALIDITY`,** such as after it was restored: what was read here is unread again.

Read [Mail](../architecture/mail.md), "Sharing" and "A read-only mail account" in [Users](../architecture/users.md), and [The database](../database.md) first.

## The rule that comes before all others

**In doubt, a share ends.** A folder that is shared by mistake shows someone else's mail, and nobody can take that back. The name proves nothing: whoever deletes "Family" and makes a new folder
"Family" has not shared the new one.

## A folder with another name

- When a folder is missing and a new one is there, `SyncFolders` asks before it deletes. It is the same folder if **both** agree:
  1. its `UIDVALIDITY` is the same. That is not enough by itself, because some servers give all folders the same one;
  2. some messages that the copy knows have the same UID **and** `Message-ID` there. The plan says how many, and which.
- Then `cache.Rename` does what it does when a folder is renamed here: the id, shares, messages, the archive and the places of draft copies stay. So do folders inside of it.
- If two could be meant, if the old one still exists, or if the folder was empty, it is a new one. So is a folder in another account.
- It costs nothing while no folder is missing, and at most a few commands otherwise.
- **Look first** what Dovecot, GreenMail, Gmail and Outlook.com do with `UIDVALIDITY` when a folder is renamed. If one of them gives a new one, there is nothing to recognise, and the docs say so.

**Look at this, too, and show what you find in the plan:** if another program deletes a folder and makes one with the same name between two looks, the row stays, and so does the share. By the
rule above it should end once `UIDVALIDITY` is another one and none of the known messages are there. A folder that was only restored keeps its share.

## What was read

- When a folder has a new `UIDVALIDITY`, what was read in it is kept by `Message-ID` until its messages are loaded again, which can take several rounds and a restart. Then it goes
  back to them, and what is left over is deleted. That needs a small table and a migration, if nothing simpler does it.
- Messages without a `Message-ID` are unread again. If two have the same one, both are read.
- A message that another program moves elsewhere stays new and unread, as today.

## When a share ends all the same

The owner learns it: the page with the shares says which folder is gone, once. The plan says where that is kept, because `share_log` is about what others do.

## Out of scope

A file of its own for the copy of the mail, which was considered and is not worth it now. Another server or user name for an account: that is another mailbox, and its shares end, as today.
Calendars and address books, whose addresses do not change with their names.

## New dependencies allowed

None.

## Tests

- Against Dovecot and GreenMail, with a second connection as the other program: renaming a folder, one with folders inside, one that is shared, the archive, and two at once.
- **What must not be taken for the same:** the same name with other mail, the same `UIDVALIDITY` with other mail, an empty folder, a copy of a folder next to the old one. The other user
  gets nothing of it, not even for a moment: ask every route that shows mail.
- A new `UIDVALIDITY`: what was read stays read, also if Scrinium stops in between.
- A connection that breaks in the middle of asking deletes nothing.
- `TestUpdateLosesNothing`, `filling` and `everything`, if there is a new table.

## After this task

`docs/database.md` and "Sharing" in `docs/architecture/users.md` say that a renamed folder loses its shares. The decision log gets a line.
