# 67 · Drag and drop: messages onto folders, contacts onto address books

Messages can be dragged from the list onto a folder in the column, and land there as with the move action of
today. Contacts can be dragged onto an address book. Needs tasks 64 and 65.

Read "Flags, moving and deleting" in [Mail](../architecture/mail.md) and [The interface](../architecture/interface.md)
first.

## Messages

**What is dragged:** a row of the list. If the row is part of the selection, the whole selection goes; otherwise
that row alone, and the selection stays as it was. The row of a conversation takes its messages in the open
folder, as actions on it do today. While dragging, a small label follows the pointer: the subject, or
"3 messages".

**Where it lands:**

- **A folder of the same account:** the messages move there, through the same action as the move dialog.
- **The kinds under "All accounts":** inbox and archive move each message into that folder of its own account,
  as the archive action does (with its question when an account has no archive). Starred sets the star and
  moves nothing. Drafts and sent take nothing.
- **Trash and junk of an account:** as the delete and junk actions, with their questions.
- **The row of an account** takes nothing itself; resting on it for 0.6 s opens its folders. Near the top and
  bottom of the column it scrolls.
- **Nothing is taken by** the folder the messages are in, a folder of another account, a folder that cannot hold
  messages (`\Noselect`), a read-only account, or a share without permission to write. The pointer says so,
  and the folder does not light up.
- **A selection from several accounts** can only land on the kinds under "All accounts"; each message goes to
  the folder of its own account.

## Contacts

A contact, or the selection, from the list onto an address book of the same account moves it there, as
changing the address book in its form does today, with undo. Groups take a contact as a member (task 56).
Address books of other accounts, read-only ones and shares without permission to write take nothing.

## How

- **The rules live in one pure module** (`web/src/drop.ts`): given what is dragged and the target, it answers
  what will happen, or why not. The columns, the lists and the tests use it.
- The browser's own drag and drop (`draggable`, `dataTransfer` with types of our own, holding only ids). No
  package. Targets ignore drops from outside, such as files.
- After the drop, as after the action: the rows leave the list at once, the notice says what happened, with
  undo; errors as today. Escape while dragging cancels.
- Mouse and pen drag. Touch does not: there a long press selects, as today, and moving stays in the menu.
- **Dragging is never the only way.** The move dialog stays and gets the shortcut `v`, as in other mail
  programs, in `shortcuts.ts` and the overview. After a drop, a live region says where the messages went.

## Out of scope

Moving between accounts (not offered today), dragging folders to sort or nest them, dragging messages or
attachments out of the browser, events (they can already be moved, task 51).

## New dependencies allowed

None.

## Tests

- `drop.ts`: every target (own folder, other folder, folder of another account, each kind under "All
  accounts", trash, junk, `\Noselect`, read-only account, share, address book, group) for one item, a
  selection, a conversation and a selection from several accounts.
- In the browser tests: dragging a message and a selection onto a folder, undo, Escape, resting on a closed
  account, the scrolling column; a contact onto an address book and a group.
- `v` opens the move dialog and is in the overview.
- Manual test with a mouse, and on a tablet with a pen and with touch, in English and German.
