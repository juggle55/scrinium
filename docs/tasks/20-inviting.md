# 20 · Inviting others

Add participants to an event. Scrinium sends them invitations, changes and
cancellations, and shows who has answered.

Read `19-invitations.md` first, with what it says about RFC 5546, the servers and
whom to believe. This task uses its code for reading, building and sending.

## In the form

- A field for participants with suggestions, as for recipients. Each one can be
  marked as optional.
- **From:** the organiser is one of the user's sender addresses (task 18). It
  cannot change once invitations are out.
- Participants who are not free cannot be shown: Scrinium only knows the user's own
  calendars.
- Only the organiser can change an event for everyone. For an event of someone
  else, the form says so and only offers what concerns the user: answer, reminder,
  calendar.
- An event with participants but without an organiser gets the user as organiser
  when the first invitation is sent.

## Sending

- **Saving does not send.** With participants, the button says "Save and send", and
  a question before it lists who gets what: an invitation, a change, or a
  cancellation. "Save without sending" is possible and says that others will not
  know.
- **Calendar first, then the mail.** If saving fails, nothing is sent. If sending
  fails, the message waits in the outbox as usual.
- **Who gets what:**
  - new participants: `REQUEST`
  - everyone, if time, place, repetition or title has changed: `REQUEST`
  - removed participants, and everyone if the event is deleted: `CANCEL`
  - nobody, if only something private has changed: reminder, calendar, colour
- One message per participant, so that nobody sees an address that is not in the
  event anyway, and one refused address does not stop the others.
- `SEQUENCE` rises when start, end, repetition, exceptions or status change, and with
  every cancellation (RFC 5546, 2.1.4). `DTSTAMP` is new in every message. After a
  change of the time, all answers are back to "no answer yet".
- Never send private things: `VALARM`, `SCHEDULE-AGENT`, and properties that begin
  with `X-` and were not written by Scrinium.
- Mark participants with `SCHEDULE-AGENT=CLIENT` in the calendar, as in task 19.

## Series

- Changes to one occurrence go out with its `RECURRENCE-ID`; the series stays.
- Deleting one occurrence cancels only that one.
- Participants belong to the whole series. Inviting someone to a single occurrence
  is not possible and says so.

## Answers

- An answer in a message shows who said what, with a button to enter it in the
  calendar. As everywhere, nothing happens by itself.
- It counts if `UID` and `RECURRENCE-ID` match an event the user organises, the
  participant is invited, and the message comes from their address. If the address
  differs, show both and let the user decide: many people answer from another one.
- Per participant, only the latest answer counts: by `SEQUENCE`, then `DTSTAMP`.
  Remember both, so that an old message that is opened later changes nothing.
- Someone who was not invited: show it, and offer to add them.
- The event lists participants by answer, with a comment if there is one.
- **An open tab must not lose answers:** they are written with the ETag, like every
  change. On a conflict, load the event again and enter the answer once more, as
  it only touches one line.

## Out of scope

Free/busy, rooms and resources, proposals for another time (say that the message
has one and what it is), delegating, reminding people who have not answered,
attachments, groups of contacts, handing an event over to another organiser.

## New dependencies allowed

None.

## Tests

- Table tests for "who gets what" and for `SEQUENCE`, for each field of the form.
- What is sent is read again by the code of task 19, and has nothing private.
- Answers: in the wrong order, twice, for an occurrence, from another address, from
  someone who was not invited, for a deleted event.
- **Two instances of Scrinium** invite each other through GreenMail, one with
  Radicale and one with RustiCal: invite, accept, move, decline, cancel. After each
  step, both calendars are right.
- Changing one line of `ATTENDEE` changes nothing else in the event.
- No answer from the calendar server while saving: nothing is sent.
- The log has no addresses of participants.
- Manual test in the browser in English and German, also at phone width.

End the summary with a checklist for real accounts: invite a Google, an Outlook
and an iPhone user, move the event, cancel it. Do they see it as an invitation, and
do their answers arrive?
