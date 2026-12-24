# 24 · Reminders and invitations

Notifications for what is in the calendar, for invitations, and the number of unread
messages on the icon. Needs task 23 and uses its devices, keys and rules.

Read "Calendar and contacts" and "Invitations" in `docs/architecture.md` first.

## Reminders

- **Off by default, with a setting of its own.** The calendar app of the phone reads the
  same events and probably reminds already; the settings say so.
- What counts is the reminder in the event (`VALARM`), relative to the start or the end, or
  at a fixed time. Scrinium does not invent any.
- Only calendars that are not hidden. Not for cancelled events, not for those the user has
  declined, and not for `ACTION:EMAIL`.
- **Repeating events:** for each occurrence, with those that were moved or deleted. Whole
  days and times without a zone count in the time zone of the device, which it has to tell
  Scrinium.
- The notification says title, time and place, as far as the user's choice from task 23
  allows. A tap opens the event.
- **When it is due:** a goroutine looks for the next reminders of all users and sleeps until
  then. It looks again when the calendar changes. No query every minute, and no table with
  all reminders of the future: a daily event without an end has too many.
- **Exactly once,** also if Scrinium restarts at that moment, the clock is changed, or the
  event is synced again. After downtime, only those that are less than 15 minutes old, or
  whose event has not begun yet.
- An event that moves after its reminder was shown gets a new one.
- Urgency `high`, and a `TTL` that ends with the event's start: a reminder that arrives an
  hour late is useless.
- The event page says "Scrinium does not remind you" today (`noReminders`). Correct it
  depending on the settings.

## Invitations and answers

- A message with an invitation, a change, a cancellation or an answer says so in its
  notification: "Ada invites you: Planning, Monday 10:00" instead of the subject.
- That takes the calendar part of the message, which the sync does not load. Load it only
  for new messages that have one (`BODYSTRUCTURE` says it), up to 1 MB, and **do not store it**.
  If it cannot be loaded in time, the subject has to do.
- **Nothing is answered or stored from a notification.** Whom to believe is decided in the
  message (task 19). If someone else than the organiser has sent it, the notification only
  has the subject.

## The number on the icon

- Unread messages in the inboxes of the accounts that notify. It is set by a notification and
  while Scrinium is open (`setAppBadge`), and goes away at 0.
- Safari allows no push without a notification, so the number can be too high after reading
  elsewhere. Say so in the settings, and let the user turn it off.

## Out of scope

Reminders by mail, snoozing, reminders that are not in the event, answering invitations from
the notification, tasks, birthdays.

## New dependencies allowed

None.

## Tests

- The next reminder of an event, a series, a moved and a deleted occurrence, whole days,
  several reminders, changes to summer time, and time zones of the device.
- Exactly once: a restart before, at and after the moment, two syncs, a clock that jumps.
- 10,000 events, 1000 of them series: finding the next reminders takes less than a second and
  does not hold up anyone else.
- Invitations of the programs in task 19, a forged one, one without a readable calendar part,
  and a message of 40 MB.
- Reminders for events changed in Radicale and RustiCal by another program.
- No title of an event in the log.
- Manual test in the browser in English and German.

End the summary with a checklist for real devices: a reminder with the phone locked, an event
moved on another device, the number on the icon after reading elsewhere.

## After this task

M7 is complete. Update the roadmap and status in the README, and add `v0.7.0` to
`CHANGELOG.md`. The user merges and tags the release.
