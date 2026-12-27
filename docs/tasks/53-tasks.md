# 53 · Tasks

Lists with things to do, with a due date and a reminder, on the calendar server, so that phones have
them, too.

Read "Calendar and contacts", "Reminders" and "Sharing" in `docs/architecture.md` first, then
`internal/calendar/calendar.go` (`Kind`), `internal/calendar/ics/edit.go`,
`internal/dav/discover.go` and `internal/davstore`.

This can become two pull requests: the server, and the pages.

## Facts

- A task is a `VTODO` (RFC 5545, 3.6.2). A list is a calendar whose
  `supported-calendar-component-set` has `VTODO`. Tried on 2026-12-26: Radicale 3.9.4 and RustiCal
  0.20.3 create such lists with `MKCALENDAR` and keep `RRULE`, `RELATED-TO`, `VALARM` and `X-`
  lines.
- **Both also accept an event in a list that is only for tasks.** So Scrinium has to look at the set
  itself, and never offers a list for what it is not meant for.
- `Prop.isEventCalendar` leaves out lists that are only for tasks. A calendar that says nothing, or
  that names both, can have tasks already. Then they are in `dav_objects`, but in no index: `read`
  returns none for an object without events.
- `dav_collections` is unique by user and path, so a calendar with both is one row, not two.
- Everything that works for calendars asks for the kind `calendar`: the list, the choice in the form
  for events, imports, exports, shares, subscriptions, the search and the birthdays of RustiCal.

## On the server

- **One kind, two uses:** a calendar notes whether it takes events, tasks, or both. A new index for
  tasks next to `events`, filled for what is stored already as `contacts.birthday` was. Nothing is
  loaded from the server again for that.
- **Lists of only tasks** never show in the calendar or in the form for events, and the other way
  round. Go through every query that asks for calendars, and write into the plan what each of them
  does.
- **Fields:** title, notes, due (a day, or a day with a time), start if another program has set one,
  priority (none, high, medium, low), done and when, reminder, repetition, the task it belongs to
  (`RELATED-TO`). All else stays byte for byte, as with events.
- **Done** sets `STATUS`, `COMPLETED` and `PERCENT-COMPLETE` together, and undoing removes them
  together.
- **A repeating task:** programs do this in different ways. Compare Tasks.org, jtx Board, Apple
  Reminders and Thunderbird first, and say in the plan which way is read by all of them. Doing one
  must never end the series by mistake.
- **Writing** is as for events: only changed lines, `If-Match`, the conflict with both versions,
  undo after deleting.
- **Reminders** use what is there for events (`internal/push/reminders.go`). `RELATED=END` counts
  from the due date. What is done does not remind.
- Access, shares and read-only as for calendars, also for `CLASS:PRIVATE`: what shows of it to
  others is only that there is a task.

## Pages

- **A part of its own** next to mail, calendar and contacts, if at least one list exists or the user
  turns it on. Whether four parts fit into the bar at the bottom of a phone is decided in the plan,
  with a picture.
- Views: today (with what is overdue), soon, one list, and what is done. A task is added with one
  line and `Enter`, and ticked off with one click, with undo.
- The day a task is due, the calendar shows it above the hours, with a box to tick. That can be
  turned off.
- Below a task are those that belong to it, one level deep. Deeper ones show at that level, and keep
  their place on the server.
- **From a message:** "Make a task of it" takes the subject and a link that opens the message in
  Scrinium. A message that is gone or moved is found by its `Message-ID`, or the page says so.
- The search finds tasks. Shortcuts, both themes, phones, as everywhere.

## Out of scope

Assigning tasks to others, attachments, time spent, boards, an order of one's own by pulling, a view
of all users' tasks, notes (`VJOURNAL`).

## New dependencies allowed

None.

## Tests

- Both servers: lists of only tasks, of only events, of both, and without a word about it.
- Tasks as Tasks.org, jtx Board, Apple, Thunderbird and Nextcloud write them, there and back.
- A calendar whose tasks were stored before the update.
- Due today in another time zone, across the change of the clocks, without a time.
- Done, undone and deleted while someone else changes the same task.
- 5,000 tasks: the page in less than 0.1 s.
- Every route in the tables for ids, shares and read-only accounts.
- Manual test in English and German, also at phone width, and with one real app on a phone.
