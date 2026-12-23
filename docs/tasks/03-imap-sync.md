# 03 · IMAP sync: folders and message list

The heart of Scrinium. One worker per account keeps the SQLite cache in step
with the IMAP server; the UI shows folders and message lists from the cache.
Build it for several accounts even though M1 tests with one.

Read the "Mail: data model and sync" section of `docs/architecture.md` first.

## Behaviour

- **Worker lifecycle:** a supervisor starts one goroutine per enabled
  account at startup and when an account is added or enabled, and stops it
  when the account is disabled or deleted. Errors back off exponentially
  (cap 15 minutes); a wrong password stops the worker and marks the account
  in the UI instead of retrying forever.
- **Folders:** `LIST` with `SPECIAL-USE` (RFC 6154) where available; set
  `mailboxes.role` from it, otherwise from common names (Sent, Gesendet,
  Drafts, Entwürfe, Trash, Papierkorb, Junk, Spam, Archive, ...). Remove
  folders that disappeared.
- **First sync is fast:** fetch the newest 200 envelopes of INBOX first so
  the list appears quickly, then backfill older messages and other folders in
  the background, newest first, in batches.
- **Envelope data:** UID, flags, INTERNALDATE, RFC822.SIZE, ENVELOPE, and
  `BODYSTRUCTURE` to set `has_attachments`. Leave `snippet` empty for now.
- **Staying current:**
  - IDLE on INBOX; poll the other folders every 5 minutes.
  - With CONDSTORE/QRESYNC (RFC 7162): fetch only changes since
    `highestmodseq`, including expunges.
  - Without: compare UID ranges for new and removed messages and refresh
    flags of the most recent messages.
  - If `uidvalidity` changes, drop the folder's cached messages and resync.
- **Threading:** fill `thread_key` from `References`/`In-Reply-To` (the root
  Message-ID), falling back to the message's own Message-ID.
- **Database:** sync writes in short transactions. If the single connection
  becomes a bottleneck, split into one writer and a small reader pool as the
  architecture describes, and say so in the PR.

## API

- `GET /api/v1/mailboxes` (all accounts of the user, with unread counts).
- `GET /api/v1/messages?mailbox={id}&before={cursor}&limit=50`, newest first,
  keyset pagination on `(received_at, id)`.
- `GET /api/v1/unified-inbox?before=...&limit=50` from the `unified_inbox`
  view, across all accounts.
- `GET /api/v1/events`: server-sent events (`mailbox.changed`,
  `account.status`), so the UI refreshes without polling.
- `GET /api/v1/accounts/{id}/status`: sync state, last success, last error.

## Frontend

Sidebar with "Unified inbox" and each account's folders (role folders first,
unread counts), a virtualized message list (sender, subject, date, unread in
bold, attachment icon, account colour), infinite scroll, live updates from
the event stream.

## Out of scope

Opening a message (task 04), any write to the server (tasks 05 and 06),
search.

## New dependencies allowed

`@tanstack/react-virtual` in the frontend.

## Tests

- Integration tests run against go-imap's in-memory server
  (`imapserver/imapmemserver`) in-process, so they need no containers: first
  sync, new message arrives, message expunged, flag changed elsewhere,
  `uidvalidity` change, folder renamed.
- Manual test against GreenMail: `make services-up`, `make seed`, watch the
  messages appear; send another with `make seed` and see it arrive live.
- If possible, one manual run against a real Dovecot to exercise
  CONDSTORE/QRESYNC; note the result in the PR.
