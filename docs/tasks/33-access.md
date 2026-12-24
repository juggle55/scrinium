# 33 · Access checks in one place

Every check of who may see or change what moves into one package, before there
are administrators, read-only connections or shares. Nothing changes for users.
Needs task 32.

Read "Sharing" and "Security" in `docs/architecture.md` first. This task decides
whether someone can see someone else's mail: when in doubt, stop and ask.

## `internal/access`

- Today each query filters by `user_id`. Find all of them, in `internal/server`
  and in the packages it calls, and make every handler that takes an id from the
  browser ask `access` first, for an account, a mailbox, a message, a draft, an
  upload, a sender, a collection, an object (event or contact), a device, a
  passkey and a session, and whatever tasks 28 to 30 added that has an id.
- It answers with the owner and what is allowed: nothing, read or write. For now
  everything of one's own is write, everything else nothing. Tasks 36 and 40 add
  read-only connections and shares, in this package only.
- Nothing allowed answers 404, as for an id that does not exist. Writing with
  only read will answer 403, with a phrase that says so.
- Queries that list the user's own things keep their `user_id`.
- The packages below `internal/server` take the owner from `access`, not from
  the session, so that tasks 36 and 40 change nothing there.

## The route test

- A table of every route under `/api/v1/` that takes an id, built from the
  route table of task 32, so that a new route without an entry fails the test.
- Each is called as a second user with ids of the first: every one answers 404,
  and nothing in the database changes.
- Task 40 adds calls with shares. Build the table so that this needs no
  rewrite.

## How to do it

- **No change in behaviour:** all existing tests pass unchanged. If one has to
  change, say why in the PR.
- One area per commit: mail, writing, calendar, contacts, notifications.
- Note in the PR every query that filtered by something else than `user_id`, or
  by nothing.

## Out of scope

Administrators, read-only connections, shares.

## New dependencies allowed

None.

## Tests

- The route test.
- For each kind of id: own, someone else's, deleted, never existed, and one of
  another kind (the id of an account used as a mailbox).
- Live updates and notifications reach only the owner.

## After this task

Add to `CLAUDE.md`: every handler that takes an id from the browser asks
`internal/access`, and every new route gets an entry in the route test.
