# 74 · Seeing when others are free

Whoever invites others picks a time, and learns only from the answers that it does not suit them. While inviting, Scrinium should show who is
free, and find a time that suits everyone.

Read "Invitations" in [Calendar and contacts](../architecture/calendar.md) and "Sharing" in [Users](../architecture/users.md) first.

## Whose times can be known

A mail address says nothing about where its calendar is. So there are three answers, **free, busy and not known,** and the last one is never shown as
free. Scrinium asks in this order:

1. **The user:** all calendars that count, see below. Nobody has to be asked.
2. **Other users of the same Scrinium,** if they allow it. This works with every calendar server, because Scrinium has all events of its users.
3. **The calendar server,** if it can ask for the times of others (RFC 6638: a `VFREEBUSY` to the `schedule-outbox-URL`). It is that of the calendar in which the
   event will be, and it only knows its own users. Radicale 3.9.4 and RustiCal 0.20.3 cannot do this.

For everyone else, such as people with Gmail or Outlook.com, it stays "not known". The page says so once, in one sentence.

## What others may see

- **A switch in the settings,** off at first: "Others on this Scrinium can see when I am busy". It says what they see: times, and nothing else. It is
  each user's own, and administrators cannot turn it on for others.
- **Only times leave the server.** No title, place, calendar, participants or ids, also not in the API. What overlaps or touches is one block, so nobody can
  count events. Private events count like all others.
- **Whose address it is:** that of a mail account of exactly one user. If two have the same one, it is not known. Further sender addresses do not count, because
  anyone can enter any address there.
- **"Not known" has no reason.** Whether someone has the switch off, or is no user at all, looks the same.
- What is asked goes in the body of the request, never in the address, and neither addresses nor times into the log.

## What counts as busy

- Events in one's own calendars. For each calendar, its dialog has "Counts as my time", which is on, but off for calendars from an address. Birthdays,
  tasks, and calendars that others share never count.
- Not what is cancelled, what the user has declined, and what is marked as free (`TRANSP:TRANSPARENT`). Scrinium does not read that yet. The form of an event gets
  a choice for it: "Busy" or "Free".
- **Perhaps busy:** `STATUS:TENTATIVE`, and invitations that the user has not answered or answered with "maybe".
- All-day events count in the time zone of the user they belong to.
- **The event itself does not count,** neither for the user nor for participants who have it in their calendar already. Otherwise nobody would be free when
  it is moved.
- If a calendar that counts could not be loaded for a day, its user is "not known".

## In the form

- **Next to each participant:** free, perhaps, busy or not known, for the time that is entered. In words and with an icon, not only as a colour. It follows when
  the time or the participants change, a moment after the last key.
- **"Find a time"** opens the day with a row for each person, the user first, and the event as a block across all rows. It can be moved with the mouse, a
  finger and the arrow keys, and to other days. On a phone, it fills the screen.
- **"Next free time"** goes to the next one at which nobody who has to come is busy, within the next four weeks. It looks between 8:00 and 18:00 from Monday to Friday, in the time
  zone of the event. Those who are optional do not hold it up. If there is none, it says so. If someone is not known, it says for whom it could not look.
- For a series, all of this is about the date that is shown, and the form says so.
- **It never stands in the way:** saving and sending work before the times are there, and if they cannot be loaded.

## In the program

- One route, `POST /api/v1/calendar/free-times`: addresses, a period of at most five weeks, and the event that does not count. Its id goes through
  `internal/access`. At most 50 addresses, and a limit on how often a user can ask, so that nobody can go through addresses or watch someone.
- Users of Scrinium are read from the cache, with `ics.Expand` and its budget. The other server is asked at the same time, and gets at most ten
  seconds.
- Whether a server can do it is read from its principal when it is looked at anyway, not from a list of servers.

## Out of scope

Google and Microsoft, which give free times only through their own interfaces. Addresses with published times (`FBURL`). Rooms and resources. Working hours of
one's own. Proposing another time to the organiser. Telling the calendar server or others about one's own times. Suggesting a time for a whole series.

## New dependencies allowed

None.

## Tests

- What counts: a table with every line above, in two time zones, across a change of the clock, with a series and a changed occurrence of it.
- The answer has nothing but times: compare the whole JSON, also for private events. Touching events are one block.
- The switch: off, on, and off again counts at once. Off and "no such user" give the same answer. So do two users with one address.
- An event that is moved does not block itself, neither for the user nor for a participant.
- Another server: Radicale and RustiCal are never asked. The simulated server in `internal/dav/davtest` learns to answer, to refuse one of several addresses, to be
  slow, and to answer nonsense.
- In the browser: every state in words, finding a time with the mouse, a finger and the keyboard, "Next free time" with someone optional and someone not known, and saving
  while the times are still loading.
- By hand: two users of one Scrinium. Then a real server that can be asked. Look first whether mailbox.org is one; Nextcloud and SOGo should be.

## After this task

"Changing events and calendars" in `docs/calendar.md` says for whom it works, and what others see. Task 20 left free times out; the decision log gets a line about the switch.
