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
- **Easy to run:** with Docker or Podman, on amd64 and arm64: Scrinium, and Radicale for
  calendars and contacts. Backups are made while it runs. For mail only, one container is enough.
- **Calendar and contacts** of your mail provider, of any other CalDAV server, or stored in Radicale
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
| **M15** | Tidying up: the code, the data structures and the database looked at afresh, one account for mail, calendars and contacts, and running it with Docker |
| **M16** | The menu of the mix: the parts in the rail, all accounts and then each account in the column, calendar, tasks and contacts grouped by account, icons for accounts, a new icon, the pages in front, a page about Scrinium, and a new README |
| **M17** | One's own way: dragging messages onto folders and contacts onto address books, shortcuts of one's own, and how often Scrinium looks |

## Quick start (development)

Requirements: Go 1.27+, Node 24+, Podman or Docker (for the test servers and image).

```sh
make deps        # first time: go mod tidy + npm ci
make services-up # start throwaway test servers: GreenMail and Dovecot (mail, rules), Radicale and RustiCal (calendars, contacts)
make rustical-user  # once: create the RustiCal user "dev" and print an app token for the tests
make seed        # put a few test messages into alice@example.test

make dev-api     # terminal 1: Go server on http://localhost:8080
make dev-web     # terminal 2: Vite with hot reload on http://localhost:5173
```

The first time, create your login there, with the setup code that terminal 1 shows.

Then add the GreenMail account in the settings, under "Accounts": `alice@example.test` as address
and user name, any password, server `localhost`, IMAP port 3143, SMTP port
3025, encryption "None". Run `make seed` again to see mail arrive live.

For calendar and contacts, `make dev-api` uses Radicale at `localhost:5232`: add an account with "Calendar and contacts" and log in with
`alice`, `bob`, `carol`, `dave` or `erin` and the password `pass`.

`make test` also opens the pages in Chrome or Chromium, if one is installed.
Tests that need a server are skipped while it is not running. Those for RustiCal
also need `SCRINIUM_TEST_RUSTICAL`, which `make rustical-user` prints.

Other targets: `make test`, `make build`, `make run`, `make container`,
`make app-up` (the image next to the test servers) and `make compose-test` (tries `deploy/compose.yaml` from nothing to the first mail).
`make help` lists them all.

## Running it

Scrinium and Radicale, the server for calendars and contacts, run next to each other in two containers, for PCs and servers
(amd64) and for a Raspberry Pi or a NAS with a 64-bit system (arm64). Choose one:

