# Scrinium

**All your mail, calendars and contacts in one small self-hosted app.**

A *scrinium* was the case in which Romans kept their letters and documents;
the imperial chancery's offices for correspondence and records were called
*scrinia*. Scrinium connects to the mail accounts you already have
(IMAP/SMTP, later Gmail and Outlook via OAuth) and shows them in one unified
inbox, with a modern web interface. It runs as a single container with a
single SQLite file, built for one person (or a family) self-hosting on a small
server.

> **Status: pre-alpha (milestone M0).** The skeleton runs, serves the web UI
> and creates its database. It cannot read mail yet. Do not expose it to the
> internet: there is no login until M1.

## Goals

- **Unified inbox** across many accounts, without copying your mail: the IMAP
  servers stay the source of truth, Scrinium caches only what it needs to
  list, sort and search.
- **Small footprint:** one static Go binary, one SQLite file, no Postgres, no
  Redis, no object storage. Tens of MB of RAM.
- **Easy to run:** one container, one volume, a Podman Quadlet unit. Backup is
  copying one directory.
- **Calendar and contacts** later, stored in [Radicale](https://radicale.org/)
  running next to Scrinium in the same pod. Phones sync with Radicale
  directly over CalDAV/CardDAV; Scrinium gives you the web interface and
  fast search.

Non-goals: being a mail *server*, team/shared inboxes, AI features.

## Roadmap

| Milestone | Scope |
|-----------|-------|
| **M0** ✅ | Skeleton: Go server, SQLite + migrations, embedded React UI, container, Quadlet, CI |
| **M1** | Login; one IMAP account: folders, message list, reading, writing, sending, flags |
| **M2** | Several accounts, unified inbox, full-text search |
| **M3** | OAuth (XOAUTH2) for Gmail and Outlook |
| **M4** | Calendar: Radicale in the pod, CalDAV client with SQLite cache, web view |
| **M5** | Contacts: CardDAV client with SQLite cache, address autocomplete |

## Quick start (development)

Requirements: Go 1.26+, Node 24+, Podman (for the test servers and image).

```sh
make deps        # first time: go mod tidy + npm install (commit go.sum and package-lock.json)
make services-up # start throwaway test servers: GreenMail (mail), Radicale and RustiCal (calendars, contacts)
make rustical-user  # once: create the RustiCal dev user, then make an app token at http://localhost:4000
make seed        # put a few test messages into alice@example.test

make dev-api     # terminal 1: Go server on http://localhost:8080
make dev-web     # terminal 2: Vite with hot reload on http://localhost:5173
```

Other targets: `make test`, `make build`, `make run`, `make container`,
`make pod-up` (image + Radicale + GreenMail as one pod). `make help` lists
them all.

## Running it (Podman)

```sh
mkdir -p ~/.config/containers/systemd
cp deploy/scrinium.container ~/.config/containers/systemd/   # set OWNER in Image= first
systemctl --user daemon-reload
systemctl --user start scrinium
```

It listens on `127.0.0.1:8080`; put a reverse proxy with TLS in front.
Container images are published to `ghcr.io/<owner>/scrinium` by the CI
workflow on every push to `main` and on `v*` tags.

## Configuration

All settings are environment variables:

| Variable | Default | Meaning |
|----------|---------|---------|
| `SCRINIUM_LISTEN` | `:8080` | HTTP listen address |
| `SCRINIUM_DATA_DIR` | `/data` | Database and cache directory (back this up) |
| `SCRINIUM_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |

## Project layout

```
cmd/scrinium/      main: config, startup, graceful shutdown, healthcheck command
internal/config/     environment variables
internal/db/         SQLite connection, embedded migrations (append-only)
internal/server/     HTTP routes, API, SPA serving, security headers
web/                 React + Vite + Tailwind frontend, embedded via web/embed.go
deploy/              Podman Quadlet unit
dev/                 test servers (GreenMail, Radicale, RustiCal), dev pod, seed script
docs/architecture.md design decisions and the reasoning behind them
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
