# 01 · Login and sessions

Nothing in the API may be reachable without logging in. Until this task is
merged, Scrinium must not be exposed to the internet.

## Decisions already made

- **Users:** a `users` table from the start, so a family instance can have
  several users later. This task only needs one.
- **Creating a user:** a CLI subcommand, not a web setup page (no race on
  first start):
  `scrinium user add <name>` reads the password from the terminal (twice) or
  from stdin when not a TTY. `scrinium user passwd <name>` changes it.
  In the container: `podman exec -it scrinium /scrinium user add me`.
- **Password hashing:** Argon2id from `golang.org/x/crypto/argon2`, with the
  parameters of RFC 9106's second recommended option (t=3, m=64 MiB, p=4),
  a random 16-byte salt, stored in the PHC string format so parameters can be
  raised later.
- **Sessions:** a random 32-byte token in a cookie; only its SHA-256 hash is
  stored in a `sessions` table (user, created, last seen, expires, user
  agent). Cookie `scrinium_session`: `HttpOnly`, `SameSite=Lax`, `Secure`
  unless `SCRINIUM_INSECURE_COOKIES=1` (for local development over HTTP).
  Sliding expiry: 30 days, refreshed at most once per hour.
- **CSRF:** for every request that changes state (anything but GET/HEAD),
  require an `Origin` (or `Referer`) header that matches the request's host.
  Document the reverse-proxy requirement (`Host` must be passed through).
- **Brute force:** in-memory limiter per username and per client IP, with
  growing delays after failed attempts. Identical error and similar timing
  for "unknown user" and "wrong password".

## Scope

- Migration `0002_users_sessions.sql`: `users`, `sessions`; add a `user_id`
  column to `accounts` (foreign key, cascade on delete).
- API: `POST /api/v1/auth/login`, `POST /api/v1/auth/logout`,
  `GET /api/v1/auth/me`. Every other `/api/v1/` route requires a session and
  answers `401` with JSON otherwise. `/healthz` stays public.
- Middleware that puts the user into the request context.
- Expired sessions are deleted by a periodic cleanup.
- Frontend: a login page; any `401` from the API sends the user there; a
  logout button.
- README: how to create the first user, locally and in the container.

## Out of scope

Passkeys, OIDC, forward-auth headers, password reset by email, several users
in the UI.

## New dependencies allowed

`golang.org/x/crypto` (argon2), `golang.org/x/term` (password prompt).

## Done when

- Tests cover: hashing and verification, login success and failure, session
  expiry, logout, CSRF rejection, the limiter, and that a protected route
  returns 401 without a session.
- Manual check: create a user with the CLI, log in through the UI, reload,
  log out.
