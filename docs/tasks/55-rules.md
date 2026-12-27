# 55 · Rules and holiday replies on the mail server

Sort mail when it arrives, and answer it while away, also when Scrinium is off.

Read "Folders, emptying and 'not junk'" and "Read-only connections" in `docs/architecture.md` first,
then `internal/mail/connect` and `RenameFolder` in `internal/mail/sync/folders.go`.

## Facts

- Sieve (RFC 5228) is a language for such rules, and ManageSieve (RFC 5804) stores scripts on the
  server, usually on port 4190. Dovecot, Cyrus and Stalwart have it. **Gmail and Outlook.com do
  not,** so this is only for some accounts, and Scrinium says so.
- Tried on 2026-12-26: Dovecot 2.4.5 of the test servers has Pigeonhole and answers on port 34190,
  with `fileinto`, `vacation`, `imap4flags`, `mailbox`, `include`, `body` and `date`. The port only
  has to be added to `dev/services.yaml` and the CI.
- **Only one script is active.** It may be from another program, or written by hand.
- `CHECKSCRIPT` and `PUTSCRIPT` say what is wrong with a script before it counts.

## Connection

- A small client of our own with the standard library: greeting, `CAPABILITY`, `STARTTLS`,
  `AUTHENTICATE PLAIN`, `LISTSCRIPTS`, `GETSCRIPT`, `CHECKSCRIPT`, `PUTSCRIPT`, `SETACTIVE`,
  `LOGOUT`. With limits for lines and answers, and fuzzed, because it reads what a server sends.
- Host of the IMAP server, port 4190, and the same login. Both can be changed in the account. No
  password without TLS, except where the account allows that already.
- It connects when the user opens the rules or changes something, not all the time.

## What is stored

- **The server is the source of truth.** The script has the rules twice: as Sieve, and as one line
  of JSON in a comment, with a checksum of both. Nothing of it is in SQLite.
- If the checksum does not fit, someone has changed the script. Scrinium shows it, and only replaces
  it after the user has agreed.
- **A script of someone else stays.** Ours is called `scrinium`. If another one is active, the user
  decides: ours includes it (`include`, if the server has that), or replaces it. It is never
  deleted.
- Before each change, the script is loaded again. If it is not the one that the page was made from,
  it says so, as with events.

## Rules

- **If** all or one of: sender, recipient, subject, list (`List-Id`), larger than, has an
  attachment. Contains, is, begins with. **Then:** move to a folder, mark as read, star, move to the
  trash, and whether the next rules count, too.
- In an order that can be changed, and each can be turned off.
- What the user types is a string in the script: quotes, backslashes, line ends and `${}` must never
  become a part of the program. That is the most important test of this task.
- "Make a rule of it" at a message fills in the sender or the list.
- **Folders:** renaming one in Scrinium changes the rules. For one that is gone, `fileinto :create`
  is not used: the rule is marked, and the mail stays in the inbox.
- Only features that the server has named are offered.

## Holiday replies

- From when until when, subject and text, at most once every so many days for each sender. In the
  zone of the user. `vacation` already leaves out mailing lists and automatic mail.
- All sender addresses of the account count as `:addresses`.
- While it is on, the settings and the menu of the account say so.

## Not offered on purpose

**Forwarding to other addresses** (`redirect`): whoever gets into Scrinium for a minute could read
all mail from then on. Rejecting mail, because it answers spammers. Scripts by hand, which other
programs do.

## Out of scope

Rules for Gmail and Outlook.com through their own interfaces, rules that Scrinium carries out
itself, applying a rule to what is there already, rules for shared mail.

## New dependencies allowed

None.

## Tests

- Against Dovecot: a message by SMTP or `LDA` really lands in the folder, and gets one reply, not
  two.
- 10,000 random texts in every field: the script does what it should, and nothing else. Umlauts in
  names of folders.
- A script of someone else, active or not, with and without `include`. One of ours that was changed
  by hand.
- Two pages at the same time.
- A server without STARTTLS, with a wrong certificate, that says nothing, and that sends endless
  lines.
- Accounts that are read-only or shared: refused.
- Manual test in English and German. Cyrus, Stalwart and real providers go under "Not verified".
