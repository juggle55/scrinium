# 27 · Changing a series from one event on

"This and all following" for repeating events: change or delete them.

Read "Calendar and contacts" and "Invitations" in `docs/architecture.md` first, then
`internal/calendar/edit.go`, `internal/calendar/organize.go` and
`internal/calendar/ics/{edit,expand,organize}.go`.

## Facts

- The standard has `RANGE=THISANDFUTURE`, but many programs ignore it, and Scrinium only shows
  such events. So the series is split, as other programs do: the old one ends before this
  event, and a new one with a new UID starts with it.
- The dialog offers "only this one" and "all" today (`chooseScope`).
- CalDAV cannot change two events in one step.

## Splitting

- **The old series** ends before the chosen event: with `UNTIL`, in the form that `DTSTART`
  requires, also if it had a `COUNT`.
- **The new one** has the rest: what is left of `COUNT`, `UNTIL`, later exceptions, added dates and
  occurrences that were changed on their own, with their new `RECURRENCE-ID`. The user's change
  is applied to it afterwards, with the rules for "all": occurrences that no longer fit are
  asked about (`MisfitError`).
- Everything Scrinium does not know stays in both: unknown properties, attachments, alarms.
- For the first event of a series, "this and all following" is "all". For the last one, it is
  "only this one". The dialog does not offer what is the same.
- If `RRULE` is one that Scrinium does not calculate, it is not offered.

## Order and errors

- **First store the new series, then shorten the old one.** If the second step fails, events are
  there twice, which can be seen and repaired. The other way round, they would be gone.
- After a failure, delete the new series again. If that fails, too, say that the events exist
  twice and until when (see `EventTwice`).
- Both steps have ETag preconditions. If the old series was changed meanwhile, nothing of the new
  one may stay.
- No answer from the server: look at what is there before saying anything.

## Deleting

- Only the old series gets shorter. Undo brings it back as today, as long as nobody was told.
- If nothing would be left, delete the event.

## Participants

- If the user is the organiser: a change (`REQUEST`) for the old series, and an invitation for the
  new one. The question whether to send it names both, and each participant gets both or
  none. Deleting sends the shorter series, not a cancellation of everything.
- Answers to the old series count for the time before. In the new one, everyone is asked again if
  the time changes. Otherwise their answers are taken along.
- An answer that arrives late for the old series must not get into the new one.
- **If someone else is the organiser,** it is not offered for changing. Deleting and declining
  concern "only this one" or "all", as today.

## Reminders

- The new series has a new UID, so its reminders are new ones (`shown_reminders`). One that was
  already shown for the same event must not come again. Find a way, or say in the plan why it is
  not worth it.

## Out of scope

Moving with the mouse, joining two series, reading `RANGE=THISANDFUTURE` from others as a change,
"all before this one".

## New dependencies allowed

None.

## Tests

- Splitting daily, weekly, monthly and yearly series at the first, second, a middle and the last
  event, with `COUNT`, `UNTIL`, none, exceptions, added dates and changed occurrences. **What
  takes place is the same before and after** if nothing is changed: a test with random series.
- Whole days, time zones, and events on both sides of the change to summer time.
- Failures at each step, with a server that breaks off (`davtest.Proxy`).
- Participants: who gets what, in the right order. Two instances of Scrinium, as in
  `TestTwoInstances`.
- Radicale and RustiCal.
- Manual test in the browser in English and German, also at phone width. How Google, Outlook and
  Apple show the two messages goes under "Not verified".

## After this task

M8 is complete. Update the roadmap and status in the README, and add `v0.8.0` to
`CHANGELOG.md`. The user merges and tags the release.
