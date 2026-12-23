# 12 · Calendar sync

Keep a complete copy of all events in SQLite and answer "what happens between
these two moments?" from it. The calendar pages follow in task 13; this task ends
at the API.

Read "Calendar and contacts" in `docs/architecture.md` first.

## Sync

- **One goroutine** for all users, every two minutes and right after Scrinium's
  own writes. One user's broken login does not hold up the others.
- **Cheap when nothing changed:** one `PROPFIND` on the home set returns names,
  colours and `sync-token` of all calendars. New and deleted calendars show up
  there, too.
- **Changes:** `sync-collection` (RFC 6578) with the stored token, then
  `calendar-multiget` for the changed events, in batches. Store the token in the
  same transaction as the last batch.
- **Compare everything** at the start, once a day, if the server refuses the
  token, and if it has none: `PROPFIND` for the ETags, load what differs, delete
  what is gone. This is needed even with tokens: RustiCal answers an invalid one
  with the full list instead of an error, so deleted events would stay forever.
- **Errors:** wait longer after each failure, like the mail sync. A refused login
  stops the sync until the login is changed. Show both in the settings.
- **An unreadable event** is stored, counted and skipped. It must not stop the
  sync or be loaded again until it changes.
- **Live updates** through the existing events: only that something changed.

## Data

- `dav_objects`: calendar, `href`, ETag, UID and the original text, unchanged.
- `events`: what lists need, and the first and last moment of the whole series,
  indexed. A series without an end has no last moment.
- **No table of occurrences.** Repeating events are calculated for the requested
  range. 1000 series of ten years took about 0.2 s for six weeks; put the numbers
  for the real code in the PR.
- The tables can be dropped at any time; the next sync fills them again.

## Reading events

`go-ical` parses, `rrule-go` calculates repetitions. What they do not do:

- **One object can hold several events** with the same UID: the series and
  changed occurrences (`RECURRENCE-ID`). These replace the original occurrence,
  also if they were moved into or out of the requested range. There are objects
  with changed occurrences only.
- **Extra dates** (`RDATE`) are ignored without an `RRULE`. `EXDATE` removes
  occurrences.
- **Time zones:** `go-ical` only knows IANA names. Outlook writes names like
  "W. Europe Standard Time": translate them with the table of the Unicode CLDR.
  For any other name use the event's own `VTIMEZONE`. If nothing helps, treat the
  time as local.
- **Local times** without a zone apply in the browser's zone, and **all-day
  events** are dates, not moments. Neither may move to another day, whatever the
  zone. The end of an all-day event is not included.
- **Summer time:** a daily event at nine stays at nine.
- `UNTIL` as a date on an event with a time includes that day, although the
  standard does not allow this form.
- **Limits:** a rule that repeats every second took 15 s to calculate. Do not
  calculate rules for seconds and minutes, only show the first occurrence. Stop
  all others after a fixed number of steps, and limit the occurrences per answer.
  Both are visible in the answer, not silent.
- Tasks, journals and free/busy objects are ignored.

## API

- `GET /api/v1/calendar/events?from=…&to=…&timeZone=…`: occurrences of all
  calendars of the user, sorted, at most about a year at once. Each has the ids of
  event and calendar, its original start as a key for the occurrence, start, end,
  all-day, title, place, and whether it repeats or was cancelled.
- `GET /api/v1/calendar/events/{id}`: all details, for one occurrence if its key
  is given. Description, place and participants are text; the server does not
  return HTML.
- `GET /api/v1/calendars` also returns the state of the sync.

## Out of scope

Pages in the browser (task 13), writing (task 14), search (M5), tasks,
reminders, subscribed calendars, WebDAV Push.

## New dependencies allowed

`github.com/emersion/go-ical` and `github.com/teambition/rrule-go`. The table of
time zone names is generated once and checked in, with its licence notice. The
container image needs time zone data (`time/tzdata`).

## Tests

- Table tests for every point under "Reading events", with the browser in
  several zones, among them `Pacific/Kiritimati` and `America/New_York`, and both
  changes of summer time.
- Files as Google, Apple, Outlook, Thunderbird and DAVx5 write them. Write them
  by hand after their pattern; no real data.
- **Radicale and RustiCal:** first sync, changed, new and deleted events, new,
  renamed and deleted calendars, a rejected token, 5000 events.
- A lost connection in the middle of a first sync and a restart lose nothing.
- Users only get their own events.
- Titles and other contents of events never appear in the log.
- A fuzz test for reading events: no panic, and an answer in bounded time.
