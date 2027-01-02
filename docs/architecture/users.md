# Users, read-only connections and sharing

## Users and administrators (M10, M11)

Scrinium has had several users since M1, each with their own accounts, calendar
login and settings. Administrators manage them in the settings, and the command line can do the same. What the
pages do is under [The interface](interface.md#the-interface-m11-m16).

- **Administrators** (`users.admin`) manage users: create them, invite them, reset a password,
  lock and unlock them, make them administrators, and delete them. The oldest user became one with
  the migration, and the first user of a new installation is one; `scrinium user add --admin` and
  `user admin <name> on` make more. The command line can do the same as the routes, with the same rules
  (`internal/auth/users.go`).
- **Administrators do not see other users' data**: no accounts, mail,
  calendars, contacts or settings, and they cannot log in as someone else. The list of users has names,
  roles, locks, open invitations, and when someone was last here. `internal/access` knows
  nothing about administrators. Whoever resets a password could use the new one, of course, but
  not unnoticed: the user's own does not work any more.
- **They confirm again who they are** before they delete a user, make an administrator, reset a password
  or invite a user again. It is the same confirmation as for [passkeys](security.md#passkeys-and-logins-m9): the
  password or a passkey, for five minutes. An invitation is included, because whoever has the link
  can log in as that user. Creating someone new, locking and taking a role back need none.
- **One administrator who can log in is always left.** Someone who is locked, or has not used their
  invitation yet, does not count (view `working_admins`). Nobody can demote, lock or delete the last one,
  or take their password in exchange for an invitation, themselves included. The check and the change are in one
  transaction. It has the lock for writing from its start, so two requests at once, or a request and
  the command line, cannot get past it.
- **Locked users** (`users.locked`) have no sessions and no notifications and get no new ones. Every login
  goes through `start` in `internal/auth/sessions.go`, after the password or passkey was checked, and
  only there do they learn it. To everyone else they look like any other user, also in
  how long the answer takes. Nothing else changes: their mail is still synced, and scheduled
  messages still go out.
- **The first user** can be created in the browser (`internal/auth/setup.go`, `web/src/Setup.tsx`), as well as with `scrinium user add`. While there is nobody, every route answers 401 with the code
  `setupNeeded`, and the page shows the setup in place of the login.
  - Whoever finds the address first must not become the administrator. So it takes a **setup code** with 60 bits, which is only in memory and in the log. There is a new one with every start.
    With `SCRINIUM_PUBLIC_URL`, the log also has a link with the code after the `#`.
  - **It is the only secret that is ever logged,** whatever `SCRINIUM_LOG_LEVEL` is. Whoever can read the log can usually also run commands in the container and create a user there, and with the first
    user the code is worth nothing.
  - Wrong codes count as failed logins of an address. The check that there is nobody and the new user are in one transaction, so two requests at once, or a request and the command line, make one
    first user. After that, the route says that the setup is over.
- **An invitation** is a link that is valid for seven days and sets the password, once. There is one for
  each user at most (`user_invitations`): a new one ends the one before. So does a new password from
  elsewhere, because the link could replace it. Only its hash is stored, so the link is shown
  once. The token is after the `#`, which browsers do not send, so it is in no log. It needs
  `SCRINIUM_PUBLIC_URL`, and the API says so without it. Nobody can register without one.
  - Until it is used, users who are new or whose password was reset have none
    (`password_hash` is empty). Inviting again changes nothing for someone who has one.
  - Using it ends all sessions from before, and counts as a confirmation, for adding a passkey right after.
  - An invitation that has ended, was replaced or never existed gets the same answer.
- **Resetting a password** logs the user out everywhere. The [second factor](security.md#the-second-factor) and passkeys (task 30) stay, unless the
  administrator also removes them, for example after a lost device.
- **Deleting a user** removes everything Scrinium has of them, drafts and outbox included. Mail
  stays on the mail servers and collections on the calendar servers; Scrinium
  does not manage the users of the built-in one.
  - In SQLite, `ON DELETE CASCADE` does all of it. `outbox.account_id` has none on purpose: deleting an account must
    not delete unsent mail. With the user, both go in one statement. `TestDeletingAUserLeavesNothing` reads
    the tables from the database, and fails for a new one until it has a row there.
  - In memory, the sync of all accounts stops first, then sessions, live updates, imports, challenges and what
    could be undone end. When the command line deletes a user, the sync looks once
    a minute for accounts that are gone.
  - Ids of users are not used again, because a request may still run for one who is gone.
- Every user can change their own password, with the old one. It ends their other sessions and an open
  invitation.
- Settings for the whole server stay in environment variables. The
  administrator role does not move OAuth secrets into the database.

## Read-only connections (M10)

The user can connect an **account, a calendar or an address book read-only**, whatever the
server would allow: `accounts.read_only` and `dav_collections.user_read_only`. The browser leaves out
what cannot be done, but it is the server that refuses.

**Who refuses.** Two places, on purpose:

- `internal/access` gives the owner Read instead of Write, so every handler refuses in the same way (403).
  It tells apart what is on a server and what only Scrinium knows: `Account` and `CollectionSettings` are the
  settings, which can always change, `Mail` and `Collection` are what is behind them. That is also the
  distinction that shares need: whoever may write to a calendar must not change its settings.
- Right before something changes on a server, for work in the background and for requests that were faster
  than the switch: `toChange` and `writable` in `internal/mail/sync`, `finish`, `QueueLetters`, `maySend` and
  `attempt` in `internal/mail/send`, and `put` and `remove` in `internal/davstore`, which all changes of
  events and contacts go through. An import stops at the next entry.

A test takes all routes from the table and wants to know of each what it does when everything is read-only.
Others record the commands and requests that GreenMail, Dovecot, Radicale and RustiCal get.

**A read-only mail account**

- Folders are opened with `EXAMINE`, also for reading a message, and bodies are loaded with `BODY.PEEK`. When
  the switch changes, connections from before are closed.
- It has no login for SMTP. `smtp_host` can be empty; what was there before stays, unused.
- **What was read** is in `seen_here`, for each user, because others can get to read a folder, too (M12). A
  message counts as read if the server or this table says so: `seen` in the API. `seenOnServer` is what the
  server says, because that cannot be taken back here. Neither a sync nor a restart changes the table, and its
  rows go with the message. A message that another program moves to another folder is a new one, and unread.
- **After switching back,** what was read here stays read, without telling the server. Marking a message as
  unread deletes the row as well.
- **Its addresses** (`senders`) stay the user's own: they say who "me" is, and an answer to all leaves them out. But they
  are not offered, and refused. Answers and forwards start with the default address of the first other account in
  use (`accounts.DefaultSender`). A draft from such an address opens without one, as if it had been removed.
- **Invitations** to such an address are answered from another one. The answer still names the address that was
  invited (`ATTENDEE`), because the organizer knows no other. If the user has organized an event with it, the
  event can change, but the participants cannot be told, and the dialog says so. It can be made up for later.
- **Outbox:** a message whose account becomes read-only is not sent. It says so at once, becomes `failed` when it
  is due, and waits for the user, also after switching back: nobody expects it to go out weeks later. The user can
  take it out and choose another address. If only the copy for the Sent folder is missing, that waits.
- **Copies of drafts** stay on the server as they are, and drafts of other programs there are not offered for
  going on. After switching back, `copies.go` makes up for what has changed.

**A read-only calendar or address book**

- `read_only` is what the server says, and the sync writes it. `user_read_only` is the user's, and the sync
  never touches it. The generated column `writable` is both together, and everything that changes something or
  offers to asks only that. It gets no `PUT`, no `DELETE` and no `PROPPATCH`.
- Its name and colour can only change with the same request that ends it. Whether it is shown is only known to
  Scrinium and can always change.
- It cannot be the calendar for invitations: the switch clears `user_settings.invitation_calendar`, and the dialog says
  so. Answers are stored elsewhere.
- Contacts in it are still suggested, and its events still remind.
- A phone writes to Radicale directly, so this only concerns Scrinium.

**A share never allows more than the connection** (M12), see [Sharing](#sharing-m12).

## Sharing (M12)

- Users can share **a mail folder, a whole mail account, a calendar or an
  address book** with other users of the same Scrinium, **to read or to write**
  (tasks 40 to 42).
- **Scrinium enforces shares itself** and works with the owner's connection, so
  sharing works with every mail and calendar server. The calendar server knows
  nothing of it: shared calendars and address books appear in Scrinium, but not
  in the calendar app of a phone that syncs with Radicale. Radicale's own
  sharing (since 3.7) was considered; it would reach phones, but only with
  Radicale.
- `shares` has owner, kind, target (an account, mailbox or collection), grantee
  and permission. Everything is `ON DELETE CASCADE`, so a deleted account,
  folder, collection or user ends its shares.
- **A share stays with its folder, and never passes to another one** (task 77). If another program
  renames a folder, Scrinium recognises it by its messages, see "Folders of other programs" in
  [mail.md](mail.md). In doubt the share ends: when the folder was deleted, when another one has its name,
  and when it had no messages to recognise it by. That happens before anything of the other
  folder is loaded, so nobody sees it who may not.
- **The owner is told** when a share ends like that (`ended_shares`), at the account in the settings, until
  they have read it. What they delete in Scrinium is no news for them.
- **One package decides who may do what: `internal/access`** (task 33, M10,
  before there are shares). Every handler
  that takes an id from the browser asks it, instead of filtering by
  `user_id` in its query. A test calls every such route as a second user,
  without a share, with one to read and with one to write.
- **Write** means flags, moving, archiving and deleting for mail; creating,
  changing and deleting for events and contacts. **Sending as the owner is not
  part of it.** It may become a permission of its own later. For the same
  reason others can only read events with participants: changing them sends
  messages in the owner's name.
- **Read changes nothing on the server.** Opening someone else's message does
  not mark it as read for the owner. With write, it does, as the owner's own
  mail program would: a folder has one state for everyone.
- Private events (`CLASS:PRIVATE` or `CONFIDENTIAL`) show others only a busy
  time.
- **What others change is recorded** in `share_log`: who, when, which kind of
  action, in which folder or collection, how many. Never subjects or texts. It is
  kept for 90 days, and the owner sees it with the share.
- Shared things carry the owner's name. They are searched, but mail from shares
  is not in the unified inbox and does not notify, and shared calendars do not
  remind, unless the grantee turns that on for the share.
- If the owner's login stops working, the grantee only learns that the owner has
  to connect it again.
- Not planned: sharing with people outside Scrinium, links without a login,
  groups, sending as someone else.

**What is there** is the server and the owner's side (task 40), shared mail (task 41), and shared calendars and address
books (task 42).

- **The rule** is `decide` in `internal/access`: the more generous of the shares that cover something, but never
  more than the connection of the owner allows, and nothing for someone who is locked. `Grant.Shared` says that it
  belongs to someone else. Settings of accounts, senders, drafts and logins cannot be shared at all.
- **Closed unless opened on purpose:** `may` in `internal/server/access.go` answers 403 (`onlyOwner`) for what others share.
  A handler that is also for that calls `mayShared`, after someone has looked at what it shows and does. So a
  new route refuses by itself. `TestRoutesWithAShare` calls every route with a share to read and with one to write, and
  `whenShared` has to say for each call what happens.
- **What a share does not show:**
  - Messages of a conversation in folders that are not shared. The queries in `internal/mail/cache` ask for that
    themselves; `ReadBy` tells them who reads, also for what counts as read.
  - Private events (`ics.ForOthers`, by `CLASS` and by what Apple's programs write), of which one occurrence is enough: they are like events that do not exist, also in the
    answer to a conflict. Only the list of a period has them, as busy. Whole calendars and address books cannot be exported.
  - The owner's answer to an invitation, and the address that they invite from.
- **What nobody does for the owner:** change events with participants, answer invitations, write from their addresses, choose the
  archive, or remove for good what else the owner has marked as deleted. Nothing moves from one user to another. What others
  delete goes to the owner's trash.
- **`internal/shares`** has the shares and the log. The database refuses what must never be, whoever asks: sharing
  what belongs to someone else, with oneself, or two things in one row (`0030_shares.sql`).
- **The log** has a row for each folder or collection of a change, with the name at that time. What comes with a whole account
  is in the log of the account, with the name of the folder. If writing it fails, the change is done all the same, and the
  log of the server says so.
- **Live updates:** `shares.logged` tells the owner that someone else has changed something, which only concerns the log.
  `shares.changed` goes to the owner and the grantee. `shares.Watcher` compares what everybody sees after
  any event, because a share can also end with a folder that is gone from the mail server, or change with the connection.
- **In the browser:** `ShareDialog.tsx`, opened from the account in the settings, the head of a folder, and the dialogs of calendars
  and address books. Every change counts at once. "Shared with you" is an area of the settings.

**Shared mail (task 41)**

- **Folders:** `GET /mailboxes` has shared folders after one's own, each once, with `shared` and `onlyRead`. The accounts they are
  in are not in `GET /accounts`, so nothing offers their addresses or settings. `GET /shared` says whose they are.
- **Hidden** shares are nowhere: not in the list, the search, all inboxes or notifications. Nor are those of an account that its owner
  has paused, except in the list. Only the inbox can be among one's own (`shares.in_inbox`); starred, sent and the others are always one's own.
- **Searching texts** runs on the server of the owner, but counts as the search of whoever searches: a new one ends only their own.
- **What was read** before someone could write stays in `seen_here`. Marking it as unread later deletes the row of the one who does it.
- **Taking back** (`internal/server/shared_mail.go`): what someone moves out of a shared folder may go where they have nothing. For ten
  minutes, `moves` remembers who has moved which message from where to where, only in memory. It allows exactly the way back, as long
  as they may still write there and the message is where they have put it. In the log, that is "restored", in the folder where it is again.
- **Answers** start from the default address of the one who writes, because the message was not for them. The owner's address stays
  among the recipients of an answer to all.
- **Invitations** are shown as in the message, without looking into a calendar (`calendar.InvitationForOthers`).
- **Trouble with the account:** `mailsync.ForOthers` takes out of every error what the owner's server, name or password has to do with it.
  Others only read that the owner has to connect the account again (`state` in `GET /shared`).
- **Live updates:** the workers only know the owner. `shares.Watcher` passes on `mailbox.changed` and `mailbox.previews` to those who have the
  folder, after it has looked at the shares, and `shares.changed` when an account stops or works again.
- **Notifications:** `push` keeps what waits for each user and account. Whether someone still has the share, and wants to hear of it, is asked
  right before sending. A click opens the shared folder. Invitations have only their subject.
- **In the browser:** `shared.ts` decides without React which share a folder or a message belongs to. A single folder has no button of its own
  while its whole account is shared, too. When a share ends while its folder is open, the page says so.

**Shared calendars and address books (task 42)**

- **Lists:** `GET /calendars` and `/address-books` have shared ones after one's own, with `owner`. There, `hidden` is the choice for the
  share, and `readOnly` is what the user may do. Hidden ones stay in the list, so that the column can show them again, but their events and
  contacts are nowhere: not in the calendar, the search, the suggestions or the reminders. What the owner hides is only hidden for the owner.
- **Without an account** with calendars there are still shares: `statuses` is empty then, and the pages show what others share
  (`useCollections` in `web/src/useShares.ts`).
- **The lists in the column** can be closed, that of each account and of each owner (`closedLists.ts`), which changes nothing about what shows. The device remembers
  it until the user logs out, because the names of others are in it.
- **Everything comes from the copy of the owner.** `davstore.Listed` and `Searchable` are the conditions for it in queries that are put
  together, and `working_shares` in the others.
- **Private events** are `busy` in the list: only start and end, without repetition or place. Their key is the start, because the
  original start of one that was moved says more. The search reads what it has found in a shared calendar before it
  counts it, so not even the number of hits says anything. They never remind. Cancelled ones are left out.
- **Changing** works with the login of the owner. The form offers only the calendars of the same owner and account for an event that is there, and
  no participants in one of someone else.
- **Taking back** belongs to whoever has deleted something (`Editor.By`). Each user can take back five things, whosever
  they were, so nobody pushes out what the owner has deleted. The share is asked again.
- **Reminders** come with `shares.remind`, in the time zone of the one who is reminded. `shares.changed` makes `push` look again.
- **Trouble:** `davstore.ForOthers` is to calendars what `mailsync.ForOthers` is to mail, and `owner.stopped` says that the owner has to connect again.
- **Live updates:** `shares.Watcher` passes on the events about calendars and contacts, which do not say which one has changed. Two who share
  with each other would send them back and forth, so what is passed on has `PassedOn` and is not passed on again.
- **Not for shared ones:** invitations are not stored there, imports do not go there, and "meanwhile" in an invitation only looks at one's own.
