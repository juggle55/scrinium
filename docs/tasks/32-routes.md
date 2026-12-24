# 32 · Typed routes

Every route of the API in one table in Go, with what it takes and what it gives, and the
browser's client generated from that table. A wrong path, a wrong parameter or a wrong type
no longer gets past the compiler. Nothing changes for users.

Read "Typed routes and queries" in `docs/architecture.md` first.

## Why

Today the routes are strings in `internal/server/server.go` (about 100), and the browser
writes its paths by hand (43 places in `web/src`) and picks the type of each answer itself.
`make types` already keeps the types in step with Go (`TestAPI`); the routes are the gap.
A typo in a path parameter (`r.PathValue("Id")`) gives an empty string and no error.

## The table

- One place, `internal/server/routes.go`, lists every route: method and path, the
  handler, the type it takes, the type it gives, and who may call it (no session, a session;
  task 35 adds administrators). The wrappers for sessions and CSRF work from that, so a
  new route cannot forget them.
- Handlers that answer JSON take their input as a struct and return their output and an
  error: `func (s *server) getDraft(ctx context.Context, in draftRef) (send.Draft, error)`.
  A helper reads path parameters (`path:"id"`), query parameters (`query:"q"`) and the
  JSON body into the struct. Errors go through `explain`, as today.
- **A `{name}` in a path without a field for it, or a field without a `{name}`, stops the
  start**, and a test reads the whole table, so it never reaches a release.
- Routes that do not answer JSON (live updates, uploads, attachments, images, the original,
  export and import files, the health check) stay as they are, but are in the table too,
  marked as raw, so that tests can list every route.
- **Paths, methods and JSON stay exactly as they are.** All existing tests pass unchanged.

## The client

- `make types` also writes `web/src/apiClient.ts`: one function per route, named like its
  handler, with typed input and output. It builds the path itself. `request` in
  `web/src/api.ts` stays the one place that calls `fetch`.
- Replace every hand-written path in `web/src` with these functions. A test fails on
  `"/api/v1` in `web/src`, outside the generated file and `api.ts`.
- `TestAPI` fails when `apiClient.ts` is out of date, as it does for the types.

## How to do it

One area per commit: mail, writing, calendar, contacts, settings and the rest. The browser
side of an area in the same commit as its routes.

## Out of scope

OpenAPI (it can be generated from the table later, if someone needs it), changing paths,
versions of the API.

## New dependencies allowed

None.

## Tests

- Every route the server registers is in the table, and the other way round.
- A path parameter without its field, and a field without its parameter, stop the start.
- `TestAPI` finds a stale `apiClient.ts`.
- A type test in TypeScript: calling a function with a wrong input does not compile
  (`// @ts-expect-error`).
- All existing tests in Go and in the browser pass unchanged.

## After this task

Add to `CLAUDE.md`: new routes only through the table in `routes.go`; the browser calls the
API only through `apiClient.ts`. Task 33 builds its test of all routes from this table.
