# 14 · Edit events

Create, change, move and delete events and calendars. The calendar server gets
every change first, then the cache.

Read "Writes" under "Calendar and contacts" in `docs/architecture.md` first.

## Behaviour

- **Form:** title, calendar, start and end, all-day, time zone, place,
  description, repetition, one reminder. Clicking a free time in the calendar
  opens it with that time, `c` with the next full hour.
- **Repetition:** daily, weekly on chosen weekdays, monthly by date or weekday
  ("last Friday"), yearly; every n; without an end, until a day, or n times. Rules
  the form cannot show are described in words and stay as they are.
- **Repeating events:** change or delete "only this event" or "all events".
  - One occurrence becomes an event of its own with `RECURRENCE-ID`, or an
    `EXDATE` when deleted.
  - Changing the title of all leaves changed occurrences alone. If the time or
    the rule changes, they no longer fit: say so and remove them only after the
    user agreed.
- **Moving to another calendar:** create it there, then delete the original. If
  the second step fails, say that the event now exists twice.
- **Deleting** can be undone for a few seconds, by creating the same text again.
- **Participants** are shown and kept. Scrinium sends no invitations or answers,
  and the form says so if there are any.
- **Calendars:** create, rename, change the colour, delete. Deleting asks for the
  name, because it cannot be undone.
- Read-only calendars offer none of this.

## Writing

- **Nothing gets lost:** change the original text, not a new event made from the
  form. Reminders, participants, categories, attachments and unknown `X-` fields
  survive, also in the other occurrences.
- **Preconditions:** `If-None-Match: *` for new events, `If-Match` for changing
  and deleting. The browser sends the ETag it saw when the form was opened.
- **Conflict (412):** load the current version and show both. The user keeps the
  other one or overwrites it knowingly. What they typed is never lost.
- **Unclear results:** if no answer arrives, look at the server before saying that
  it failed.
- **After writing,** load the event again: Radicale stores it in a different
  form than it was sent.
- **Valid files:** new UID, `DTSTAMP`, `LAST-MODIFIED` and `SEQUENCE`. `go-ical`
  does not wrap long lines, and refuses to write an event without `DTSTAMP`, which
  others leave out. `UNTIL` of an event with a time is in UTC.
- **Time zones:** an event with a zone needs its `VTIMEZONE` (RFC 5545). Keep the
  existing one. Generate a new one from Go's time zone data and check it against
  that data for the coming years.
- Titles and texts are data: a line break or `;` in them must not become a new
  field.
- Limit the size of an event and its fields. Never log contents.

## API

- `POST /api/v1/calendar/events`, `PUT` and `DELETE /api/v1/calendar/events/{id}`,
  with the ETag, and the occurrence if only one is meant. A conflict is status 409
  with the current version.
- `POST /api/v1/calendars`, `PATCH` and `DELETE /api/v1/calendars/{id}`

## Out of scope

"This and all following", invitations by email and answering them, drag and drop,
notifications (phones do that), attachments, tasks, sharing calendars, import and
export, working offline.

## New dependencies allowed

None beyond those of task 12.

## Tests

- Against **Radicale and RustiCal:** create, change, move, delete, undo, one
  occurrence, all occurrences, and calendars. After each, the cache equals what
  the server returns.
- Changing one field of files like those from task 12 changes nothing else. Compare
  field by field, for the series and for one occurrence.
- Conflicts: changed or deleted elsewhere while the form was open, two tabs, and
  an ETag in the weak form.
- No answer after a `PUT` that worked, and after one that did not.
- Text with line breaks, `;`, `,`, `\`, emoji, and lines of over 75 bytes with
  umlauts at the break.
- Users cannot write into calendars of others, or read-only ones.
- Manual test in the browser with both servers, also at phone width.

End the summary with a checklist for real devices: a phone (iPhone or DAVx5) and
Thunderbird connected to the same Radicale. Create, change and delete events on
each side, change one occurrence of a series, and check times in another time
zone.

## After this task

M4 is complete. Update the roadmap and status in the README, and add `v0.4.0` to
`CHANGELOG.md`. The user merges and tags the release.
