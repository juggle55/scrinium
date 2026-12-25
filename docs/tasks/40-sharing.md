# 40 · Sharing: tables and managing shares

The tables for shares and the owner's side of sharing. The grantee's mail,
calendar and contacts pages follow in tasks 41 and 42. Needs tasks 33 to 36,
and the new interface (M11).

Read "Sharing", "Read-only connections" and "Security" in
`docs/architecture.md` first. From this task on, someone can read someone else's
mail: when in doubt, stop and ask.

## Access

Task 33 moved every check into `internal/access`, and its route test calls every
route as a second user. This task gives `access` the shares, and the route test
its second half: with a share to read (reads work, writes answer 403 with a
phrase that says so) and with one to write (both work), also through a whole
shared account. This is the most important test of M12.

- Shared things: the share's permission, but read if the connection is
  read-only.
- A message has the permission of its mailbox, or of its account if the whole
  account is shared. An object has that of its collection.

## Tables

- `shares`: owner, kind (`account`, `mailbox`, `calendar`, `addressbook`),
  exactly one of account, mailbox or collection, grantee, permission (`read`,
  `write`), when. One per target and grantee, never with oneself. Every
  reference `ON DELETE CASCADE`. Also the grantee's choices for tasks 41 and 42:
  hidden, in the unified inbox, notify, remind; all off.
- `share_log`: when, owner, who acted, kind and id of the target with its name
  at that time, the action, how many messages or objects. Never subjects or
  texts. It stays when the share ends, goes with the owner, and is cleaned up
  after 90 days.
- Changes by others go through the same code as the owner's, and add a row.

## The owner's side

- "Share" for an account, a folder, a calendar and an address book: the other
  users of this Scrinium who are not locked, read or write, the current shares
  with a button to end each, and the log.
- **The dialog says what sharing means:** others see it in Scrinium with the
  owner's login; calendars and address books do not appear on their phones; nobody
  can send in the owner's name.
- A read-only connection offers only read. Shares stay as they are when the
  connection becomes read-only later; the connection limits them, and the
  dialog says so.
- Only owners change their shares. Administrators cannot change those of others.
- `GET /api/v1/users` gives the names and ids of the other users for the
  dialog, nothing else.

## The grantee's side, for now

- A live update when a share starts, changes or ends.
- An area "Shared with you" in the settings (task 45): owner, what, permission, and a switch to
  hide it. Tasks 41 and 42 show the contents.

## Out of scope

Showing shared mail, calendars and contacts (tasks 41 and 42), sending as the
owner, groups, people outside Scrinium, links.

## New dependencies allowed

None.

## Tests

- The second half of the route test.
- Permissions with read-only connections, also when the connection changes
  later.
- Shares end with a deleted account, folder (also one renamed on the server),
  collection, owner and grantee. The log of a deleted owner goes.
- The log has no subjects: a test shares a message with a marked subject,
  changes it, and does not find the mark in the database outside the cache.
- Two changes to the same share at once.
- A locked grantee keeps the shares but reaches nothing.
- Manual test in English and German.
