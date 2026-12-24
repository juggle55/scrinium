# 31 · One file per language

Everything that depends on a language moves into one JSON file per language. A
new language is a new file in a directory and nothing else: no change to the
code and, for whoever runs Scrinium, not even a new build. Users notice nothing:
English and German read exactly as before.

Read "Languages" in `docs/architecture.md` first. It describes the result; this
brief says how to get there.

## The rule

**No text, word or pattern of a language remains in the code**, neither for
showing nor for recognising. When this task is done, `grep` finds German only in
`web/locales/de.json` and in tests. The code may know that languages exist, but
never which.

## What moves

Everything that is in a language today, found with `grep` on 24 December:

| Where | What |
|---|---|
| `web/src/i18n/en.ts`, `de.ts` | the interface |
| `web/src/i18n/server.de.ts`, `serverEnglish.ts`, `internal/phrase/phrases.go` | what the server says |
| `web/src/calendar/words.ts` | sentences about repetitions |
| `internal/phrase/notifications.go` | `NotificationWords`, `EventWords` |
| `internal/phrase/answers.go` | `AnswerWords`, `InviteWords`: messages that answer or send invitations |
| `internal/mail/mime/compose.go` | `Wording`; the prefixes Scrinium writes (`Re:`, `Fwd:`) and those it recognises (`replyPrefix`, `forwardPrefix`) |
| `internal/mail/mime/quotation.go` | the lines that start a quoted original (`originalLine`) |
| `internal/mail/sync/fetch.go` | names of folders by purpose, for servers without SPECIAL-USE (`roleNames`) |
| `internal/mail/cache/search.go` | names of folders that the search accepts (`folderNames`) |
| `internal/transfer/csv.go` | German names of the columns in contacts that Outlook and Google export (task 28) |
| `internal/auth/auth.go` | the constants `English` and `German` |
| `internal/server/compose.go`, `organize.go`, `invitations.go`, `internal/push/service.go`, `reminders.go` | `if language == German` |

`grep` again before starting, and add what is missing here.

## The files

- `web/locales/<code>.json`, nested by area as `en.ts` is today (`login`,
  `mail`, `event`, …), and in addition:
  - `meta`: `name`, the language's own name ("Deutsch"), and `dir`, `ltr` for
    now. Nothing reads `dir` yet. **A file without `meta.name` is not offered as
    a language**, but its lists for recognising are used (see below).
  - `server`: the phrases of `phrases.go`, by code. **`en.json` becomes the
    source of the English texts**: `define` keeps only the code, and a test fails
    if a code has no English text, or if `en.json` has one that no `define` uses.
  - `notification`, `event` (reminders), `answer`, `invite`: what the structs in
    `internal/phrase` hold today.
  - `quote`: what `Wording` holds, and the prefixes Scrinium writes. Dates stay Go
    layouts (`02.01.2006 15:04 -0700`); `docs/translating.md` explains them.
  - `folders`: what the sidebar calls folders with a purpose.
  - `recognize`: lists for reading what other programs wrote. Reply and forward
    prefixes, the lines above a quoted original, names of folders by purpose,
    and the names of columns in exported contacts.
    **Scrinium uses the lists of all files together**, whatever the user's
    language: a German mailbox has to be understood by an English user. So
    `sv` in `replyPrefix` today becomes a `sv.json` with only `recognize`.
- **Keep the keys and the shape of `t`**, so that the components change as
  little as possible: a text without arguments stays a string (`t.save`), one
  with arguments becomes a function that takes them by name
  (`t.badAnswer({ path, status })` instead of `t.badAnswer(path, status)`).
- Values are the subset of ICU MessageFormat in the architecture:
  `{count, plural, one {# message} other {# messages}}`. What a message cannot
  do, such as joining a list or formatting a date, the caller does with `Intl`
  and passes in as an argument.

## Reading messages

- Our own parser and formatter: `web/src/i18n/message.ts` and
  `internal/locale`. Placeholders, `plural` (`#`, `=n`, the categories `zero`,
  `one`, `two`, `few`, `many`, `other`), `select`, and the apostrophe escapes of
  ICU. `other` is required in both. Anything else is an error that names the
  file and the key.
- Plural categories: `Intl.PluralRules` in the browser,
  `golang.org/x/text/feature/plural` in Go.
- Both pass the same cases in `web/locales/testdata.json`: message, language,
  arguments, result or error.
- Each message is parsed once, when its language is loaded.

## Loading

