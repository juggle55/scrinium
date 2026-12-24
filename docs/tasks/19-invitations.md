# 19 · Answering invitations

A message with an invitation shows what it is about and lets the user answer. The
event goes into the calendar, and the answer to the organiser.

Read "Calendar and contacts" in `docs/architecture.md` first, and sections 2.1.4,
2.1.5, 3.2 and 6 of RFC 5546 (iTIP), RFC 6047 (iMIP) and section 7.1 of RFC 6638.
Task 18 has to be done: the answer must come from the address that was invited.

## Facts about the servers

Tested with Radicale 3.9.4 and RustiCal 0.20.3:

- Neither sends invitations or answers: no `calendar-auto-schedule`, no
  scheduling inbox or outbox. **Scrinium sends them itself.**
- Both keep `ORGANIZER`, `ATTENDEE`, `SEQUENCE` and `SCHEDULE-AGENT` as they are.
- Both also store a `METHOD`, which stored events must not have (RFC 4791, 4.1).
  Remove it.
- Both refuse a second event with the same `UID` in a calendar with 409.

## Reading

- A part of type `text/calendar` with a `method` is an invitation, wherever it is
  in the message. Many programs send it twice, as an alternative text and as
  `invite.ics`: show it once. Both parts stay available as attachments.
- `method` in the header and `METHOD` in the text must say the same.
- Handle `REQUEST`, `CANCEL` and `REPLY`. For anything else (`ADD`, `COUNTER`,
  `REFRESH`, `DECLINECOUNTER`, `PUBLISH`), show the event and say that Scrinium
  cannot answer it.
- Limits as for events from the calendar server. Never log contents.

## In the message

A box above the text shows title, time in the user's zone, place, organiser,
participants and repetition, and:

- **What else is on that day** at that time, from calendars that are not hidden.
- **For a request:** "Accept", "Maybe", "Decline", and the calendar for it. The
  last one used is chosen. The user can add a comment for the organiser.
- **For a change:** what is different from the event in the calendar.
- **For a cancellation:** "Remove from calendar".
- **For an answer** to one's own invitation: who has answered what, see task 20.
- An event that is over, or an outdated message, says so and has no buttons.

If the calendar is not set up, the box only shows the event.

## Nothing happens by itself

- Opening or syncing a message never changes the calendar and never sends
  anything.
- Before an answer goes out, the page says to whom and from which address.
- Declining asks whether to leave the event out or keep it as declined.

## Whom to believe

Anyone can write any name into an invitation. Therefore:

- A change or cancellation belongs to an event if `UID` matches, and
  `RECURRENCE-ID` for a single occurrence. It is accepted only if the organiser is
  the same as in the stored event, **and** the message comes from that address or
  the `SENT-BY` that is stored. One that is only in the message can be forged. Otherwise show both addresses and warn; the user may still
  go on.
- Newer means a higher `SEQUENCE`, or the same with a later `DTSTAMP`. Everything
  else is outdated and changes nothing.
- A new invitation whose organiser is not the sender shows both. This is common
  with calendar services, so it is a hint and no alarm.
- None of the user's addresses among the participants: say so, and let the user
  choose the address to answer from. The organiser may ignore it.
- Links and texts are shown as in the calendar, never as HTML.

## Storing and answering

- **Calendar first, then the answer.** Store the organiser's event as it came,
  with the user's `PARTSTAT` changed and `METHOD` removed. Changes keep what the
  user has added, such as a reminder. If this fails, nothing is sent.
- Mark the organiser with `SCHEDULE-AGENT=CLIENT`, so that a server which does send
  answers leaves it to Scrinium. This parameter never goes into a message.
- **The answer** (`METHOD:REPLY`) has `UID`, `DTSTAMP`, `ORGANIZER`, the `SEQUENCE` and
  `RECURRENCE-ID` of the request, and only one `ATTENDEE`: the user, spelled as in
  the invitation. It goes to the organiser's address, not to `Reply-To`.
- The mail has a sentence in plain text and the calendar part as an alternative,
  with `method=REPLY; charset=UTF-8`. Subject and sentence are in the language of
  the user.
- It uses the outbox, which so far needs a draft. Such a message has none: it can
  be tried again or discarded, but not edited.
- **Series:** answer for all, or for one occurrence.
- Changing one's mind later works from the message and from the event in the
  calendar.

## Out of scope

Proposing another time, delegating, forwarding invitations, tasks, answering for
other people, automatic answers, S/MIME.

## New dependencies allowed

None.

## Tests

- Invitations as Google, Outlook, Apple, Thunderbird and Nextcloud write them,
  written by hand after their pattern; no real data. Request, change, cancellation,
  one occurrence, twice in one message, and with Windows time zones.
- The rules above as table tests: another organiser, another sender, `SENT-BY`, older
  and equal `SEQUENCE`, unknown `UID`, user not invited.
- The answer parsed again, compared with what the RFCs ask for.
- **Radicale and RustiCal:** accept, change one's mind, accept a change, remove a
  cancelled event. The event is already in another calendar.
- Failures in between: calendar saved but the answer refused, no answer from the
  calendar server.
- A fuzz test for reading invitations.
- Manual test in the browser in English and German, also at phone width.

End the summary with a checklist for real accounts: invitations from Google
Calendar, Outlook and an iPhone, answered in Scrinium. Does the organiser see the
answer?
