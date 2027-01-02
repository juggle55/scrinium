# Notes for coding agents

Scrinium is a small self-hosted mail, calendar and contacts web app: Go
backend, SQLite, React frontend embedded in the binary, shipped as one
container. Before larger changes, read `docs/architecture.md`, the
pages in `docs/architecture/` about what you change, and the task brief in
`docs/tasks/` you were asked to carry out.

## Commands

- `make deps` once (go mod tidy, npm ci)
- `make test` before every commit (go vet, go test, tsc, and the pages in Chrome if it is installed)
- `make sqlc` after changing a query or a migration
- `make licenses` and `make audit` after changing a dependency
- `make pictures` when Scrinium looks different: the pictures and icons of the README, from made-up data
- `make demo` builds the demo without a server, see `docs/demo.md`
- `make dev-api` + `make dev-web` for local development
- `make services-up && make seed` for test servers: GreenMail (IMAP/SMTP), Dovecot (IMAP),
  Radicale and RustiCal (CalDAV/CardDAV); `make rustical-user` once for a
  RustiCal user
- `make compose-test` after changing `deploy/` or the image: from nothing to the first mail, with a backup and an update.
  The names of containers and volumes are the same in `compose.yaml` and the Quadlet units, because the docs rely on it

## Rules

- Keep the footprint small: no Postgres, Redis, message queues or object
  storage. No cgo (`CGO_ENABLED=0` must keep working).
- Standard library first. Ask before adding a Go or npm dependency.
- The IMAP servers are the source of truth for mail. Never store full message
  bodies in SQLite. The only exception is what the user writes: drafts, their
  attachments and the outbox, which exist nowhere else until they are sent.
- The calendar servers are the source of truth for calendars and contacts, Radicale by default. Scrinium keeps
  a complete, disposable cache in SQLite (raw iCalendar/vCard included) and
  writes to the server first, with ETag preconditions.
- An account has mail, calendars and contacts, or both. Never send a password anywhere but to `logins.hosts`; see
  `docs/architecture/accounts.md`.
- One binary: backend and frontend talk only through `/api/v1/`. Background
  work runs as goroutines in the same process; no queues or extra services.
- Migrations in `internal/db/migrations` are append-only: add a new numbered
  file, never edit a released one. Foreign keys are off in them, so nothing cascades. What they repair in a table
  with the only copy of something is counted in `internal/db/repairs.go`. See `docs/database.md`, where each table has a line.
- A time is `db.Time` or `db.MaybeTime`, in Unix milliseconds, never a text or seconds. A new column needs its type in `sqlc.yaml`, a check, and its
  place in `Times` in `internal/db/dbtest`.
- New queries go into the `.sql` files in the folder `queries` of their package, for
  sqlc, unless they are put together at runtime: those need a comment that says why.
  Never edit the generated code. What sqlc gets wrong is in
  `docs/architecture/api.md`.
- Every handler that takes an id from the browser, in the path, the query or the
  body, asks `internal/access` first (`may` in `internal/server/access.go`) and
  goes on with the owner it names, not with the user. A new kind of id gets a
  line there. The exception is `/api/v1/admin/`, where ids are those of users: only
  administrators get there, because of the path, and they never see what others have.
- What belongs to a user has a reference with `ON DELETE CASCADE`, and a new table gets a
  row in `everything` in `internal/auth/users_test.go`, and in `filling` in `internal/db/dbtest`. What is kept in memory for a
  user ends in `deleteUser` in `internal/server/users.go`.
- What must not come back with an old backup, such as logins, ends in `prepare` in
  `internal/backup/restore.go`.
- New routes only through the table in `internal/server/routes.go`, with who may call
  them. The handler takes a struct and returns its answer and an error; see
  `docs/architecture/api.md`.
- Every new route gets an entry in the route test
  (`internal/server/routes_test.go`), with a call for each id that it takes.
- Browsers keep what they have loaded until the server announces a change. A route that changes something has to
  announce it, see `announces` in `internal/server/endpoint.go` and `announced` in `web/src/queries.ts`.
- The browser calls the API only through `web/src/apiClient.ts`, which `make types`
  writes from that table. Never write a path of the API by hand.
- No colours in components, only the tokens of `web/src/themes/tokens.ts` (`bg-surface-side`,
  `text-muted`). Colours of accounts and calendars go through `web/src/themes/data.ts`. What is
  shown on what belongs into the list in `web/src/themes/themes.test.ts`.
- What shows where at which width is decided in `layoutOf` in `web/src/place.ts`, and tested in
  `web/scripts/screens.test.mjs`. A page belongs into the frame of `web/src/frame`.
- Use the building blocks of `web/src/ui` before writing new markup, and show a new one
  with its states on `/dev/ui` (`make dev-web`).
- Never log passwords, tokens or message contents. The only exception is the setup code while there is
  no user, see `sayHowToBegin` in `cmd/scrinium/main.go`.
- Do not copy code from Cypht (LGPL-2.1). Kurrier (MIT) code may be copied
  with its copyright notice.
- API routes live under `/api/v1/`, return JSON, and use camelCase fields.
  Run `make types` after changing a type or a route of the API; new types are listed
  in `internal/server/apitypes_test.go`.
- Nothing of a language in the code, neither to show nor to recognise: it belongs in
  `web/locales`, English in `en.json` and the same in `de.json`, with "du". Run
  `make types` after changing `en.json`. What the server says also needs a code in
  `internal/phrase/phrases.go`. See `docs/translating.md`.
- Users in tests come from `authtest.AddUser`, whose password is checked at once. A test that shares
  nothing with others begins with `t.Parallel()`.
- Tests use the GreenMail dev server for IMAP behaviour; add Dovecot when
  testing CONDSTORE/QRESYNC.
- DAV client changes must pass against both Radicale and RustiCal. Use only
  standard CalDAV/CardDAV; no server-specific code paths without a comment
  explaining which server needs it.
