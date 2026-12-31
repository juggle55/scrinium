# Developing Scrinium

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

`make test` also opens the pages in Chrome or Chromium, if one is installed. `make browsers` gets Firefox and WebKit, the engine of Safari, and `make test-browsers` runs the
same tests there. It takes some minutes, and GitHub does it for each pull request.
Tests that need a server are skipped while it is not running. Those for RustiCal
also need `SCRINIUM_TEST_RUSTICAL`, which `make rustical-user` prints.

Other targets: `make test`, `make build`, `make run`, `make container`,
`make app-up` (the image next to the test servers) and `make compose-test` (tries `deploy/compose.yaml` from nothing to the first mail).
`make help` lists them all.

## Where things are

```
cmd/scrinium/         main: config, startup, graceful shutdown, healthcheck, keygen and user commands
internal/             the backend, see the packages in docs/architecture.md
web/                  React + Vite + Tailwind frontend, embedded via web/embed.go
deploy/               files for Docker Compose, units for Podman Quadlet, an example with Caddy, the backup script
dev/                  test servers (GreenMail, Dovecot, Radicale, RustiCal), seed script, the test of compose.yaml
docs/                 these pages, see docs/README.md
docs/tasks/           task briefs, one pull request each
```

## Before a pull request

- [`CLAUDE.md`](../CLAUDE.md) has the rules of the code, for people as well as for coding agents.
- [architecture.md](architecture.md) says why things are the way they are, and leads to a page about each part.
- Run `make test`. It also checks the links in these pages, and that [configuration.md](configuration.md) has every setting.
- **After changing a dependency,** run `make licenses` and `make audit`. The second looks for known holes, and GitHub does the same every Monday, in the workflow `audit`. If it is red, update
  the package that it names, or look whether Scrinium is concerned at all.
- **When Scrinium looks different,** run `make pictures`: it takes the pictures of the README again, from made-up data.
