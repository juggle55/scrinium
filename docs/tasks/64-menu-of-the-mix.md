# 64 · The menu of the mix

The rail holds the parts instead of the accounts, and the column beside it shows all accounts first and
then each account with a round button. The accounts in the list get a small button in place of the dot.
This changes the frame around every page, but nothing in the pages themselves.

Read section 11 of [`docs/ui-plan.md`](../ui-plan.md) and [The interface](../architecture/interface.md), and
look at `docs/ui/desktop.png`, `phone-list.png`, `phone-menu.png` and their `-dark` versions. They are the
designs: follow them, and say in the PR where you did not and why. Task 63 should be done first, for the
page about Scrinium; the rest does not need it.

## The rail (`frame/Rail.tsx`)

From top to bottom:

- **The button that creates** what the open part is for (`CreateButton`, today in the column): a new message,
  event, task or contact, on `accent`, an icon with its name as tooltip. What the menu of today's split
  button offers (other senders, templates) opens from a small arrow on the button, with a right click and
  with a long press.
- **Refresh**, as today: it looks for new mail and loads calendars and contacts again, and turns while
  something syncs.
- A line, then **the parts:** mail with the count of unread messages, calendar, tasks (only where there are
  tasks, as today), contacts, each with its icon in its colour. The open part is on `selected`.
- At the foot: **settings**, and **the user's button** with their initials. It opens the menu that is in the
  column today (shortcuts, settings, log out), with "About Scrinium" (task 63) in it.
- Tab leads to one entry and the arrow keys to the rest, as today.

## The column (`frame/Column.tsx`, `frame/Folders.tsx`)

For the mail, with a small heading over each section:

- **All accounts:** inbox, starred, drafts, sent and archive of all accounts together, each with icon, name and
  count. "Drafts" still opens the page with all drafts. Junk and trash are in each account's folders; the views
  across accounts serve every kind, so showing them again is one line.
- **Accounts:** one row per account: an arrow, its round button (28 px, its colour, its first letter, or the
  icon of task 66 once there is one; name and address as tooltip), the name, and the count. The arrow opens
  the account's folders below it as a tree, with the folders of its own, each with icon and count. Which are
  open is kept on the device. A paused account and one with trouble show it as today.
- **Shared:** the shares of others, one row each, with the owner's initials and the mark for shared, and the
  folders below as for an account.
- A section with nothing in it is not shown. The title of the column and its menu go: the menu moved to the
  user's button.
- Addresses stay as they are; what is chosen follows from them.

## The list

- In views of several accounts, a row shows the account's round button at 20 px (its letter or icon) where
  the dot is today, with the name of the account in hidden text. In a folder of one account it shows nothing.
- The tag of the account above a message stays.

## Phones and the middle widths

- **Phones:** the parts stay at the bottom. The drawer has the user's button and name with a close button on
  top, then the same sections as the column (the buttons at 32 px), settings at the foot. It closes as today.
- **768 to 1199 px:** the rail stays; the column is the drawer, as today.

## Out of scope

The columns of calendar, tasks and contacts (task 65), icons for accounts (task 66), dragging (task 67).

## New dependencies allowed

None.

## Tests

- The browser tests of the frame at 390, 768, 1024, 1280 and 1440 px, light and dark, with one account, with
  three, with a share, and with a paused account and one with trouble.
- The rail: creating in each part, the menu of other senders and templates, refresh while syncing, the user's
  menu.
- The column: opening an account stays after a reload; counts per account and across accounts.
- The list: the button only in views of several accounts.
- Keyboard and screen reader: the order, the names of the buttons, the arrow keys in the rail.
- All tests of the pages still pass. Screenshots next to those in `docs/ui/` in the PR.
- Manual test on a phone, a tablet and a computer, in English and German.
