# 48 · Folders, junk and an empty trash

Create, rename and delete mail folders, empty the trash and the junk folder at once, and say that
something is not junk.

Read "Flags, moving and deleting" and "Sharing" in `docs/architecture.md` first, then
`internal/mail/sync/actions.go`, `sent.go` (`roleFolder`) and `SyncFolders` in
`internal/mail/cache/sync.go`.

## Facts

- `imapclient` has `Create`, `Rename`, `Delete` and `Subscribe`. Scrinium only creates folders
  with a purpose so far: archive, sent, drafts, trash and junk.
- **A folder is known by its name.** `SyncFolders` deletes one whose name is gone and adds the new
  one, with other ids. So a renamed folder loses its cache, what was read here (`seen_here`) and
  its shares.
- `accounts.archive_folder` is a name, too.
- Names have a delimiter that depends on the server, and folders can lie inside of others. Some
  servers want everything below `INBOX`; `roleFolder` tries both.
- `INBOX` cannot be renamed in the usual sense: RFC 9051 moves its messages to a new folder and
  leaves it empty.
- On Gmail folders are labels: deleting one removes the label, and the messages stay in "All
  Mail".

## Folders

- **Creating:** a name, and inside of which folder. The server decides what it allows, and its
  reason is shown. Control characters and the delimiter in the name are refused before. The new
  folder is subscribed, for other programs.
- **Renaming and moving into another folder** are the same command. Folders inside come along.
  - **It keeps its id** in Scrinium, and so do the folders inside: only the name changes in the
    cache, in one transaction after the server has confirmed. Shares, what was read and open pages
    stay.
  - The sync must not run in between, or it would see a deleted and a new folder:
    `Manager.Change`.
  - If the `UIDVALIDITY` is another one afterwards, the messages are loaded again, but the folder
    and its shares stay.
  - The chosen archive folder follows.
- **Deleting:** the messages go to the trash first, as deleting messages does. The dialog says how
  many, and which folders are inside. Only an empty folder is deleted on the server. If moving
  breaks off, the folder stays with what is left. On Gmail, the dialog says that the messages stay
  in "All Mail".
- **Folders with a purpose** (inbox, drafts, sent, junk, trash, archive) cannot be renamed or
  deleted here.
- Undo: creating and renaming can be taken back. Deleting cannot, but the messages are in the
  trash.
- Where: a menu at each folder of an account, and "New folder" below them. On phones, in the
  drawer. Also "New folder" in the dialog for moving.

## Emptying

- **Trash and junk** get "Empty" above their list, with the number of messages in the question. It
  cannot be undone, and says so.
- It means what was there when the user agreed: messages that arrive meanwhile stay. It works in
  parts, so that ten thousand messages do not run into the limit for one request, and it says how
  far it is.
- Servers without `UIDPLUS`: `ErrOthersDeleted` asks, as today.

## Not junk

- In the junk folder, "Junk" becomes "Not junk", with the same key `!`: it moves the message to
  the inbox. Undo works.
- The keywords `$Junk` and `$NotJunk` are set if the server keeps keywords (`PERMANENTFLAGS`),
  because filters learn from them. Many learn from the move alone.
- In the junk folder, images are never loaded without asking, also from trusted senders.

## Shares and read-only accounts

- **Only the owner** creates, renames, deletes and empties, also if someone may change everything
  in an account. Each route gets an entry in the route test, and in the tables for read-only
  accounts and for shares.
- "Not junk" is moving, so whoever may write can do it. If only the junk folder is shared, the
  message goes to the owner's inbox, and can be taken back like any other (`moves` in
  `internal/server/shared_mail.go`).
- The dialog for deleting says with whom a folder is shared. Its shares end.
- A folder renamed by another program is still a new one, and loses its shares.

## Out of scope

Colours or an order of one's own for folders, subscribing and unsubscribing, quotas, rules that
sort mail, deleting old messages by themselves, marking a whole folder as read.

## New dependencies allowed

None.

## Tests

- Against GreenMail and Dovecot, and with the servers in memory: every command recorded.
- Renaming a folder with others inside while a sync runs, while a message in it is open, and while
  it is shared: ids, shares and `seen_here` are the same. With another `UIDVALIDITY`.
- Names with umlauts, quotes, the delimiter, spaces at the ends, a name that exists, 500
  characters.
- Deleting with 3,000 messages, breaking off in the middle, without a trash folder, on a server
  like Gmail.
- Emptying while messages arrive.
- Someone with a share to write is refused everything but "Not junk".
- Manual test in English and German, also at phone width. Gmail and Outlook.com go under "Not
  verified".
