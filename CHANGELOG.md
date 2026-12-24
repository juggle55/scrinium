# Changelog

## Unreleased

- **Phones:** in narrow windows, the sidebar is a drawer that opens with the
  menu button, and all pages fit the screen.
- **German:** Scrinium speaks German. It follows the language of the browser, or
  your choice in the settings. Replies and forwards follow it, too.
- Fixed: in new browsers, the page could go blank after leaving a list of messages.
- **Security:** a mail server can no longer crash Scrinium with an invalid
  answer, blocked clients can no longer get around the login limiter, and
  requests that never finish are ended. Only the owner of the database can read
  it. Everyone has to log in once after the update.

## v0.3.0

Signing in without a password (milestone M3).

- **Sign in with Google:** connect Gmail and Google Workspace accounts without an
  app password. It needs an OAuth client of your own, see
  [docs/oauth.md](docs/oauth.md). Existing Gmail accounts can switch.
- **Sign in with Microsoft:** connect Outlook.com and Microsoft 365 accounts,
  which accept no passwords. This needs an OAuth client, too.

Known limits:

- Tested with simulated providers, not yet with real accounts.
- Outlook.com sometimes refuses to open the mailbox after a successful sign-in.
  Scrinium says so and keeps trying.
- Only mail: calendars and contacts at Google and Microsoft are not connected.

## v0.2.0

Search (milestone M2).

- **Instant search:** press `/` to find messages by subject, people or preview
  while typing, in all accounts or one folder. Parts of words are enough, and
  filters like `from:`, `in:`, `is:unread` or `after:2026-01-31` narrow it down.
- **Message texts:** press Enter to let the mail servers search the texts, too.
  Results arrive account by account.
- The first start after the update builds the search index, which takes a few
  seconds with 100,000 messages.

Known limits:

- What is found in message texts depends on the mail server. Some only find
  whole words or their beginnings, see the README.
- A text search finds up to 1000 messages, and uses one more connection per
  account while it runs.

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
