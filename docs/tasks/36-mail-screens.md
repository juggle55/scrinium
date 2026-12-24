# 36 · The mail screens

Mail in the new shape: the narrow bar with the accounts, the folders of all accounts together,
the list and the message, and the same on phones. Needs task 35.

Read "The interface" in `docs/architecture.md` and sections 3, 4 and 6 of `docs/ui-plan.md`,
and look at `docs/ui/desktop.png`, `phone-list.png`, `phone-menu.png`, `phone-message.png` and
their `-dark` versions. They are the designs: follow them, and say in the PR where you did not
and why.

## Folders of all accounts

Today only the inbox has a view across accounts (`GET /api/v1/unified-inbox`). The menu needs
one for each kind of folder:

- Inbox, sent, drafts, archive, junk and trash: the folders with that role in every enabled
  account, as the unified inbox does today. One route for all of them, with the role as a
  parameter; the old route may stay as long as something uses it.
- **Starred:** flagged messages of all accounts and folders, except junk and trash.
- Counts of unread messages for each, and per account for the arrow that opens a kind per
  account.
- A kind that no account has is not shown. Accounts without a role for a kind (no archive)
  are left out of it.
- It is all a query on the cache; no new requests to the mail servers.

## On a computer (1200 px and wider)

- **The rail** (64 px): refresh at the top (syncs all accounts, turns while it does), a line,
  "All accounts" with the count of unread messages, then one round button per account in its
  colour with its first letter, its name and address as tooltip. Below a line, room for shares
  (M12): nothing shows yet. At the foot: calendar and contacts in their colours, a line,
  settings. The chosen entry has the marker on the left.
- **The folders** (272 px): the title "Scrinium" and the menu that today's header offers, then
  "New message" with a menu for other senders (task 18), then the kinds of folders of "All
  accounts". The arrow of a kind opens it per account, with the account's dot and count.
  **With an account chosen in the rail,** the column shows only that account's folders, its
  own ones included, as a tree, as today's sidebar does.
- **The list** (400 to 440 px): the folder's name and the number of unread messages, the
  search field (`/` as today), the filters all, unread, starred, with attachments (as chips,
  using the filters the search knows), and the rows. A row has the dot for unread, the sender,
  the dot of the account (only in views of several accounts), the time, the subject, the
  preview, and symbols for attachment and star. Conversations as task 25 shows them.
  Selecting several, the bar for them and undo stay.
- **The message:** the bar of icon buttons in groups (reply, reply to all, forward | star |
  archive, junk, delete), "more" at the end with the rest of today's actions. Names and
  shortcuts as tooltips and in `aria-label`. Then the subject, the sender with avatar (photo of
  the contact, otherwise initials), recipients, date, the tag of the account, the body in its
  frame as today, attachments, and the other messages of a conversation as task 25 shows them.
- The address says what is shown, as today, so that a reload and the back button work.

## Between 768 and 1199 px

The rail stays; the folders become a drawer over the list, opened from the list's title. List
and message side by side.

## On phones (below 768 px)

- **The list:** a bar with the menu, the name of the folder with "All accounts · 12 unread" or
  the account below it, and search. The filters scroll sideways. A floating "Write" button.
  At the bottom: mail (with the count), calendar, contacts.
- **The drawer:** the accounts in a row on top ("All accounts", the accounts, a line, room for
  shares), the folders as on a computer, settings at the foot. It closes when a folder is
  chosen, on the dimmed list, with Escape and with the back gesture.
- **A message:** back, the folder, the tag of the account and "more" on top; the body; at the
  bottom reply, reply to all, forward, star, archive and delete. Junk is under "more".
- The bars keep clear of the notch and the home indicator (`env(safe-area-inset-*)`), as
  today.

## What stays

Everything the mail pages do today: keyboard shortcuts (`shortcuts.ts`), selecting several,
undo, live updates, the notice for a new version, the number on the icon, printing, the
original, images and trusted senders, invitations in messages, drafts and sending later (task
29). If something has to go, the PR says so before it is merged.

## Access

`nav` for the rail and the folders, `main` for the message, one `h1`. `aria-current` for the
chosen entries, `aria-expanded` for the arrows. Tab goes rail, folders, list, message; arrow
keys move within the rail and within the list. Every target at least 44 px on computers and
48 px on phones.

## Out of scope

Calendar, contacts and settings in the new shape (their part of the plan is open), the form
for writing (it opens as today, in the new colours), shares in the rail (M12), new features.

## New dependencies allowed

None.

## Tests

- The views of all accounts for each kind: the right folders, starred across folders without
  junk and trash, counts per kind and per account, a kind no account has, a disabled account.
- What shows where at 390, 768, 1024, 1280 and 1440 px.
- An account chosen in the rail shows its own folders; "All accounts" the views across
  accounts; both survive a reload.
- The drawer: opens, and closes in each of the four ways.
- All existing tests still pass, the shortcuts included.
- Screenshots in the PR next to those in `docs/ui/`, light and dark, with the differences
  listed.
- Manual test on a phone and a computer, in English and German.

## After this task

Mark section 4 of `docs/ui-plan.md` as built. Calendar, contacts and settings get their
briefs when the plan answers them.
