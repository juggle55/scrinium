# Mail: data model and sync

- SQLite stores **accounts**, **mailboxes** (with sync bookmarks
  `uidvalidity`, `uidnext`, `highestmodseq`) and **messages** (envelope data:
  subject, from, to, dates, flags, size, a short snippet, threading keys).
- **Message bodies are not stored in the database.** They are fetched from
  IMAP when a message is opened, over a connection of its own that is closed
  after three minutes without use. The parsed messages used last stay in memory
  (50 MB). Messages over 50 MB cannot be opened. Only the first 200 characters
  are stored, as `snippet`, see [Previews](#previews-m11).
- **Views across accounts** (`cache/views.go`) are queries on the cache, which is why it
  exists: all inboxes, and in the same way sent, drafts, archive, junk and trash, which are
  the folders with that role in every enabled account. "Starred" has what is flagged in all
  folders but junk and trash.
  - `GET /api/v1/views` says which there are, and what is unread in each and per account. A
    view that no account has is missing. `GET /api/v1/views/{view}?account=0` lists one, or
    only what one account has in it.
  - Folders with a role are asked one by one and merged. Starred messages come from many
    folders, so they have a small index of their own (0029), and are single messages that the
    browser groups, as in a search. A copy counts once (Gmail's "All Mail").
  - With 100,000 messages: 0.1 to 1.6 ms for a view, 6 ms for the menu with all counts, 34 ms
    if every message is starred. Measure again with
    `go test ./internal/mail/cache -run '^$' -bench Views -benchtime 20x`.
- **Sync engine:** one worker per enabled account, with two connections. One
  stays in the inbox and waits with IDLE; the other polls the remaining
  folders every five minutes and loads older messages, so a long first sync
  does not delay new mail. Folders are opened read-only.
  - **How often** (M17) is up to the user, and to each account: `sync_folders_minutes` in `users` and
    `accounts`, where 0 is as for all. `Store.RoundsOf` in `internal/accounts/pace.go` puts it together with
    `SCRINIUM_MIN_SYNC_MINUTES`. A worker asks it before each pause, so choices from before a new limit need no
    change. After a choice, `PaceChanged` makes the workers look at once: from an hour to a minute would
    otherwise take an hour. One that waits after an error goes on waiting.
  - **The inbox does not follow it:** with IDLE it is compared every five minutes anyway, because flags
    change without notice and a dead connection can be silent for hours. Without IDLE it is asked every minute, or
    as seldom as chosen from 15 minutes on, because whoever chooses that wants to spare the server.
    A server that hangs up meanwhile is no error, and the next round connects again.
  - The newest 200 inbox messages come first, then the newest of every other
    folder, then the older ones in batches.
  - **Changed flags:** with CONDSTORE (RFC 7162) only what changed since
    `highestmodseq`; otherwise the newest 500 messages of a folder are
    compared, so flag changes on older ones go unnoticed.
  - **Deleted messages:** if the number of messages differs from the cache
    once the new ones are loaded, compare all UIDs. The cached ones are read before the server is
    asked, or a message that is moved there meanwhile would look as if it was gone. go-imap does not support
    QRESYNC, and this works on every server.
  - If `uidvalidity` changes, or `uidnext` goes back, drop the folder's cached messages and resync.
    See "Folders of other programs" for what becomes of shares and of what was read here.
  - Changing an account's server or user name drops its cache too.
  - After an error the worker waits from ten seconds up to 15 minutes. A
    refused login stops it until the account is edited or Scrinium restarts;
    if the password worked before, only after the third refusal.
  - Writes from the UI go to IMAP first, see "Flags, moving and deleting".
  - **Looking now** (`POST /api/v1/accounts/refresh`): both connections of each account look
    for changes, and its state is `syncing` until they have. An account that waits after an
    error tries again. One whose login was refused does not: more attempts could lock it.
- **SQLite connection:** one is enough so far. During a first sync of 20,000
  messages (1.6 s from a local server, before the search index) the slowest
  list request took 25 ms. While something else writes all the time, listing
  100 messages takes 7 ms instead of 0.3 ms (median; 77 ms at worst).
  Split into a writer and a small reader pool if that ever changes.
- **Errors for the user:** packages return their own error values, and `explain`
  in `internal/server/answer.go` is the one place that turns them into a status
  and a text. What it does not know is logged and answered as an internal error.
  Where the words or the status depend on the route, the handler returns a
  `refusal`, an error that has its answer with it.
- **Live updates:** `GET /api/v1/events` only says *what* changed; the browser
  then reloads it, and collects what comes within half a second (`collector` in `reload.ts`). Events are not stored, but counted for each user (`Hub.State`). Each answer says the count from before it was made in the header
  `Scrinium-State`, and the first event, `hello`, says it, too. If a page has something from before another count, it has missed something and reloads everything (`missed.ts`). If the count of an answer is ahead of the events for too long, the connection is dead, as after a phone has slept, and the page
  connects again. So what is `announced` in `queries.ts` is loaded once and then only after an event, while the page is connected. **A route that changes such a thing has to announce it:** with `announces` in the table of routes, if nothing
  behind it does so already (`TestChangesAreAnnounced`). What is not announced, such as drafts and what the commands of Scrinium change, is loaded again when someone comes back to the window. Browsers allow six HTTP/1.1 connections per host and each open
  tab uses one, so the reverse proxy should speak HTTP/2. A page that is left closes its
  connection, because browsers keep such pages to go back to; when one comes back, it connects again.

## Long lists (M20)

A list is as long as it is from the beginning, and only what is on the screen is loaded. Before, it grew with every page, and the scroll bar jumped away from the mouse that held it.

- **`places=100`** in `GET /messages`, `/views/{view}` and `/tags/{id}/messages` asks how many rows a list has, with a mark after every 100 (`cache/views.go`). A mark is a cursor: the time and the id of a
  message. What lies between two of them (`before`, `until`) stays the same part of the list, also after messages have come and gone, even the one with the mark.
- **In the browser,** `blocks.ts` divides the list at the marks, and `useBlocks.ts` loads the blocks near the screen, 20 rows ahead. A block that is only passed while someone pulls the scroll bar is not loaded: the list has to
  rest for 120 ms, or the next one has to come slowly, as with the wheel. When something changes, only the blocks near the screen are loaded again.
- **After an action,** the blocks far from the screen that have some of its messages are loaded again, too (`reloadFar` in `actions.ts`), or what was deleted would be back in them. That happens before the rest is loaded again and once after it, because the list moves on meanwhile. What other programs change there shows once
  the block comes near.
- **New marks** are asked for with the top of the list, but not more often than every 30 seconds in lists of more than 5,000 rows. They never replace those in use (`renew`), or what is on the screen would be loaded again.
- **Rows that are not loaded** are there without a message (`undefined` in `lines`). Keys lead to them, and wait. A selection from one row to another loads what is between them, up to 2,000 rows, because half of them would look
  like all.
- **The date** of the first row on the screen is shown while the scroll bar is held, while rows are missing, and once someone has scrolled by more than one screen with the wheel or a finger, until a second after (`ScrollDate.tsx`).
  What moves the list by itself does not count, such as opening the next message.
- **More than 100 rows from the top, the list keeps its place** when something above it changes.
- **A search does not know how much it finds,** because that would take as long as finding all of it. So it goes on at its end, as before.
- **Starred messages and tags** count messages, although the browser makes one row of a conversation. Such a list can become a little shorter while it is loaded.
- **At most about 200,000 rows** can be reached by scrolling, because Firefox draws nothing that is higher than 17.9 million pixels. The search finds the others.
- **Speed** with 100,000 messages: the marks take about 0.1 seconds, and 0.07 with 25,000 conversations. A page of 200 takes 1 to 4 ms.

## Previews (M11)

Lists show the start of each text. The sync loads it after the message itself
(`internal/mail/sync/previews.go`).

- **What is loaded:** the structure of the message, then the beginning of its first text part with
  `BODY.PEEK[…]<0.n>`: 4 KB of plain text or 8 KB of HTML. If that has only a quotation or a style
  sheet, or the part is blank, the next request doubles it or takes the next part. After three
  requests, at most 32 KB, it is enough. Nothing is marked as read, and only 200 characters are kept.
- **The rules** are in `mime.Preview` and `Message.Snippet`, the same for a part that is cut and for
  an opened message: no quotations, also with an answer below or between, no frame of OpenPGP, no
  invisible characters. A character, a tag or an entity that was cut in half is left out. Encrypted
  messages have none.
- **Which messages:** first what a list or a conversation has just shown (`ShowPreviews`), then new
  mail, then the newest 200 of the inbox and 50 of each other folder. That is two pages of the inbox
  and more than a screen elsewhere; with 100 folders it is still only about 25 MB, once. All
  others wait until they are shown, so neither a first sync nor an update reads a whole mailbox. At
  most 1000 messages wait at a time.
- **What comes first:** previews use the second connection of the sync, so no server sees another
  login. New mail and flags of the inbox come over the first one, and opening has its own. The second one
  looks at all folders first when it is time to, and loads 50 previews at once in between. Older messages
  of a first sync make room for what someone is looking at.
- **Failures:** a batch may take a minute. If it fails, its messages are tried once more, each
  alone, and one that fails again gets an empty preview until it is opened. After each failure
  previews wait, from ten seconds up to 15 minutes. The sync of the inbox and its state do not
  notice. The log only says how many failed.
- **`snippet`** is `NULL` until someone has looked, and empty if there is nothing to show.
- **Browsers** get `mailbox.previews` and load only lists and conversations again, not the numbers in the
  menu. The third line of a row is as high without a preview, so nothing moves.
- **1000 new messages** (42 MB: plain, with HTML, only HTML with 11 KB of styles, with files) took
  5.1 MB and 100 commands. All had their preview after 0.8 seconds with Dovecot and 5.6 with
  GreenMail; with 50 ms more for each command, after 7 and 9, the first ones after one. Measure
  again with
  `SCRINIUM_MEASURE=1 go test ./internal/mail/sync -run MeasurePreviews -v`.

## Conversations (M8)

- **What belongs together** (`cache/conversations.go`): messages of one account that name each
  other in `Message-ID`, `In-Reply-To` or the first of `References`. The table
  `conversation_ids` has every id that was seen or named, so the order of the sync does not
  matter, and neither does a message in the middle that is missing, as long as the next one
  names an id that is known. A message that belongs to two conversations joins them. Subjects
  do not count.
- Once a day, `Store.ForgetConversations` deletes the ids of conversations of which no message is left.
- Messages from before 0022 are joined at the next start, 100,000 in about a second.
- **Anyone can name any message,** so a stranger who knows an id can get into a conversation.
  Nothing depends on belonging to one: images, the check of the sender and notifications look
  at each message alone.
- **Lists** (`?grouped=1`) have the newest message of each conversation in the folder, without a
  table of their own. A view across accounts asks each folder and merges, which is ten times faster
  than one query. Searches return single messages, and the browser groups them.
- **What is counted:** the folder of the list and all others except junk, trash and drafts, and
  nothing with the flag `\Draft` elsewhere (Gmail's "All Mail").
  Copies with the same `Message-ID` count once (Gmail's "All Mail").
- **Actions** get the ids of the messages in the folder of the list, or those that a search has
  found. So neither the user's own messages in Sent nor what has arrived meanwhile is touched.
- **Reading:** a message is loaded when it comes near the screen, and marked as read when it is
  there. Up to 1000 messages are shown.
- With the setting off, lists and reading are as before.

## Flags, moving and deleting

- One endpoint, `POST /api/v1/messages/actions`, handles any selection:
  accounts in parallel, and one command per folder. It uses the connection for
  opening messages, and reports success per message. The cache changes only
  after the server confirmed.
- **Moving** uses `MOVE`. Without it: `COPY`, wait for the answer, then
  `\Deleted` and `UID EXPUNGE`. go-imap's own fallback sends all of them at
  once, so a refused copy would lose the messages. If a connection breaks after
  such a command was sent, it is not repeated.
- **Without `UIDPLUS`** only a plain `EXPUNGE` is left, which removes everything
  marked as deleted. If that includes other messages, the user is asked before
  anything changes.
- **A moved message keeps its row id**, so undo just moves the same id back. The
  new UID comes from `COPYUID`. With several messages their Message-IDs are
  compared as well, because go-imap sorts the UIDs. Servers without `COPYUID`
  are searched for the Message-ID. If the place stays unknown, the next sync
  loads the message with a new id, and undo is not offered.
- **A sync does not bring a moved message back** to its old folder, although it may have loaded that one just before
  (`cache/leavers.go`). A server never gives a UID to another message, so the places that were left are remembered for some minutes.
- **Row ids of messages are never used again** (`AUTOINCREMENT`), so an outdated
  browser tab cannot act on another message.
- **Trash** and **junk** are created if missing. **Archive** is the folder with that role, or
  the one the user picked (`accounts.archive_folder`); on Gmail it is "All
  Mail". Deleting for good only works inside the trash.

## Folders, emptying and "not junk" (M13)

`internal/mail/sync/folders.go`, `internal/server/folders.go`, and in the browser `FolderDialogs.tsx`.

- **A folder that is renamed or moved here keeps its id,** and so do those inside, with their messages, shares and
  what was read here. After the server has confirmed, `cache.Rename` changes the names in one transaction, also
  that of the chosen archive and the places of draft copies.
- **Nothing else syncs the account meanwhile:** `Manager.hold` stops its worker, as `Change` does, but leaves the other
  accounts alone while the mail server is asked. If the connection breaks after `RENAME`, a new one asks which name
  exists.
- **At the top, there are two names,** `Work` and `INBOX/Work`, because some servers only allow the second. The page
  shows no difference, so neither may exist.
- **Folders with a purpose** are neither renamed nor deleted here. No folder is renamed to a name that would give it a purpose,
  because that could not be taken back.
- **Deleting** moves the messages to the trash first, and only removes folders that are empty then. **On Gmail** the messages stay
  where they are: a folder is a label there, and moving them to the trash would take them out of "All Mail", too.
- **In parts:** deleting and emptying take 500 messages for each request and answer how many are left. The browser asks again,
  shows the progress, and stops when the dialog is closed. Nothing goes on in the background.
- **Emptying** takes only what is below the `UIDNEXT` of the moment when the question was shown. What arrives later stays.
- The numbers in the dialogs come from the server (`GET /mailboxes/{id}/contents`), because the cache may not have
  everything yet.
- `DELETE /mailboxes/{id}` refuses a folder with messages unless `withMessages` is set, so that a new folder can be taken back without a risk.
- **Marking all as read** (`internal/mail/sync/seen.go`, in the browser `markAll.ts`) asks the server what is unread, so it is all of the folder and
  not what the cache has. 2,000 messages for each request, only below the `UIDNEXT` of the first one. The answer names the UIDs that were unread; the
  browser keeps them and sends them back for undo, so the server remembers nothing. If the connection breaks after `STORE`, the second
  try goes on with the same UIDs: they are read by then, and a new search would leave them out of the undo. Who may only read a folder marks
  what is in the cache for themselves (`seen_here`). 20,000 messages take 2 to 3 seconds on Dovecot.
- **Junk:** moving into the junk folder sets `$Junk`, and moving out of it `$NotJunk`, if the folder keeps keywords
  (`PERMANENTFLAGS`). That holds for every move, so undo teaches a filter the opposite again. Messages that go to the trash
  say nothing. Images in the junk folder are never loaded without asking.
- **Tags** are IMAP keywords (`internal/mail/tags`). The name becomes the keyword in the same way as in Thunderbird (`KeywordOf`: modified UTF-7, small letters, `_` for what is
  not allowed), so a tag with the same name is the same one there. After that it never changes, also when the tag gets another name. `tags` has names, colours and the order. `messages.keywords` repeats
  the keywords of `flags` that can be a tag, for the small index `messages_tagged`: not those with a `$` but `$label1` to `$label5`, and not `Junk` and the like (`CanBeTag`, and the same in migration 0050).
  - A folder whose `PERMANENTFLAGS` has neither the keyword nor `\*` would forget it at once, so setting one is refused there with a sentence.
  - `GET /api/v1/tags` also names the keywords that have no tag. The browser adds the five standard ones by itself, because only it knows their names in the language of the user. Once deleted, they are
    `hidden`, or they would come back. The others are offered in the settings.
  - Deleting a tag can take the keyword off all messages first. If that does not work everywhere, the tag stays.
  - In what others share, the keyword is on the owner's server. Each user has their own names for it.
- **IMAP4rev1, also where a server has IMAP4rev2** (`useRev1` in `internal/mail/connect`). For the new one, go-imap writes names of folders in UTF-8, but still takes `&` for
  the start of UTF-7: one folder "Rock & Roll" on Dovecot 2.4 kept the whole account from syncing. Nothing else in Scrinium needs IMAP4rev2.

## Folders of other programs (M20)

`internal/mail/sync/same.go` decides whether a folder on the server is one that Scrinium knows, because shares and
what was read here hang from it. The name proves nothing, and neither does `uidvalidity` alone: GreenMail
gives the same to all folders that are made within a second.

- **The proof are messages:** the five newest and the five oldest with a Message-ID. At least half of them, and no fewer than
  three, have to be there again (all, if there are fewer). If a UID belongs to another message now, it is another folder.
- **Renamed:** only if a folder is missing and another one is new, those with the same `uidvalidity` are opened and compared by
  UID. If two could be it, neither is. Every folder proves it by itself; an empty one goes along with the one
  that it is inside of. An empty folder alone counts as a new one.
- **The same name with new UIDs,** such as after restoring it: the messages are looked for by Message-ID before the cache is
  emptied. If it is the same folder, what was read here waits in `seen_again` until they are loaded, also across a
  restart. If not, its shares end in the same transaction.
- **An error decides nothing:** if the connection breaks, everything stays until the next round.
- **After asking, the folder is opened again.** Messages may have arrived in between, and the folder would look complete without them.

Whether this is worth its code is in [To reconsider](../reconsider.md).
