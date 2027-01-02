# Writing and sending

- **Drafts** and their attachments live in SQLite and are saved two seconds
  after the last change, and before the form is left (see [The interface](interface.md#the-interface-m11-m16)). Recipients are kept as typed and only checked when
  sending. The server prepares replies and forwards, so quoting, prefixes and
  `References` have one implementation. The mail server gets copies, see
  [Drafts on the mail server](#drafts-on-the-mail-server-m9).
- **Senders** (M6): the table `senders` holds the addresses of each account with name and
  signature. The first is the account's own; triggers create it and keep it equal to
  `accounts.email`. One is the default for new messages. The list comes with
  `GET /api/v1/accounts`, because the field "From" needs all of them at once.
  - An answer or a forward comes from the address the message was sent to: `From` (one's
    own message), `To`, `Cc`, `Delivered-To`, `X-Original-To`. An exact match wins over a
    plus address. Without a match, it is the default.
  - Drafts have a `sender_id`. If the address was removed, sending asks for another one.
  - Scrinium cannot know which addresses a server accepts. A refusal is recognized by
    Microsoft's code 5.7.60 or by its text, at any step, and explained to the user.
- **Signatures** are plain text below a line with `-- `. The server puts them into new
  drafts, and from then on they are part of the text: nothing is added when sending. The
  browser exchanges them with the address (`web/src/signature.ts`), unless the user has
  edited them. Quoting leaves out the signature of the other person, but keeps what is
  quoted below it. A draft with nothing but a signature is not listed.
- **Formatted text** (M8) is a structure of our own (`internal/mail/rich`): a flat list of lines
  with a kind (text, heading, code, item), a depth of quotation and of lists, and pieces that are
  bold, italic, struck through, code or a link. What does not fit does not exist.
  - Drafts keep it as JSON in `rich`; `body` then has the plain version, which the server
    makes. `NULL` is a plain draft. The setting only decides how new messages start.
  - The server writes both versions: `text/plain`, good to read by itself, and simple HTML
    without classes. If nothing is formatted, only the first one is sent.
  - `rich.FromHTML` reads messages to be quoted and what the user pastes. Images are left out and
    tables become text. More than 5000 lines are quoted as plain text. Writing HTML and
    reading it back gives the same text, which a fuzz test checks.
  - **The editor** (`RichEditor.tsx`) needs no package. `richInput.ts` says what a key or an event is about, `richText.ts` changes the structure and
    knows nothing of the page; `richDom.ts` draws it node by node and reads it back. The
    browser only does ordinary typing and input methods by itself, and the changed lines are
    read afterwards. Nobody can stop an input method, which is also the keyboard of most phones, and it writes in the place of what is selected. A chosen
    image is, so `RichEditor` makes a line below it first (`compositionstart`).
  - It is tested in Chrome, Firefox and WebKit, but not yet on real phones, see [Trying Scrinium on a phone](../trying-on-phones.md).
  - Nothing that was pasted or quoted ever becomes HTML in the page of Scrinium. Links can only
    be `http`, `https` and `mailto`, checked in the browser and on the server.
- **Outbox:** sending builds the message and stores it before the first
  attempt. Only what is to go out later is built when it is due. A goroutine sends what is due, one message per account at a time.
  The draft is kept, hidden, until the server accepted the message, so a
  refused one can be edited.
  - Network errors and temporary refusals (4xx) are repeated after one minute,
    doubling up to one hour, without an end. A permanent refusal (5xx) or a
    refused login waits for the user.
  - **All recipients or none:** if one is refused, the message is not sent.
  - **Unclear results are never repeated automatically.** The state `sending`
    is stored right before the end of the message goes out. If no answer
    follows, or Scrinium stops at that moment, the message may have been
    delivered, so the user decides. The `Message-ID` stays the same, which
    lets many servers drop a duplicate.
- **Sent copy:** appended to the Sent folder over a connection of its own,
  unless `accounts.save_sent` is off (Gmail stores it by itself). If this
  fails, only the copy is repeated. It first looks for the `Message-ID`, so no
  copy is stored twice. A missing Sent folder is created. Blind copies are
  listed in this copy only.
- **Suggestions** come from contacts and from the table `addresses`, filled along
  with the message cache. Addresses the user has written to come first, then
  contacts, then all others; senders of junk mail are left out. Each address
  appears once, with the name of the contact if there is one. See
  [Contacts](calendar.md#contacts-m5).
- An account cannot be deleted while it has messages in the outbox.
- Only ASCII addresses work. Others need SMTPUTF8 or IDNA.

## Images in the text (M13)

- **A block of its own** in `rich.Doc` (`image`), between two lines: the upload, a description, and one of three sizes. A line of
  text never has an image in it, so nothing has to flow around it.
- **Uploads with `in_text`** are images for the text, the others are attachments. `NewInlineImage` judges PNG, JPEG and GIF by their data
  and decodes them once. SVG can contain scripts, and WebP is unknown to old programs.
- **Only images of the same draft count:** `ownImage` in `internal/mail/send` leaves out all others when a text is stored.
  `internal/access` cannot see that, because the ids are inside of the text.
- **Removed images stay** until the draft goes, so that undo can bring them back. The limit for attachments counts only what will be sent;
  everything together may be twice as large. Sending checks it once more.
- **The message:** `multipart/related` around the HTML, inside of `multipart/alternative`, and with attachments inside of `multipart/mixed`.
  Names and ids are made anew (`image-1.jpg`). The plain version has the description in brackets.
- **Made smaller in the browser** (`web/src/images.ts`): 1600 pixels at the longer side, and always written anew, which removes the EXIF
  data. Animated GIFs stay as they are. The original stays in the memory of the page, for attaching it instead.
- **In the editor,** the line of an image is `contenteditable=false`, and choosing it selects the line as a whole. Arrow keys stop at images
  because the editor sees to that: browsers jump over them. What is typed at one goes below it.
- **Drafts of other programs** come back with their images in place. What cannot be shown there becomes an attachment.
- **Quoted messages** have a word where an image was, but only for images that were part of the message, not for those from the internet.

## Templates (M13)

- `internal/mail/templates`: a name, a subject and a text, up to 100 for each user. They exist nowhere else, so they are in SQLite.
- Saving a message as one leaves out the signature, images, and what is quoted or passed on (`rich.Doc.Own`).
- Inserting happens in the browser, at the cursor. It never replaces anything, and fills in the subject only if there is none.

## Drafts on the mail server (M9)

The draft in SQLite is the one that counts. `send/copies.go` keeps a copy in the Drafts folder,
unless `accounts.save_drafts` is off or the account is read-only, and compares both. `mailsync.DraftFolder` does the IMAP
part, over a connection of its own. One job per account runs at a time.

- **When:** a minute after the last change, or as soon as the editor is closed. `version`
  in `draft_sync` goes up with every change, and `copied` is the version on the server. That table has all about the copy, and `drafts` only what was written. Drafts with nothing but
  a signature are not copied.
- **What:** the whole message with blind copies, `\Draft` and `\Seen`. The `Message-ID` stays the
  same for a draft; the message that is sent later gets another one. Recipients that are no
  addresses yet are written as typed.
- **Never none:** `draft_copies` gets a row before the server gets the message, then the place of
  the new version (`APPENDUID`), and only then the old one is deleted. If something breaks, the
  message is found again by its `Message-ID` and its SHA-256. The rows outlive their draft, so
  copies of sent and discarded drafts are deleted later, too.
- **Another name for the folder:** the sync changes the places in `draft_copies`, perhaps while a job looks for a copy at the old one. So a row is only forgotten if it still
  has the place where someone has looked (`ForgetCopyAt`). Otherwise the job begins again.
- **Deleting** uses `UID EXPUNGE`. Without it, and if others are marked as deleted in the folder,
  the old copy is only marked as well, and tried again with the next version or after an hour.
- **What is missing is checked on the server by UID,** never by searching: some servers do not find
  at once what was just stored. The sync only says when to look. It looks at the Drafts folder
  every five minutes, or as often as the user has chosen, so that is how long changes from elsewhere can take.
- **Changed in another program:** the copy is gone, and there is another message with its
  `Message-ID`. That one becomes a draft of its own. If ours has not changed since the last copy,
  it is hidden (`superseded_by`) instead of being overwritten, because it may be open in a
  window. Whoever goes on typing there gets it back, and has two drafts.
- **Gone without another one:** the draft stays, says so, and is copied again when it changes.
- **Encrypted:** the copy of a draft that will be encrypted is, too, see [encrypted mail](encryption.md#writing).
- **Written in another program:** "Go on writing" makes a draft of the message. Nothing changes on
  the server until the draft does. What cannot be read completely, such as drafts encrypted to a key that is not here,
  stays where it is. Images from inside the text become attachments. `format=flowed` is joined to
  paragraphs again.
- **Turning copies off** deletes them. What another program has written stays if it was only
  opened here and not changed.
- **Gmail** keeps a message without a folder in "All Mail", so old versions are moved to the trash.
  A draft that was changed on its website has another `Message-ID`: ours then says that it is
  gone, and the other one is listed next to it.
- **Servers that change the `Message-ID`** (Exchange is said to) are no problem with `UIDPLUS`.
  Without it, the new message is recognized by its date. If that fails, too, the copy stays as it
  is and the draft says so; otherwise each version would leave another one behind.

## Sending later and taking back (M9)

- Both are times in the outbox. `send_at` is what the user has chosen, and `next_attempt_at` when
  it is due. The browser calculates "tomorrow morning" in its time zone and sends a moment, so
  the server needs no time zones.
- **Scheduled messages are checked at once and built when they are due,** for the right `Date`. The
  draft stays hidden behind them and cannot change.
- **More than a day late,** a scheduled message does not go out by itself any more: it becomes
  `failed` and asks. That is checked whenever something is due, so it also counts for a computer
  that slept. Timers run for a minute at most, because they stand still meanwhile.
- **What will not go out** says so in the outbox and in the settings: the account is paused or
  [read-only](users.md#read-only-connections-m10), its login is refused, or the address was removed. A paused
  account only holds back what is scheduled.
- **Taking back:** a message waits for `user_settings.undo_seconds` (10 by default). The server counts, so
  closing the window changes nothing. Undo and sending take the same lock, so it either comes
  back or is sent. Answers to invitations and messages to participants do not wait.

## Later, and waiting for an answer (M14)

`internal/mail/later` decides when, `mailsync/later.go` moves the messages.

- **A folder "Later" on the mail server** has what was put away, so it is away on the phone, too. The first use creates it, or takes one with this name.
  Creating a folder ends the connections of the account, so whoever needs the same one waits for it, and reading and flags try again (`targetOr`, `dropped`).
  Its name is in `accounts.later_folder`, and it has the role `later`, but can be renamed. If another program renames it, the sync
  recognises it by its messages, as every folder, see "Folders of other programs" in [mail.md](mail.md).
- **The table `later`** says when a message comes back and where to, and nothing about what it is. It names the message by its id in the cache, which moving keeps,
  and by its `Message-ID` for when the cache had to load it again. A message in the folder without a row has no time, and stays.
- **The row is written before the message moves,** and `returning` before it moves back. If the connection breaks after that, the server is asked: is it still in the folder,
  or at home? Without `MOVE`, it can be in both. Then only the copy in the folder goes. So nothing comes back twice, and nothing is forgotten because the cache lacks it.
- **What another program does counts:** a message that is not in the folder any more when it is due is forgotten. If the whole folder is gone, that takes a day longer.
- **In the lists,** a message stands where it came back (`messages.returned_at`). Lists are sorted by `listed_at`, a virtual column with indexes, which costs nothing measurable
  with 100,000 messages. Searches are still by `received_at`. A row in `later` keeps the time for 30 days, for a cache that is loaded again.
- **Unread** becomes only the newest message of each conversation. All that is due together is one notification for each account.
- **An answer brings it back at once,** if it has arrived since (`later.since`, with a minute for a clock that is behind). A message that another program only moves to
  another folder looks new, too, but has an older date.
- **Waiting** (`awaited`) is about the `Message-ID` of a message that was sent, which stays in the Sent folder. An answer names it in `In-Reply-To`, or names a message that the user
  has written after it. The choice is kept with the draft, and counts from when the message is really sent.
- **Nobody has answered** if a program has: `Auto-Submitted`, `Precedence` (but not `list`), and reports about delivery (`messages.automatic`). The user's own messages do not count either.
  Messages from before the update are taken for those of people.
- **Only in the user's own accounts,** and never in one that is only read. If an account is paused or becomes read-only, everything waits.
- 1,000 messages that are due at the same time are back after 0.1 s on a server in memory, with 100 for each command.
- **The pages:** `/later` lists all of it (`LaterPage.tsx`), and the folder of an account shows when each message comes back in the place of its date. The browser
  calculates the times to choose from (`sendLater.ts`), as for sending later. Messages of a conversation that were put away together are one line (`conversationId`).
  Undoing is an ordinary move back. "Follow up" is a reply to all on one's own message, which goes to the same recipients.

## Rules and holiday replies (M14)

`internal/mail/managesieve` speaks ManageSieve (RFC 5804), and `internal/mail/rules` writes and reads the script.

- **The mail server sorts and answers,** also when Scrinium is off. That needs Sieve, which Dovecot, Cyrus and Stalwart have. Gmail and Outlook.com do not; there, and
  where nothing answers, `GET /api/v1/accounts/{id}/rules` says so as `problem`.
- **The connection** goes to the host of IMAP, port 4190, with `STARTTLS` and the same login. All three can be changed in the account, for which the password has to be
  entered again. It is only unencrypted if IMAP is, too. What a server sends has limits, and what it said before the encryption is thrown away. It connects when someone
  looks at the rules or changes something, and not all the time.
- **The script `scrinium` is the only place of the rules:** as Sieve, and as JSON in a comment, with a checksum of both. If the checksum does not fit, someone has changed
  it. Then the page gets the script (`byHand`), and it is only replaced after the user has agreed (`replaceByHand`). The version of a page is a hash of the script, so that
  of two pages only the first one wins.
- **The database only has what must not wait for that server:** whether there are rules, and when a reply is on (`accounts.has_rules`, `reply_on`). It is what was seen last.
- **A script of another program is never deleted.** If one is active, the user decides whether ours goes on with it (`include`, at the end) or takes its place.
- **What users type is only ever a string.** `quote` is the only way into the script. The script never has `require "variables"` or `"encoded-character"`, so `${}` means
  nothing. A test takes 10,000 random texts in every field through a reader of its own, and 60 through Dovecot.
- **A folder that is gone** would end the whole script for a message, and with it the holiday reply. So every rule asks for its folder first (`mailboxexists`), and the page
  names what is missing. Renaming a folder in Scrinium changes the rules; if that fails, there is a warning.
- **The reply comes first,** because a rule can end the script. It is sent once in so many days, never to lists and programs, which `vacation` takes care of. Its `:handle`
  stays while only the words change, and is a new one for a new period. All sender addresses of the account count, also those that are added later.
- **The page** (`web/src/settings/Rules.tsx`, `/settings/accounts/{id}/rules`) stores each change at once, and always everything, because the server has one script.
  `saveRules.ts` lets one request follow the other: switching off, sorting and deleting show before the server has them, a form waits. If someone else was faster, it loads
  their rules, keeps the form open, and looks for the rule again by what it says, because rules have no ids.
- **A new rule ends with "no more rules after it",** because two rules that move the same message would leave two of it.
- **"Make a rule of it"** in the menu of a message opens the form with the `List-Id`, otherwise with the sender. It is not there for Gmail and Outlook.com, for accounts that
  are only read, for the mail of others, and for what the user has sent.
- **While a reply goes out,** the folders and the settings say so, from `autoReply` of the account. `rules.changed` tells the open pages when that is new.
- **There is no forwarding, on purpose:** whoever gets into Scrinium for a minute could read all mail from then on.
- **Not verified:** Cyrus, Stalwart, Open-Xchange and real providers.
