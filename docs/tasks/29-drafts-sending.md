# 29 · Drafts everywhere, and sending later

Drafts are also in the Drafts folder of the mail server. Messages can be sent at a chosen time,
and taken back shortly after sending.

Read "Writing and sending" and "Flags, moving and deleting" in `docs/architecture.md` first,
then `internal/mail/send` and `internal/mail/sync/sent.go`.

## Facts

- Drafts, their attachments and the outbox live in SQLite. That stays so: writing must work while
  the mail server does not answer.
- `outbox.next_attempt_at` says when a message is due, and the goroutine sleeps until then.
- `SaveSent` shows how to store a message in a folder once: it looks for the `Message-ID` first.
- IMAP cannot change a message. A new version is a new message, and the old one is deleted.
- The Drafts folder is synced like any other. Its messages open in the message view today.

## Drafts on the server

- A setting for each account, **on by default**. Turning it off removes the copies.
- **When:** a minute after the last change, and at once when the editor is closed. Not with every
  autosave. New messages with nothing but a signature are not copied.
- A copy is the whole message with attachments, formatted if the draft is, with `\Draft` and
  `\Seen`, and a `Message-ID` that stays the same for this draft. The blind copies are in it, as in
  other programs.
- **Replacing:** first store the new version, then delete the old one, and only this one (`UID
  EXPUNGE`). If the server cannot do that, see `checkExpunge`. What is left over after a failure
  is cleaned up with the next version.
- After sending or discarding, the copy is deleted.
- **What was written elsewhere:** a message in the Drafts folder that Scrinium does not know gets a
  button "Go on writing". It makes a draft of it, with recipients, text, formatting,
  attachments and `References`. From then on, it is one of ours.
- **Changed in both places:** if the copy is gone and another version with the same
  `Message-ID` is there, the draft was changed in another program. If ours has not changed
  since, take over the other one and say so. If it has, **keep both**: the other one becomes a
  draft of its own. Never decide by the time alone.
- If the copy is gone without another one, someone has deleted or sent it. Keep our draft, and
  say that it is no longer on the server. Do not copy it again until it changes.
- The list of drafts shows all of them once: ours, and those of the servers.
- Conversations show no drafts of ours twice.
- Gmail and Outlook treat drafts in their own ways, for example with other `Message-ID`s. Look up
  what is known, and find a way that at worst leaves two drafts, never none.

## Sending later

- Next to "Send": tomorrow morning, Monday morning, or a date and time. In the time zone of the
  browser, which is shown. "Morning" is 8:00.
- It waits in the outbox, which shows when it goes out, and offers: now, another time, edit
  (makes it a draft again).
- `Date` is the time of sending, not that of writing. So the message is built when it is due.
  Addresses, attachments and the sender are checked before, so that nothing fails at night
  that could have been known.
- If Scrinium was not running at that time, it sends at the next start if this is less than a
  day later. Otherwise it asks: "Good morning" on the evening of the next day helps nobody.
- **The server has to run,** not the browser. Say so in one sentence.
- Changing the password of the account, removing the address or pausing the account: say what will
  not go out.

## Taking back

- After "Send", a notice offers to undo for **10 seconds**. The setting: off, 5, 10, 20 or 30
  seconds. Until then, the message waits in the outbox.
- Undo opens the draft as it was, with the place of the cursor if possible.
- Closing the window does not stop it: the server sends it after this time.
- Answers to invitations and messages to participants do not wait. They are part of a change in the
  calendar.
- Taking back later, from others' mailboxes, is not possible, and nothing suggests it.

## Out of scope

Templates, sending again and again, following up without an answer, sending to a list one by one,
snoozing received mail, sharing drafts with others.

## New dependencies allowed

None.

## Tests

- Copies: made, replaced, deleted. A break at any step leaves one or two versions, never none.
- Changed elsewhere, changed in both places, deleted elsewhere, a server that gives out new
  `Message-ID`s, without `UIDPLUS`, and a Drafts folder with another name or none.
- Going on with drafts of Thunderbird, Apple Mail, Outlook and Gmail (recorded by hand).
- Sending later: over the change to summer time, a restart before, at and after the time, a
  long pause, two windows, a removed address.
- Taking back in the last moment: either it comes back or it was sent, never both.
- GreenMail and Dovecot. No text or address in the log.
- Manual test in the browser in English and German, also at phone width. Real providers go
  under "Not verified", with a checklist for the user.
