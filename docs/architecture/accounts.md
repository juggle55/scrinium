# One account for mail, calendars and contacts (M15)

- **An account is one login at a provider.** It can have mail (IMAP and SMTP), calendars, contacts and tasks
  (CalDAV and CardDAV), or both. The user has one list of accounts, each with one name and one colour. Many
  providers offer all of it with one login. Accounts at Google and Microsoft stay mail only.
- **The built-in server is an account of its own** for each user who connects to it, once and without mail, named
  "Scrinium" until the user renames it. Its address comes from `SCRINIUM_DAV_URL` at every start and is not in the
  database. Without that setting nobody can add one, and users can still add others.
- **Users may add any calendar and contacts server,** as they may add any mail server (see
  [Security](security.md)): logged-in users are trusted.

## In the database

`accounts` has what is said of the whole account, `logins` the user name and the sealed secret, `mail_settings` and
`dav_settings` one row each where the account has that part. Collections hang from the account.
[database.md](../database.md) has each table.

- **One login or two:** the calendars can use the login of the mail, or a user name and password of their own. Both parts name a
  row in `logins`, which is the same one if they share it. An account has no login that no part uses.
- **`dav_settings` has two addresses,** for calendars and for contacts, because some providers have a server for each. The second is
  empty if it is the same.
- **`dav_collections` has the account and also its user.** SQLite would otherwise read the collections of everyone to find those of
  one user. A foreign key over both columns keeps them from contradicting each other.
- **Calendars from an address** have no account and hang from their user.
- **The state of the sync** is only in memory, as that of the mail. After a start it is known within seconds.

## In Go

- `internal/accounts` has the whole account: `Settings` with `Mail` and `DAV`, each nil if there is none. `ForSync` and `ForDAV` are
  what the workers get. What only mail has, such as senders, asks for an account with mail.
- `internal/davstore` syncs each account with a goroutine for calendars and one for contacts, see [Calendar and contacts](calendar.md).
- **The API** has the same shape: `/api/v1/accounts` with `mail` and `dav`. What is not mentioned in a change stays, and `null` takes a part away.
  Lists of calendars, address books and lists of tasks have `statuses`, one for each account, and each collection has its `accountId`.

## Where a password goes

- **Only to the places it was entered for.** `logins.hosts` has them, with protocol and port. Another one needs the password again, also
  when the calendars begin to use the login of the mail. The browser asks for it (`accountSettings.ts`), and the server insists on it.
- **A server that keeps the data elsewhere,** as some large providers do, ends in an error with the name of that host. The form offers to
  allow it, which adds it to `logins.hosts` (`alsoTo` in the API). Nothing is sent there before.
- **The built-in server** is the choice of the administrator. A new `SCRINIUM_DAV_URL` counts at once.
- **Certificates** are always checked. Plain `http` has to be written in the address, and the form warns about it.

## The form for a new account

`AccountForm.tsx`, with all that Scrinium knows about providers in `web/src/presets.ts`: their domains, servers, and what they want first.
[Adding a mail provider](../adding-a-provider.md) says what belongs into it.

- **The address decides the provider,** until the user chooses one or changes a server. For known ones, the form only asks for the address, the
  password and a name; user name and servers are under "Server settings".
- **Any other domain:** when the user leaves the field, `POST /api/v1/accounts/mail-server` asks the name server (`internal/mail/find`), without a password and nobody
  else. `MX` tells who receives the mail, and `presets.ts` knows whose hosts those are. `SRV` (RFC 6186, RFC 8314) can name the servers;
  only those with encryption count. They show in the form with where they come from, because a name server can be wrong: the
  password goes there only after the user has tested or saved.
- **Steps** (`ProviderSteps.tsx`) lead to the provider's own pages, never to those of others. The addresses are in `presets.ts`, next to the documentation that names them.
- **App passwords:** where the provider says what they look like (`AppPassword` in `presets.ts`: Google and Fastmail), anything else is noticed in the browser, before it goes anywhere, and
  spaces that are only there for reading are taken out. Everywhere else, a password stays as it was entered.
- **Saving a new account with mail tests it first.** If a login fails, the form stays open, with "Save anyway" for a server that is only down. The route for
  creating an account does not test mail itself, so that others can use it without a connection.

## Finding the calendar server

`dav.Finder` looks for it when the user presses "Find", by the address that was typed, or that of the mail:

1. SRV records `_caldavs._tcp` and `_carddavs._tcp` of the domain, with the path from the TXT record (RFC 6764).
2. `/.well-known/caldav` and `/.well-known/carddav` at the domain.

It has no password, and it only finds addresses with `https`. The form shows what it has found, and the user stores it. The two addresses of Fastmail
come with its entry in the list of providers (`presets.ts`), because it documents them.

## What belongs together

- **Several accounts are one calendar, one list of contacts, one search.** Invitations and new tasks go to any that can be written to. Reminders, birthdays,
  import, export and suggestions cover all.
- **Moving, merging duplicates, and the members of a group** stay within one account: a group names its members by their `UID`, which other
  servers do not know. The browser only offers what is possible (`sameAccount`).
- **With more than one account,** names of calendars and address books have that of the account in front, where a list has all of them (`useCollectionLabel`).
- **Sharing a whole account** means its mail. Calendars and address books are shared one by one.

## Pausing, reading only, taking away

- **A paused account** is not synced, and what was loaded stays visible. Nothing in it can change until it goes on.
- **A read-only account** is read-only for all it has. Single collections can be read-only on top of that.
- **Taking a part away** deletes what Scrinium has of it. For the mail, that includes addresses and signatures, so the form says so, and it is refused
  while a message from there is not sent yet. Nothing is deleted on the servers.

## The update to version 44

- Mail accounts keep their number, name and settings. The login to the calendar server becomes the account "Scrinium", with all its collections, so
  nothing has to be loaded again and shares stay.
- **It needs the secret key,** because secrets are sealed for the row they are in, and they move to `logins`. This is the first migration that goes on in Go
  (`internal/db/accounts.go`). Without the key, the update stops and changes nothing. Passwords that another key has sealed cannot be moved: the log says how many, and
  users enter them again.
- `scrinium export` and looking into a backup need no key, also not for a backup of an older version.
