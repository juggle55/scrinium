# Languages

The interface is in English and German. Users choose one in the settings, or
leave it to the browser, as on the login page. Dates and numbers follow the
language, but look as in the region of the browser; which day a week starts with
only depends on the browser. The log, the command line and the docs are in English.

**Every language is one file, and nothing of a language is in the code.**
`internal/locale` reads the files on the server, `web/src/i18n` in the browser.

- `web/locales/<code>.json` holds everything a language needs: the interface,
  what the server says (`server`), notifications, answers to invitations, the
  lines above quoted messages, the names of folders, and lists for recognising
  what other programs wrote (`recognize`: prefixes such as "AW:", lines such as
  "Ursprüngliche Nachricht", folder names). `en.json` is the source. `de.json`
  is kept complete by the project, with "du".
- **A new language is a new file.** The files in `web/locales` are built in.
  Files in `$SCRINIUM_DATA_DIR/locales/` are read at startup as well, and add a
  language or replace single texts, so whoever runs Scrinium needs no build for
  it. A broken file there is left out with a warning.
- **The server has the languages, the browser asks for them:** `GET /locales/`
  and `GET /locales/<code>.json`, without a session, because the login page is
  translated. English is also in the bundle, as the fallback. Missing texts are
  shown in English.
- The languages in the settings, and what `user_settings.language` accepts, are the files
  with a `meta.name`. A file without one is no language of the interface, but
  its lists for recognising count. **Recognising uses the lists of all files,**
  whatever the user's language.
- **Message format:** values are ICU MessageFormat, limited to placeholders
  (`{name}`), `plural` (with `#`, `=0` and the categories of the language) and
  `select`. The parser is our own, in TypeScript and in Go, and both are tested
  with one list of cases (`web/locales/testdata.json`). Plural categories come
  from `Intl.PluralRules` in the browser and `golang.org/x/text/feature/plural`
  on the server. Numbers are shown as they are, without separators. Lists of days
  are joined with `listComma` and `listAnd` under `event.rule`, because
  `Intl.ListFormat` would write "a, b, and c" for some readers of English.
- **Texts have to fit the English ones:** a placeholder that English does not have,
  or a plural of what is no number there, is a mistake. The other way round is
  fine, so English texts pass more than they need where other languages may need it.
- How an event repeats is put together from keys under `event.rule`, by
  `sayRule` in `web/src/calendar/words.ts`. Rules that are too unusual only say
  that the event repeats.
- Text between `backquotes` is shown as code (`<Marked>`). No HTML in
  translations.
- **Checks:** `make types` writes `web/src/i18n/keys.ts` from `en.json`, so a
  wrong key or a missing placeholder value does not compile. `make locales`,
  part of `make test`, reports for every other file what is missing, what is no
  longer in English, and placeholders or plural arguments that differ; in
  `de.json` that fails the test. A test fails on letters outside ASCII in the
  code, unless a comment on the line says why (`// letters: …`), and another on a key
  that the Go code asks for and `en.json` does not have. A pseudo-language, in which
  every text is in brackets, shows on screen what is still in the code; `make dev-api`
  offers it.
- **The server** says only what is listed in `internal/phrase/phrases.go`, by code;
  the texts are under `server`. The API sends the code, the details and the English text, as does the outbox in
  the database. The browser translates it with the `server` part of the file
  and shows the English text where it does not know the code. What mail servers
  and providers say is quoted and stays as it is.
- `docs/translating.md` tells contributors and those who run Scrinium how to
  start a language and check it. Translation platforms such as Weblate read
  this format, so one can be connected later.
