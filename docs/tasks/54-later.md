# 54 · Later: putting mail away, and waiting for an answer

Put a message away until a time, and be reminded if nobody answers what you have sent.

Read "Flags, moving and deleting", "Conversations", "Sending later and taking back" and
"Notifications" in `docs/architecture.md` first, then `internal/mail/sync/actions.go` and
`folders.go`, and `internal/push/reminders.go`.

## Putting away

- **The message moves to a folder "Later"** on the mail server, and comes back to where it was. So
  it is away on the phone, too, and whatever happens to Scrinium, every program can find it.
  Scrinium only stores when it is due.
- The folder is created when it is needed first. It is known by its id, and not by its name, so that
  it can be renamed (task 48).
- **What is stored:** account, where it came from, `Message-ID`, UID and `UIDVALIDITY`, and when it
  is due. No subject and no text.
- **When it is due:** it moves back, becomes unread, and there is a notification, like for new mail.
  It stands at the top of the list, with the time when it came back, although its date is older. The
  order of lists comes from an index: say in the plan how that stays fast.
- If Scrinium was off, or the mail server cannot be reached, it comes back as soon as possible, and
  not twice: look on the server before trying again.
- **Another program** has moved or deleted the message meanwhile: then that counts, and the time is
  forgotten. A message in "Later" without a time stays there, and the list says so.
- **An answer in the same conversation** brings it back at once.
- When: this evening, tomorrow, the weekend, next week, or a time of one's own, as in "Send later".
  Undo. Key `z`, if it is free.
- The list "Later" shows for each when it comes back, soonest first, and can change that.

## Waiting for an answer

- **While writing:** "Remind me if nobody answers", after three days, a week, or a time of one's
  own. Also later, from a message in "Sent".
- An answer is a message that names it in `In-Reply-To` or `References`, from someone else.
  Automatic ones do not count (`Auto-Submitted`, `Precedence`, delivery reports).
  `internal/mail/send` writes the `Message-ID`, so it is known before it is sent.
- Without an answer, there is a notification, and the message is in "Later", marked as waiting.
  "Follow up" opens an answer to it, to the same recipients.
- It ends when an answer comes, when the user says so, or when the message is deleted.

## Shares, read-only accounts, backups

- Both are only for the owner, and not for accounts that are connected read-only. Each route gets
  its entries in the tables of the tests.
- After a restore, what is due comes back, but only what is still in "Later".
- The tables get a row in `everything` in `internal/auth/users_test.go`.

## Out of scope

Putting away what others share, hiding a conversation for good, several reminders for one message,
putting away by place.

## New dependencies allowed

None.

## Tests

- GreenMail and Dovecot, with and without `MOVE`: there and back, the date stays the same.
- Restart, a server that is away, and a connection that breaks right after moving: never twice,
  never lost.
- Moved, deleted or answered elsewhere meanwhile. The folder renamed or deleted.
- An answer, one from an automatic system, one from the user, one in another folder.
- 1,000 messages that are due at the same time.
- The clock is changed, and the user is in another time zone.
- Manual test in English and German, also at phone width.
