# 36 · Read-only connections

Mail accounts, calendars and address books that Scrinium only reads, because the
user wants it so. Needs task 33.

The switches go into the existing dialogs as they are: they are small, and the
new interface (M11) builds those dialogs again anyway.

Read "Read-only connections" in `docs/architecture.md` first.

## Mail accounts

- Migration: `accounts.read_only`. A switch when an account is added and in its
  settings, with one sentence on what it means. It says, too, that other
  programs can still change the mailbox.
- **Without SMTP:** a read-only account asks for no SMTP settings. An account
  that becomes read-only keeps them, unused, so switching back needs nothing.
- **No sender:** its rows in `senders` stay, but are not offered and are refused
  by the server. Replying to or forwarding one of its messages starts with the
  user's default sender, or asks for one if there is none. Invitations in its
  messages can be answered only from another sender.
- **The server refuses** flags, moving, archiving, deleting and undo, creating
  Trash or Archive, and drafts and sending from it. No copies of drafts go to
  its server, and nothing is sent later from it (task 29).
- **Reading:** bodies are already loaded with `BODY.PEEK`. Opening a message
  sends no `STORE`, whatever `mark_seen_on_open` says.
- **What the user has read** is remembered in a new table
  `seen_here (user_id, message_id)`, `ON DELETE CASCADE` on both. Marking as
  read or unread changes only this table. Unread counts, the unified inbox, the
  number on the icon and notifications count a message as read if the server
  or this table says so. Task 41 uses the same table for folders that others
  share to read, hence the user.
- The sidebar shows a lock. What cannot be done is not offered; a keyboard
  shortcut for it says why in the status line.

## Calendars and address books

- Migration: `dav_collections.user_read_only`. The sync updates `read_only` from
  the server and never touches the user's choice.
- **Read-only is either of the two.** Everything that checks `read_only` today
  checks both; find every place (`internal/davstore`, `internal/calendar`,
  `internal/contacts`, the API) and use one expression for it.
- A switch in the dialog of calendars and address books, which they share. If
  the server allows no writing, the switch is on and cannot be changed, and a
  sentence says why.
- The calendar for invitations (`users.invitation_calendar`) cannot be read-only:
  making it read-only clears that choice and says so. Answers to invitations are
  stored only in writable calendars.
- Contacts in read-only address books are still suggested while writing.

## Out of scope

Read-only for the whole calendar login, for single mail folders, or on other
devices: a phone still writes to Radicale directly.

## New dependencies allowed

None.

## Tests

- Every route that changes something refuses a read-only account or collection,
  also when the switch was turned on in another tab. Take the list of routes
  from the route table of task 32.
- Opening and reading messages of a read-only account sends no `STORE` and no
  `FETCH` without `PEEK` (record the commands of the test server).
- Local read state: counts, the unified inbox, the number on the icon; it
  survives a sync and a restart, and goes with the message.
- Senders of read-only accounts are neither offered nor accepted by the server.
- The user's choice survives a sync that changes the server's `read_only`; all
  four combinations.
- Radicale and RustiCal: a collection that the server lets the user write, but
  the user made read-only, gets no `PUT` and no `DELETE` (record the requests
  with the proxy in `internal/dav/davtest`).
- Manual test in English and German.

## After this task

M10 is complete: update the roadmap and status in the README, and add `v0.10.0` to
`CHANGELOG.md`. The user merges and tags the release.
