# 35 · Users and administrators on the server

Administrators, invitations and locked users, on the server and on the command
line. The pages in the settings follow in task 39, with the new interface.
Needs task 33, and task 30 for passkeys.

Read "Users and administrators" and "Security" in `docs/architecture.md` first.

## Administrators

- Migration: `users.admin` and `users.locked`. The oldest user becomes an
  administrator.
- Routes for administrators live under `/api/v1/admin/` and are checked by one
  wrapper, like the session check: a new route there is protected without doing
  anything. Others get 403.
- **What administrators can do:** list users (name, administrator or not, last
  seen from the newest session, locked, open invitation); create a user with a
  password or with an invitation; invite again; reset a password, with a new one
  or a new invitation, which ends all sessions and notifications of that user
  and can also remove their passkeys, for a lost device;
  lock and unlock; make someone an administrator and take it back; delete.
- **They send their own password again** to delete a user, make an
  administrator or reset someone else's password. It counts for five minutes.
- There is always one administrator left. Nobody can demote, lock or delete the
  last one, also not with two requests at the same time.
- **Locked users** cannot log in, neither with a password nor with a passkey.
  Only someone with the right password or passkey learns
  that the user is locked; everyone else gets the answer for a wrong password.
  Locking ends their sessions at once.
- **Administrators do not see the data of others.** `internal/access` knows
  nothing about them.

## The command line

`scrinium user add [--admin] <name>`, `user list`, `user lock <name>`,
`user unlock <name>`, `user admin <name> on|off`, `user delete <name>` (asks for
the name again), `user invite <name>` (prints the link). `user passwd` stays.
The rule about the last administrator holds here, too.

## Invitations

- A table of invitations: hash of the token, user, who made it, when it ends
  (seven days), when it was used.
- The link is `SCRINIUM_PUBLIC_URL/invite#<token>`. The token is after `#`, so
  it never reaches the server's or the proxy's log; the page of task 39 sends it
  in the body. Without `SCRINIUM_PUBLIC_URL` there are no invitations, and the
  API says why.
- `POST /api/v1/invite` with the token and a password, with the rules of
  `user add` (at least 12 characters), logs in. It needs no session. The invitation ends
  when it is used, with a new one for the same user, when the user is deleted,
  and after seven days.
- Wrong tokens count in the login limiter, per client address.

## Each user's own password

`POST /api/v1/password` with the old and the new one. It ends all other sessions
of the user and their notifications, and keeps the current one.

## Deleting a user

- Everything of theirs in SQLite goes. Check every table that has a `user_id` or
  hangs from one that has, and add `ON DELETE CASCADE` in a migration where it
  is missing.
- Their sync workers stop, and their live updates close.
- The answer says that mail stays on the mail servers and calendars and contacts
  on the calendar server, and that the user of the calendar server has to be
  removed there.

## Out of scope

The pages (task 39), registering without an invitation, logging in through
other services, renaming users, groups, quotas, sending invitations by mail.

## New dependencies allowed

None.

## Tests

- Every route under `/api/v1/admin/` refuses users who are not administrators.
  The list comes from the route table of task 32.
- An administrator is a second user in the route test of task 33: 404
  everywhere.
- The last administrator, also with two requests at once, and on the command
  line.
- The password of the administrator again: needed, and expired after five
  minutes.
- Invitations: once only, expiry, replaced by a new one, refused after the user
  is deleted, wrong tokens slowed down, no token in the log.
- A locked user: no login, no open session, no notification.
- Deleting: a test creates one row of every table for a user, deletes the user,
  and finds nothing left of them. It reads the tables from `sqlite_master`, so
  a new table is covered.

## After this task

The README says that the first user is an administrator, and lists the new
commands.
