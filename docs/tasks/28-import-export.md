# 28 · Import and export

Bring calendars and contacts in from files, and save them as files at any time.

Read "Calendar and contacts" in `docs/architecture.md` first, then `internal/davstore/write.go`,
`internal/calendar/ics` and `internal/contacts/vcard`.

## Facts

- The copy in SQLite has every object as the server sent it (`dav_objects.data`), so an export
  needs no server.
- `Session.CreateAgain` stores an object with a UID from elsewhere, at a path that depends on the
  UID. RustiCal 0.20.3 takes the UID of a deleted object only at its old path again.
- One object on the server has one UID: a series and its changed occurrences belong together. A
  file has all events of a calendar in one `VCALENDAR`.
- Servers get one request per object. 5000 events are 5000 requests.

## Export

- For a calendar: one `.ics`. For an address book: one `.vcf`. For everything: a ZIP with one
  file for each (`archive/zip`), in the settings.
- **Nothing is left out or changed:** unknown properties, alarms, time zones, photos. Two time
  zones with the same name but another description must not be mixed up.
- `X-SCRINIUM-…` parameters stay out: they only mean something here.
- The answer is streamed, so a large calendar takes no memory. It is a download with a name like
  `Work 2026-12-24.ics`, and `no-store`.
- Mail is not exported: it is on the mail server, and any mail program can fetch it from there.

## Import

- Files: `.ics` and `.vcf`, also several at once, and ZIP files with these, as Google gives them.
  Up to 50 MB. Limits for the contents of a ZIP: number of files, size after unpacking. Names
  in it are only shown, never used as paths.
- vCard 2.1, 3.0 and 4.0, with the encodings that `vcard` reads. For contacts, also CSV from
  Google and Outlook: only the columns that are known by name. The others are named before
  anything is stored.
- **First a look, then storing.** The server reads the file and says:
  - how many are new, how many exist already and are the same, how many exist and differ;
  - what cannot be read, with title or line, and why;
  - what is no event or contact, such as tasks. These are left out.
- The user chooses the calendar or address book, or a new one, and for those that differ:
  leave them (default) or replace them. Nothing is replaced without this choice.
- **The same** is decided by the UID within the chosen calendar. For contacts without a UID: the same
  name and one address or number in common. If the UID exists in another calendar of the user,
  say so and leave it out.
- Events without a UID get one that depends on their content, so that a second import finds
  them.

## Nobody gets mail

- **An import never sends invitations,** and nobody counts as not invited yet. Events with
  participants keep them. If the user is the organiser, the participants count as told, as with
  events of other programs.
- `METHOD` is removed: a file is not an invitation. An invitation belongs into the message
  view (task 19).
- Reminders of events that are over do not come (`shown_reminders`).

## Storing

- In the background, a few at the same time, with progress in the browser through the event
  stream. The page can be closed.
- The sync must not get in the way, nor the import in the way of the sync (see `edited` in
  `internal/davstore/sync.go`).
- **It can be stopped, and it can break off.** What is stored stays. A second import of the
  same file goes on where it ended, since the others are the same by then.
- At the end: how many were stored, and a list of what the server has refused, with the reason.
- **Undo:** within the hour, everything that was new can be deleted again, unless it has changed
  since. What was replaced comes back.

## Security

- Files come from strangers. All limits of the parsers apply, and the fuzz tests cover reading
  files with many objects.
- What is stored goes through the same checks as an edit: what cannot be read again is not
  stored. The rest stays as it is.
- CSV: a value that begins with `=` or `+` is text here. Nothing is calculated.

## Out of scope

Mail, tasks, settings and accounts, subscribing to a calendar by its address, logging in to Google
to fetch data, merging duplicates, regular backups (see `docs/calendar.md`).

## New dependencies allowed

None. `archive/zip` and `encoding/csv` are in the standard library.

## Tests

- **There and back:** export, delete, import: the same objects. With random ones, too.
- Files as Google Calendar, Google Contacts, Outlook, Apple Calendar and Contacts, Thunderbird
  and Nextcloud write them, made by hand after their pattern, without data of real people.
- Damaged files, 10,000 events, a series with 500 exceptions, two calendars with the same UID,
  ZIP bombs, wrong encodings.
- Breaking off at any point, twice the same file, a sync meanwhile, undo.
- No mail goes out, checked with the outbox.
- Radicale and RustiCal.
- Manual test in the browser in English and German, also at phone width. Real exports go under
  "Not verified", with a checklist for the user.
