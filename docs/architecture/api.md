# Typed routes and queries (M10)

- **Routes:** every route of the server is one entry in the table in
  `internal/server/routes.go`: method and path, who may call it, and the handler.
  The types that it takes and gives are in the signature of the handler:
  `func (s *server) getDraft(ctx context.Context, in byID) (send.Draft, error)`.
  - **What a handler takes** is a struct whose fields say where they come from:
    `path:"id"`, `query:"timeZone"`, or a field called `Body` for the JSON.
    `internal/server/endpoint.go` reads it. An id that is no number becomes 0,
    which belongs to nothing. `partial[T]` is a body that can leave out fields.
  - **A `{name}` in the path without a field, or a field without a `{name}`, stops
    the start**, and a test reads the whole table.
  - **How it answers** is the word around the handler: `answers` (200), `creates`
    (201), `accepts` (202), `does` (204, nothing to say) and `raw`, for what is not
    JSON or reads a form with files. Raw handlers write their answer themselves,
    but take their parameters in the same way. `upTo` allows a larger body, and
    `stoppable` is for searches, which the browser ends when the user types on.
    `announces` tells the browsers of the user what has changed, for a route behind which nothing does so already.
  - **Who may call it** is `users`, `anyone` or `administrators`, which is the same as being
    under `/api/v1/admin/`.
  - Handlers get no request. The few that need more than their input (cookies,
    the host, the address of the browser) ask `requestOf`.
- **The browser's functions:** `make types` writes `web/src/apiClient.ts`, with one
  function for each route, named like its handler. It takes what is in the path,
  then the body, then the rest of the address, and for a search a signal to stop
  it. For raw routes it returns the address and is called `...Url`. `request` and
  its siblings in `web/src/api.ts` are the only ones that call `fetch` for the API,
  and a test finds paths that were written by hand. `TestAPI` fails if the file is
  out of date. The answer of the two uploads and of the search in texts is the one
  thing whose type the browser still names itself.
- **Queries:** SQL is in `.sql` files in the folder `queries` of the package that
  uses it, and `make sqlc` writes Go functions next to them, with typed parameters
  and results. sqlc is a tool with a fixed version in the `Makefile`, not part of
  the program and not in `go.mod`. The generated code needs only `database/sql`.
  `sqlc.yaml` lists the packages, and the columns whose type in Go is another one
  than in SQLite, such as booleans and times.
  - **sqlc checks against a real SQLite:** it applies the migrations to a database in
    memory and prepares every query there. Its own analysis does not know all of
    FTS5. A new migration needs `make sqlc`, too.
  - `TestSQLC` fails if the generated code is out of date. It is skipped if sqlc was
    never downloaded, except in CI. `TestQueries` finds what sqlc gets wrong without
    saying so.
  - **Mistakes of sqlc to know about.** Expressions such as `MAX(...)` and `COALESCE`
    of a subquery have no type: `CAST` gives them one, also to parameters that are
    compared with no column. Columns that exist in a subquery as well need their
    table in front, or all types are lost. A parameter that is only in front of `IN`
    is left out. After `'\'`, names of parameters are not seen: `char(92)` is the same.
    Either all parameters have names or none. Numbered ones behind `sqlc.slice` get
    values of the list.
  - **Lists of ids are one JSON array** for `json_each`, not `sqlc.slice`: SQLite limits
    the number of parameters, and an empty list needs no special case.
  - In a transaction, use `WithTx`, or `queries.New(db.Prepare(tx))` for statements that
    run many times: SQLite then reads them only once.
  - **Written by hand** are eight queries that are put together at runtime, each with a
    comment: the lists of messages, both searches for mail, those for events and
    contacts (`cache`, `calendar`, `contacts`), and four in `davstore` whose table
    depends on the kind. So are those of `internal/db` for the migrations
    themselves, whose table is not in the schema, and for what they repair.
