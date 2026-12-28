# 65 · Calendar, tasks and contacts grouped by account

With task 62 an account can have calendars, task lists and address books, and with task 64 the mail column
groups by account. The columns of the calendar, the tasks and the contacts follow: each account with its
round button, and below it what it has.

Read section 11 of [`docs/ui-plan.md`](../ui-plan.md) and look at `docs/ui/calendar.png`, `contacts.png` and
their `-dark` versions. Needs tasks 62 and 64.

## The calendar

- The column keeps the small month. Below it **"Accounts":** one section per account that has calendars, its
  head with the arrow, the round button and the name (as in the mail), and below it its calendars.
- **Each calendar** has a box in its colour, with a tick when it is shown and only its border when it is
  hidden; its name turns grey then. The box replaces today's checkbox and dot (`CollectionList.tsx`), and is
  a `checkbox` for screen readers. Read-only and changing it stay as today.
- **"Other calendars"**: calendars from an address and the birthdays, as a section of their own after the
  accounts, with the icon of a calendar in place of a round button. (The picture shows "School holidays" in
  an account; one from an address belongs here.)
- **"Shared":** grouped by the owner: the owner's round button with the mark for shared, and below it each
  calendar in the colour the owner gave it.
- "New calendar" moves into each account's section, as a small button in its head, because it has to know
  the account.
- Which sections are closed is kept on the device, as today.

## The tasks

The same for the task lists (`tasks/TaskColumn.tsx`): per account, then "Shared", with their counts. Lists
are chosen, not shown and hidden, so they have no box: the chosen one is on `selected`.

## The contacts

- "All contacts" with its count on top, then "Accounts": per account its address books, each with an icon
  of an address book and its count, then the groups as today, then "Shared" by owner.
- In "All contacts" every row of the list shows the 20 px button of its account at the end, as the mail list
  does; in one address book it shows none.
- A contact shows its account and address book in its tag.

## Out of scope

Moving events, tasks or contacts between accounts, dragging contacts (task 67), colours of one's own for
shared calendars.

## New dependencies allowed

None.

## Tests

- The columns with one account, with three, with subscribed calendars and birthdays, with shares, and with a
  read-only account, in the browser tests, light and dark.
- Showing and hiding by the box, with the mouse and the keyboard; the state survives a reload.
- "New calendar" lands in the account of its section.
- "All contacts" and one address book; the buttons in the list.
- Manual test on a phone and a computer, in English and German.
