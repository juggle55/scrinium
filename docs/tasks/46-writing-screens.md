# 46 · The form for writing

Writing a message in the place of the open message on a computer, and over the whole screen on a
phone. Needs task 38.

Read "Writing and sending", "Drafts on the mail server" and "Sending later and taking back" in
`docs/architecture.md` and sections 4 and 6 of `docs/ui-plan.md` first, then `web/src/Compose.tsx`,
`web/src/drafts.ts` and `web/src/RichEditor.tsx`. **There are no pictures of this screen.** The
pictures in `docs/ui/` show how the parts look; use the building blocks of `web/src/ui/` and the
tokens, and put screenshots into the PR.

## Facts

- The form has the address `/compose/<id>` and replaces the list as well as the message. Where the
  user came from is a variable in `drafts.ts`; a reload forgets it, and closing then leads to the
  inbox.
- What is written is stored two seconds after the last change, when the page is left, and when the
  window is hidden. If the server cannot be reached, the text stays in the browser and is tried
  again. Closing also tells the server, which then copies the draft to the mail server.
- After taking a message back, the form opens again with the cursor where it was.
- Another program can change a draft while it is open here; a notice says so.

## On a computer (768 px and wider)

- **The form takes the place of the open message.** Rail, folders and list stay as they are, with
  the chosen folder and the scroll position. On screens without a list, such as contacts, the form
  takes the place of the contact or the event.
- **The address keeps the place:** `/mailbox/5/compose/7`, as `/mailbox/5/m/7` does for a message, also
  for the views across accounts, the search and the contacts. So a reload keeps both, and back works.
  `/compose/7` alone still works and shows the inbox beside it.
- **Choosing another message** in the list stores the draft, closes the form and opens the message. The
  status line says that the draft was stored, with a button to go on writing. If it could not be
  stored, the form stays and says why.
- **A new message while one is open** stores the first one the same way. There is one form at a time.
- After sending, discarding or closing, the message is back that was open before. After an answer,
  that is the message that was answered.
- While the form is open, the shortcuts that change messages (`e`, `#`, `u`, `s`, `x`), answer them (`r`,
  `a`, `f`) or move through the list (`j`, `k`, `n`, `p`) do nothing, wherever the focus is. Otherwise a
  key next to a text field deletes mail or closes the form.

## On phones (below 768 px)

- The form fills the screen; the bar at the bottom and the floating button are gone meanwhile.
- On top: close, the state ("stored"), and send. Sending later, formatting and discarding are under
  "more".
- Attaching and the buttons for formatting are in a bar above the keyboard (`visualViewport`). The
  line with the cursor is never behind the keyboard or that bar.
- The back gesture closes the form and stores the draft. It never asks and never loses anything.

## The form

- A bar on top: "Send" with a menu for sending later (`SplitButton`), attach, formatting, the state of
  the draft, discard, close.
- From, To, Cc and Bcc, subject and text as today. "From" shows the account's dot. It is only a line
  of text if there is one address to choose.
- Attachments use the building block of the messages, with size, progress and a button to remove
  them. Files can be dropped anywhere on the form, and it shows that while they are over it.
- Discarding asks once, as today.
- Notices (changed in another program, not on the mail server, refused) are above the fields, with
  the texts of today.

## What stays

Everything the form does today: suggestions for recipients, signatures that change with the sender,
formatting and turning it off, quotations, sending later, taking back with the cursor in its place,
Ctrl+Enter, Enter in a field that does not send, the limit for attachments, the warning before the
window closes, and drafts from other programs. If something has to go, the PR says so before it is
merged.

## Access

The form is a `form` with a name, in `main`. After opening, the focus is in "To", or in the text for an
answer, as today. After closing, it is on the message in the list. The state of the draft is
announced, but not with every store. Targets as in task 38.

## Out of scope

Several forms at a time, a window of its own, templates, new kinds of formatting, answering an
invitation (its form stays).

## New dependencies allowed

None.

## Tests

- **Nothing is lost:** choosing another message, a new message, back, forward, a reload and closing
  the window, each right after typing, with the server there and not there.
- The addresses: from the inbox, a folder, the search, a contact, the drafts and the outbox, and
  `/compose/7` alone. Where closing, sending and discarding lead.
- The shortcuts do nothing while the form is open, with the focus in a field, on a button and in the
  list. Ctrl+Enter still sends.
- A draft that another program changed or that was sent in another window, while it is open.
- What shows where at 390, 768, 1024, 1280 and 1440 px.
- All existing tests pass, those for the editor included.
- Manual test on a phone with its keyboard and on a computer, in English and German, light and
  dark, with screenshots in the PR.

## After this task

Mark the form in section 4 of `docs/ui-plan.md` as built. Update "The interface" in
`docs/architecture.md`.
