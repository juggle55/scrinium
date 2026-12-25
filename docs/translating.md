# Translating Scrinium

Everything that depends on a language is in one file per language, in
[`web/locales`](../web/locales): `en.json` for English, `de.json` for German. A new
language is a new file. Nothing else has to change.

- [Start a language](#start-a-language)
- [Without building Scrinium](#without-building-scrinium)
- [Placeholders](#placeholders)
- [Plurals](#plurals)
- [Choosing between words](#choosing-between-words)
- [How an event repeats](#how-an-event-repeats)
- [Dates](#dates)
- [Recognising other programs](#recognising-other-programs)

## Start a language

1. Copy `web/locales/en.json` to the code of your language, such as `fr.json` or
   `pt-BR.json`.
2. In `meta`, set `name` to what the language calls itself, such as `Français`. Only
   files with a name can be chosen. `dir` is for later; leave it at `ltr`.
3. Translate the texts. The names on the left stay as they are. You can stop at any
   time: delete what is not translated yet, and Scrinium shows it in English.
4. Run `make locales`. It says what is missing and what cannot work, such as a
   placeholder with a wrong name.
5. Start Scrinium, and choose the language in the settings, under "Appearance".
6. Open a pull request.

Text between `` `backquotes` `` is shown as code. HTML does not work. Texts that are
hard to understand on their own are easier to find with the **pseudo-language**: `make
dev-api` offers "⟦Pseudo⟧" among the languages, which shows every text in brackets.

## Without building Scrinium

If you run Scrinium, put your file into the directory `locales` in the data volume
(`$SCRINIUM_DATA_DIR/locales/fr.json`) and restart Scrinium.

You can also change single texts of a language that is there already. The file then
has only those:

```json
{ "views": { "inbox": "Alle Eingänge" } }
```

Save this as `de.json`. A list, such as those in `recognize`, is replaced as a whole. If
Scrinium cannot read a file, it leaves it out and starts without it; the log names
the file and the text.

## Placeholders

Words in braces are filled in: `"Not saved: {reason}"`. Keep the names, but put them
where your language needs them. You can leave one out, or use it twice.

An apostrophe is an ordinary character. Only right before a brace, or a `#` in a plural,
it has a meaning: `'{'` shows the brace itself. Two apostrophes `''` show one.

## Plurals

English has two forms, one for 1 and one for everything else:

```json
"events": "{n, plural, one {# event} other {# events}}"
```

`#` stands for the number. Your language may have more forms, or only one. This is
Polish, which has three for whole numbers:

```json
"events": "{n, plural, one {# wydarzenie} few {# wydarzenia} many {# wydarzeń} other {# wydarzenia}}"
```

The forms are called `zero`, `one`, `two`, `few`, `many` and `other`. The
[plural rules of the CLDR](https://www.unicode.org/cldr/charts/latest/supplemental/language_plural_rules.html)
list which ones a language has, and for which numbers (the "cardinal" ones). `other` is always
needed. For a certain number, write `=0` or `=1`:

```json
"deleteForGood": "{n, plural, =1 {Delete this message for good?} other {Delete # messages for good?}}"
```

Some English texts have a plural with only `other`, such as
`{n, plural, other {# selected}}`. English needs no more there, but your language can use all
its forms.

## Choosing between words

`select` chooses by a value that is not shown:

```json
"weekday": "{weekday, select, mon {Monday} tue {Tuesday} … other {Sunday}}"
```

Translate what is in the inner braces. The words before them (`mon`, `tue`) and
`other` stay. Plurals and choices can be inside of each other.

## How an event repeats

The texts under `event.rule` are the parts of one sentence. Each gets what was said
so far as `{every}`:

| Text | Example |
|---|---|
| `every` | Every 2 weeks |
| `onWeekday`, `onDays` | Every 2 weeks **on Monday** |
| `inMonths` | Every year on day 24 **of December** |
| `times`, `until` | Every day**, 5 times** |

They get more than English needs, so that others can say it in their own way. German
makes "Jeden Montag" of `onWeekday` when `interval` is 1. That is why the English text has
cases that look the same.

`listComma` and `listAnd` join several days: "Monday, Wednesday and Friday".

## Dates

The interface writes dates as the browser does for a language. Only what the server
writes, such as notifications and the line above a quoted message, has a pattern in the file. A
pattern shows how it writes this moment: **Monday, 2 January 2006, 15:04:05, seven hours
behind UTC**.

| Part | Write |
|---|---|
| Day | `2`, or `02` for always two digits |
| Month | `1`, or `01` |
| Year | `2006` |
| Hour and minute | `15:04` (24 hours) or `3:04 PM` |
| Difference to UTC | `-0700` |
| Time zone | `MST` |

So `02.01.2006 15:04` is how German writes it. Everything else stays as it is. `Jan` and `Mon`
work, too, but are always in English, so use numbers.

## Recognising other programs

`recognize` is not shown. It has the words that other programs write in your
language, so that Scrinium understands them:

- `replyPrefixes`, `forwardPrefixes`: what stands before a subject, such as `AW` and `WG`,
  without the colon.
- `originalLines`, `forwardedLines`: the line above an earlier or a forwarded message.
- `headerLines`: how Outlook begins the header above an earlier message, such as `Von`.
- `folders`: names of folders on mail servers that do not say which one is for sent mail
  or for the trash.
- `contacts`: the names of the columns when Outlook or Google export contacts.

**Scrinium uses these lists of all languages together**, whatever the user reads. So
they are useful without a translation: `sv.json` has only the prefix `SV`. Leave out what
you do not know, and do not copy the English words.
