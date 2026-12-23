# 11 · Connect the calendar server

Run Radicale next to Scrinium, log in to it for each user, and list their
calendars in the settings. This task also builds the DAV client that tasks 12
to 14 and the contacts in M5 use. Events come in task 12.

Read "Pod layout" and "Calendar and contacts" in `docs/architecture.md` first.

## Configuration

- `SCRINIUM_DAV_URL`: the address of the server as Scrinium reaches it, such as
  `http://localhost:5232` in the pod. Without it, everything stays as it is.
- Only the administrator sets the address. Users enter a user name and a
  password (for RustiCal an app token), so nobody can point Scrinium at other
  machines in the network.
- It needs `SCRINIUM_SECRET_KEY_FILE`. Plain HTTP to anything but the same
  machine is allowed, with a warning in the log.

## Deployment

- **Three Quadlet units:** `scrinium.pod`, `scrinium.container` and
  `radicale.container`. The pod publishes the ports, not the containers. Pin the
  Radicale version.
- **Radicale** uses htpasswd with bcrypt and lets users only see their own
  collections. Its image contains the `htpasswd` command and the bcrypt module.
  Find out whether it starts without a password file, and describe how to create
  the first user. The users have to survive an update of the container.
- **Phones** reach Radicale through the reverse proxy under `/radicale/`, with
  redirects from `/.well-known/caldav` and `/.well-known/carddav`. Check in
  Radicale's documentation which header it needs for the path, and give an
  example for Caddy and nginx.
- **Existing installations** keep working with the single container. Describe
  the move to the pod step by step, with the same volume and key.
- **Backup** now means two volumes. Update the README and the "one container"
  statements in it.

## DAV client

A small client of our own in `internal/dav`, on `net/http` and `encoding/xml`.
`go-webdav` parses events and drops the original text, hides status codes such as
412 in an internal type, and reports an error after a successful `PUT` if the
ETag is a weak one.

- `PROPFIND`, `REPORT`, `GET`, `PUT` and `DELETE`, multistatus answers, and errors
  that carry the status. Properties can fail one by one inside a 207.
- **Discovery:** `/.well-known/caldav`, the principal, the calendar home set, the
  calendars in it. If the well-known address does not exist, start at the
  configured one.
- **Redirects:** Go repeats a `PROPFIND` as `GET` after a 301, and Radicale
  answers with one. Follow redirects in our own code, only on the same scheme,
  host and port. The same goes for every `href` the server sends: the password
  must never reach another server.
- Limits for the time and size of every answer.
- Never log or return passwords. Errors are readable, as in
  `internal/mail/connect`: unreachable, login refused, not a CalDAV server.

## Behaviour

- **Settings:** a section "Calendar" with user name and password. Saving logs in
  first and stores nothing if that fails. The password is encrypted for a
  purpose of its own, so it cannot be used as a mail password or the other way
  round.
- After that, the calendars are listed with name and colour, and whether they
  are read-only. Collections without events (task lists, address books) are left
  out.
- Removing the login deletes the cached data, not the calendars on the server.
- Without `SCRINIUM_DAV_URL` the settings say that the administrator has to set
  up the calendar.

## API

- `GET`, `PUT` and `DELETE /api/v1/dav/account`: the login; never returns the
  password
- `GET /api/v1/calendars`: `id`, `name`, `color`, `readOnly`

New migration with `dav_accounts` (one per user) and `dav_collections`. Row ids
are never used again (`AUTOINCREMENT`), as for messages. The kind of a collection
is stored, because M5 adds address books.

## Out of scope

Events (task 12), creating and changing calendars (task 14), several calendar
servers per user, logging in to Radicale with the Scrinium password, creating
Radicale users from Scrinium, address books (M5).

## New dependencies allowed

None.

## Tests

- **Both servers:** tests run against Radicale and RustiCal, and fail instead of
  skipping in CI. `rustical principals create` and
  `rustical principals app-token create` work without a prompt; use them in
  `make rustical-user`, too. RustiCal does not start without a volume at
  `/var/lib/rustical`. GitHub's `services` cannot pass arguments, so start the
  servers in a step, like Dovecot.
- A simulated server for what the real ones do not do: redirects and hrefs to
  another host, status codes inside a 207, broken XML, endless answers, no answer.
- Users only see their own login and calendars.
- The password appears neither in the log nor in any answer of the API.
- The pod with the real units: a fresh installation, and moving from the single
  container. Log in to Radicale with a wrong password and as another user.
- Manual test in the browser.
