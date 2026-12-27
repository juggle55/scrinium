# Scrinium

**All your mail, calendars and contacts in one small self-hosted app.**

A *scrinium* was the case in which Romans kept their letters and documents;
the imperial chancery's offices for correspondence and records were called
*scrinia*. Scrinium connects to the mail accounts you already have
(IMAP/SMTP, later Gmail and Outlook via OAuth) and shows them in one unified
inbox, with a modern web interface. It runs as a single program with a single
SQLite file, with [Radicale](https://radicale.org/) next to it for calendars and
contacts, and is built for one person, a family or a few friends self-hosting on a
small server.

> **Status: early (milestone M14).** Mail works: several accounts, a unified
> inbox, reading, writing, sending, flags, moving, archiving and deleting.
> Search finds subjects and people at once, and message texts through the mail
> servers. Google and Microsoft accounts can sign in without a password. The
> calendar shows, creates and changes events. Contacts can be
> seen and changed, and are suggested while writing. One search finds messages,
> events and contacts. Invitations can be sent and answered. You can write from several
> addresses, each with a name and a signature. Drafts are on the mail server, too, and
> messages can be sent later or taken back for a few seconds. You can log in with a passkey.
> Accounts, calendars and address books can be connected read-only. Administrators add and invite
> others in the settings. Mail folders and accounts, calendars and address books
> can be shared with other users of the same Scrinium. Backups are made while it runs, mail folders
> can be managed, and newsletters ended. Messages can have images in the text, and templates save typing.
> Events can be moved with the mouse, and the calendar shows birthdays and calendars from an address.
> Lists of tasks are on the calendar server, too. Mail can be put away until later, and Scrinium can remind you if nobody answers.
> Your mail server can sort new mail by rules and answer it while you are away, also when Scrinium is off (not at Gmail and Outlook.com).
> Contacts can have photos and groups to write to, and duplicates become one.
> See [CHANGELOG.md](CHANGELOG.md).

## Goals

- **Unified inbox** across many accounts, without copying your mail: the IMAP
  servers stay the source of truth, Scrinium caches only what it needs to
  list, sort and search.
- **Small footprint:** one static Go binary, one SQLite file, no Postgres, no
  Redis, no object storage. Tens of MB of RAM.
- **Easy to run:** Podman Quadlet units for one pod: Scrinium, and Radicale for
  calendars and contacts. Backups are made while it runs. For mail only, one container is enough.
- **Calendar and contacts,** stored in Radicale
  running next to Scrinium in the same pod. Phones sync with Radicale
  directly over CalDAV/CardDAV; Scrinium gives you the web interface and
  fast search.
- **Share what you want to:** a mail folder, an account, a calendar or
  an address book, with other users of the same Scrinium, to read or to write.
- **In your language** (from M10): one file per language that anyone can
  translate, also without building Scrinium, see [docs/translating.md](docs/translating.md). **And in your colours:**
  three themes, each light and dark, one of them for poor sight.

Non-goals: being a mail *server*, help-desk features such as assigning messages
or tickets, AI features.

## Roadmap

| Milestone | Scope |
|-----------|-------|
| **M0** ✅ | Skeleton: Go server, SQLite + migrations, embedded React UI, container, Quadlet, CI |
| **M1** ✅ | Login; IMAP accounts: folders, message list, reading, writing, sending, flags, moving, archiving, deleting, undo, keyboard shortcuts |
| **M2** ✅ | Search: subject, people and preview while typing, message texts through the mail servers |
| **M3** ✅ | Sign in with Google and Microsoft: OAuth (XOAUTH2) for Gmail, Outlook.com and Microsoft 365 |
| **M4** ✅ | Calendar: Radicale in the pod, CalDAV client with SQLite cache, month, week, day and list, editing events |
| **M5** ✅ | Contacts: CardDAV client with SQLite cache, suggestions while writing, contacts pages and editing; one search for mail, events and contacts |
| **M6** ✅ | Everyday mail: several sender addresses with names and signatures, answering invitations and inviting others, folded quotations, images from trusted senders, printing |
| **M7** ✅ | On the phone: installable app, notifications for new mail and invitations, reminders for events |
| **M8** ✅ | Daily use: conversations, formatted mail, changing a series from one event on |
| **M9** ✅ | Settling in: import and export, drafts on the mail server, sending later, passkeys and a list of devices |
| **M10** ✅ | Groundwork: one file per language, typed routes and SQL, access checks in one place, administrators and invitations on the server, connecting accounts, calendars and address books read-only |
| **M11** ✅ | A new interface: accounts in a narrow bar, folders of all accounts together, themes with light and dark mode, users and invitations in the settings |
| **M12** ✅ | Sharing: mail folders and accounts, calendars and address books, to read or to write |
| **M13** ✅ | Keeping order: backup and restore, managing mail folders, unsubscribing from newsletters, images and templates while writing, moving events, birthdays and calendars by address |
| **M14** ✅ | Less to do by hand: tasks, putting mail away until later, rules and holiday replies on the mail server, groups and photos of contacts, and fewer clicks |
| **M15** | Tidying up: the code, the data structures and the database looked at afresh, running it with Docker, and a new README |

## Quick start (development)

Requirements: Go 1.27+, Node 24+, Podman (for the test servers and image).

```sh
make deps        # first time: go mod tidy + npm ci
make services-up # start throwaway test servers: GreenMail and Dovecot (mail, rules), Radicale and RustiCal (calendars, contacts)
make rustical-user  # once: create the RustiCal user "dev" and print an app token for the tests
make seed        # put a few test messages into alice@example.test

make dev-api     # terminal 1: Go server on http://localhost:8080
make dev-web     # terminal 2: Vite with hot reload on http://localhost:5173
```

The first time, create your login there, with the setup code that terminal 1 shows.

Then add the GreenMail account in the settings, under "Mail accounts": `alice@example.test` as address
and user name, any password, server `localhost`, IMAP port 3143, SMTP port
3025, encryption "None". Run `make seed` again to see mail arrive live.

For calendar and contacts, `make dev-api` uses Radicale at `localhost:5232`: log in with
`alice`, `bob`, `carol`, `dave` or `erin` and the password `pass`.

`make test` also opens the pages in Chrome or Chromium, if one is installed.
Tests that need a server are skipped while it is not running. Those for RustiCal
also need `SCRINIUM_TEST_RUSTICAL`, which `make rustical-user` prints.

Other targets: `make test`, `make build`, `make run`, `make container`,
`make pod-up` (image + Radicale + GreenMail as one pod). `make help` lists
them all.

## Running it (Podman)

```sh
# Once: the key that encrypts your mail passwords
podman run --rm ghcr.io/juggle55/scrinium keygen | podman secret create scrinium-key -

mkdir -p ~/.config/containers/systemd
cp deploy/scrinium.pod deploy/*.container ~/.config/containers/systemd/

# Once: the first user of the calendar and contacts server, asks for a password
podman run --rm -it -v radicale-data:/var/lib/radicale --entrypoint htpasswd \
  ghcr.io/kozea/radicale:3.9.4 -B -c /var/lib/radicale/users me

systemctl --user daemon-reload
systemctl --user start scrinium-pod
```

This starts Scrinium and Radicale in one pod. [docs/calendar.md](docs/calendar.md)
explains how to connect them and your phone, and how to
**move from the single container** of earlier versions. That one keeps working; to
run Scrinium for mail only, see the comment in `deploy/scrinium.container`.

**Back up the key** somewhere other than the data volume:

```sh
podman secret inspect --showsecret --format '{{.SecretData}}' scrinium-key
```

A backup does not contain it, on purpose: whoever gets hold of
one cannot read your mail passwords. If you lose the key, nothing else is
lost, but every mail password has to be entered again.

[docs/backup.md](docs/backup.md) explains how to back up the rest every night, and how to go back.

Then create the first user. Open Scrinium in a browser and enter the setup code, a name and a password. The code is
in the log, so that nobody else can do that before you, and there is a new one with every start:

```sh
podman logs scrinium 2>&1 | grep setup_code | tail -1
```

Or do it on the command line, without the browser:

```sh
podman exec -it scrinium /scrinium user add me
```

**The first user is an administrator.** After an update from a version without administrators, it is
the oldest user. Administrators add, invite, lock and delete the others in the settings, under "Users". These
commands do the same, also while Scrinium runs:

| `scrinium user …` | |
|-------------------|---|
| `add [--admin] <name>` | Creates a user, and asks for the password |
| `invite <name>` | Prints a link with which the user chooses a password. It works once, for seven days, and needs `SCRINIUM_PUBLIC_URL`. |
| `passwd <name>` | Changes a password and logs that user out everywhere. Passkeys stay; the user can delete them in the settings, under "Security" |
| `list` | Shows all users: administrators, who is locked, when they were last here, open invitations |
| `admin <name> on` or `off` | Makes someone an administrator, or takes it back |
| `lock <name>`, `unlock <name>` | A locked user is logged out everywhere and cannot log in. Nothing is deleted, and their mail is still loaded |
| `delete <name>` | Deletes a user and everything Scrinium has of them, also drafts and messages that are not sent yet. It asks for the name again. Mail stays on the mail servers, calendars and contacts on the calendar server; remove their user there, too |

`add` and `passwd` ask for the password on a terminal, or read it from stdin. One administrator
who can log in always has to be left. Administrators manage users, but they do not see anyone's mail,
calendars or contacts. What a command changes reaches open pages within half a minute.

Everyone changes their own password in the settings, under "Security".

It listens on `127.0.0.1:8080`; put a reverse proxy with TLS in front.

Container images are published to `ghcr.io/juggle55/scrinium` by the CI workflow:

| Tag | |
|-----|---|
| `latest` | The last release. The unit files use it, and `podman auto-update` installs the next one |
| `0.13.0` | This release, and never another one |
| `edge` | What is in `main` right now, to try new things out. It may have mistakes |

Every version can update the database, and an older one may not be able to use it any more. So make a backup before you change to
`edge`, and only go back to `latest` once there is a release that is newer.

### Notifications

Phones and computers can show new mail and remind you of events while Scrinium is closed; turn it on on
each device, in the settings under "Notifications". Scrinium has to reach the push service of the browser over HTTPS, for example
`*.push.apple.com`, `fcm.googleapis.com` or `updates.push.services.mozilla.com`. If your server
may not connect to the internet freely, allow these. They cannot read the notifications.

### Passkeys

Everyone can add passkeys in the settings, under "Security", and then log in with a fingerprint, a face, a
PIN or a security key. The password keeps working. Passkeys need HTTPS and a domain; IP addresses do not work.

**They belong to the domain for good.** If you move Scrinium to another one, everyone has to log in
with the password and add new ones. If Scrinium can be reached at several addresses, set
`SCRINIUM_PUBLIC_URL` to the one where passkeys should work.

### Reverse proxy

- **TLS is required.** The session cookie is only sent over HTTPS, and browsers install Scrinium
  as an app only then.
- **Pass the `Host` header through unchanged.** Scrinium compares it with the
  browser's `Origin` header to block cross-site requests; if they differ,
  logging in fails with status 403. Caddy and Traefik do this by default,
  nginx needs `proxy_set_header Host $http_host;`.
- **Enable HTTP/2.** Every open tab keeps a connection for live updates, and
  browsers allow only six per site with HTTP/1.1.
- **Set `SCRINIUM_TRUSTED_PROXIES`** to the proxy's address and have the proxy
  send `X-Forwarded-For` (nginx:
  `proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;`). Failed
  logins are slowed down per user name and per client address. Without this
  setting all clients share the proxy's address, so one attacker can delay
  logins for everyone by up to 15 minutes. The address to enter is the one
  Scrinium sees, which with containers is often not the proxy's own: log in
  with a wrong password and look for `msg="failed login" ip=...` in the log.
- **Allow large requests.** Attachments are uploaded one by one, up to the
  limit below. nginx refuses more than 1 MB by default and needs
  `client_max_body_size 30m;`.

## Configuration

All settings are environment variables:

| Variable | Default | Meaning |
|----------|---------|---------|
| `SCRINIUM_LISTEN` | `:8080` | HTTP listen address |
| `SCRINIUM_DATA_DIR` | `/data` | Database and cache directory (back this up, and the calendar and contacts server, see [docs/backup.md](docs/backup.md)) |
| `SCRINIUM_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `SCRINIUM_MAX_UPLOAD_MB` | `25` | Limit for all attachments of a message together, 1 to 200. Many mail servers accept no more than 25 |
| `SCRINIUM_TRUSTED_PROXIES` | | Comma-separated addresses or networks whose `X-Forwarded-For` header is believed |
| `SCRINIUM_SECRET_KEY_FILE` | | File with the key that encrypts stored passwords, made with `scrinium keygen`. Without it, no accounts can be added |
| `SCRINIUM_DAV_URL` | | Address of the calendar and contacts server as Scrinium reaches it, such as `http://localhost:5232`, see [docs/calendar.md](docs/calendar.md). Without it there are no calendar and no contacts |
| `SCRINIUM_BACKUP_DIR` | | Directory in which Scrinium stores a copy of its database every night, see [docs/backup.md](docs/backup.md). Without it there are none |
| `SCRINIUM_BACKUP_KEEP` | `7` | How many of them stay, 1 to 366 |
| `SCRINIUM_INSECURE_COOKIES` | `0` | `1` allows the session cookie over plain HTTP; local development only |
| `SCRINIUM_PUBLIC_URL` | | Address users open, such as `https://mail.example.org`. Needed for signing in with Google or Microsoft, and for inviting users. Passkeys belong to its domain: after changing it, they have to be added again. Push services see it as the sender of notifications; without it, they see the address the browser used |
| `SCRINIUM_GOOGLE_CLIENT_ID` | | OAuth client for signing in with Google, see [docs/oauth.md](docs/oauth.md) |
| `SCRINIUM_GOOGLE_CLIENT_SECRET_FILE` | | File with the secret of that client |
| `SCRINIUM_MICROSOFT_CLIENT_ID` | | OAuth client for signing in with Microsoft, see [docs/oauth.md](docs/oauth.md) |
| `SCRINIUM_MICROSOFT_CLIENT_SECRET_FILE` | | File with the secret of that client |
| `SCRINIUM_MICROSOFT_TENANT` | `common` | Who can sign in: `common`, `consumers` (personal accounts), `organizations` (work and school) or the id of a directory |

## Signing in with Google or Microsoft

Personal Gmail accounts work with an app password. To sign in without one, for
Google Workspace, and for Outlook.com and Microsoft 365, Scrinium needs an OAuth
client that you create yourself: [docs/oauth.md](docs/oauth.md) shows how.

## Searching

Press `/` and type. Subjects, people and the first lines of messages you have
opened are searched at once, and parts of words are enough. The empty search page
lists the filters.

Press Enter to search message texts, too. Scrinium does not store them, so each
mail server searches its own messages, by its own rules:

| | Dovecot 2.4.5 | GreenMail 2.1.18 |
|---|---|---|
| "nummer" finds "Versicherungsnummer" | no, only beginnings of words | yes |
| "muller" finds "Müller" | no | no |
| Matches inside HTML tags | no | yes |
| Finds a word split by a tag (`Rech<b>nung</b>`) | no | no |

The first search on a server can take long, because some build an index then. If
a server does not answer in time, try again later.

## Project layout

```
cmd/scrinium/      main: config, startup, graceful shutdown, healthcheck, keygen and user commands
internal/accounts/   mail accounts of each user
internal/auth/       users, password hashing, sessions, login limiter
internal/calendar/   calendars and events: reading and changing them
internal/config/     environment variables
internal/contacts/   address books and contacts, reading and changing them, suggestions
internal/contain/    keeps a panic from ending the program
internal/contentline/ the lines that iCalendar and vCard consist of
internal/dav/        CalDAV and CardDAV client
internal/davstore/   login, sync, copy and writing for calendar and contacts
internal/transfer/   import and export of events and contacts
internal/db/         SQLite connection, embedded migrations (append-only)
internal/events/     live updates for the browsers of a user
internal/invalid/    the error for input that the user has to correct
internal/mail/cache/ folders and message envelopes in SQLite
internal/mail/connect/ logging in to IMAP and SMTP servers, readable errors
internal/mail/images/ loading remote images
internal/mail/mime/  parsing and building messages, sanitizing HTML
internal/mail/rich/  the structure of formatted text, as HTML and plain text
internal/mail/send/  drafts, outbox, sending over SMTP
internal/mail/sync/  IMAP sync engine: one worker per account; opening messages
internal/oauth/      signing in at mail providers
internal/phrase/     everything the server says to users, for translating it
internal/publicnet/  connecting to addresses from strangers without exposing the network
internal/push/       notifications on phones and computers (Web Push)
internal/quote/      makes texts from other servers safe to show
internal/retry/      when to try again after a failure
internal/search/     reading search queries, asking the indexes
internal/secrets/    encryption of stored passwords and tokens
internal/shares/     what users share with each other, and the log of what others change
internal/server/     HTTP routes (all in routes.go), API, SPA serving, security headers
web/                 React + Vite + Tailwind frontend, embedded via web/embed.go
deploy/              Podman Quadlet units
dev/                 test servers (GreenMail, Dovecot, Radicale, RustiCal), dev pod, seed script
docs/calendar.md     setting up calendar and contacts, phones
docs/backup.md       making backups and going back
docs/oauth.md        setting up the sign-in with Google and Microsoft
docs/translating.md  adding or correcting a language, also without building Scrinium
docs/architecture.md design decisions and the reasoning behind them
docs/ui-plan.md      the plan for the new interface (M11)
docs/tasks/          task briefs for the next steps, one pull request each
```

## Acknowledgements

Ideas borrowed with thanks from [Cypht](https://github.com/cypht-org/cypht)
(combined views across accounts) and
[Kurrier](https://github.com/kurrier-org/kurrier) (modern UI for mail, calendar
and contacts). Built on [emersion](https://github.com/emersion)'s Go mail and
DAV libraries, with [Radicale](https://radicale.org/) for calendars and
contacts.

## License

[MIT](LICENSE)
