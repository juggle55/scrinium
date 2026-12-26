# 51 · Calendar: moving events, birthdays and other calendars

Move events with the mouse, see birthdays from the contacts, and subscribe to calendars by their
address, such as school holidays.

Read "Calendar and contacts", "Reminders" and "Sharing" in `docs/architecture.md` first, then
`web/src/calendar/TimeGrid.tsx`, `Month.tsx`, `events.ts`, and `internal/calendar/objects.go`.

This can become two pull requests: moving events, and the two new kinds of calendars.

## Moving events

- **In the week and the day:** pull an event to another time or day, and its lower edge to another
  end. In steps of 15 minutes. **In the month:** to another day; the time stays.
- Whole days move by days, and do not become events with a time, or the other way round.
- **It is the same change as in the form,** with the same questions: for a series, which events
  are meant (`chooseScope`); for participants, whether they get a message
  (`EventRefusal.notices`). Until the user has answered, the event shows in its new place,
  faintly. Giving up puts it back.
- Afterwards a notice with undo. That is another change with the new ETag; if someone else has
  changed the event since, it says so.
- **The time zone of the event stays.** An event at 9:00 in New York that is pulled by an hour is
  at 10:00 there. Across the change of the clocks, it is the time on the wall that counts.
- **Not everything moves:** read-only calendars, private events of others, events that others have
  organized, and shared events with participants. The pointer shows that.
- Only with a mouse or a pen: on phones, a finger scrolls and swipes (`useSwipe.ts`). A click
  still opens an event, so moving begins after 5 pixels.
- `Escape` while pulling gives up. Near the edge, the page scrolls along.
- With the keyboard, the form does the same. That is enough, and the label of an event does not
  promise more.

## Birthdays

- **A calendar of its own, "Birthdays",** computed from the contacts of all address books that are
  shown. It is not on the calendar server and cannot be changed.
- **Lists must never read vCards,** because photos make them large. So the birthday becomes a
  column of the index (`contacts`), and what is there already is read once in the background, as
  for other indexes.
- The title has the name and the age, if the year is known. The 29th of February is on the 28th in
  other years.
- A click opens the contact.
- **RustiCal has such calendars already** (`_birthdays_…`). Where the server offers one for the
  same address book, ours leaves it out, or everything would be there twice. Find out how it can
  be recognized with standard properties first.
- Off at first; the settings turn it on. Reminders: one choice for all, at 9:00 on the day or the
  day before.
- Of address books that others share, only if they are not hidden. The birthdays are part of the
  contacts, so nothing more is shown.

## Subscribing by address

- **An address that ends in a calendar file,** `https:` or `webcal:` (which means `https:`). Name
  and colour are suggested from the file, and can be changed.
- It is read-only, only in Scrinium, and says so. It needs no login to a calendar server, and does
  not go there: `dav_collections` belong to one, so this is a table of its own. The list of
  calendars, the events of a period, the search and `useLogin` have to know both.
- Loaded every six hours, or as often as the file wants (`REFRESH-INTERVAL`, `X-PUBLISHED-TTL`),
  but at most once an hour. With `If-None-Match` and `If-Modified-Since`. After errors less and
  less often; the old events stay, and the list says since when.
- Up to 5 MB and 10,000 events. `ics.ReadFile` reads it: what is damaged is left out and counted.
- **No reminders,** unless the user turns them on for this calendar. No invitations, whatever the
  file says.
- Only public addresses (`publicnet`), also after redirects: users must not read pages of the
  internal network through Scrinium. Addresses with a password in them are refused. The address
  can be a secret in itself, so it is sealed like a password, never in the log, and only its host
  is shown.
- It can be shared like any other calendar, only to read.

## Out of scope

Creating events by pulling over free time, tasks, publishing one's own calendar at an address,
subscribing to address books, other calculated calendars such as holidays or the phases of the
moon.

## New dependencies allowed

None.

## Tests

- Moving: every edge of the day, across the change of the clocks, another time zone, a series with
  each answer, participants, a conflict, giving up, undo. In a real browser, with the pointer of
  the DevTools protocol.
- A click, a double click and pressing without moving do not change anything.
- Birthdays without a year, on the 29th of February, in 5,000 contacts, after a contact has
  changed, with the birthday calendars of RustiCal.
- A subscription against a server of the test: 304, redirect, private address, 6 MB, a page that
  is no calendar, an address that is gone, events with alarms and attendees.
- Private events in a subscribed calendar that is shared: busy, as everywhere.
- Manual test in English and German, light and dark, on a computer and at phone width.

## After this task

M13 is complete. Update "Calendar and contacts" in `docs/architecture.md`, the roadmap and status
in the README, and add `v0.13.0` to `CHANGELOG.md`. The user merges and tags the release.
