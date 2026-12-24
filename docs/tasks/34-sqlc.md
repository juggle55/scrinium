# 34 · Typed SQL with sqlc

The queries move from strings in Go into `.sql` files, and sqlc generates Go functions from
them, with typed parameters and results, checked against the schema of the migrations.
Columns, parameters and `Scan` can no longer drift apart. Nothing changes for users.
Needs task 33, which touched the same queries.

Read "Typed routes and queries" in `docs/architecture.md` first.

## First: can sqlc read our schema?

- sqlc as a tool, pinned (1.31 or newer), run by `make sqlc`: through the `tool` directive in
  `go.mod`, or `go run …@version`. It is not linked into Scrinium.
- Engine `sqlite`, schema from `internal/db/migrations` in their order, `sql_package:
  database/sql`. The generated code needs nothing but the standard library.
- **Convert `internal/auth` first.** If sqlc cannot read the migrations (virtual tables for
  FTS5, triggers, views), try a schema written out from a migrated database as its input. If
  that fails too, **stop and report** what fails, with examples, and do not work around it
  with types written by hand. The user decides then.
- sqlc's support for SQLite is its weakest. Note in the PR every query it got wrong or could
  not read.

## Then package by package

- One commit per package. Where the generated code lives (one package for all, or one next
  to each package) is your choice; say why in the PR.
- Queries that are put together at runtime stay written by hand, with a comment that says
  why. So do queries on FTS5 that sqlc cannot read. Count them in the PR.
- Lists in `IN (…)` use `sqlc.slice`. Transactions use the generated `WithTx`.
- **No change in behaviour:** all existing tests pass unchanged, against a real SQLite, as
  today. The connection settings in `internal/db` stay.
- `make sqlc` regenerates; a test or CI fails when the generated code is out of date.

## Out of scope

Changing the schema, a query builder, an ORM.

## New dependencies allowed

sqlc, as a tool only. Nothing that runs in Scrinium.

## Tests

- The existing ones, unchanged.
- Generated code out of date fails.
- `sqlc vet` in CI, if it works with SQLite.

## After this task

Add to `CLAUDE.md`: new queries go into `.sql` files for sqlc, unless they are put together at
runtime. Record in the decision log of `docs/architecture.md` whether sqlc was taken, and how
many queries stay written by hand.