- **[Docker](#docker),** with one file for Docker Compose. On a server, a NAS or your own computer.
- **[Podman](#podman),** with units for systemd (Quadlet). Without root, and with updates by itself.

Everything after that is the same for both, because the containers and volumes have the same names. **Where a command begins with `podman`,
write `docker` if you use Docker.**

### Docker

You need Docker with Compose 2.24 or newer (`docker compose version`). In a new folder:

```sh
curl -O https://raw.githubusercontent.com/juggle55/scrinium/main/deploy/compose.yaml

# Once: the key that encrypts your mail passwords
mkdir -m 700 secrets && docker run --rm ghcr.io/juggle55/scrinium keygen > secrets/scrinium.key && chmod 644 secrets/scrinium.key

# Once: the first user of the calendar and contacts server, asks for a password
docker compose run --rm --entrypoint htpasswd radicale -B -c /var/lib/radicale/users me

docker compose up -d
```

- **The key** can only be reached by you and root, because nobody else may open the folder `secrets`. The file in it has to stay readable, or
  Scrinium cannot use it.
- **Settings** go into a file `.env` in the same folder. [`.env.example`](deploy/.env.example) has those to look at first; all of
  them are [below](#configuration). `docker compose up -d` applies a change.
- **For mail only,** without Radicale, also get [`compose.mail.yaml`](deploy/compose.mail.yaml) and leave out the
  command for its user. The file says at the top what to write into `.env`.
- **With HTTPS:** [`compose.caddy.yaml`](deploy/compose.caddy.yaml) and its [`Caddyfile`](deploy/Caddyfile) add Caddy, which gets a
  certificate for your domain by itself. What belongs into `.env` is at the top of the first one.
- **Updates:** `docker compose pull && docker compose up -d`. Make a [backup](docs/backup.md) first.
- **If a port is in use** ("port is already allocated"), choose another one with `SCRINIUM_PORT` or `RADICALE_PORT` in `.env`.

`podman compose` can use the same files, but the units below fit Podman better.

### Podman

```sh
git clone https://github.com/juggle55/scrinium.git && cd scrinium

# Once: the key that encrypts your mail passwords
podman run --rm ghcr.io/juggle55/scrinium keygen | podman secret create scrinium-key -

# Once: the first user of the calendar and contacts server, asks for a password
podman run --rm -it -v radicale-data:/var/lib/radicale --entrypoint htpasswd \
  ghcr.io/kozea/radicale:3.9.4 -B -c /var/lib/radicale/users me

mkdir -p ~/.config/containers/systemd
cp deploy/scrinium.pod deploy/*.container ~/.config/containers/systemd/
systemctl --user daemon-reload
systemctl --user start scrinium-pod
loginctl enable-linger "$USER"   # keeps it running after you log out
```

- **The key** is a secret of Podman.
- **Settings** go into `~/.config/containers/systemd/scrinium.container`, as lines with `Environment=`. Then run
  `systemctl --user daemon-reload` and `systemctl --user restart scrinium-pod`.
- **For mail only,** without Radicale, see the comment in `deploy/scrinium.container`. The single container of earlier versions
  keeps working, too, and [docs/calendar.md](docs/calendar.md#moving-from-the-single-container) explains how to move from it.
- **Updates:** `podman auto-update` installs the next release, and `systemctl --user enable --now podman-auto-update.timer` does that every night.
- **If a port is in use,** change `PublishPort` in `scrinium.pod`.

### Keep the key

**Save the key** somewhere other than the data. With Docker, it is the file `secrets/scrinium.key`. With Podman, this shows it:

```sh
podman secret inspect --showsecret --format '{{.SecretData}}' scrinium-key
```

A backup does not contain it, on purpose: whoever gets hold of
one cannot read your mail passwords. If you lose the key, nothing else is
lost, but every mail password has to be entered again.

[docs/backup.md](docs/backup.md) explains how to back up the rest every night, how to go back, and how to move between Docker and
Podman. [docs/calendar.md](docs/calendar.md) explains how to connect the calendar server and your phone.

### The first user

Open Scrinium in a browser, at `http://localhost:8080` on the same computer, and enter the setup code, a name and a password. The code is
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

### From other devices

Scrinium only listens on `127.0.0.1:8080`. To use it from other computers and phones, put a [reverse proxy](#reverse-proxy) with HTTPS in front.
Without HTTPS, nobody can log in from another device.

### Versions

The images are at `ghcr.io/juggle55/scrinium`:

| Tag | |
|-----|---|
| `latest` | The last release. The files in `deploy/` use it |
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

`deploy/compose.caddy.yaml` is an example that does all of this by itself. For a proxy of your own:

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
  with a wrong password and look for `msg="failed login" ip=...` in the log. With rootless Docker or Podman, the proxy in a container may see
  the same address for everyone, too.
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
| `SCRINIUM_DAV_URL` | | Address of the built-in calendar and contacts server as Scrinium reaches it, such as `http://localhost:5232`, see [docs/calendar.md](docs/calendar.md). Without it, users can still add the calendars and contacts of other servers |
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
cmd/scrinium/         main: config, startup, graceful shutdown, healthcheck, keygen and user commands
internal/             the backend, see the packages in docs/architecture.md
web/                  React + Vite + Tailwind frontend, embedded via web/embed.go
deploy/               files for Docker Compose, units for Podman Quadlet, an example with Caddy, the backup script
dev/                  test servers (GreenMail, Dovecot, Radicale, RustiCal), seed script, the test of compose.yaml
docs/calendar.md      setting up calendar and contacts, phones
docs/backup.md        making backups and going back
docs/oauth.md         setting up the sign-in with Google and Microsoft
docs/translating.md   adding or correcting a language, also without building Scrinium
docs/architecture.md  design decisions, the packages and the reasoning behind them
docs/architecture/    how each part works, one page per topic
docs/ui-plan.md       the plan for the new interface (M11)
docs/tasks/           task briefs for the next steps, one pull request each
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
