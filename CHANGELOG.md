# Changelog

## Unreleased

- **Search:** press `/` to find messages by subject, people or preview while
  typing, in all accounts or one folder. Parts of words are enough, and filters
  like `from:`, `in:`, `is:unread` or `after:2026-01-31` narrow it down.
- The first start after the update builds the search index, which takes a few
  seconds with 100,000 messages.

Known limits:

- Message texts are not searched yet, except for the first lines of messages
  that were opened before.

## v0.1.0

The first release: a mail client for daily use (milestone M1).

- **Accounts:** log in, and connect several IMAP/SMTP accounts. Passwords are
  stored encrypted.
- **Inbox:** all accounts in one unified inbox or folder by folder, updated live.
- **Reading:** HTML mail is sanitized and isolated. Remote images are blocked
  until you ask for them.
- **Writing:** reply, forward and attach files. Drafts save themselves, and the
  outbox retries after network problems, even after a restart.
- **Organising:** mark, flag, move, archive and delete single messages or many
  at once, with undo and keyboard shortcuts (press `?`).

Known limits:

- Only tested with GreenMail and Dovecot. Gmail needs an app password; OAuth
  follows with M3.
- There is no search and no layout for phones yet.
- Drafts stay in Scrinium and do not appear in other mail programs.
- Only plain text can be written, and recipient addresses must be ASCII.
