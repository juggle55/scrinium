# 43 · The calendar screens

The calendar in the new shape, on a computer and on a phone, and today's events next to the
mail on wide screens. Needs task 38 for the rail, the drawer and the bar at the bottom.

Read "The interface" and "Calendar and contacts" in `docs/architecture.md` and sections 3, 5
and 6 of `docs/ui-plan.md` first, then `web/src/calendar/`. **There are no pictures of these
screens.** The pictures in `docs/ui/` show how the parts look; use the building blocks of
`web/src/ui/` and the tokens, and put screenshots into the PR.

## Facts

- `CalendarPage.tsx` has the views month, week, day and list, each with an address of its own
  (`/calendar/week/2026-12-25`). Without one, a computer starts with the week and a phone with
  the list. An open event and the form are in the state of the page, not in the address.
- An open event and the form sit in a panel on the right from 1024 px on; below, they take
  the place of the view.
- On phones the week shows three days, and the month creates no events, because its days are
  too small to hit.
- `CalendarList.tsx` (which calendars are shown, their dialog) is in the sidebar while the
  calendar is open.
- `GET /api/v1/calendar/events` gives the events between two times. The browser keeps them for
  five minutes, and live updates (`calendar.changed`) reload them.

## On a computer (1200 px and wider)

- **The rail** as in the mail, with the calendar as the chosen part.
- **The column** (272 px, where the folders are in the mail): the title "Calendar", "New event",
  a small month to jump with, then the calendars, each with its colour, a switch to show it,
  and the dialog of today. The lock of read-only calendars (task 36) shows here.
- **The small month** marks today, the days that are in view, and days with events. A click goes
  to that day in the current view. It has its own arrows, which do not move the view, and
  replaces today's date field on computers.
- **The view** has a bar on top: back, today, forward, the title (such as "21 – 27 December
  2026") with the number of the week, and the four views as chips.
- **An open event and the form** stay a panel on the right (400 px). The view keeps its place
  and its scroll position beside it.

## Between 768 and 1199 px

The rail stays; the column becomes a drawer, opened from the title, as in the mail. An open
event is a panel from 1024 px on and takes the place of the view below that, as today.

## On phones (below 768 px)

- A bar with the menu, the title and "today"; below it the four views as chips that scroll
  sideways. The date field stays, because it is the quickest way to a day far away.
- The list is first. A floating button creates an event, on the day that is in view.
- The drawer has the calendars, and settings at its foot.
- An event and the form fill the screen, with "back" on top. The form keeps its buttons in
  reach while the keyboard is open.
- Swiping sideways goes to the next and previous period in the day and three-day views. It
  must not get in the way of the back gesture at the edge of the screen, and there are always
  the buttons, too.

## Today's events next to the mail

- **Only from 1600 px on,** as a column (280 px) on the right of an open message: today's date,
  then today's events in the order of the day, all-day ones first. Events that are over are
  muted. An event shows its time, title, place and the colour of its calendar.
- If nothing is left today, a sentence says so, and the first event of tomorrow follows, if
  there is one.
- A click opens the event in the calendar; back leads to the mail with the same message open.
- A button hides the column, and it stays hidden on this device (`localStorage`, as the theme).
  The menu of the message offers it again.
- It changes at midnight and after the computer slept, uses the same queries as the calendar,
  and shows only calendars that are shown there. Without a login to a calendar server there is
  no column.
- Texts in events come from anywhere: no HTML, and a title that is too long is cut.

## What stays

All shortcuts (`calendarShortcuts`), the addresses of the views, creating by clicking a free
time, undo, answering invitations, participants, editing one event or a series, time zones and
the notices for a login that no longer works. If something has to go, the PR says so before it
is merged.

## Access

`nav` for the rail and the column, `main` for the view, one `h1`. The small month is a grid with
arrow keys, and each day says its full date and whether it has events. Moving to another period
is announced (`role="status"`), as today. Targets as in task 38.

## Out of scope

Dragging events, new views, colours beyond those of the calendars, tasks (VTODO), shared
calendars (task 42), the search for events (it stays in the one search).

## New dependencies allowed

None.

## Tests

- What shows where at 390, 768, 1024, 1280 and 1600 px.
- The small month: the days of weeks that begin on Sunday and on Monday, the change of the year,
  days with events, arrow keys.
- Today's events: over, running and coming ones, all-day ones, over midnight, in another time
  zone, none left, hidden calendars, no login, midnight while the page is open (with a clock of
  the test).
- The column stays hidden after a reload, also without storage (private windows).
- All existing tests pass, the shortcuts included.
- Manual test on a phone and a computer, in English and German, light and dark, with
  screenshots in the PR.

## After this task

Mark the calendar in section 5 of `docs/ui-plan.md` as built. Update "The interface" in
`docs/architecture.md`.
