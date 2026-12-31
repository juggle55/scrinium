# 75 · Loading faster, and knowing about weak packages

The browser gets all of Scrinium in one script: 1.06 MB, which would be 333 KB with gzip. Neither Scrinium nor the `Caddyfile` in `deploy/` compresses it, so a phone
loads all of it before it shows the first message. And nobody learns by themselves when a package that reads mail from strangers has a known hole.

**Built on 2026-12-31.** Compressing saves 58 % the first time, and loading pages later another 60 KB before the inbox shows. There is no Dependabot; the decision log says why. The workflow for
known holes stands by itself, so it needs no list of exceptions.

Needs v0.20.0 to be out. Read "Typed routes" in [Typed routes and queries](../architecture/api.md) and
[The installed app](../architecture/notifications.md) first.

## Smaller on the way

- **Only what is the same for everyone is compressed:** the built files of `web/dist`, and the languages under `/locales/`. **Never an answer of the API:** what
  someone else can put into a compressed answer, such as the text of a mail, can give away a secret next to it by its size (BREACH). The stream of events stays
  as it is, too, because it must not wait for more.
- **Compressed once, not for each request.** `make web` writes `.br` and `.gz` next to each file, with what Node has for it, and both are embedded. Go only picks
  one by `Accept-Encoding`. A language from the data directory is compressed when it is read.
- Without the compressed files, as in development, the plain one is served. Fonts and PNG stay as they are.
- `Vary: Accept-Encoding`, and the same `Cache-Control` and `Content-Type` as before. A proxy that compresses by itself must not do it twice.

## Smaller at the start

- **Pages that are not needed for the inbox load when they are opened:** settings, calendar, tasks, contacts, and the editor for formatted text. `import()` and
  `lazy` of React are enough. The plan says with numbers which cuts are worth it: ten small files are slower than two.
- **Nothing flickers.** What someone will probably open next is loaded as soon as the first page is there and the browser has nothing to do. The offline page does not change.
- **An update while Scrinium is open:** the files of the version before are gone then, and a page that was not loaded yet cannot be. Whoever opens it gets the line
  "new version" (`NewVersion.tsx`), not an empty page or an endless wait, and **nothing that was written is lost.** Without a connection, it says so, and tries again.
- `checkVersion` in `install.ts` knows a version by the name of its script. That has to stay right with several.

## Known holes in packages

- **`govulncheck` in CI,** with a fixed version and run with `go run`, like sqlc, so that it is not in `go.mod`. It only fails for code that Scrinium
  really calls. `npm audit --omit=dev` for what the browser gets.
- **Every week as well,** because a hole becomes known without anyone changing the code. A release must not wait for a hole that nobody can close yet: the plan
  says how to leave one out, with a reason and a date.
- **Suggestions for updates by Dependabot,** once a week and grouped, for Go, npm and the actions of CI. Only if the owner wants it, because it opens pull requests on GitHub. An
  update changes the list of licences (`make licenses`), so its test fails until someone has run that. How to finish such a pull request goes into `docs/development.md`.

## Out of scope

Compressing answers of the API. A service worker that keeps the program. Vite 8 and TypeScript 7, which are updates of their own. A smaller font.

## New dependencies allowed

None. `govulncheck` is a tool that CI runs.

## Tests

- Each kind of file with `br`, `gzip`, both, neither, and `br;q=0`. What is unpacked is the same as the plain file.
- No route under `/api/` ever answers with a `Content-Encoding`: take all of them from the table.
- In the browser: opening each page by its address and from the inbox, with slow answers (`SCRINIUM_TEST_SLOW`), and a file that is missing while a draft is open.
- Before and after, in the summary: bytes until the inbox is there, the size of the binary, and the time on a slow connection.
