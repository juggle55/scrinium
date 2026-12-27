# 58 · Cleaning up the code

Go through the whole codebase once, and leave it smaller and easier to read. **Nothing that a user
sees changes,** and nothing about the database: that is task 59.

Needs tasks 53 to 57, so that nothing else is being built meanwhile. Read all of
`docs/architecture.md` first.

## First a look at everything

Read every package and every folder of `web/src`, and write down what is wrong before changing
anything: what, where, why it matters, and how large the change is. Show that list, sorted by what
it is worth. What is only a matter of taste is not on it.

What to look for:

- **Dead code:** functions, types, routes, queries, texts in `web/locales`, tokens, icons, options
  and environment variables that nothing uses. Prove it, for example with `deadcode` run once from
  outside of the repository, and by building without it.
- **The same thing twice:** helpers, checks, dialogs and tests that were written again for mail,
  calendar, contacts and tasks. One place, if that is shorter and not only more abstract.
- **What has grown too large,** such as `RichEditor.tsx`, `Compose.tsx`, `ics/organize.go`,
  `ics/edit.go`, `mail/send/outbox.go` and `fakeApi.ts`. Divide it only where there is a seam.
- **Exceptions that are no longer needed:** for old versions, for servers and for browsers. Those for
  updates from released versions stay.
- **Rules of `CLAUDE.md` that the code breaks,** and rules that are no longer true.
- **Errors that are swallowed,** goroutines without an end, contexts that are not passed on, and
  timers, listeners and object URLs in the browser that are not cleaned up.
- **Dependencies:** what is used, whether it is still needed, and known vulnerabilities
  (`govulncheck`, `npm audit`). Update what is safe, in commits of their own.
- **Tests** that test nothing, that depend on time, or that are slow for no reason. Run the pages
  with `SCRINIUM_TEST_SLOW`.

## Then the changes

- Many small commits, each with one topic, and all tests after each. Moving code and changing it are
  two commits.
- A bug that turns up gets a test and a commit of its own, and a line in the changelog.
- `docs/architecture.md` has over 2,000 lines. Divide it by topic into `docs/architecture/`, with a short
  overview in the old place, and take out what is no longer true. Links from the briefs, the code and
  `CLAUDE.md` have to work. The decision log stays complete.

## Out of scope

Tables, columns and what is in them (task 59), new features, another framework or library, new looks,
formatting whole files.

## New dependencies allowed

None. Tools that only look at the code are run from outside and stay out of `go.mod` and `package.json`.

## Tests

- All tests before and after, with all four servers and in the browser. None is removed without a
  reason in its commit.
- Before and after: lines of code, size of the binary, of the image and of the JavaScript, time until
  the first page, memory when idle. Nothing gets worse without a reason.
- Pictures of all pages before and after, light and dark, wide and on a phone: no difference.
- Manual test in English and German.
