# 41 · Shared mail

Folders and whole accounts that others share appear in the grantee's mail, to
read or to write. Needs task 40, and task 38 for the mail pages of the new
interface.

Read "Sharing" in `docs/architecture.md` first.

## Where it appears

- **The rail:** below a line under the user's own accounts, one round button
  per share, with the owner's initials and a mark for shared (see "The
  interface" in `docs/architecture.md`). Choosing it shows the shared folders
  beside it, as for an own account: all of a shared account, or the one shared
  folder. Hidden shares are not shown.
- The message list, reading, attachments, images, the original and printing
  work as for own mail. The list and the message say whose mail it is.
- **Unified inbox, notifications and the number on the icon** include a shared
  inbox only if the grantee turned it on for that share.
- **Search** covers shared folders, and the results say whose they are. Filters
  work as for own mail. Texts are searched on the owner's mail server.
- **Live updates** for shared folders reach the grantee's browsers, too.
- If the owner's login stops working, the grantee sees that the owner has to
  connect the account again, and nothing of the error.

## Read

- Nothing changes on the server: no `STORE`, bodies only with `PEEK`.
- What the grantee has read is kept in `seen_here` from task 36, for them alone.
- **Images:** the trusted senders are the grantee's; the name of the mail server
  that checks senders is the owner's, because it belongs to the account.

## Write

- Flags, moving within the account, archiving, deleting, undo. All go through
  the owner's account and into `share_log`.
- Opening a message marks it as read on the server if the grantee's
  `mark_seen_on_open` says so, as the owner's would. The folder has one state for
  everyone.
- **A single shared folder:** messages can be moved only into other folders that
  the grantee may write. Deleting and archiving put them into the owner's Trash
  and Archive, even if those are not shared, so the owner can get them back;
  undo works right after. Deleting for good only in a shared Trash.
- Moving between accounts of different users is not offered.

## Never

- **Sending:** replying to or forwarding a shared message starts a draft from the
  grantee's own sender. The owner's addresses are never offered, and the server
  refuses them. Drafts stay the grantee's.
- **Invitations** in shared mail are shown, but cannot be answered: the answer
  would come from the owner.

## Out of scope

Sending as the owner, sharing drafts or the outbox, the owner's signatures,
moving mail between users.

## New dependencies allowed

None.

## Tests

- Read: list, open, search, attachments, images. No `STORE` and no `FETCH`
  without `PEEK` reaches the server (record the commands).
- Write: flags, moving, archiving, deleting, undo, each with a row in
  `share_log`. A single shared folder deletes into the owner's Trash, but its
  Trash cannot be opened.
- Unified inbox, notifications and the number on the icon only with the switch.
- A share that ends while the grantee has the folder open: the next request
  answers 404, and the page says that the folder is no longer shared.
- The owner's login fails: the grantee learns only that it has to be connected
  again.
- A reply to shared mail is sent from the grantee's sender; the owner's are
  refused.
- Manual test with two users in two browsers, in English and German.
