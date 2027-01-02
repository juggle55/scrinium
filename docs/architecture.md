# Architecture

This document records the decisions behind Scrinium and why they were made.
Change it when a decision changes, and add a line to the decision log. How each part
works is on the pages under [Topics](#topics).

## Principles

1. **Small and boring.** One process, one SQLite file, standard library first.
   Every dependency must earn its place; a one-person project pays for each one
   in upgrades for years.
2. **The servers are the source of truth.** Mail lives on the IMAP servers,
   calendars and contacts live on their CalDAV and CardDAV servers, Radicale
   in the pod by default. Scrinium keeps caches it can
   throw away and rebuild, and never becomes the only copy of anyone's data.
   Drafts and unsent messages are the exception until they are sent.
3. **Standards over integrations.** IMAP, SMTP, CalDAV, CardDAV, OAuth2. No
   provider-specific APIs unless there is no standard way.

## Topics

How the parts work, each on a page of its own:

- [Mail: data model and sync](architecture/mail.md): what is stored of mail, the sync, previews, conversations, flags and folders
- [Writing and sending](architecture/writing.md): drafts, images, templates, the outbox, sending later, putting away, rules and holiday replies
- [Search](architecture/search.md): the index, the search on the mail servers, and in calendar and contacts
- [Calendar and contacts](architecture/calendar.md): the DAV client, the cache, changes, subscribed calendars, tasks, contacts, invitations, import and export
- [The interface and its themes](architecture/interface.md): what shows where, the building blocks and the themes
- [The installed app and its notifications](architecture/notifications.md): the service worker, Web Push, reminders and the number on the icon
- [Typed routes and queries](architecture/api.md): from the handler in Go to the call in the browser, and the queries of the database
- [Languages](architecture/languages.md): texts, plurals and what differs between languages
- [Encrypted mail](architecture/encryption.md): OpenPGP, where the keys are, reading and writing
- [Security](architecture/security.md): logins, passwords, codes from an app, remote images, unsubscribing and passkeys
- [Users, read-only connections and sharing](architecture/users.md): administrators, invitations, read-only connections and sharing
- [One account for mail, calendars and contacts](architecture/accounts.md): what an account is, its logins, finding a server and the built-in calendar server
- [Gmail and Outlook.com: mail only](architecture/providers.md): signing in at Google and Microsoft
- [Backup](architecture/backup.md): making and restoring backups
- [The database](database.md): every table, what can be thrown away, the rules, and changing the schema

## Shape of the system: one binary, two layers

Scrinium is a **modular monolith**: one Go binary, shipped as one container,
with a strict boundary between backend and frontend.

- **Backend (Go):** JSON API under `/api/v1/`, background workers (one IMAP
  sync worker per account, two for its calendars and contacts) as goroutines in the same
  process, live updates to the browser via server-sent events.
- **Frontend (React):** a single-page app built to static files and embedded
  with `go:embed`. It talks to the backend only through `/api/v1/`.

Why not separate backend and frontend deployments: for a self-hosted app with
one or a few users, two services only add work (two images, CORS and cookie
setup, versions that drift apart) and buy nothing. Because the API boundary is
strict, a separate frontend, a CLI or a mobile app can still be added later
without changing the backend.

No message queue, no separate worker service, no Redis: background work runs
in the same process and its state lives in SQLite.

### Packages

```
internal/access            who may read or change what, with shares
internal/accounts          accounts of each user: mail, calendars and contacts, and their logins
internal/auth              login, codes, passkeys, sessions, users and invitations
internal/backup            copies of the database: making, checking and restoring them
internal/calendar          calendars, events and tasks
internal/calendar/feeds    calendars from an address
internal/calendar/ics      reading and changing events and tasks: repetitions, time zones, invitations
internal/config            environment variables
internal/contacts          address books, contacts and groups
internal/contacts/vcard    reading, changing and merging vCards
internal/contain           keeps a panic from ending the program
internal/contentline       the lines that iCalendar and vCard consist of
internal/dav               CalDAV/CardDAV client
internal/davstore          sync, copy and writing for each account, shared by calendar and contacts
internal/db                SQLite connection, embedded migrations, helpers for transactions
internal/events            live updates for the browsers of a user
internal/invalid           the error for input that the user has to correct
internal/locale            the languages, from web/locales and the data directory
internal/mail/cache        folders, message envelopes and the search index in SQLite
internal/mail/connect      logging in to mail servers
internal/mail/find         whose mail server a domain has, by its name server
internal/mail/images       loading remote images
internal/mail/later        putting mail away, and reminding of what nobody has answered
internal/mail/managesieve  client for the scripts of a mail server
internal/mail/mime         parsing and building messages, cleaning HTML, checking senders
internal/mail/rich         formatted text that the user writes
internal/mail/pgp          keys for encrypted mail, encrypting and signing
internal/mail/rules        rules and holiday replies, as scripts on the mail server
internal/mail/send         drafts, outbox, sending over SMTP
internal/mail/sync         IMAP sync engine, opening and changing messages
internal/mail/templates    texts for messages
internal/mail/unsubscribe  ending newsletters
internal/oauth             signing in at mail providers
internal/pace              how often Scrinium can look at a server
internal/phrase            everything the server says to users, for translating it
internal/publicnet         connecting to addresses from strangers without exposing the network
internal/push              notifications on phones and computers (Web Push)
internal/quote             makes texts from other servers safe to show
internal/retry             when to try again after a failure
internal/search            reading search queries, asking the indexes
internal/secrets           encryption of stored passwords and tokens
internal/server            routes, API, serving the frontend, security headers
internal/shares            what users share, and the log of what others change
internal/transfer          import and export of events and contacts
internal/webauthn          checking passkeys
```

## Stack

| Layer | Choice | Notes |
|-------|--------|-------|
| Backend | Go 1.27+, `net/http` (routing patterns) | Static binary, `CGO_ENABLED=0` |
| Database | SQLite via `modernc.org/sqlite` (pure Go) | WAL mode; FTS5 for search |
| IMAP | `github.com/emersion/go-imap/v2` (`imapclient`) | **Pre-release (beta)**: pin an exact version, test every upgrade against Dovecot |
| MIME | `github.com/emersion/go-message` | Parsing and building messages; already a dependency of go-imap. Import `go-message/charset` for legacy charsets |
| OpenPGP | `github.com/ProtonMail/go-crypto` | Encrypted mail. Go's own package is frozen and knows no modern keys. It needs `cloudflare/circl`, and both are pure Go |
| MIME fallback | `github.com/jhillyerd/enmime` | Only if go-message fails on too much real-world mail: more tolerant, but more dependencies |
| SMTP | `github.com/emersion/go-smtp`, `go-sasl` | `net/smtp` is frozen. XOAUTH2 is a few lines on top of go-sasl |
| HTML sanitizing | `github.com/microcosm-cc/bluemonday` | Server side, before mail reaches the browser |
| HTML parsing | `golang.org/x/net/html` | Finds earlier messages; bluemonday uses it, too. `publicsuffix` from the same module helps to check senders |
| CalDAV/CardDAV client | Our own, on `net/http` and `encoding/xml` | A handful of request types; see the decision log for why not go-webdav |
| iCalendar | `github.com/emersion/go-ical` | Parsing; go-ical does not wrap long lines and only knows IANA time zones |
| vCard | Our own, sharing the text layer of the calendar (M5) | Changes single lines and keeps all others, see the decision log |
| Recurrence | `github.com/teambition/rrule-go` | Calculating recurring events when they are needed; comes with go-ical |
| Calendar/contacts server | Radicale (default), separate container | GPLv3, separate process, so no licensing impact |
| Second DAV server for tests | RustiCal | Rust, one binary, SQLite; AGPL-3.0, separate process. Still 0.x, so not the default yet |
| Frontend | React, Vite, TypeScript, Tailwind v4, TanStack Query | Built to static files, embedded with `go:embed` |
| Packaging | Distroless static image for amd64 and arm64, Podman Quadlet, Docker Compose | Without cgo, Go compiles for the other platform, so nothing is emulated |

## Pod layout (from M4)

```
                 reverse proxy (TLS)
                 ├── /                          → scrinium :8080
                 └── /.well-known/caldav,
                     /.well-known/carddav,
                     /radicale/                  → radicale   :5232   (phones, desktop apps)

  pod ┌──────────────────────────────────────────┐
      │ scrinium  ── localhost:5232 ──▶ radicale │
      │ volume: scrinium-data (SQLite)           │
      │ volume: radicale-data   (collections)      │
      └──────────────────────────────────────────┘
```

- Containers in a pod share `localhost`, so Scrinium reaches Radicale
  without exposing it.
- **With Docker Compose** (`deploy/compose.yaml`, M15) there is no pod. Both are in a network of their own, and Radicale is
  `radicale:5232`. Names of containers and volumes are the same as in the units, so that the commands in the docs are, too.
  `dev/compose-test.sh` tries it from nothing to the first mail, in CI with Docker, rootless Docker and Podman.
- Radicale uses htpasswd (bcrypt) authentication. Scrinium stores each
  user's Radicale credentials encrypted, like mail credentials. The address of
  this built-in server is configured by the administrator. Users can also add the
  calendars and contacts of other servers, as they add mail servers, see
  [accounts](architecture/accounts.md); a password goes only to the server
  it was entered for. Single sign-on
  through Radicale's reverse-proxy header authentication is worth evaluating
  later.
- The reverse proxy removes `/radicale` from the path and sends it as
  `X-Script-Name`, so that Radicale's answers contain the right addresses. See
  `docs/calendar.md`.
- Radicale does not start without a file with users. It is in its volume, and the
  first user is created before the first start.
- Two volumes to back up: `scrinium-data` and `radicale-data`, see [Backup](architecture/backup.md#backup-m13).

## Licensing notes

- Scrinium is MIT.
- **Radicale** is GPLv3. It runs as a separate process in its own container,
  so Scrinium's license is unaffected.
- **Kurrier** is MIT: its UI components may be copied, keeping its copyright
  notice in the copied files or in a NOTICE file.
- **Cypht** is LGPL-2.1: use it as a design reference only. Do not copy or
  port its code into this repository.
- **Inter** is under the SIL Open Font License 1.1. `web/src/fonts` has
  `InterVariable.woff2` unchanged from release 4.1 of `rsms/inter`, with its licence next to it. The
  licence is also in the font file itself, so it goes along in the binary. Whoever changes the
  file, for example to leave out scripts, has to keep the licence with it.
- **What is in the program** (Go, its packages, and those from npm that the browser gets) is under MIT, BSD or the
  licence of Inter. They want their texts to go along, so `make licenses` writes them into `web/public/licenses.txt` and their names into
  `web/src/licenses.json`, for the page "About Scrinium". Run it after changing a dependency; tests compare the list
  with what is used. It stops at a licence that it does not know, so that someone looks at it.

## Decision log

| Date | Decision | Why |
|------|----------|-----|
| 2026-12-21 | Go, not Rust | Code easy to review for one person; goroutines fit many long-lived IMAP connections; large standard library; fast builds |
| 2026-12-21 | One binary with API + embedded SPA | No benefit from separate deployments for self-hosting; strict API keeps the option open |
| 2026-12-21 | Radicale as calendar/contacts server | Mature and maintained; avoids owning DAV sync quirks with iOS/DAVx5; go-webdav's server side moves slowly |
| 2026-12-21 | go-message for MIME, enmime as fallback | Already pulled in by go-imap, fewer dependencies |
| 2026-12-21 | Full SQLite cache for calendar and contacts | Fast search, range queries and autocomplete; Radicale stays source of truth |
| 2026-12-21 | Test the DAV client against Radicale and RustiCal | Keeps Scrinium server-agnostic; RustiCal fits the one-binary/SQLite idea and may become the default once it reaches 1.0 |
| 2026-12-22 | Renamed from Poststelle to Scrinium | "Poststelle" only names mail; a *scrinium* held a Roman's letters and records, which fits mail, calendar and contacts. International and not taken by other software |
| 2026-12-23 | Trusted proxies are configured explicitly | Behind a proxy every client has the same address, so the per-address limiter needs `X-Forwarded-For`, which anyone can forge unless the sender is known |
| 2026-12-23 | Changing an account's server needs its password again | Otherwise anyone with access to an open session could send the stored password to a server of their own |
| 2026-12-23 | CONDSTORE without QRESYNC; deletions by comparing UIDs | go-imap has no QRESYNC, and patching it would mean maintaining a fork. The comparison only runs when message counts differ |
| 2026-12-23 | Two IMAP connections per account | IDLE blocks a connection, and new mail should arrive while older messages still load |
| 2026-12-23 | Images reach the message frame as `data:` URLs | Without `allow-same-origin` browsers block the frame's requests to Scrinium, and with it a mistake in the sanitizer would expose the app |
| 2026-12-23 | Multipart bodies are split by our own code | go-message stops at the first damaged part header and would hide the rest of the message; it still reads headers and decodes |
| 2026-12-23 | Drafts, attachments and unsent mail are stored in SQLite | They exist nowhere else, sending has to survive a restart, and one file stays enough for a backup |
| 2026-12-23 | A message whose delivery is unclear is not sent again automatically | SMTP cannot tell whether it arrived; a duplicate is worse than a question |
| 2026-12-23 | Our own fallback for servers without `MOVE` | go-imap's version marks and expunges messages even if copying them failed |
| 2026-12-23 | Message ids stay the same when moving and are never reused | Undo is a plain move back, and an outdated tab cannot delete the wrong message |
| 2026-12-23 | Message texts are searched by the IMAP servers, not in SQLite | Keeps the rule that bodies are never stored, and needs no full download; the price is that speed and results depend on the server |
| 2026-12-23 | The search index uses trigrams and is kept by triggers | Finds parts of words, for twice the space of an index of whole words; no code path can forget to update it |
| 2026-12-23 | Text searches send one command per word and combine the results with the cache | A single command misses messages with one word in the subject and another in the text, because servers match differently |
| 2026-12-23 | OAuth clients are configured with environment variables, not in the browser | There is no administrator role, and the client secret stays out of the database |
| 2026-12-23 | No `golang.org/x/oauth2` | The flow is two HTTP requests; what matters (when to renew, when to forget, whom to tell) would remain our own code |
| 2026-12-23 | An account is added even if Outlook.com does not open the mailbox yet | The fault comes and goes, so waiting for a good moment could take forever. The login for sending still has to work |
| 2026-12-23 | Our own DAV client instead of go-webdav | go-webdav 0.8.1 drops the original text of events, hides status codes such as 412 in an internal type, and reports an error after a successful `PUT` with a weak ETag. What we need is small, and M5 uses it, too |
| 2026-12-23 | Occurrences of repeating events are calculated, not stored | Fast enough, and saves a table, a daily job and a limit of two years |
| 2026-12-23 | Title and place of events are not stored a second time | Reading them from the raw text takes about 0.01 ms per event, and there is nothing that could get out of step. Search (M5) needs its own table anyway |
| 2026-12-23 | Hidden calendars are filtered in the browser | Showing them again takes no request, and the API stays simple |
| 2026-12-23 | Frontend tests run with Node's own test runner | No package needed. The few type declarations it lacks are in `web/src/calendar/node.d.ts` |
| 2026-12-23 | Calendar search comes with contacts in M5 | One search page for mail, events and contacts is designed once |
| 2026-12-23 | Events are changed line by line in the raw text | Writing them again with go-ical would lose the order and form of what other programs wrote, and it does not wrap long lines |
| 2026-12-23 | Undo of deleted events lives in memory | Two minutes do not justify a table, and the calendar server has no trash |
| 2026-12-23 | No go-vcard for contacts (M5) | Contacts are changed line by line in the raw text, like events. vCards have the same form of lines, so the existing text layer fits |
| 2026-12-23 | Photos of contacts that are only links are never loaded (M5) | They would tell their server when the user looks at someone |
| 2026-12-23 | Our own texts in TypeScript instead of a translation package | Two languages need no loading, no extraction tool and no message format: functions do plurals, and the compiler finds what is missing |
| 2026-12-23 | Calendar and contacts share login, sync and writing (`davstore`), but sync separately | The rules for tokens, ETags and conflicts are the same and hard to get right twice. One slow or broken part does not stop the other |
| 2026-12-23 | A change during the first load of a query loads it once more | TanStack Query joins the running request, whose answer may be older than the change (`web/src/reload.ts`) |
| 2026-12-24 | Contacts are sorted and filtered in the browser | It knows the order of each language, which SQLite does not, and answers at once |
| 2026-12-24 | Birthdays without a year in the form of Apple | Version 3.0 has none, and most programs that know them at all know this one |
| 2026-12-24 | Calendars and address books share their components in the browser | The list, the dialog, conflicts and unsaved input behave the same in both |
| 2026-12-24 | The index has a row for each changed occurrence, not one for each object | Otherwise a search could not tell which occurrence has the words |
| 2026-12-24 | Existing objects are indexed by a goroutine, not by the migration | Only Go can read iCalendar and vCard, and nobody has to wait for it at startup |
| 2026-12-24 | Everyday mail and invitations come before notifications and an installable app (M6) | Mail, calendar and contacts meet in an invitation, and that was the largest gap in daily use |
| 2026-12-24 | Sender addresses before invitations (M6) | An answer has to come from the address that was invited |
| 2026-12-24 | "Always load images" needs a sender confirmed by the mail server (M6) | Anyone can write any address into a message |
| 2026-12-24 | The address of an account is also a row in `senders`, kept by triggers | Everything that sends needs only one table, and no code can create an account without a sender |
| 2026-12-24 | Signatures are part of the draft, not added when sending | The user sees exactly what goes out, and can change it |
| 2026-12-24 | A `SENT-BY` counts only if it is in the stored event | Anyone can write it into a forged message |
| 2026-12-24 | Moving a series drops changed occurrences that the message does not repeat | RFC 5546, 4.4.7, says that they are lost, and a changed time from before may make no sense any more |
| 2026-12-24 | What participants know is stored in the event (`X-SCRINIUM-…`) | It has to survive a new copy, and another Scrinium with the same calendar needs it, too |
| 2026-12-24 | The server decides who has to be told, and asks | It compares with what everyone knows. The browser only knows what the user has just changed |
| 2026-12-24 | Events of others cannot be changed, but for what is private | Their organiser would overwrite it, and the others would never see it |
| 2026-12-24 | The user confirms the name of the mail server that checks senders | RFC 8601 wants it so, and the names of many servers have nothing in common with the provider |
| 2026-12-24 | Only the topmost `Authentication-Results` counts | Servers add theirs on top. Whether they remove forged ones below it is not certain |
| 2026-12-24 | Installable web app instead of apps for Android and iOS (M7) | One code base, no stores and no accounts with Apple or Google. Web Push works on both since iOS 16.4 |
| 2026-12-24 | Mail is not stored for reading offline (M7) | It would leave a copy on every device, and logging out has to leave nothing behind |
| 2026-12-24 | Reminders are off by default (M7) | The phone's calendar reads the same events and would remind a second time |
| 2026-12-24 | One time zone per user for reminders (M7) | With one per device, travelling would show the same reminder twice |
| 2026-12-24 | Conversations follow only what messages say about each other, not the subject (M8) | "Invoice" from two companies does not belong together |
| 2026-12-24 | In conversations, the frame of a message has our origin, but no scripts (M8) | Its height cannot be measured otherwise, and each message would have a scroll bar of its own |
| 2026-12-24 | Plain text stays the default for writing, and the server makes HTML and text from a draft (M8) | It works everywhere, and the browser does not have to be trusted |
| 2026-12-24 | "This and all following" splits the series: the new one is stored before the old one is shortened (M8) | Many programs ignore `RANGE=THISANDFUTURE`. If the second step fails, events are there twice instead of gone |
| 2026-12-24 | An import never sends mail and never overwrites without asking (M9) | A file can have hundreds of events with participants, and old versions of what exists already |
| 2026-12-24 | Drafts stay in SQLite, the mail server gets a copy (M9) | Writing has to work while the server does not answer. In doubt, there are two versions instead of none |
| 2026-12-24 | A version from another program becomes a draft of its own, and ours is hidden (M9) | Overwriting ours would lose what someone types in a window that is still open |
| 2026-12-24 | No header of our own in copies of drafts (M9) | Programs that keep unknown headers would make their version look like ours. UID and checksum are enough |
| 2026-12-24 | Scheduled messages are not sent by themselves more than a day late (M9) | "Good morning" the next evening helps nobody. Everything else is still tried without an end |
| 2026-12-24 | Passkeys come in addition to the password (M9) | Losing a device must not lock anyone out, and there is no administrator page to help |
| 2026-12-24 | Passkeys without a package and without attestation (M9) | Browsers give out the key in the ordinary form, so about 250 lines and the standard library are enough. Which device a passkey is on does not matter |
| 2026-12-24 | A passkey whose counter goes backwards still logs in (M9) | Most passkeys do not count at all, and a counter can be wrong without a copy. The user is told and decides |
| 2026-12-24 | `SCRINIUM_PUBLIC_URL` can be set without an OAuth provider (M9) | Passkeys belong to the address |
| 2026-12-24 | Imports use one standard request for each object (M9) | Radicale would take a whole calendar at once, but that replaces it and is not CalDAV. The price is time: minutes for thousands of events |
| 2026-12-24 | Groundwork without new screens (M10), then a new interface (M11), then sharing (M12) | Languages, access checks, users and read-only connections do not depend on how it looks. The screens of M11 and M12 are built once, on the new interface |
| 2026-12-24 | One JSON file per language, read by the browser and the server, and nothing of a language in the code (M10) | Contributors can translate without TypeScript, a new language needs no code, and the server has no German of its own any more. Replaces the TypeScript texts; still no translation package |
| 2026-12-24 | Language files also from the data directory (M10) | Whoever runs Scrinium can add or correct a language without building it. The browser therefore gets languages from the server |
| 2026-12-24 | Recognising uses the lists of all languages (M10) | A German mailbox has to be understood whatever language the user reads |
| 2026-12-24 | Our own parser for a small part of ICU MessageFormat (M10) | Placeholders, plurals and selections are all that is needed; packages for all of ICU are many times larger. Plural rules come from `Intl` and from `golang.org/x/text`, which is a dependency already |
| 2026-12-24 | Themes are CSS files of tokens; components have no colours (M11) | A new theme needs no code, and dark mode is decided in one place |
| 2026-12-24 | Administrators in the browser, without access to the data of others (M11) | A family should not need a terminal to add someone. An administrator who could read everyone's mail would have to be trusted by everyone |
| 2026-12-24 | Read-only is a choice of the user, on top of what the server allows (M10) | Some accounts should only be watched, for example an old one or someone else's calendar |
| 2026-12-24 | Shares are enforced by Scrinium, not by the calendar server (M12) | Works with every mail and calendar server. The price: phones that sync with Radicale do not see shared calendars and address books |
| 2026-12-24 | Write permission does not include sending as the owner (M12) | Sending in someone's name needs more trust than sorting their mail; it can become a permission of its own |
| 2026-12-24 | All access checks in `internal/access`, before shares exist (M10) | With shares, `WHERE user_id = ?` in each query is no longer the whole rule, and one forgotten query would show someone else's mail. Moved first, with no change in behaviour, the existing tests prove it |
| 2026-12-24 | (Replaced on 2026-12-27, see below.) The menu as in Hylki: accounts in a narrow bar, the folders of all accounts together beside it (M11) | The unified inbox comes first, and one click shows a single account. Calendar, contacts and settings sit at the foot of the bar; on phones the parts move to a bar at the bottom and the folders into a drawer |
| 2026-12-24 | The colours of the icon for the interface, with a colour for each part and each kind of folder (M11) | The app and its icon look like one thing, and folders are found by colour as well as by name. Light and dark were designed together |
| 2026-12-24 | Routes in one typed table, the browser's client generated from it (M10) | A wrong path, parameter or answer type no longer compiles. It is the same idea as `make types`, needs no package, and the test of all routes in task 33 is built on it. OpenAPI was considered: it would move the truth into a YAML file and add a package; it can be generated from the table later |
| 2026-12-24 | The types of a route are in the signature of its handler, and mistakes in its path stop the start (M10) | Reflection reads them once, so there is no second list and no code generator for Go. The compiler cannot check a path, but nothing with a wrong one ever runs |
| 2026-12-24 | Raw routes take their parameters like all others (M10) | A typo in `PathValue` gives an empty string there, too. What they answer stays their own business |
| 2026-12-24 | SQL checked by sqlc, if it can read our schema (M10) | Columns, parameters and `Scan` cannot drift apart, and the SQL stays SQL. The generated code needs only `database/sql`. sqlc's support for SQLite is its weakest, so task 34 tries one package first and stops if it fails. Jet was considered: a builder in Go is harder to read and review, and a package at runtime |
| 2026-12-24 | sqlc was taken: it reads all migrations, with FTS5, triggers and views (M10) | 251 queries are generated and 13 stay written by hand: 8 are put together at runtime, 5 belong to the migrations. The bytecode of old and new queries was compared, and where it differs, their results. sqlc is run with `go run` and a fixed version, because the `tool` directive would add its modules to `go.mod` |
| 2026-12-24 | One package of queries for each package that uses them, not one for all (M10) | Who may touch which table stays visible, names need no prefix, and a query is next to its code |
| 2026-12-24 | Lists of ids stay JSON arrays in queries (M10) | `sqlc.slice` makes one parameter of each value, and SQLite allows 32,766. An empty list would become `NULL`, with which `NOT IN` finds nothing |
| 2026-12-25 | The path decides that a route is for administrators, not its entry in the table (M10) | A new route is safe before anyone thinks about it |
| 2026-12-25 | Administrators confirm with the password or a passkey, like for passkeys (M10) | One rule for everything that lets someone in for good. A passkey proves more than a password |
| 2026-12-25 | Only administrators who can log in count as the last one (M10) | One who is locked, or has not used their invitation, cannot help anyone |
| 2026-12-25 | A locked user keeps everything, and their mail is still synced (M10) | Locking is about who gets in. It can be taken back at any time, and nothing is missing then |
| 2026-12-25 | Ids of users are never used again, with a trigger and `settings` (M10) | `AUTOINCREMENT` would need a new table, and dropping the old one would delete everything that refers to it |
| 2026-12-25 | Being read-only is checked by `internal/access` and again right before each change on a server (M10) | Copies of drafts, the outbox and imports run in the background and never ask `access`, and a switch can change between the question and the request |
| 2026-12-25 | Settings and contents are kinds of their own in `internal/access` (M10) | The owner of a read-only calendar may change the switch, but nothing in it. One more level would not do: here the settings allow more than the contents, and with a share it is the other way round |
| 2026-12-25 | A message that the server counts as read cannot be marked as unread in a read-only account (M10) | The table only knows what was read here. A second state would hide what other programs do in the mailbox |
| 2026-12-25 | Messages in the outbox do not keep an account from becoming read-only, but they wait for the user afterwards (M10) | Someone who turns it on wants it to count now. Sending something weeks later, when it is turned off again, would be a surprise |
| 2026-12-25 | One generated column for what the server and the user say about a collection (M10) | No query can forget one of the two |
| 2026-12-25 | Borders of fields and buttons are as faint as in the designs, in the theme Scrinium only (M11) | They have about 1.5:1, less than the 3:1 of WCAG 2.2, and look calmer. The owner has compared both and chosen this. Neutral keeps 3:1 and Contrast 4.5:1, for poor sight and bright light |
| 2026-12-25 | The whole Inter file instead of one cut down to Latin (M11) | 350 KB, loaded once. It is the released file, checked by whoever compares it, and names in Greek and Cyrillic have the same letters as the rest. Cutting would need a tool for fonts in the build |
| 2026-12-25 | The page for being offline has the colours in it instead of `theme.js` (M11) | Without a connection, a script may not load either |
| 2026-12-25 | Shades for accounts are calculated in TypeScript, not with CSS (M11) | Relative colours in CSS cannot promise a contrast. The tests check the same code that runs |
| 2026-12-25 | One route for all views across accounts, with the kind as a parameter (M11) | The unified inbox was the first of seven. Its own route is gone, nothing used it any more |
| 2026-12-25 | The account in the rail follows from the address, and is not stored (M11) | A reload, the back button and a link show the same. A stored choice could contradict the page |
| 2026-12-25 | The drawer is an entry in the history (M11) | Phones close things with the back gesture. Otherwise it would leave the page and keep the drawer open |
| 2026-12-25 | Pages are tested in an installed Chrome, without a package (M11) | What shows where, the keyboard and the size of targets can only be seen in a browser. Playwright would be a large dependency for that; what is needed of the protocol takes 200 lines |
| 2026-12-25 | No preview for messages that were never opened (M11) | Loading the start of every text would be a second first sync. The plan can still decide otherwise |
| 2026-12-25 | Previews also for messages that were never opened, but only for new ones, the newest of each folder and those in a list (M11) | Replaces the line above. New mail is what the preview is for. A few kilobytes for each, over a connection that is there anyway, and the rest of a large mailbox is only read when someone looks at it |
| 2026-12-25 | A finger that starts at the edge of a phone never moves the calendar (M11) | Phones go back from there. In between, the calendar keeps the browser from going back as well, which some do from anywhere: one movement would count twice |
| 2026-12-25 | Today's events next to the mail open in the calendar like those of the search (M11) | One step back leads to the message, whether with the button of the browser or by closing the event |
| 2026-12-25 | The days of the small month are smaller than 44 px (M11) | Seven of them share 248 px. They are above the 24 px of WCAG 2.2, and arrow keys, the arrows of the view and the list lead to the same days |
| 2026-12-25 | The latest messages with a contact compare whole addresses, after the index has found candidates (M11) | The index knows only parts of words. A table with the people of every message would answer faster, but would grow with all mail, and the slowest case takes 0.1 s |
| 2026-12-25 | A message from a contact opens in its folder, and closing it leads back to the contact (M11) | Everything that can be done with a message is there. The way back is in the history, as for contacts from the search |
| 2026-12-25 | The forms in the settings ask before they are left, instead of offering their input afterwards (M11) | They have passwords, which should not wait in memory for someone to come back. The forms for events and contacts stay as they are |
| 2026-12-25 | Entries of the history have numbers (M11) | After the back button, a page has to be shown again, and the browser does not say in which direction someone went. The Navigation API would know, but older phones do not have it |
| 2026-12-25 | `/settings` stays the address of the first area on a computer, instead of leading to it (M11) | A window can become narrower, and then it is the list. Notifications that are on a device keep this address |
| 2026-12-25 | The order of the contacts is two chips instead of a select (M11) | They look like the filters of the mail in the same place, and take one click |
| 2026-12-25 | Leaving the form for writing waits until the text is stored, instead of storing it afterwards (M11) | Only then can the form stay if it does not work. With a server that answers, nobody notices. The router can hold a page already |
| 2026-12-25 | What could not be stored is kept in `sessionStorage`, not in `localStorage` (M11) | It outlives a reload and a tab that a phone has thrown away, but not the window. Text of messages should not stay on a device that others use |
| 2026-12-25 | The form stays next to the calendar in the place of an event (M11) | Whoever takes a message back there often writes about a date. It is a little wider than an event, for its bar |
| 2026-12-25 | The list of users is loaded again every half a minute instead of being announced (M11) | Few people look at it, rarely, and the command line is another process that could not announce anything |
| 2026-12-25 | The token of an invitation stays in the address until it was used (M11) | Without it, a reload would need the message with the link again. Afterwards it opens nothing any more, and is taken out of the history all the same |
| 2026-12-25 | An invitation for someone else asks to log out first, instead of replacing the session (M11) | Other windows of the browser would go on as another user, and store drafts there |
| 2026-12-25 | Handlers refuse what others share unless they call `mayShared` (M12) | A forgotten handler then shows too little instead of someone else's mail. The tables of tests say for every route what it does |
| 2026-12-25 | What shares must not show is refused with the first of the three tasks, not with the pages (M12) | The routes are open as soon as there are shares, whatever the pages offer |
| 2026-12-25 | Private events do not exist for others until there is a page that shows them as busy (M12) | A title that was shown once cannot be taken back |
| 2026-12-25 | Shared accounts are not in the list of accounts (M12) | Every place that offers addresses or settings would have to leave them out, and a forgotten one would offer to write as someone else |
| 2026-12-25 | Taking back a move out of a shared folder is only in memory, for ten minutes (M12) | It is for the notice that has just come. The owner has the message in their trash and can always bring it back |
| 2026-12-25 | Hidden shared calendars stay in the column, unlike hidden mail (M12) | A calendar is turned on and off all the time, as one's own. Otherwise the way back would lead through the settings |
| 2026-12-25 | Hidden address books of others are not suggested, unlike one's own (M12) | Whoever hides what someone else shares does not want to meet it while writing |
| 2026-12-25 | Private events of others cannot be opened (M12) | There is nothing to see but the time, which the calendar shows already |
| 2026-12-26 | Backups are made by Scrinium itself, with `VACUUM INTO` (M13) | It works while Scrinium runs, needs no other tool in the container, and gives one file that can be checked |
| 2026-12-26 | Keeping order comes before new kinds of things, such as tasks (M13) | A good backup makes everything after it safer, and folders and newsletters concern everybody every day |
| 2026-12-26 | Users who were locked or deleted since a backup come back locked (M13) | Otherwise a restore would let someone in again who was put out for a reason. Unlocking takes one click |
| 2026-12-26 | Backups cannot be downloaded in the browser (M13) | An open session of an administrator would be enough to take everything of everybody |
| 2026-12-26 | On Gmail, deleting a folder leaves its messages alone (M13) | Moving them to the trash first, as elsewhere, would delete them from "All Mail" and all other labels |
| 2026-12-26 | The browser asks for one part after another when a folder is emptied or deleted (M13) | It needs no queue, shows how far it is, and whoever closes the page has stopped it |
| 2026-12-26 | Only the owner manages and empties folders (M13) | A share is about messages. What others delete goes to the owner's trash, and nobody else should be able to empty that at once |
| 2026-12-26 | What a DKIM signature covers is read from the message, not checked again (M13) | Checking it would need a new dependency and the DNS. If several signatures of a domain differ, there is no one click, so the result errs on the safe side |
| 2026-12-26 | A mail for unsubscribing counts once it was sent, and a page only as opened (M13) | Otherwise the message would say something that nobody knows |
| 2026-12-26 | Images are lines of their own, in three sizes (M13) | It fits into the flat structure, looks the same in every mail program, and works with a keyboard |
| 2026-12-26 | Images are made smaller in the browser, not on the server (M13) | Go's standard library neither reads WebP nor turns photos the right way round, and the place where a photo was taken stays on the device, unless someone attaches the original |
| 2026-12-26 | Tasks, putting mail away and rules live on the calendar and mail servers, and Scrinium only stores what they cannot (M14) | Phones and other programs have the same, and nothing is lost if Scrinium is |
| 2026-12-26 | A repeating task moves to its next date when it is done, and its finished dates are not kept (M14) | All programs understand what is stored then. The drawback is that they do not show among what is done |
| 2026-12-26 | Rules never forward mail to other addresses (M14) | Whoever gets into Scrinium for a minute could otherwise read all mail from then on |
| 2026-12-27 | The image `latest` is the last release, and `edge` is `main` | Both wrote to `latest` before, so updating by itself could install unfinished work, or go back to an older version after the database was updated |
| 2026-12-27 | The first user can be created in the browser, with a code that is only in the log | Needs no command in the container. A page without a code, or one that is open for some minutes after the start, would let a stranger be faster. The drawback is a secret in the log, which is worth nothing once there is a user |
| 2026-12-27 | One page per topic in `docs/architecture/`, and this one for the overview and the decisions | One page of 2,100 lines was more than anyone reads before a change |
| 2026-12-27 | The width of the list is remembered by the device and not by the server | A laptop and a large screen need different ones |
| 2026-12-27 | One account for mail, calendars and contacts; the built-in calendar server is an account of its own (M15) | The columns of calendar, tasks and contacts group by account as mail does, with the same names and colours, and many providers offer all of it with one login. A rebuild of the tables, packages and API right after task 59, not columns added to the mail account. Considered: calendar connections of their own (a second list of the same providers), and one calendar server per user as before (nothing to group) |
| 2026-12-27 | Users may add the calendars and contacts of any server, as they may add any mail server (M15) | The same trust as for mail, and the same rule: a password goes only to the server it was entered for. Before, only the server of the administrator was allowed, which left out the calendars at the mail provider |
| 2026-12-27 | The menu of the mix replaces the menu as in Hylki: the parts in the rail, all accounts and then each account in the column, with round buttons (M16) | Hylki's rail serves only mail, so calendar, tasks and contacts sat at its foot without a column of their own grouped like the mail. With the parts in the rail every part gets the same column. The unified folders still come first; refresh stays in the rail. The buttons in the list are 20 px, so that a row stays quiet |
| 2026-12-27 | A new icon: a cabinet with three compartments, mail on top, in the colours and line icons of the app; the capsa moves to the page about Scrinium (M16) | The capsa was beautiful when large and could not be read at 16 px. Large compartments hold at every size; below 48 px the signs go and the colours stay. Showing the capsa next to the login would make people wonder whether they are in the right place, so it only tells where the name comes from |
| 2026-12-27 | Dragging is an addition, never the only way: the move dialog gets the key `v` (M17) | Dragging needs a pointer and a steady hand; the keyboard and screen readers need another way to the same |
| 2026-12-27 | Shortcuts of one's own: single keys only, stored as what differs from the default (M17) | Keys with Ctrl, Alt or Meta and sequences collide with browsers and systems. Storing only the differences lets new commands arrive with their default |
| 2026-12-27 | Each user chooses how often Scrinium looks, above a floor the administrator sets (M17) | A small server or a slow provider needs fewer requests, an impatient user more; the floor keeps one user from loading a server that others share |
| 2026-12-28 | All pending migrations run in one transaction, with foreign keys off and checked at the end (M15) | A failed update leaves a database that the version before can still open. With foreign keys on, building a table anew deletes everything that refers to it |
| 2026-12-28 | An older Scrinium refuses a database from a newer one (M15) | It would write into tables that it does not understand. A backup from before the update is the way back |
| 2026-12-28 | Values from a list are checked by the database (M15) | A state that does not exist would hide a message or a draft without an error. Languages and themes stay free, because they change without a migration |
| 2026-12-28 | No statistics for SQLite; the order of joins is written down where it matters (M15) | Its plans are then the same for everyone and can be tested. SQLite would otherwise read the calendars and contacts of all users to sort those of one |
| 2026-12-28 | The database is made smaller only when Scrinium starts, and only if half of it is empty (M15) | It takes exclusive use of the file. SQLite fills empty space again, so it is seldom worth it |
| 2026-12-28 | Secrets move to a table of their own, `logins`, and the update needs the key (M15) | Mail and calendars can share a login, and changing the password in one place is enough. Secrets are sealed for their row, so they cannot move without being opened. Stopping without a key loses nothing; going on would lose every password |
| 2026-12-28 | An account has two addresses for calendars and contacts, and a collection has its user next to its account (M15) | Some providers have a server for each. The user in the collection saves reading those of everyone, and a foreign key over both keeps them right |
| 2026-12-28 | A login goes to another host only after the user has allowed that host by name (M15) | Some large providers keep the data on another host than the one that is known. Following by itself would hand the password to whoever can change an answer |
| 2026-12-28 | Moving, merging and groups stay within one account (M15) | Members of a group are named by a number that only one server knows, and moving between servers can lose what the other does not store |
| 2026-12-28 | With Compose, the file with the key is readable, but in a folder that only its owner can open (M15) | Compose passes on the rights of the file as they are, and Scrinium runs as a user of its own, 65532. Giving the file to that user needs root, and another number with rootless Docker. The folder works for all of them |
| 2026-12-28 | Scrinium reads `.env` itself, instead of `compose.yaml` naming each setting (M15) | Every setting can be there without a change to the file, and podman-compose does not fill in a setting that has the name of its variable |
| 2026-12-28 | Mail only, and Caddy, are files that add to `compose.yaml` (M15) | Nothing is there twice. A profile would have to be asked for with every command, or Radicale would not be the default |
| 2026-12-28 | The test servers start with a script, `dev/services.sh`, not from Kubernetes YAML (M15) | Docker cannot read that, and the script is the same for Podman, Docker and CI |
| 2026-12-28 | The licences of all packages go along in the program (M16) | MIT and BSD ask for their notices in every copy, and a list by hand would be out of date with the next update |
| 2026-12-28 | The icons for accounts are a fixed list, checked by the database, and no pictures of one's own (M16) | Sixteen drawings in the style of the others can be told apart at 20 px and fit every colour. Another one needs a migration, but they rarely change |
| 2026-12-29 | Dragging uses what browsers have for it, not the events of the pointer (M17) | The picture at the pointer, the sign for "not here" and Escape come from the system. It does not start with a finger, which scrolls the list |
| 2026-12-29 | How often Scrinium looks does not count for the inbox, unless someone chooses 15 minutes or more and the server has no IDLE (M17) | New mail should not wait because someone wants to spare the server the other folders. And the look every five minutes is what finds a dead connection |
| 2026-12-29 | The floor is one of the choices, and what was chosen below it stays stored (M17) | Then there is always something to choose, and lowering the floor again gives everyone back what they had |
| 2026-12-29 | No shortcuts of one's own after all (M17) | Dropped before anything of it was built. The keys are the same for everyone, and the overview (`?`) shows them |
| 2026-12-30 | The icon is an envelope with three strips now, and the capsa is gone from the page about Scrinium | One shape instead of three boxes with signs, the same at every size. The capsa has the same blue square and was twice as large, so the page seemed to have two icons. The sentence says where the name comes from |
| 2026-12-30 | A finger drags messages and contacts after holding them, with events of our own | People asked for it on phones, where the folders are in a drawer. It tells the rows the same as browsers do with a mouse, so what is taken where is decided in one place. Replaces that a finger drags nothing (M17) |
| 2026-12-30 | Swiping a message shows actions, and only a long way does one at once | As in other mail programs. Everything that leaves the list can be undone, or asks first |
| 2026-12-30 | The order of the accounts is a number of each account, and also decides where new mail comes from | One order everywhere, on every device. A setting of its own for the sender would be a second list that means nearly the same |
| 2026-12-30 | Personal Microsoft accounts sign in with a code, if there is no client secret | It needs no https address and no secret that expires, which kept people with a small server at home away. Work accounts keep the redirect, because Microsoft advises companies to block codes. Scrinium brings no client ID of its own: whoever registers it answers for all who use it |
| 2026-12-30 | Accounts can have a picture of one's own after all, made into a small PNG by the browser | People want to tell accounts by the logos that they know. The server neither stores nor serves an SVG, so it needs nothing to clean one. Replaces "no pictures of one's own" of 2026-12-28; the sixteen icons stay |
| 2026-12-30 | For mail providers, icons of our own in the same list, and no logos | The logos are trademarks, also in sets of icons with a free licence. Whoever wants one uploads it to their own server |
| 2026-12-30 | On phones and tablets, wide mail is made to fit by changing its widths in the frame, and the server keeps no style sheets | What newsletters say about phones is in style sheets, which could load or cover things and would need a parser of their own. Changing widths after the browser has drawn them also helps mail that says nothing about phones |
| 2026-12-30 | Tags are IMAP keywords, made as Thunderbird does it, and only names and colours are in Scrinium | They survive a new installation and show in other programs. Considered: a table of messages and tags (works on every server, but only here, and is lost when a message is moved elsewhere). Where a server keeps no keywords, there are no tags |
| 2026-12-30 | The form for accounts knows providers by a list of our own and by the name server, and asks no service such as that of Thunderbird | The domain of someone is nobody else's business, and the name server is asked anyway once mail is loaded. A list of all providers would be out of date without it, ours only has those with something to explain |
| 2026-12-31 | The second factor is a code from an app (TOTP), which each user turns on for themselves | It works at every address, also without https, and with every app. Passkeys stay the better way, and need no code because the device asks for a finger, a face or a PIN. Mail would arrive inside Scrinium, and text messages need a service |
| 2026-12-31 | No browser is trusted after a code, and administrators cannot demand the second factor | A login lasts until 30 days without use, so the code is asked for rarely. A trusted browser would be one more thing that gives access. Demanding it would lock people out who have no app |
| 2026-12-31 | Wrong codes have a limit of their own, and recovery codes count only for the address | There are only a million codes, so waiting has to take longer than after wrong passwords. Whoever knows the password must not be able to keep the user out |
| 2026-12-31 | QR codes are drawn by about 200 lines of our own in the browser | One picture is not worth a dependency, and the key goes nowhere else |
| 2026-12-31 | Encrypted mail with OpenPGP, not S/MIME | Everyone can make a key, without an authority that has to give out a certificate for each address. GnuPG and Thunderbird know it |
| 2026-12-31 | The private key is on the server, behind a passphrase that is entered once for each login | Messages are parsed, sanitized and built there. In the browser it would need a second mail reader and a large library, from a server that could change both. It protects from the provider and from a stolen backup, not from whoever runs the server, and the settings say so |
| 2026-12-31 | Keys are asked for at the domain of an address, and not at key servers | Nobody else should learn who writes to whom, and anyone can put a key with any name on a key server |
| 2026-12-31 | The subject is not encrypted | Few programs besides Thunderbird read it, and lists would show dots, also those of Scrinium. The form says that it can be read |
| 2026-12-31 | The frontend and the languages are compressed, answers of the API never (M20) | It is 1.6 MB the first time, and 0.7 MB compressed. In a compressed answer, the text of a mail could give away a secret next to it by the size of the whole (BREACH). The copies are made once by the build, so it costs no time and no package |
| 2026-12-31 | Calendar, contacts, tasks, settings and the form for writing are files of their own, loaded after the inbox (M20) | It saves another 60 KB before the inbox shows. That is little next to compressing, so there are only these five. The price is that a file can be gone after an update, and there is a page that says so |
| 2026-12-31 | Known holes in packages are looked for in a workflow of its own, and there is no Dependabot (M20) | A hole that nobody can close yet must not stop a release. Each pull request of Dependabot would need `make licenses` by hand |
| 2026-12-31 | Lists have their full length, and load what is on the screen by marks from the server (M20) | The scroll bar jumped away from the mouse whenever a page was added. Considered: pages by number, which move with every new message, and loading everything up to a place, which takes hundreds of requests in the middle of a large folder. Marks are cursors, so they stay right |
| 2027-01-01 | What the server announces is loaded once, and kept until the next announcement. The server counts them for each user, and says the count with each answer | A page loaded the same several times, and everything again whenever it connected or someone came back to it. With the count, it knows whether it has missed something. Considered: keeping everything for some seconds, which only guesses, connecting before loading, which leaves a gap, and repeating events, which the server would have to store |
| 2027-01-01 | A folder is recognised by its messages, and in doubt its shares end (M20) | A folder that was deleted and made again with the same name passed on its shares, and others saw what nobody had shared. One that was renamed elsewhere lost them without a word. Considered: trusting `uidvalidity` (some servers repeat it), the identifier of RFC 8474 (neither Dovecot nor GreenMail offered it), and only telling the owner, which is simpler and in [To reconsider](reconsider.md) |
| 2027-01-01 | Every time in the database is in Unix milliseconds, with types of its own in Go (M20) | There were texts with and without milliseconds, and seconds, and a rule not to compare them. Now the compiler refuses it. Considered: texts everywhere, which are larger and take a function of SQLite for each calculation. The API still has ISO texts, and cursors of lists, so that an open page survives the update |
| 2027-01-02 | The demo is Scrinium without a server: the made-up API of the tests answers in the browser | Nobody can send spam with it or see what others do, it needs no mail server and no care, and any host of static pages will do. Considered: a real Scrinium with test servers, which would have to be cleaned up and watched |
| 2027-01-02 | A table is divided where its parts are written by other code at other times, and not because it is long (M20) | Each setting was another column next to the password, and the sync of drafts wrote to the table with the only copy of the text. Triggers add the new rows, so none can be missing. Considered: a table of names and values for settings, which has no types and no checks, and dividing `mail_settings` and `outbox`, too, which gains nothing |
