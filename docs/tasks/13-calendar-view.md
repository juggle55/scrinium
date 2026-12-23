# 13 · Calendar view

Show the events of task 12 in the browser: month, week, day and a list. Read
only; editing follows in task 14.

## Views

- **Month:** six weeks, events as bars or lines, "3 more" opens the day.
- **Week and day:** hours down the side, all-day events on top. Overlapping
  events share the width. A line marks the present, and the view starts at the
  working hours.
- **List:** the coming events by day. This is the default on phones, where the
  week shows three days.
- **Event details** open on click: time, calendar, place, description,
  participants with their answers, repetition in words, reminders. Links in texts
  can be clicked, but only `http`, `https` and `mailto`. Everything else is shown
  as plain text.
- Cancelled events are crossed out. Events of several days run across them.

## Behaviour

- **Calendars** are listed in the sidebar with their colours, and can be hidden.
  This is stored per user on the server, not on the calendar server.
- **Colours** come from the server, also as `#rrggbbaa`. Text on them must stay
  readable in light and dark mode.
- **Addresses:** `/calendar/week/2026-12-23`. Reloading and going back work. No
  titles in the address.
- **Browsing:** previous, next, today, and a date to jump to. Neighbouring ranges
  are loaded in advance, so that moving on shows no empty page.
- **Time zone** is the browser's. If the event has another one, the details also
  show its own time.
- **Week start and hours:** from the browser's language, Monday if it does not
  say. Week numbers according to ISO 8601.
- **Midnight and summer time:** the marked day moves on by itself, and days with
  23 or 25 hours are drawn correctly.
- **Live updates** reload the visible range without jumping or closing the open
  event.
- **Keyboard:** `t` today, `j`/`k` next and previous, `m`, `w`, `d` and `l` for the
  views, `Esc` closes. Add them to the overview. They must not collide with those
  for mail.
- Each event can be reached with the Tab key and read by a screen reader with
  day, time, title and calendar.
- **States:** not set up, no login yet, still loading, the server cannot be
  reached (cached events stay visible, with a note), nothing planned.

## API

Only `PATCH /api/v1/calendars/{id}` with `{hidden}`. If something else is missing
in the API of task 12, extend it there and keep `web/src/api.ts` in sync.

## Out of scope

Creating and changing events (task 14), search (M5), printing, a year view, a
second time zone in the grid, showing today's events next to the mail.

## New dependencies allowed

None. The views are CSS grids. `Intl` formats dates, and all date arithmetic
belongs in one file without React, so that it can be tested on its own.

## Tests

- **Date arithmetic** and the layout of overlapping events, with table tests.
  There is no test runner for the frontend yet: use the one built into Node, which
  needs no package, and add it to `make test` and CI.
- Zones east and west of UTC, both changes of summer time, year change, week 53,
  29 February, events across midnight and of several days.
- 500 events in one month still scroll smoothly.
- Manual test in the browser with Radicale: all views, light and dark, phone
  width, only with the keyboard, and with another time zone.
