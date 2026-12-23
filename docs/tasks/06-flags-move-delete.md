# 06 · Flags, move, delete

Everyday actions on messages, single and in bulk. The server is changed first,
then the cache; the UI updates optimistically and rolls back on failure.

## Behaviour

- **Read / unread, flagged / unflagged:** `UID STORE` with `+FLAGS` or
  `-FLAGS`.
- **Move:** `UID MOVE` (RFC 6851) when the server supports it, otherwise
  `UID COPY` plus `\Deleted` plus `UID EXPUNGE` (UIDPLUS), and if UIDPLUS is
  missing, ask before falling back to a plain `EXPUNGE`, which can remove
  other deleted messages too.
- **Delete:** move to the Trash role folder; delete permanently only inside
  Trash, after confirmation. **Archive:** move to the Archive role folder;
  if none exists, offer to pick one and remember it per account.
- **Bulk:** select several messages (also across accounts in the unified
  inbox); actions are grouped per account and folder and sent as one command
  per group.
- **Undo:** a short "Undo" toast for move, archive and delete, which moves
  the messages back.
- **Keyboard shortcuts:** `j`/`k` next/previous, `x` select, `e` archive,
  `#` delete, `u` toggle unread, `s` toggle flag, `r` reply, `a` reply all,
  `f` forward, `c` compose, `?` show all shortcuts.

## API

`POST /api/v1/messages/actions` with a list of message ids and one action
(`seen`, `unseen`, `flag`, `unflag`, `move` with target mailbox, `archive`,
`trash`, `delete`). The answer reports success per message.

## Out of scope

Filters and rules, labels and tags, snooze, server-side search.

## Tests

- Integration tests against the in-memory IMAP server for each action, with
  and without MOVE and UIDPLUS (the in-memory server can be configured, or
  wrap it to hide capabilities).
- A test that a failed server command leaves the cache unchanged.
- Manual test with GreenMail: archive, delete and undo in the unified inbox.

## After this task

M1 is complete. Write a short entry in the README's roadmap table and open a
release `v0.1.0`.