- **The server has all languages.** Package `web` embeds `locales/*.json` next to
  `dist`. In addition `internal/locale` reads `$SCRINIUM_DATA_DIR/locales/*.json`
  at startup. A file there adds a language, or replaces single texts of one that
  is built in. That way whoever runs Scrinium can add or correct a language
  without building it.
- A built-in file that cannot be read stops the start, with file and key; the
  tests read every one, so this does not reach a release. A file in the data
  directory that cannot be read is left out, with a warning in the log that
  names file and key, and Scrinium starts.
- **The browser gets languages from the server:** `GET /locales/` lists them,
  `GET /locales/<code>.json` gives one, merged, with an ETag. Both need no
  session, because the login page is translated too, and both are routed before
  the frontend. English is also in the bundle, as the fallback and for when the
  server cannot be reached. A key that a language does not have is shown in
  English.
- `auth.Language` accepts "" and every language that has a file with
  `meta.name`. The settings list the same, by `meta.name`.
- Every `if language == German` becomes a lookup in `internal/locale`.

## Checks

- `make types` writes `web/src/i18n/keys.ts` from `en.json`: the shape of `t`,
  with the names of the arguments, `number` for those of `plural`, `string` for
  the others.
- `make locales`, also run by `make test`: for every file except `en.json`,
  what is missing, what is no longer in `en.json`, arguments that differ, and
  messages that do not parse. It fails for `de.json`. For other files it prints
  how much is translated.
- **A test fails on letters outside ASCII in Go and TypeScript code**, outside of
  tests, `web/locales` and comments. An exception needs a comment on the same
  line that says why. Searches still fold letters, but with the
  rules of Unicode, not with a list of our own (`replaceAll("ß", "ss")` in
  `web/src/contacts/contacts.ts`).
- **A pseudo-language** finds texts that are still in the code: `make locales`
  writes `web/locales/testdata/pseudo.json`, in which every text of `en.json` is
  `⟦…⟧` and a third longer. In development it can be chosen like a language.
  Every text on the screen without the brackets is in the code. Go tests check
  notifications, answers and quotes with it.

## Moving the texts

- Convert, then delete the old files and structs: there must be no second place
  for texts.
- `describeRule` in `web/src/calendar/words.ts` builds its sentence from keys
  under `event.rule`. The functions per language go away. A rule that the keys
  cannot express says only that the event repeats, as unusual rules do today.
- **No text may change.** Before deleting the old ones, render every text with
  sample arguments from the old and the new, with a script that is not
  committed. Say in the PR that they matched, or list what differs and why. The
  same for the lists: recognised are exactly the same prefixes, lines and folder
  names as before.
- Commit by area (interface, server, notifications and answers, quotes and
  recognising), so that the PR can be read.

## `docs/translating.md`

For contributors and for whoever runs Scrinium, in plain words:

- Start a language: copy `en.json` to the code of the language, set
  `meta.name`, translate, run `make locales`, choose the language in the
  settings, open a pull request.
- Without building: put the file into `locales/` in the data volume and restart.
  Single texts can be corrected the same way, with a file that has only those.
- Plurals with an example in English and one with more categories, a link to the
  CLDR plural rules, the Go date layouts in `quote`, and what `recognize` is for.

Link it from the README.

## Out of scope

Right-to-left layout, a translation platform, new languages for the interface,
translating the docs, the log or the command line.

## New dependencies allowed

None. `golang.org/x/text` becomes a direct dependency; it is one already,
through go-message. No npm package.

## Tests

- `testdata.json`: plurals in English and German, Polish or Russian with `few`
  and `many`, `=0`, a `select` with a `plural` inside, `#` outside of a plural,
  apostrophes, a missing argument, a missing `other`, unbalanced braces.
- A language with only `meta` works and shows English everywhere. A file with
  only `recognize` is not offered, but its prefixes are recognised.
- A file in the data directory adds a language, replaces one text of `de.json`,
  and, when it is broken, is left out with a warning.
- `make locales` finds a missing key, an obsolete one, a renamed placeholder,
  and a placeholder that became a plural.
- The test against letters outside ASCII finds an umlaut in a Go file of a test
  fixture.
- Notifications, reminders, answers to invitations, the lines above quotes and
  the names of folders in German come from `de.json`.
- Manual test in the browser in English, German and the pseudo-language: nothing
  reads differently in English and German, and in the pseudo-language every text
  has its brackets.

## After this task

Change the rule about texts in `CLAUDE.md`: everything that depends on a
language belongs in `web/locales/`, English in `en.json` and the same in
`de.json`, with "du"; nothing of a language in the code. Correct "Languages" in
`docs/architecture.md` where the code turned out differently.
