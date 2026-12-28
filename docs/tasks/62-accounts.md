# 62 · One account for mail, calendars and contacts

Today an account is a mail account, and every user has one more login for calendars, contacts and
tasks (`dav_accounts`), on the server the administrator sets. After this task an account is one login
at a provider, with mail, with calendars, contacts and tasks, or with both, and a user can add the
calendars and contacts of any server. The built-in server becomes an account of its own.

This is a rebuild, not an addition: the tables, the packages and the API are cut anew around the
account, and nothing is kept only so that old code keeps working. It comes right after task 59, so
that the database changes in one round, and uses its `docs/database.md`.

Read [One account for mail, calendars and contacts](../architecture/accounts.md),
[Calendar and contacts](../architecture/calendar.md), [Mail](../architecture/mail.md) and
[Security](../architecture/security.md) first.

## The tables

- **`accounts`:** what the user sees and owns: `id`, `user_id`, `name`, `color`, `enabled`,
  `read_only`, the times. Nothing about servers.
- **`logins`:** how Scrinium signs in: `id`, `account_id`, method (password or OAuth), user name, the
  sealed secret, the OAuth provider and its server, and the hosts it was entered for. One or two per
  account: mail and calendar can share one.
- **`mail_settings`:** one row per account that has mail, keyed by `account_id`: the address, IMAP and
  SMTP (host, port, encryption), its `login_id`, and every column that is only about mail
  (`save_sent`, `archive_folder`, `notify`, and what else has been added to `accounts` since `0001`).
  The triggers that keep `senders` in step move here.
- **`dav_settings`:** one row per account that has calendars, contacts and tasks, keyed by `account_id`:
  the address, its `login_id`, `builtin`, and the state of the sync.
- **`dav_collections`** hangs from `account_id`. Calendars from an address (`subscribed`) have no account:
  for them `account_id` is `NULL` and `user_id` says whose they are, with a `CHECK` that only those can be
  so. The row with an empty user name in `dav_accounts` that they need today goes, and so does
  `dav_accounts`.
- Everything that hangs from an account (folders, senders, drafts, rules, …) keeps its `account_id`.
  Everything that hangs from a user deletes with it.
- **One migration** builds the new tables, moves the data and drops the old ones, as SQLite requires
  (new table, copy, drop, rename), then `PRAGMA foreign_key_check`. It follows the rules of task 59 for
  tables with the only copy of something.
- **Secrets are sealed with their row** (see Security), so moving them takes a step in Go after the SQL:
  open each with its old context and seal it with the new, in the same transaction. A failure leaves the
  database as it was.
- **Every calendar login of today** becomes an account without mail, named "Scrinium", in the next free
  colour, with `builtin` set and its collections. Paths, tokens and items stay, so nothing is loaded again.

## The packages

- **`internal/accounts`** owns accounts, logins and both settings: creating, changing, deleting, the rules
  below, and what the workers get. `Account` has `Mail` and `DAV`, each nil if the account has none.
- **`internal/davstore`** loses its own login and takes it from `internal/accounts`, as the mail sync does.
- **The workers:** mail as today for accounts with mail. Calendars, contacts and tasks go through all
  accounts with `dav_settings` instead of all users. Errors, waiting and stopping after three refused
  logins are per account, and the settings show them per account.
- **`internal/access`:** collections, events, tasks and contacts are checked through their account (or,
  for subscribed calendars, their user), like folders and messages. Shares (M12) point to collections and
  stay as they are.

## The rules

- **An account has mail, calendars and contacts, or both;** one with neither cannot be saved. Accounts at
  Google and Microsoft have mail only.
- **The built-in account** takes its address from `SCRINIUM_DAV_URL` at every start, never from its row,
  and the user cannot change it. The warning that the server's answers point elsewhere applies to it alone.
  It is made when the user connects to the built-in server, as today. Without the setting there is none,
  and the sentence that the administrator has to set it becomes one that the user can add a server.
- **Other servers:** an address, and the account's mail login or one of its own. For an account with mail,
  try its domain first: SRV records `_caldavs._tcp` and `_carddavs._tcp` (RFC 6764, `net.LookupSRV`), then
  `/.well-known/caldav` and `/.well-known/carddav` on the domain; offer what was found, otherwise ask for
  the address. Discovery as today from there on. `web/src/presets.ts` gets the CalDAV and CardDAV addresses
  of providers only where their own documentation gives them, with the link in a comment.
- **As for mail servers:** certificates are always checked; plain `http` only when chosen, with the same
  sentence as for mail. A login only goes to the hosts it was entered for: changing an address without
  entering the password again is refused, also for a login that mail and calendar share. Never log an
  address with a user name in it.
- **Read-only:** `accounts.read_only` covers the mail, calendars, contacts and tasks of an account; single
  collections can still be read-only (`user_read_only`). `writable` asks all three.
- **Across accounts:** the calendar for invitations and the list for new tasks are any writable ones of any
  account; search, suggestions while writing, reminders, birthdays, the number of unreadable items, import,
  export and backup cover all accounts.
- Deleting an account deletes its cache, mail and calendars alike, and says that nothing on the servers is
  deleted.

## The API

Cut anew around the account, in the route table, with no old routes kept for the browser: both ship together.

- `/api/v1/accounts` lists accounts with `mail` and `dav`, each null or its settings (addresses, user
  names, whether the mail login is used; never a password). Creating and changing take the same shape;
  the password goes in a field of its own, as today.
- Finding the calendar server for an address is a route of its own, so the form can offer it before saving.
- Calendars, task lists and address books carry `accountId` (null for subscribed ones). The routes for
  today's single calendar login go.
- `make types` and the generated client follow.

## The browser

The pages keep their layout and get only what they need. The grouping in the columns comes with task 65.

- **Adding an account** starts with what it has: mail, calendar and contacts, or both. The account form
  gets a section "Calendar and contacts": off, or the address with "Find", and "the login of the mail
  account" or a user name and password of its own. The built-in account shows its address without letting
  it change.
- Today's settings of the calendar server (`settings/DavSettings.tsx`) go: the built-in server is one
  account in the list. The lists of calendars and address books put the account's name before each, until
  task 65.
- Texts in the language files.

## Out of scope

The new columns of calendar, tasks and contacts (task 65), calendars of Google and Microsoft, moving events
or contacts between accounts, one login for several users.

## New dependencies allowed

None.

## Tests

- The migration on databases from before, filled with everything there is (also subscribed calendars,
  shares, tasks, rules, read-only accounts): every account, login, secret, sender, collection, token and
  item arrives, nothing is loaded again, `foreign_key_check` is empty, the secrets open only with their new
  rows. A failing step in Go leaves the database as it was. A backup from before can be restored.
- Two accounts with calendars, on Radicale and on RustiCal: trouble with one does not hold up the other; a
  refused login stops only its account.
- An account with mail only, one with calendars and contacts only, one with both and a shared login;
  changing the mail password changes it for both.
- Changing an address without the password is refused; the password reaches no other host (record the
  requests).
- Discovery: SRV, `/.well-known`, nothing found, a certificate that does not fit.
- Invitations, tasks, search, suggestions, reminders, birthdays, import and export across two accounts.
- The route test: another user's accounts, logins and collections answer 404.
- Manual test with a provider that offers mail, calendars and contacts with one login, and with the
  built-in server, in English and German.
