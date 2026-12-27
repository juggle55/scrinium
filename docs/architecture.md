# Architecture

This document records the decisions behind Scrinium and why they were made.
Change it when a decision changes, and add a line to the decision log.

## Principles

1. **Small and boring.** One process, one SQLite file, standard library first.
   Every dependency must earn its place; a one-person project pays for each one
   in upgrades for years.
2. **The servers are the source of truth.** Mail lives on the IMAP servers,
   calendars and contacts live in Radicale. Scrinium keeps caches it can
   throw away and rebuild, and never becomes the only copy of anyone's data.
   Drafts and unsent messages are the exception until they are sent.
3. **Standards over integrations.** IMAP, SMTP, CalDAV, CardDAV, OAuth2. No
   provider-specific APIs unless there is no standard way.

## Shape of the system: one binary, two layers

Scrinium is a **modular monolith**: one Go binary, shipped as one container,
with a strict boundary between backend and frontend.

- **Backend (Go):** JSON API under `/api/v1/`, background workers (one IMAP
  sync worker per account, one DAV sync worker) as goroutines in the same
  process, live updates to the browser via server-sent events.
- **Frontend (React):** a single-page app built to static files and embedded
  with `go:embed`. It talks to the backend only through `/api/v1/`.

Why not separate backend and frontend deployments: for a self-hosted app with
one or a few users, two services only add work (two images, CORS and cookie
setup, versions that drift apart) and buy nothing. Because the API boundary is
strict, a separate frontend, a CLI or a mobile app can still be added later
without changing the backend.

No message queue, no separate worker service, no Redis: background work runs
in the same process and its state lives in SQLite.

### Planned packages

```
internal/config      environment variables
internal/db          SQLite connection, embedded migrations, helpers for transactions
internal/server      HTTP routing, API handlers, SPA serving
internal/auth        login, passkeys, sessions, users and invitations (M1/M9/M10)
internal/webauthn    checking passkeys (M9)
internal/oauth       signing in at mail providers (M3)
internal/secrets     encryption of stored credentials (M1)
internal/accounts    mail accounts of each user (M1)
internal/events      live updates for the browsers of a user (M1)
internal/mail/connect  logging in to IMAP and SMTP servers (M1)
internal/mail/cache  folders and message envelopes in SQLite (M1)
internal/search      reading search queries, asking the indexes (M2/M5)
internal/mail/sync   IMAP sync engine, opening messages (M1)
internal/mail/send   drafts, outbox, SMTP submission (M1)
internal/mail/mime   parsing, building, HTML sanitizing (M1)
internal/mail/images loading remote images (M1)
internal/dav         CalDAV/CardDAV client (M4/M5)
internal/davstore    login, sync, copy and writing, shared by calendar and contacts (M4/M5)
internal/transfer    import and export of events and contacts (M9)
internal/contentline the lines that iCalendar and vCard consist of (M4/M5)
internal/calendar    calendars and events (M4)
internal/calendar/ics reading and changing events: repetitions, time zones (M4)
internal/calendar/feeds calendars from an address (M13)
internal/contacts    address books and contacts: suggestions, changing them (M5)
internal/contacts/vcard reading and changing vCards (M5)
internal/invalid     the error for input that the user has to correct
internal/phrase      everything the server says to users, for translating it
internal/retry       when to try again, for both kinds of sync and for sending
internal/quote       makes texts from other servers safe to show
internal/contain     keeps a panic from ending the program
internal/locale      the languages, from web/locales and the data directory
internal/access      who may read or change what, with shares (M10)
internal/shares      shares, and the log of what others change (M12)
internal/backup      copies of the database: making, checking and restoring them (M13)
```

## Stack

| Layer | Choice | Notes |
|-------|--------|-------|
| Backend | Go 1.27+, `net/http` (routing patterns) | Static binary, `CGO_ENABLED=0` |
| Database | SQLite via `modernc.org/sqlite` (pure Go) | WAL mode; FTS5 for search |
| IMAP | `github.com/emersion/go-imap/v2` (`imapclient`) | **Pre-release (beta)**: pin an exact version, test every upgrade against Dovecot |
| MIME | `github.com/emersion/go-message` | Parsing and building messages; already a dependency of go-imap. Import `go-message/charset` for legacy charsets |
| MIME fallback | `github.com/jhillyerd/enmime` | Only if go-message fails on too much real-world mail: more tolerant, but more dependencies |
| SMTP | `github.com/emersion/go-smtp`, `go-sasl` | `net/smtp` is frozen. XOAUTH2 is a few lines on top of go-sasl |
| HTML sanitizing | `github.com/microcosm-cc/bluemonday` | Server side, before mail reaches the browser |
| HTML parsing | `golang.org/x/net/html` | Finds earlier messages; bluemonday uses it, too. `publicsuffix` from the same module helps to check senders |
| CalDAV/CardDAV client | Our own, on `net/http` and `encoding/xml` | A handful of request types; see the decision log for why not go-webdav |
| iCalendar | `github.com/emersion/go-ical` | Parsing; go-ical does not wrap long lines and only knows IANA time zones |
| vCard | Our own, sharing the text layer of the calendar (M5) | Changes single lines and keeps all others, see the decision log |
| Recurrence | `github.com/teambition/rrule-go` | Calculating recurring events when they are needed; comes with go-ical |
| Calendar/contacts server | Radicale (default), separate container | GPLv3, separate process, so no licensing impact |
| Second DAV server for tests | RustiCal | Rust, one binary, SQLite; AGPL-3.0, separate process. Still 0.x, so not the default yet |
| Frontend | React, Vite, TypeScript, Tailwind v4, TanStack Query | Built to static files, embedded with `go:embed` |
| Packaging | Distroless static image, Podman Quadlet | |

Only `modernc.org/sqlite` is used in M0; the others arrive with the milestone
that needs them.

## Pod layout (from M4)

```
                 reverse proxy (TLS)
                 ├── /                          → scrinium :8080
                 └── /.well-known/caldav,
                     /.well-known/carddav,
                     /radicale/                  → radicale   :5232   (phones, desktop apps)

  pod ┌──────────────────────────────────────────┐
      │ scrinium  ── localhost:5232 ──▶ radicale │
      │ volume: scrinium-data (SQLite)           │
      │ volume: radicale-data   (collections)      │
      └──────────────────────────────────────────┘
```

- Containers in a pod share `localhost`, so Scrinium reaches Radicale
  without exposing it.
- Radicale uses htpasswd (bcrypt) authentication. Scrinium stores each
  user's Radicale credentials encrypted, like mail credentials. The address of
  the server is configured by the administrator, so users cannot point Scrinium
  at other machines, and passwords are never sent to any other address. Single
  sign-on
  through Radicale's reverse-proxy header authentication is worth evaluating
  later.
- The reverse proxy removes `/radicale` from the path and sends it as
  `X-Script-Name`, so that Radicale's answers contain the right addresses. See
  `docs/calendar.md`.
- Radicale does not start without a file with users. It is in its volume, and the
  first user is created before the first start.
- Two volumes to back up: `scrinium-data` and `radicale-data`, see [Backup](#backup-m13).

## Mail: data model and sync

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
  - The newest 200 inbox messages come first, then the newest of every other
    folder, then the older ones in batches.
  - **Changed flags:** with CONDSTORE (RFC 7162) only what changed since
    `highestmodseq`; otherwise the newest 500 messages of a folder are
    compared, so flag changes on older ones go unnoticed.
  - **Deleted messages:** if the number of messages differs from the cache
    once the new ones are loaded, compare all UIDs. go-imap does not support
    QRESYNC, and this works on every server.
  - If `uidvalidity` changes, drop the folder's cached messages and resync. A
    renamed folder counts as a new one.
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
  then reloads it. Events are not stored, so it reloads everything after
  reconnecting. Browsers allow six HTTP/1.1 connections per host and each open
  tab uses one, so the reverse proxy should speak HTTP/2. A page that is left closes its
  connection, because browsers keep such pages to go back to; when one comes back, it connects again.

### Previews (M11)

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

### Conversations (M8)

- **What belongs together** (`cache/conversations.go`): messages of one account that name each
  other in `Message-ID`, `In-Reply-To` or the first of `References`. The table
  `conversation_ids` has every id that was seen or named, so the order of the sync does not
  matter, and neither does a message in the middle that is missing, as long as the next one
  names an id that is known. A message that belongs to two conversations joins them. Subjects
  do not count.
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

### Flags, moving and deleting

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
- **Row ids of messages are never used again** (`AUTOINCREMENT`), so an outdated
  browser tab cannot act on another message.
- **Trash** and **junk** are created if missing. **Archive** is the folder with that role, or
  the one the user picked (`accounts.archive_folder`); on Gmail it is "All
  Mail". Deleting for good only works inside the trash.

### Folders, emptying and "not junk" (M13)

`internal/mail/sync/folders.go`, `internal/server/folders.go`, and in the browser `FolderDialogs.tsx`.

- **A folder that is renamed or moved here keeps its id,** and so do those inside, with their messages, shares and
  what was read here. After the server has confirmed, `cache.Rename` changes the names in one transaction, also
  that of the chosen archive and the places of draft copies. A folder that another program renames is still a new one.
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
- **IMAP4rev1, also where a server has IMAP4rev2** (`useRev1` in `internal/mail/connect`). For the new one, go-imap writes names of folders in UTF-8, but still takes `&` for
  the start of UTF-7: one folder "Rock & Roll" on Dovecot 2.4 kept the whole account from syncing. Nothing else in Scrinium needs IMAP4rev2.

### Writing and sending

- **Drafts** and their attachments live in SQLite and are saved two seconds
  after the last change, and before the form is left (see [The interface](#the-interface-m11)). Recipients are kept as typed and only checked when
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
  - **The editor** (`RichEditor.tsx`) needs no package. `richText.ts` changes the structure and
    knows nothing of the page; `richDom.ts` draws it node by node and reads it back. The
    browser only does ordinary typing and input methods by itself, and the changed lines are
    read afterwards. It was tried in Chromium only.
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
  [Contacts](#contacts-m5).
- An account cannot be deleted while it has messages in the outbox.
- Only ASCII addresses work. Others need SMTPUTF8 or IDNA.

### Images in the text (M13)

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

### Templates (M13)

- `internal/mail/templates`: a name, a subject and a text, up to 100 for each user. They exist nowhere else, so they are in SQLite.
- Saving a message as one leaves out the signature, images, and what is quoted or passed on (`rich.Doc.Own`).
- Inserting happens in the browser, at the cursor. It never replaces anything, and fills in the subject only if there is none.

### Drafts on the mail server (M9)

The draft in SQLite is the one that counts. `send/copies.go` keeps a copy in the Drafts folder,
unless `accounts.save_drafts` is off or the account is read-only, and compares both. `mailsync.DraftFolder` does the IMAP
part, over a connection of its own. One job per account runs at a time.

- **When:** a minute after the last change, or as soon as the editor is closed. `drafts.version`
  goes up with every change, and `copied` is the version on the server. Drafts with nothing but
  a signature are not copied.
- **What:** the whole message with blind copies, `\Draft` and `\Seen`. The `Message-ID` stays the
  same for a draft; the message that is sent later gets another one. Recipients that are no
  addresses yet are written as typed.
- **Never none:** `draft_copies` gets a row before the server gets the message, then the place of
  the new version (`APPENDUID`), and only then the old one is deleted. If something breaks, the
  message is found again by its `Message-ID` and its SHA-256. The rows outlive their draft, so
  copies of sent and discarded drafts are deleted later, too.
- **Deleting** uses `UID EXPUNGE`. Without it, and if others are marked as deleted in the folder,
  the old copy is only marked as well, and tried again with the next version or after an hour.
- **What is missing is checked on the server by UID,** never by searching: some servers do not find
  at once what was just stored. The sync only says when to look. It looks at the Drafts folder
  every five minutes, so that is how long changes from elsewhere can take.
- **Changed in another program:** the copy is gone, and there is another message with its
  `Message-ID`. That one becomes a draft of its own. If ours has not changed since the last copy,
  it is hidden (`superseded_by`) instead of being overwritten, because it may be open in a
  window. Whoever goes on typing there gets it back, and has two drafts.
- **Gone without another one:** the draft stays, says so, and is copied again when it changes.
- **Written in another program:** "Go on writing" makes a draft of the message. Nothing changes on
  the server until the draft does. What cannot be read completely, such as encrypted drafts,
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

### Sending later and taking back (M9)

- Both are times in the outbox. `send_at` is what the user has chosen, and `next_attempt_at` when
  it is due. The browser calculates "tomorrow morning" in its time zone and sends a moment, so
  the server needs no time zones.
- **Scheduled messages are checked at once and built when they are due,** for the right `Date`. The
  draft stays hidden behind them and cannot change.
- **More than a day late,** a scheduled message does not go out by itself any more: it becomes
  `failed` and asks. That is checked whenever something is due, so it also counts for a computer
  that slept. Timers run for a minute at most, because they stand still meanwhile.
- **What will not go out** says so in the outbox and in the settings: the account is paused or
  [read-only](#read-only-connections-m10), its login is refused, or the address was removed. A paused
  account only holds back what is scheduled.
- **Taking back:** a message waits for `users.undo_seconds` (10 by default). The server counts, so
  closing the window changes nothing. Undo and sending take the same lock, so it either comes
  back or is sent. Answers to invitations and messages to participants do not wait.

### Later, and waiting for an answer (M14)

`internal/mail/later` decides when, `mailsync/later.go` moves the messages.

- **A folder "Later" on the mail server** has what was put away, so it is away on the phone, too. The first use creates it, or takes one with this name.
  Creating a folder ends the connections of the account, so whoever needs the same one waits for it, and reading and flags try again (`targetOr`, `dropped`).
  Its name is in `accounts.later_folder`, and it has the role `later`, but can be renamed. If another program renames it, it is known by its `UIDVALIDITY`
  together with a `Message-ID` that was put there. Most servers give several folders the same `UIDVALIDITY`, so neither is enough alone.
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

### Rules and holiday replies (M14)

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

### Search (M2)

**Subject, people and snippet** are searched in SQLite while the user types:

- The FTS5 table `message_search` indexes the message cache. It uses trigrams,
  so that parts of words match, which matters for German compounds. It takes
  about 50 MB for 100,000 messages (22 MB with whole words) and holds no copy of
  the texts.
- **Triggers** on `messages` keep the index current, so no code can forget it.
  `INSERT OR REPLACE` only tells them which rows it removed with
  `recursive_triggers`, which is on for every connection. Flags are not part of
  the index and changing them does not touch it. The index adds about 1.1
  seconds to storing 20,000 messages.
- **One query:** collect the ids the index finds, then walk through the messages
  by date until the page is full. Asking the index about each message instead
  took 20 seconds for rare words.
- **Speed** with 100,000 messages: up to 45 ms for words of three or more
  characters. Shorter ones are not in the index and use `LIKE`, which takes
  about 120 ms if nothing matches and only ignores accents in longer words.
  Filters alone take about 90 ms if nothing matches. Measure again with
  `go test ./internal/mail/cache -run '^$' -bench Search -benchtime 10x`.
- **Filters above a list** (unread, starred, with attachments) are searches in that folder or
  view (`view`, `accountId`), at most 29 ms with 100,000 messages.
- **API:** `POST /api/v1/search`. `keep` names messages that stay in the
  results although they do not match: reading a message must not remove it from
  a search for unread ones, and hits in message texts come in this way.
- **Search terms** are neither logged nor part of any URL. The browser keeps
  them in its history state, for going back and reloading.

**The latest messages with a contact** (M11, `cache/exchanged.go`, `GET /api/v1/contacts/{id}/messages`) are
the five newest from one of the contact's addresses, or to one (To and Cc), in all folders of the enabled
accounts except junk, trash and drafts.

- **The index finds candidates, the comparison decides.** `message_search` also finds `joanna@example.org` for
  `anna@example.org`, so the whole address is compared with `from_addr`, `to_json` and `cc_json`, regardless
  of case. As in the search, SQLite walks through the messages by date until there are enough.
- **Copies count once,** by their `Message-ID`, also in two accounts. The one in an inbox opens.
- **Sent** means that it lies in a Sent folder, or is from an address of the user.
- **Whose:** `internal/access` is asked about the contact, and the mail is always that of the user who asks.
  That stays so when contacts are shared (M12).
- **Speed** with 100,000 messages: 7 ms for an address that never occurs, 42 ms for one in every fifth message,
  83 ms for one in every message, and 103 ms if 20,000 others only look similar. Measure again with
  `go test ./internal/mail/cache -run '^$' -bench Exchanged -benchtime 20x`.

**Contacts and events** (M5) are searched on the same page, with requests of their own
(`POST /api/v1/search/contacts` and `/calendar`), so that a slow one holds up no other.
Hidden calendars and address books are left out.

- **Index:** `contact_search` and `event_search` use trigrams, too, but keep their texts,
  because words of one and two characters need `LIKE`. Go fills them in the transaction
  that stores an object, and triggers clean up. Objects from before the index are brought
  in at startup by a goroutine, one per transaction (`davstore/index.go`).
- **The language** is that of mail (`internal/search`). With a filter that only makes
  sense for messages, or without a word to look for, contacts and events are left out.
  `before:` and `after:` also apply to events.
- **Phone numbers:** neighbouring words of digits and signs are compared as one number,
  without zeros at the start. `0170 1` finds `+49 170 1…`.
- **A series is one result** with its next date, or its last one if it is over. If only an
  occurrence that was changed on its own has the words, the result is this one.
- **Order:** contacts with the words in their name come first. Events from today on come
  first, the nearest first, then what is over, the latest first. Only events that may get
  into the 200 results are read and calculated.
- **Speed:** at most 9 ms with 5000 contacts and 30 ms with 10,000 events, 1000 of them
  series without an end. Measure again with
  `go test ./internal/contacts ./internal/calendar -run '^$' -bench Search -benchtime 10x`.

**Message texts** are searched by the mail servers with `UID SEARCH`, only when
the user asks for it. They are not indexed in SQLite: that would mean
downloading all mail once and keeping an index of nearly half the size of the
texts. Even without the texts themselves, it would hold the words of every
message.

- **One command per word**, only for the text. A message matches if each word is
  in its text (says the server) or in its subject, people or snippet (says the
  cache). In a single command, a word in the subject would have to match by the
  rules of the server, and "nummer invoice" would miss an invoice with the
  subject "Versicherungsnummer". Servers without an index of their own read the
  mail once per word.
- **Filters** are checked in the cache. Dates are sent along, a day or two
  wider, because IMAP ignores time zones.
- **Connections:** one per account for the duration of the search, so there are
  up to four per account. Accounts are searched in parallel, folders one after
  another, inboxes first. A folder may take 60 seconds, then the search of this
  account ends with an error.
- **One search per user:** a new one ends the old one and waits until its
  connections are closed. Closing the request, changing the account and shutting
  down end a search, too.
- **API:** `POST /api/v1/search/texts` streams one JSON object per line: first
  the accounts, then ids of hits and the end of each account. The browser passes
  the ids to `POST /api/v1/search` as `keep`. So hits are sorted, paged, updated
  and handled like all other results. The limit is 1000 hits.
- **Dovecot** builds its index during the first search and refuses the search if
  that takes too long. It goes on building, so trying again later helps.

## Calendar and contacts (M4, M5)

Radicale is the source of truth. Scrinium is a CalDAV/CardDAV client with a
**complete local cache in SQLite**, because searching, range queries ("this
week") and address autocomplete while typing must answer in milliseconds, and
CalDAV queries against a server that stores one file per item cannot.

Unlike mail bodies, the raw iCalendar and vCard objects **are** stored in
SQLite: they are a few KB each, and thousands of them are a few MB. Contacts with
photos are the exception, with up to 1 MB or more. Lists and suggestions must
therefore never read the raw text.

**Sync**

1. Discover calendars and address books via `/.well-known/caldav` and
   `/.well-known/carddav`, then the principal and home sets. The two can have
   separate principals: RustiCal reports no address books under `/caldav`. A server
   may have only one of the two; the login fails only if it has neither.
2. One `PROPFIND` on the home set returns names, colours and `sync-token` of all
   calendars, another one those of all address books. Usually nothing changed, and this is the only request.
3. If a token is new, ask with `sync-collection` (RFC 6578) what changed since the
   last time, and `multiget` it in batches of 100 (contacts: 20,
   because of their photos). Each batch is stored at once,
   the token with the last one, so an interrupted sync continues where it stopped.
   The token of the report is stored next to the one of the overview, because
   RustiCal writes them differently.
4. At startup, once a day and if a token is rejected, compare everything:
   `sync-collection` without a token lists all items with their ETags (`PROPFIND`
   does on servers without tokens). Load what differs, delete what is missing.
   Changes alone are not enough: RustiCal 0.20.3 answers an invalid token with the
   full list, which does not say what was deleted.
5. Run at startup, every two minutes, when the settings are opened, and right after
   Scrinium's own writes.
6. If the user changes something through Scrinium while a sync is running, that sync
   stores nothing more and starts again: its answers may be from before the change.

Calendars and contacts each have one goroutine, which works for all users, one after
the other, and a state of their own: trouble with one does not hold up the other. Only
a refused login stops both. Who had an error waits
10 seconds, then longer and longer, up to 15 minutes. If a login that worked before
is refused three times in a row, the sync stops until the login is changed.

An item that cannot be read, is too large or is missing in the answer is stored as
unreadable, counted in the settings, and loaded again only when it changes.

**Writes** go to Radicale first, with `If-Match` (update) or
`If-None-Match: *` (create). A `412 Precondition Failed` means someone else
changed the item: refetch it and show the conflict. After a successful write the
item is loaded again, because Radicale stores it in a different form than it was
sent. Only then update the cache.

- **Only what the user changed** goes to the server. `ics/edit.go` replaces single
  lines of the raw text and leaves all others as they are, byte for byte, because
  other programs keep things there that Scrinium does not know. The server builds
  rules and time zones itself from checked values; the browser never sends
  iCalendar. Two lines are removed because they would contradict the new text:
  Apple's map position when the place changes, and the formatted description of
  Outlook when the description changes.
- **Series:** a change applies to one event (its own `VEVENT` with `RECURRENCE-ID`)
  or to all. If the series moves, its exceptions move along. Events that were
  changed on their own and no longer fit are only removed after the user agreed.
  Rules that the form cannot show are described in words and stay; the time of day
  can change, the day cannot. "This and all following" divides the series, see below.
- **This and all following** (M8, `ics/split.go`, `calendar/following.go`): the old series ends
  with `UNTIL` ahead of the event, and a new one with a new UID begins with it. What is left of
  `COUNT`, exceptions, added dates and events that were changed on their own go to the part they
  belong to. Afterwards, the user's change applies to all of the new series.
  - **Checked before storing:** both parts together must take place exactly when the old series
    did, over nine years around the event. If not, it is refused.
  - **The new series is stored first,** then the old one is shortened. If that fails, the new one
    is deleted again. If this fails, too, or nobody knows what happened, the user is told that
    events may exist twice, and participants are told nothing.
  - **Participants** get the end of the old series and an invitation to the new one, or neither.
    Their answers are taken along, unless the time changes. Those to the old series stay
    with it, because the UID differs.
  - It is not offered for the first event, the last one, and series of someone else.
  - Reminders that were due before are noted as shown for the new UID.
- **Conflicts:** the user sees both versions. Overwriting applies only the user's
  changes, to the current version and with its ETag. If the event was deleted
  meanwhile, it can be created again from the form.
- **No answer:** if the connection breaks during a write, Scrinium loads the item
  and compares, before it says whether it worked. Closing the browser does not
  stop a write that has started.
- **ETags:** a proxy that compresses answers marks them as weak, and servers refuse
  those in `If-Match`. Scrinium sends them back as strong ones. Without any ETag, an
  event cannot be changed, because that could overwrite someone else's version.
- **Moving to another calendar** creates the event there first and then deletes the
  old one. If that fails, it exists twice, which the user is told.
- **Undo:** deleted events stay in memory for two minutes, five per user. A restart
  forgets them.
- **Participants** can be invited by the organiser, see below. Of an event of someone else,
  the user can only change the reminder, the calendar and the own answer.
- **Events of someone else** keep their `SEQUENCE` and `DTSTAMP` when the user changes
  them, such as the reminder. These number the versions of the organiser, whose next change
  would look outdated otherwise.

**Tables**

| Table | Content |
|-------|---------|
| `dav_collections` | calendars and address books: path, name, colour, both sync tokens, whether the user hides it, and whether the server or the user makes it [read-only](#read-only-connections-m10) |
| `dav_objects` | one row per event or contact: path, ETag, UID, raw iCalendar/vCard |
| `events` | first and last moment of the whole series, indexed |
| `tasks`, `task_search` | one row per task: whether it is done, and to which one it belongs; title and notes for searching |
| `contacts`, `contact_emails` | name, organisation; email addresses with their domain, indexed for suggestions |
| `contact_words` | FTS5 index of names, nicknames and organisations, without accents |
| `event_texts`, `event_search` | what searches look at, one row per event and per occurrence that was changed on its own |
| `contact_search` | the same for contacts, and their phone numbers as digits |

Occurrences of repeating events are not stored but calculated for the requested
range, together with everything else, from the raw text: 1000 series of ten years
take 0.02 s for six weeks, 5000 single events 0.03 s. Rules for every day or week skip
the years before by whole periods. Rules that repeat every
second or minute are not calculated, because one of them can take 15 s; the answer
marks these events as `incomplete`. An answer has at most 10,000 occurrences and
says so if there are more.

**In the browser** (`web/src/calendar`), days are texts such as `2026-12-23` and
moments are milliseconds, and they only meet in `dates.ts`. That file, the layout of
overlapping events (`layout.ts`), the wording (`words.ts`) and the values of the form
(`form.ts`) know nothing of React
and are tested with Node's own test runner. The hours follow the clock on the wall:
on the day it is set back, the hour that happens twice is drawn once.

**Time zones.** Repetitions are calculated in the local time of the event and
converted afterwards, so nine o'clock stays nine o'clock. A zone is looked up by its
IANA name, then its Windows name (the table is generated from the Unicode CLDR),
then in the event's own `VTIMEZONE`. Whole days are dates, and times without a zone
apply wherever the user is; for both, the browser sends its zone.

### Moving events with a pointer (M13)

- **It is a change like in the form.** `moveEvent.ts` loads the event, asks which of a series are meant, pulls the values of the form
  (`pullValues`) and sends `changes`, with the ETag it has just seen. If the times are not those on the page, it stops there.
- **What counts is how far it was pulled, on the clock of the event.** So an event in New York keeps its zone, a series goes as far
  as the one that was pulled, with all its weekdays, and the change of the clocks does not shift anything.
- **Rules that the form cannot show** (`unit: "keep"`) cannot be shifted to other days. Single events of them can.
- **Until the server has answered,** the page shows a calculated event in the new place, marked as `pending`. All of the layout is as for
  any other. It stays until the lists are new, so nothing jumps back.
- **`fixed`** in the list of events says that someone else has organized it, or that it is shared and has participants. The server checks
  each change as always.
- **The pointer** (`usePull.ts`): mouse and pen, from 5 pixels on. The scrolling area captures it, because the event itself is drawn anew in
  other places. The click that follows does not count.
- **A finger** scrolls and swipes, unless it stays on an event for 0.4 seconds first. Then the event is lifted, and a label at the top says
  where it would go. A second finger gives up. All touches go to the element where they began, even when it has left the page because
  the event is drawn in another day. So `holdTouch` listens there, or the browser would scroll after all.
- **Pulling over free time makes a new event** (`draw` in `usePull.ts`, `draftOf` in `move.ts`), with the same edges, scrolling, `Escape` and holding. It has all steps of
  15 minutes that the pointer has touched, up or down, also over midnight; in the month, whole days. What the page shows is an entry with `drawn`, like one
  that is being moved, and nothing is stored: letting go opens the form with these times. A finger that only stays makes one of the usual length, like a
  click. An hour that the clock leaves out has no length, so the times are those that exist. On phones, this works in the month, too, where days are too small for a click.
- **No undo after "this and all following",** and none after changed occurrences were dropped: two series do not become one again.

### Birthdays (M13)

- **A calculated calendar** (`calendar/birthdays.go`): it has no row in `dav_collections`, its id is 0, and that of its events, too. What
  differs is in `Occurrence.Birthday`: the contact and the age. A click opens the contact.
- **`contacts.birthday`** is a column of the index, because lists never read vCards. `NULL` means that nobody has looked yet, and the indexing
  in the background (`davstore/index.go`) finds those rows. 5,000 birthdays take 6 ms for six weeks.
- **Of which contacts:** those in address books that the user has not hidden, also of those that others share. The same name on the same day
  counts once. The 29th of February is on the 28th in other years.
- **RustiCal 0.20.3 has such calendars already,** one for each address book, and no standard property says so. So ours leaves out a birthday if a
  calendar that the server lets nobody change has something with that name on this whole day, every year. If the user hides that calendar, ours has it again.
  When a birthday is removed from a contact, RustiCal does not announce that its own event is gone; the daily comparison finds out.
- **Reminders** are one choice for all, at 9:00 on the day or the day before (`users.birthdays_remind`).

### Calendars from an address (M13)

`internal/calendar/feeds` subscribes to calendar files, such as school holidays, and loads them again and again.

- **They are in `dav_collections`,** marked as `subscribed` and always read-only. So the list, the periods, the search, shares, reminders and what
  is private work as for all others. `subscriptions` has the address and the state of loading.
- **The sync with the server leaves them alone,** and so does removing or changing the login: the queries in `davstore.sql` say `NOT subscribed`
  wherever they are about the server. Imports, exports and invitations do not look at them either.
- **No login is needed.** Collections belong to a row in `dav_accounts`, so such a user has one with an empty name, which counts as no login.
- **The address can be a secret,** so it is sealed like a password. Only its host is shown and logged, and no error of `net/http` is passed on, because these
  name the address. It cannot be shown again or changed.
- **Only `https` and only public addresses** (`publicnet`), also after each of at most five redirects. No addresses with a password.
  30 attempts per user and hour, 30 calendars per user.
- **How often:** every six hours, or as the file says (`REFRESH-INTERVAL`, `X-PUBLISHED-TTL`), between one hour and a week, with `If-None-Match` and
  `If-Modified-Since`. After errors, after one hour, two, four, up to a day. The old events stay, and the list says since when.
- **Up to 5 MB,** also after unpacking, and 10,000 events, which take less than a second to store. `ics.ReadFile` takes the file apart; what is damaged is left
  out and counted. Events that say the same as before keep their row and id, whatever `DTSTAMP` says.
- **Whatever the file says, nobody has invited the user:** no answers, no participants to tell. Its alarms only remind if the user wants that.

### Tasks (M14)

- **A task is a `VTODO` in a calendar.** `dav_collections.events` and `tasks` say what a calendar can hold, as its `supported-calendar-component-set` does. A list
  of tasks is one that holds nothing else. It is left out wherever it is about events, and `davstore.Kind.Fits` refuses the wrong use, because Radicale 3.9.4 and
  RustiCal 0.20.3 would store an event there. How a list looks, hiding, sharing, exporting and deleting it goes through the routes of calendars.
- **Two views of one kind:** `calendar.TaskKind` has a table of its own, but is synced as `calendar.Kind` (`Of`). An object has a row in `events` or in `tasks`.
  Tasks that were stored before M14 are read once in the background (`tasks_to_read`).
- **Reading** (`ics/task.go`) treats a `VTODO` as an event whose start is `DTSTART`, or else `DUE`. So the rule, exceptions, zones and reminders are the same code.
- **Repeating tasks** are stored in two ways by others. Tasks.org moves the only date on; jtx Board and Thunderbird keep the series and store what was done as occurrences of
  their own. Scrinium reads both: a task is due at the first date that is not done. It writes the first way, so what is stored is an ordinary task for everyone.
  Dates that have gone by are skipped, `COUNT` goes down with them, and the last date is really done. New ones have a `DTSTART`, because jtx Board repeats nothing without it.
- **What the server keeps** is compared with what was sent, after every change. Open-Xchange stores only simple tasks: some versions refuse a repetition, others leave it out.
  The user is told, and `repeats_lost` remembers it until a repetition was stored. There is no list of servers.
- **Undo** works for every change, not only for deleting, because a click is enough to be done with something.
- **Moving to another list** takes everything below along. Deleting does not: those that belong to it stay.
- **Of others,** private tasks only show that they are there. Someone cannot move a task to which one belongs that they do not see.
- **Reminders** are those of the date that is due now. The next one is not known before.
- **The pages** (`web/src/tasks`) load all that is to do at once and sort it into views in the browser (`tasks.ts`). They draw 200 rows, and more on request.
  The part shows as soon as there is a list, one's own or a shared one, so whoever uses no tasks sees nothing of them.
- **Ticking off** shows at once, and the row stays marked until the lists are loaded again (`edit.ts`). A second click meanwhile does nothing.
- **The form** sends only what differs, as for events. Another day only puts off a task that repeats weekly; for months and years the rule is about the
  day, so it is sent again.
- **In the calendar,** a due task is an entry above the hours with a second button (`Entry.task`), also if it has a time. It cannot be pulled to another day.
- **A task made of a message** has the address `/message/<Message-ID>`. `GET /messages/find` looks for it among one's own accounts. Tasks from the mail of others get no link,
  because only the owner's accounts would find it.
- 5,000 tasks take 30 ms: `GET /api/v1/tasks` reads all that are not done, and the last 200 that are.

### Contacts (M5)

- **Reading** accepts vCard 2.1, 3.0 and 4.0 as Apple, Google, Outlook, Thunderbird and
  DAVx5 write them. Groups are kept but are not contacts. A missing `UID` or name does not matter.
- **Suggestions** match the beginning of an address, of its domain, or of any part of
  the name, nickname or organisation, regardless of case and accents. "ø" and "ł" are
  letters of their own. They never read the raw text: with 5000 contacts, 500 of them
  with photos of 1 MB, and 20,000 addresses from mail, they take 4 to 15 ms. Contacts in
  hidden address books are suggested, too.
- **Changing** works like for events: `vcard/edit.go` replaces single lines of the raw
  text. The browser only sends what the user has changed. Each email address, number and
  the like has an ID made of its line, so that a change finds it again even after
  someone else has changed other parts. If a line goes, those of its group that only
  describe it (`X-`) go, too.
- **Versions:** new contacts are 3.0, others keep their version. A contact in version 2.1
  becomes 3.0 when it is changed; if it would not read the same afterwards, Scrinium
  refuses. RustiCal does not accept 2.1 at all.
- **`REV`** is written with each change and always differs from the last one. If no answer
  arrives, it tells whether the change was stored.
- **`FN`**, the name to show, follows the name if it was made of it before.
- **Birthdays without a year** use Apple's `X-APPLE-OMIT-YEAR` in version 3.0, which has no
  form of its own for them.
- **Copies of an address** (`LABEL`, `X-ABADR`) are removed when the address changes, because
  they would contradict it.
- **Photos** stay in the raw text and have an endpoint of their own. Only JPEG, PNG, GIF
  and WebP by their content are sent, with the policy for attachments. Links are never
  loaded. The browser may keep photos, but has to ask each time whether it may show them.
- **Changing a photo** (M14) is part of the form, because every change writes the whole contact anyway: one request, one version to compare. The browser cuts the middle
  out (`portrait` in `images.ts`): 512 pixels, a JPEG below 100 kB, without what the camera has noted. The server looks at it as at an image in a message. Only the line of
  the photo changes, in the form of the version, and what Apple writes next to it (`X-IMAGEHASH`, `X-IMAGETYPE`) goes.
- **Groups** (M14, `groups.go`, `vcard/group.go`) are written in two ways, and both are in one list. One is a vCard of its own that names its members by their UID
  (`X-ADDRESSBOOKSERVER-MEMBER`, or `MEMBER` in version 4.0): Apple and DAVx5. The other is a name in the `CATEGORIES` of each contact: Nextcloud, and DAVx5 if it is set so.
  New ones are the first, because another name is then one change. A group that is only a name has the id 0 and says so; it is changed in its contacts.
- **The index** (`contact_groups`, `contact_group_members`, `contact_categories`, `contacts.uid`) is read from the vCards. UIDs are compared without `urn:uuid:` and case.
  Members can be in another address book of the same owner. Those that are not there are kept and counted. What was stored before 0039 is read once in the background.
- **Changing a group never asks what to do about a conflict.** The browser sends who comes and who goes, and the server does that to the newest version, up to five times.
  A group only gets contacts of its own owner, and `access.ContactGroup` says who may change it.
- **Writing to a group** happens in the browser (`contacts/groups.ts`), which has the contacts anyway: one address of each, the preferred one. From 20 on, it asks whether they
  may see each other, and otherwise uses Bcc. A group that is a member of another one counts as unknown.
- **Duplicates** (M14, `duplicates.go`) are contacts in one's own address books that can be changed, with the same address, number or name. Numbers are compared by their
  last digits, so that 0170 is +49 170, and names without case, accents and the order of their words. What more than five share, such as the number of a company, says nothing.
  5,000 contacts take about 20 ms. `not_duplicates` remembers by UID which pairs are none, so it outlives the copy of the contacts.
- **Making one of two** (`vcard/merge.go`): the one that stays gets everything that only the other one has, also lines that Scrinium does not know, and keeps its UID. Where both
  have a name, a birthday and the like, the user chooses. What has no place, such as a second title, is listed before anything happens (`merge/preview`).
- **The order of the steps:** the one that stays is written, the other one deleted, both with their ETag, and then groups get the one that stays. If something breaks, there is
  more than needed, and the page says so. Undo takes the same steps back. Nobody can merge what others share, because that would take a contact away from its owner.
- **Two changes at once:** RustiCal 0.20.3 accepts two of the same version if they arrive together. So `davstore` sends those of one object one after the other (`oneAtATime`).
- **Radicale 3.9.4 escapes the `;` and `,`** in the `data:` address of a photo in version 4.0. Scrinium reads both.
- **The list** is loaded as a whole, then sorted and filtered in the browser, which draws
  only the rows on screen. With 5000 contacts that is 1.2 MB in 25 ms, and the filter
  takes at most 6 ms.

### Invitations (M6)

- **Scrinium sends them itself,** as mail (iMIP, RFC 6047). Radicale 3.9.4 and RustiCal
  0.20.3 have no scheduling: no `calendar-auto-schedule`, no inbox or outbox. For servers
  that do, events are marked with `SCHEDULE-AGENT=CLIENT`; both servers keep it.
- **Where:** `calendar/ics/invite.go` reads, compares and writes texts, without knowing who
  the user is. `calendar/invitation.go` decides what is possible and changes the calendar.
  `server/invitations.go` sends the answer through the outbox, where it has no draft.
- **Nothing happens without a click:** no message changes the calendar or sends an answer
  by being opened. The page sends back the ETag it has seen; if something has changed
  meanwhile, nothing is stored or sent.
- **Newer** is a higher `SEQUENCE`, or the same with a later `DTSTAMP`. An occurrence without
  a version of its own is compared with its series.
- **Whom to believe:** a change or cancellation has to name the organiser of the *stored*
  event and come from that address, or from the `SENT-BY` that is stored. A `SENT-BY` that is
  only in the message proves nothing. Otherwise the user sees the addresses and has to confirm.
- **A cancellation** can also only remove some participants. Without `STATUS:CANCELLED`, it
  concerns the user only if it names them.
- **What is stored** is the organiser's text without `METHOD`, which both servers would
  accept although it is not allowed. The user's answer, reminders, categories, colour and
  deleted occurrences stay. Of the organiser's reminders, only those that show a text are kept.
- **A new time or repetition** asks for a new answer. Occurrences that were changed on their
  own are lost then, unless the message has them (RFC 5546, 4.4.7); the page says how many.
- **Calendar first, then the mail.** If the calendar cannot be saved, nobody is told
  something that is not true.
- **The answer** has only what RFC 5546, 3.2.3, asks for, with title and time, and one
  participant, spelled as in the invitation.
- **The path of a stored invitation** depends on its `UID`. RustiCal remembers deleted
  events and takes their `UID` only at the same path again.
- **Inviting** (`calendar/ics/organize.go`, `calendar/organize.go`):
  - **What everyone knows** is written next to their name in the event:
    `X-SCRINIUM-SENT` has the `SEQUENCE` and short hashes of time, texts and deleted
    occurrences as they were told last, or `NO`. `X-SCRINIUM-ANSWERED` has the version of
    their last answer. The calendar server is the source of truth for events, and the copy in
    SQLite can be dropped, so there is no better place. Both servers keep the marks.
  - **Who gets what** follows from comparing these marks with the event (`Notices`), not from
    what the user has just done. So a change that was saved without sending, or made on a
    phone, is made up for later, and nobody is uninvited who was never invited. Without
    marks, another program has invited; then the versions before and after are compared.
  - **`SEQUENCE`** rises with the time, the repetition, deleted occurrences and removed
    participants, and is counted across the whole series. `DTSTAMP` also changes with the
    texts, and neither with what is private. A new time drops the answers.
  - **The server asks:** a change that participants should hear of is refused with 409 and the
    list of messages, until the request says `send` or `silent`. Events that are over tell
    nobody.
  - **One message per participant,** written before anything is stored and queued together
    afterwards. The Sent folder gets one copy of each kind, which names the others as `Bcc`.
    Only what is on a list of public properties goes out.
  - **Deleted occurrences** are sent as a cancellation with `RECURRENCE-ID`; a changed
    series is sent with all its changed occurrences.
  - **Answers** are entered by the user. They only touch the line of one participant, so a
    conflict is solved by trying again. An answer to an earlier time does not count.
- "This and all following" (`RANGE=THISANDFUTURE`), counter proposals and the like are only shown.

The cache is disposable: dropping these tables triggers a full resync. With
mail, events and contacts in the same SQLite file, one page searches all
three.

**Server-agnostic by design.** Scrinium only speaks standard CalDAV and
CardDAV, so the server behind it is a configuration value. Integration tests
for the DAV client run against **Radicale and RustiCal** (both in
`dev/services.yaml`): two implementations never behave exactly alike, and
differences between them expose client bugs early. Moving between servers
works through `.ics`/`.vcf` export and import.

Notes on the two servers:

- **Radicale** stores one file per item and uses passwords (htpasswd). It refuses
  contacts without `FN` or `UID`, and a second one with the same UID in an address
  book. It announces only vCard 3.0, but stores all versions.
- **RustiCal** stores everything in one SQLite database. CalDAV/CardDAV
  clients authenticate with **app tokens**, created in its web UI or on the
  command line, not with the password; the password only logs in to the web UI.
  It stores contacts as they are, even without a name or UID, but refuses empty
  fields. It also offers WebDAV Push, OIDC and group sharing.

### Import and export (M9)

- **An import has three steps:** read the files, compare with the copy (`plan.go`), store in the
  background (`service.go`). Each user has at most one. Files, results and what an undo needs
  are only in memory, for an hour.
- **Files are taken apart by lines** (`contentline.Take`), so that one damaged entry does not cost
  the others. Events with the same `UID` and the time zones they name become one object. What
  has no `UID` gets one that follows from its content, so a second import finds it.
- **"The same"** is decided by a fingerprint without order, case and escaping, because servers
  rewrite objects, and without the times of writing, because Google exports the time of the
  export. Contacts without a `UID` are found by name and one address or number.
- **Nobody is told anything:** notes of Scrinium in `X-SCRINIUM-…` are dropped, so participants
  count as told by another program. `SCHEDULE-AGENT=CLIENT` keeps servers with scheduling
  (RFC 6638) from writing to them.
- **Storing** is one `PUT` at a time: several at once helped little on both servers. The sync of
  this kind pauses, because each change would make it start over (`Bulk` in
  `internal/davstore`), and gets its turn every three minutes. Radicale looks through the
  calendar for each new event and becomes slower with its size.
- **The path of an object follows from its `UID`,** for all new ones. RustiCal takes the `UID` of
  a deleted event only at its old path; if ours is refused, `<UID>.ics` is tried, which most
  programs use.
- **An export** reads the copy in small steps and is sent while it is written. If it fails, the
  connection breaks, so that half a file does not look like a whole one. Time zones with one
  name and different descriptions get different names, except those that everyone knows.

## Security

- **Login:** the first user is created in the browser with a code from the log, or on the command
  line (`scrinium user add`), and the others there or by
  [administrators](#users-and-administrators-m10-m11) in the settings. They log in
  with a password (Argon2id, RFC 9106's second recommended option)
  or with a [passkey](#passkeys-and-logins-m9). A reverse proxy's forward-auth header may come later.
- **Sessions:** a random token in an `HttpOnly`, `Secure`, `SameSite=Lax`
  cookie whose name starts with `__Host-`, so no other subdomain can set it;
  the database holds only its SHA-256 hash. They end after 30 days without use,
  on logout, when the user ends them from another browser, when the user is locked, and when the
  password changes. The one with which users change it themselves goes on.
- **Every `/api/` route except login and invitations needs a session.** The table of routes says
  for each who may call it, and nothing else registers routes. A test has the
  short list of those that anyone may call, so a new one there has to be meant.
- **Everything under `/api/v1/admin/` needs an administrator.** The path decides, not the table, so
  a new route there is protected even if its entry is wrong. The answer for others is a 403
  with the code `onlyAdministrators`; the code `confirmFirst` means something else, see below.
- **Every id from the browser is checked by `internal/access`** before a handler
  does anything with it. It names the owner, for whom the rest is done. What is
  not allowed gets the same answer as an id that never existed. That is 404,
  except where a missing thing has always meant something else: changing an event
  or a contact answers 409 "deleted meanwhile", so that it can be created again,
  turning off what is gone succeeds, and an import that has ended is a 400. The
  route test (`internal/server/routes_test.go`) calls every route of the table
  as a second user, compares the answers and the whole database, and checks that
  every handler asks. Then it does the same with an administrator. The routes under
  `/api/v1/admin/` do not ask: their ids are those of users, not of what users have.
- **CSRF:** requests other than GET and HEAD need an `Origin` (or `Referer`)
  that matches `Host`. Reverse proxies must pass `Host` through. GET requests
  change nothing, because a link on any website can send one: opening a message
  and marking it as read are two requests.
- **Login limiter:** in memory, per user name and per client address (IPv6 per
  /64). After five failures the wait doubles from one second, up to one minute
  per user name, so nobody can lock a user out for long, and up to 15 minutes
  per address. `X-Forwarded-For` counts only from `SCRINIUM_TRUSTED_PROXIES`.
  At most two passwords are checked at once, because each needs 64 MiB. The
  list of failures is limited. Refused attempts do not count, and the longest
  blocks are the last to be dropped, so nobody can push out their own. Wrong
  links of invitations count for the address.
- **Slow clients:** a request without a session has 30 seconds to arrive. With a
  session, 30 seconds without any data end it, so slow uploads work. Unused
  connections close after 3 minutes.
- **Files:** only the owner can read the database. Scrinium warns if others can
  read the secret key, except below `/run`, where containers get their secrets.
- **Other servers may send nonsense.** Lists of message numbers are checked
  before they are expanded, and a panic while talking to a server only ends
  that session, action or attempt (`internal/contain`), not Scrinium.
- **Stored secrets** (IMAP/SMTP passwords, later OAuth refresh tokens and
  Radicale credentials) are encrypted with AES-256-GCM. The key is *not* in
  the database: `SCRINIUM_SECRET_KEY_FILE` (Podman secret). Each value starts
  with a version and a key id, so keys can be rotated later, and is bound to
  its row, so it cannot be copied to another account. Without a key Scrinium
  runs, but stores and reads no passwords. Cypht's idea of deriving the key
  from the user's password is an option to revisit.
- **A stored password only goes to the server it was entered for.** Changing
  host, port, encryption or user name requires entering it again, so an open
  session is not enough to send it elsewhere.
- **Mail server connections** always verify certificates, and STARTTLS never
  falls back to plain text. "No encryption" has to be chosen explicitly.
  Logged-in users can make Scrinium connect to any host and port, also in the
  internal network: they are trusted, and home servers live there.
- **HTML mail** passes three barriers, each of which should be enough:
  - The server keeps only listed elements, attributes and CSS properties.
    `<style>` blocks are dropped, so some newsletters look plainer.
  - The browser shows the result in an `<iframe sandbox>` without scripts and
    without an origin, so it can reach neither the app nor the API.
  - The frame's own CSP allows nothing but inline styles and `data:` images.
  - In a conversation, the frame has the origin of Scrinium, because its height has to be
    measured (`MessageFrame.tsx`). It still allows no scripts, no forms and no top-level
    navigation. If the server, the sandbox and the policy all failed, only the missing origin
    would have helped. Single messages do not need this and have none.
- **Images in mail:** browsers do not let a frame without an origin load
  anything from Scrinium, so the app around it fetches them and inserts them as
  `data:` URLs. Remote images are blocked until the user asks for them. The
  server then loads them, never the browser: only addresses that occur in that
  message, only public IP addresses (checked when connecting, so DNS and
  redirects cannot get around it), at most 10 MB, and only PNG, JPEG, GIF and
  WebP, judged by the data. The sender still learns that someone loaded them.
- **Trusted senders** (M6): images of chosen addresses are loaded without asking, but only if
  the message is really from them. That takes the header `Authentication-Results` (RFC 8601),
  which anyone can write into a message:
  - It counts only if it is the topmost one and has the name of the user's mail server.
    The user has to confirm that name. Scrinium finds it in the newest messages: nearly all
    of them must have it on top, from several domains. Only a name that was found can be
    confirmed. Another mailbox starts without one.
  - Microsoft may leave out the name. A header without one counts only for its accounts.
  - DMARC has to pass for the domain in `From`, or a DKIM signature of that domain or one
    above it, but not of a public suffix such as `co.uk`. More than one sender never counts.
  - What is not clearly right, such as an open comment, counts as nothing.
- **Earlier messages** are found before the sanitizer removes what identifies them, and
  marked with a random text that goes through it like any other. Only afterwards does it
  become `<details>` with an attribute that the sanitizer lets no message have. Folding
  works without scripts. When in doubt, nothing is folded (`mime/quotation.go`).
- **Printing** uses a frame of its own with the same HTML and policy. It has the origin of
  Scrinium, because otherwise the page could not call `print`, but still allows no scripts.
- **The original** is sent as `text/plain` with `nosniff` and the policy for attachments.
- **Attachments** are always offered for saving, as `application/octet-stream`.
  Only the four image types above may be displayed. What the message claims is
  shown as text and never used.
- The app sets a strict CSP, `nosniff`, `no-referrer` and `frame-ancestors
  'none'` on every response.

### Unsubscribing from newsletters (M13)

`internal/mail/mime/unsubscribe.go` reads the headers, `internal/mail/unsubscribe` makes the request, and
`internal/server/unsubscribe.go` decides what is offered.

- **Three ways,** from `List-Unsubscribe` (RFC 2369): one click, a mail, or a page. Nothing happens before the user has read
  what will, and to which host.
- **One click** (RFC 8058) is a `POST` from the server. It is only offered if the sender is real (`CheckSender`), if both headers are there
  exactly once with one `https` address, and if a valid DKIM signature covers both. The mail server only says which domains have
  signed, not what. So Scrinium reads that from the signatures: if a domain has several, all of them have to cover both headers,
  because nobody knows which one is the valid one.
- **The request** is `multipart/form-data` with the one field of the RFC, without cookies, only to public addresses, 10 seconds, and
  without following redirects. The address is taken from the message, never from the browser. It often contains who the user is, so it is
  in no log and no error; the host is. A user can make 20 requests in an hour, which is counted in memory.
- **A mail** opens as a draft in plain text without a signature, because a program reads it. Only the first recipient, the subject and the text of
  the `mailto:` link count.
- **A page** opens in a tab of its own. Scrinium calls nothing.
- **`unsubscribed`** has when and how, by the `List-Id` or else the address of the sender. A mail counts once it was sent:
  the draft knows its list (`drafts.unsubscribes`). For a page, it only says that it was opened, and that never replaces one of the others.
- **Not offered** in the junk folder, where an answer would tell that somebody reads there, nor for mail that others share. The server
  refuses both.

### Passkeys and logins (M9)

- **Checked with the standard library** (`internal/webauthn`), after sections 7.1 and 7.2 of
  *Web Authentication Level 3*. No attestation is asked for, and the browser hands out the key as
  DER, so no CBOR has to be read. ES256, Ed25519 and RS256. Type, challenge, origin, domain, the
  flags for presence and verification, algorithm and signature all have to fit. The answer never
  says what did not; the log does, without ids, handles or challenges.
- **The domain** (RP ID) is the host of `SCRINIUM_PUBLIC_URL`, otherwise that of the page. It is
  stored with each passkey, because with another domain it is lost. With an IP address or without
  https there are none, and the settings say why.
- **Challenges** are in memory for five minutes, work once, and are for one purpose: logging in,
  adding or confirming, the last two for one user. An address or a user can have 100. After that
  their own oldest one goes, so a single address cannot push out those of others.
- **Whose passkey it is** says a random handle (`users.passkey_handle`), so nobody enters a name. A
  passkey that is known already is refused when adding: otherwise someone could take over one
  of another user, who would then log in to their account.
- **The counter** going backwards can mean that there is a copy. The user gets in, because the key
  is proven, but is told so now and in the settings. The highest number is kept, so a copy that
  lags behind is noticed each time.
- **The limiter** counts failures by address only. With the name, strangers could lock people out.
- **Adding and deleting needs a confirmation** (`sessions.confirmed_at`): the password or a passkey,
  a login with a passkey, or a password that was chosen just now, in the last five minutes. So does
  what administrators do to let someone else in. An open window is not enough. Guessing the
  password there is limited like at the login.
- **The password stays,** also for getting back in after losing a device. Passkeys survive a new
  password.
- **Logging in** offers a button and suggestions in the field for the name (conditional mediation).
  The page renews the challenge of the suggestions every four minutes.
- **Ending a login** deletes the session and with it its notifications, and tells the hub, which
  sends `session.ended` to the open pages of this session and closes their streams. The pages
  forget what they have loaded. The command line is another process, so pages notice within
  25 seconds what it does.
- **New browsers:** a cookie of its own (`scrinium_browser`, 400 days) outlives the session and gives
  access to nothing. Only tokens that Scrinium has given out to this user count (table
  `browsers`), so nobody can pass for a known browser. A login without one is announced on
  the user's devices with notifications. No IP addresses are stored: behind a proxy or a mobile
  network they say little.

## Installed as an app (M7)

- `web/public/manifest.json` and the icons make Scrinium installable. The settings say how it
  works on this device (`web/src/install.ts`). Nothing offers it unasked.
- **The service worker** (`web/public/sw.js`) steps in only when a page is loaded and Scrinium
  does not answer, or a proxy answers with 502, 503 or 504. It then shows one page, which the
  app has put into the browser's cache in the user's language. Nothing else is stored, and
  requests to `/api/` never pass through it.
- It takes over at once, because nothing depends on an older one. After going back to a
  Scrinium without it, it stays in the browser and does no harm. To get rid of it for good, a
  version would have to ship a `sw.js` that unregisters itself.
- **New versions:** when the event stream connects again, the app compares its own script with
  the one in the server's `index.html`, and offers to load the new one. It never does so by
  itself. Forms with something unsaved ask before the page is left.
- Missing files are answered with 404, not with `index.html`: everything under `assets/`, and
  names with a dot in the first part of the path. Routes of the frontend must not have one.

## Notifications (M7)

- **Web Push** (RFC 8030, 8291, 8292) without a dependency: Go's standard library has all of
  it (`internal/push`). The push services of Apple, Google and Mozilla pass encrypted messages
  on. They cannot read them, but see when this server sends something to a device. Texts are
  padded to 1 or 2 kB, so their length says little. It is off until the user turns it on, per
  device.
- **New mail** is what the sync finds in the inbox after a bookmark, so a first sync and a new
  `uidvalidity` announce nothing. It has to be unread, less than an hour old and unknown: a
  message whose `Message-ID` is already in another folder was only moved. Copies in Sent do
  not count, nor those in Gmail's "All Mail".
  Loading older messages leaves everything after the bookmark to the sync. Otherwise mail that
  arrives in that moment would be stored without being announced.
- **Sending** waits two seconds for more, and 30 seconds since the last notification of the
  account. While a window of the user is visible, it waits a minute. Only what is still unread
  in the inbox then is announced, and several messages together.
- **Visibility:** each window names itself when it opens the event stream, and tells whether
  it is visible. It is forgotten with its stream.
- **A device belongs to a session** (`ON DELETE CASCADE`). Logging out, a new password and 30
  days without opening Scrinium end its notifications. It is loaded again before every
  attempt, so a late retry does not reach someone who has logged out.
- **Addresses of devices** come from the browser and are treated like those of images: only
  HTTPS, only public IP addresses, checked when connecting (`internal/publicnet`), and no
  redirects. Whoever knows one can send something there, so they are sealed in the database,
  never returned and never logged.
- **The signing key** is made once and sealed with the secret key. With another secret key, a
  new one is made and all devices are forgotten, because browsers only accept the old one.
- **Apple requires a contact** in the signature. It is `SCRINIUM_PUBLIC_URL`, otherwise the
  address the browser used, and never the email address of a user. The signature is used for
  six hours: Apple wants no new one more than once an hour.
- **404 and 410** remove a device. After 429, 5xx or no answer, it is tried three more times
  within about six minutes. What cannot be sent is lost, but the mail is still there.
- **Limits of Safari:** only installed apps get notifications, and each push has to show one.
  So a notification stays although the message was read elsewhere.
- The text is written by the server in the user's language (`internal/phrase`), because the
  service worker has no translations. It still never stores mail, events or contacts.

### Buttons in notifications (M14)

- **One new message** has "Archive" and "Mark as read", several have only the second, up to 50 of them. "Archive" is missing if the account has no archive folder or can only
  be read. A reminder has "In 10 minutes".
- **The push message has ids and the texts of the buttons,** nothing else, and nothing that logs in. The service worker calls
  `POST /api/v1/notifications/messages` or `/again`, and the browser adds its login. These two addresses are written into `sw.js`, which cannot use `apiClient.ts`; a test
  compares them. If a notification gets too long for a push, it goes without buttons.
- **Archiving happens only from the folder where the message was then** (`OnlyIn`). If someone has put it elsewhere, or deleted it, that stays so and counts as done. So pressing
  twice, or on two devices, does no harm.
- **If it does not work** (logged out, no network, refused), the service worker opens the message with `?failed=`, and the page says what did not work as soon as someone is logged
  in. If the browser does not let it open a page any more, because the answer took too long, the notification comes back and says so.
- **"In 10 minutes"** is in the database (`again_at` in `shown_reminders`), so a restart does not lose it. When it is due, the reminder is looked up again by its hash: of an event
  that was moved, deleted or cancelled meanwhile, there is nothing to say. It goes to all devices of the user.
- **Which browsers have buttons** (December 2026): Chrome and Edge, on computers and Android, show two. Firefox has them since version 152. Safari has none, neither on Macs nor
  on iPhones; there, everything is as before.
- `sw.js` replaces itself at once, so a click can reach a newer version than the one that has shown the notification. All that it needs is with the notification, and old ones
  only have a path.

### Reminders

- **What counts** are the alarms in the events (`ics/remind.go`), except those that send mail or
  were dismissed in another program (`ACKNOWLEDGED`). Hidden calendars, cancelled events and
  declined ones do not remind.
- **One goroutine** (`push/reminders.go`) calculates the next six hours for each user who wants
  reminders and has a device, and sleeps until the first one. It looks again when the calendar,
  the settings or the time zone change. There is no table of future reminders, because a series
  can be endless. After a start it waits 15 seconds, so that the calendar is current.
- **Exactly once:** before sending, a hash of the event's UID, the times of event and reminder
  goes into `shown_reminders`. So a reminder comes again only if one of them moves, and neither
  a restart, a new sync nor another time zone repeats it. A crash at that moment loses it.
- **Late ones:** up to 15 minutes, because other programs tell the calendar server first. After
  a pause also older ones, if the event has not begun. Nothing from before they were turned on.
- **The time zone** is that of the last browser with notifications that was opened. Whole days
  and times without a zone depend on it.
- At most 30 an hour per user, in case of a calendar full of nonsense.
- A push service keeps a reminder only until the event starts, but at least 15 minutes.

### Invitations in notifications

- The sync notes where the calendar object of a new message is (`BODYSTRUCTURE`), up to 1 MB.
  Right before a notification about a single message, only this part is loaded, for at most
  five seconds, and not kept.
- The rules are those of the message view (see "Invitations"). With any doubt about the sender,
  or for answers from someone who was not invited, the notification has the subject. Nothing in
  the calendar changes.

### The number on the icon

- Unread messages in the inboxes that notify. The server sends it with every notification, and
  the app sets it while it is open. Android shows a dot of its own instead. A push must show a
  notification, so reading elsewhere does not lower the number at once.

## Gmail and Outlook.com (M3): mail only

- Personal Gmail works from M1 with an **app password** over IMAP/SMTP.
- Outlook.com requires **OAuth2**, and Google Workspace accounts often have no
  app passwords. Scrinium uses IMAP/SMTP with **XOAUTH2**, not the Gmail or
  Graph APIs, so there is one mail code path.
- Each self-hoster registers their own OAuth client, set with environment
  variables. The sign-in is a redirect in the browser (authorization code with
  PKCE), because Google's device flow does not allow the scope for mail.
- **Google:** a client with the audience "Personal" only works for the account
  of its owner, without a warning or a time limit. For several users it has to
  be "External" and *In production*: in *Testing*, refresh tokens expire after 7
  days. Google shows an "unverified app" warning and allows 100 users.
- **Microsoft:** registering a client needs an Azure account with an active
  subscription. Refresh tokens last 90 days and are replaced with each use. The
  new one is stored before the access token is used, and only if the old one is
  still there, so it never overwrites one from signing in again.
- **Two SMTP servers at Microsoft:** Outlook.com and Microsoft 365 share the IMAP
  server, but not the one for sending. The ID token (scope `openid`) names the
  directory, which is always the same for personal accounts. Nothing else is
  taken from it.
- **"User is authenticated but not connected"** is what Outlook.com sometimes
  answers to a valid token. `connect` tries up to four more times, a second
  apart. After that it is a passing failure, never a reason to sign in again, and
  it does not keep an account from being added.
- **One place for logging in:** `internal/mail/connect` takes a password or a
  function that returns access tokens, so syncing, opening, searching and
  sending all work with both. If a server refuses a token, it asks for another
  one once.
- **Tokens:** the refresh token is stored like a password, but encrypted for
  another purpose, so neither can be used as the other. Access tokens stay in
  memory in `internal/accounts` and are renewed two minutes before they expire,
  by one request per account at a time.
- **When the permission ends** (`invalid_grant`), the refresh token is deleted,
  unless there is a newer one. So "Sign in again" survives a restart. All other
  failures keep it and are retried.
- **A refused login ends at the challenge.** With XOAUTH2 the server explains the
  refusal in a challenge and waits for an empty response. go-imap would send `=`,
  so Scrinium closes the connection instead of waiting for the final "no".
- **Signing in:** the state belongs to a session, works once and lives for ten
  minutes in memory. The callback checks the session itself, because it has to
  redirect to the login rather than answer with JSON. It stores an account only
  after logging in to both servers, and always redirects, so the code does not
  stay in the address bar. The result is kept in memory and
  `GET /api/v1/oauth/result` tells it once.
- **The servers are fixed** for such accounts, so an open session cannot send a
  token elsewhere.
- `internal/oauth/oauthtest` simulates Google and Microsoft with mail
  servers. The tests of the sign-in run for both.
- **Out of scope:** calendars and contacts stored at Google or Microsoft.
  Google's CalDAV API requires OAuth, and Microsoft offers calendars only
  through the Graph API, not CalDAV.

## Typed routes and queries (M10)

- **Routes:** every route of the server is one entry in the table in
  `internal/server/routes.go`: method and path, who may call it, and the handler.
  The types that it takes and gives are in the signature of the handler:
  `func (s *server) getDraft(ctx context.Context, in byID) (send.Draft, error)`.
  - **What a handler takes** is a struct whose fields say where they come from:
    `path:"id"`, `query:"timeZone"`, or a field called `Body` for the JSON.
    `internal/server/endpoint.go` reads it. An id that is no number becomes 0,
    which belongs to nothing. `partial[T]` is a body that can leave out fields.
  - **A `{name}` in the path without a field, or a field without a `{name}`, stops
    the start**, and a test reads the whole table.
  - **How it answers** is the word around the handler: `answers` (200), `creates`
    (201), `accepts` (202), `does` (204, nothing to say) and `raw`, for what is not
    JSON or reads a form with files. Raw handlers write their answer themselves,
    but take their parameters in the same way. `upTo` allows a larger body, and
    `stoppable` is for searches, which the browser ends when the user types on.
  - **Who may call it** is `users`, `anyone` or `administrators`, which is the same as being
    under `/api/v1/admin/`.
  - Handlers get no request. The few that need more than their input (cookies,
    the host, the address of the browser) ask `requestOf`.
- **The browser's functions:** `make types` writes `web/src/apiClient.ts`, with one
  function for each route, named like its handler. It takes what is in the path,
  then the body, then the rest of the address, and for a search a signal to stop
  it. For raw routes it returns the address and is called `...Url`. `request` and
  its siblings in `web/src/api.ts` are the only ones that call `fetch` for the API,
  and a test finds paths that were written by hand. `TestAPI` fails if the file is
  out of date. The answer of the two uploads and of the search in texts is the one
  thing whose type the browser still names itself.
- **Queries:** SQL is in `.sql` files in the folder `queries` of the package that
  uses it, and `make sqlc` writes Go functions next to them, with typed parameters
  and results. sqlc is a tool with a fixed version in the `Makefile`, not part of
  the program and not in `go.mod`. The generated code needs only `database/sql`.
  `sqlc.yaml` lists the packages, and the columns whose type in Go is another one
  than in SQLite, such as booleans.
  - **sqlc checks against a real SQLite:** it applies the migrations to a database in
    memory and prepares every query there. Its own analysis does not know all of
    FTS5. A new migration needs `make sqlc`, too.
  - `TestSQLC` fails if the generated code is out of date. It is skipped if sqlc was
    never downloaded, except in CI. `TestQueries` finds what sqlc gets wrong without
    saying so.
  - **Mistakes of sqlc to know about.** Expressions such as `MAX(...)` and `COALESCE`
    of a subquery have no type: `CAST` gives them one, also to parameters that are
    compared with no column. Columns that exist in a subquery as well need their
    table in front, or all types are lost. A parameter that is only in front of `IN`
    is left out. After `'\'`, names of parameters are not seen: `char(92)` is the same.
    Either all parameters have names or none. Numbered ones behind `sqlc.slice` get
    values of the list.
  - **Lists of ids are one JSON array** for `json_each`, not `sqlc.slice`: SQLite limits
    the number of parameters, and an empty list needs no special case.
  - In a transaction, use `WithTx`, or `queries.New(db.Prepare(tx))` for statements that
    run many times: SQLite then reads them only once.
  - **Written by hand** are eight queries that are put together at runtime, each with a
    comment: the lists of messages, both searches for mail, those for events and
    contacts (`cache`, `calendar`, `contacts`), and four in `davstore` whose table
    depends on the kind. So are the five of `internal/db` for the migrations
    themselves, whose table is not in the schema.

## Languages

The interface is in English and German. Users choose one in the settings, or
leave it to the browser, as on the login page. Dates and numbers follow the
language, but look as in the region of the browser; which day a week starts with
only depends on the browser. The log, the command line and the docs are in English.

**Every language is one file, and nothing of a language is in the code.**
`internal/locale` reads the files on the server, `web/src/i18n` in the browser.

- `web/locales/<code>.json` holds everything a language needs: the interface,
  what the server says (`server`), notifications, answers to invitations, the
  lines above quoted messages, the names of folders, and lists for recognising
  what other programs wrote (`recognize`: prefixes such as "AW:", lines such as
  "Ursprüngliche Nachricht", folder names). `en.json` is the source. `de.json`
  is kept complete by the project, with "du".
- **A new language is a new file.** The files in `web/locales` are built in.
  Files in `$SCRINIUM_DATA_DIR/locales/` are read at startup as well, and add a
  language or replace single texts, so whoever runs Scrinium needs no build for
  it. A broken file there is left out with a warning.
- **The server has the languages, the browser asks for them:** `GET /locales/`
  and `GET /locales/<code>.json`, without a session, because the login page is
  translated. English is also in the bundle, as the fallback. Missing texts are
  shown in English.
- The languages in the settings, and what `users.language` accepts, are the files
  with a `meta.name`. A file without one is no language of the interface, but
  its lists for recognising count. **Recognising uses the lists of all files,**
  whatever the user's language.
- **Message format:** values are ICU MessageFormat, limited to placeholders
  (`{name}`), `plural` (with `#`, `=0` and the categories of the language) and
  `select`. The parser is our own, in TypeScript and in Go, and both are tested
  with one list of cases (`web/locales/testdata.json`). Plural categories come
  from `Intl.PluralRules` in the browser and `golang.org/x/text/feature/plural`
  on the server. Numbers are shown as they are, without separators. Lists of days
  are joined with `listComma` and `listAnd` under `event.rule`, because
  `Intl.ListFormat` would write "a, b, and c" for some readers of English.
- **Texts have to fit the English ones:** a placeholder that English does not have,
  or a plural of what is no number there, is a mistake. The other way round is
  fine, so English texts pass more than they need where other languages may need it.
- How an event repeats is put together from keys under `event.rule`, by
  `sayRule` in `web/src/calendar/words.ts`. Rules that are too unusual only say
  that the event repeats.
- Text between `backquotes` is shown as code (`<Marked>`). No HTML in
  translations.
- **Checks:** `make types` writes `web/src/i18n/keys.ts` from `en.json`, so a
  wrong key or a missing placeholder value does not compile. `make locales`,
  part of `make test`, reports for every other file what is missing, what is no
  longer in English, and placeholders or plural arguments that differ; in
  `de.json` that fails the test. A test fails on letters outside ASCII in the
  code, unless a comment on the line says why (`// letters: …`), and another on a key
  that the Go code asks for and `en.json` does not have. A pseudo-language, in which
  every text is in brackets, shows on screen what is still in the code; `make dev-api`
  offers it.
- **The server** says only what is listed in `internal/phrase/phrases.go`, by code;
  the texts are under `server`. The API sends the code, the details and the English text, as does the outbox in
  the database. The browser translates it with the `server` part of the file
  and shows the English text where it does not know the code. What mail servers
  and providers say is quoted and stays as it is.
- `docs/translating.md` tells contributors and those who run Scrinium how to
  start a language and check it. Translation platforms such as Weblate read
  this format, so one can be connected later.

## Themes (M11)

- **Components name roles, never colours:** `bg-surface-side`, `text-muted`, `border-line`,
  `bg-accent`, and the colours of the three parts, `mail`, `calendar` and `contacts`.
  `web/src/themes/tokens.ts` lists all of them with what they are for, and Tailwind's
  `@theme inline` in `index.css` makes classes of them. Tailwind's own colours, sizes,
  corners and shadows are switched off. A test fails on palette classes such as `zinc-500`,
  and on colour values, in `web/src` outside of `web/src/themes`.
- **A theme is one CSS file**, `web/src/themes/<id>.css`, that sets every token
  for light and for dark. The app finds them with `import.meta.glob`; adding one
  needs no other change. Its name comes from `themes.<id>` in the language
  files, otherwise it is the id.
- Three come with Scrinium: **Scrinium** with the colours of the icon (ink,
  parchment, terracotta, ochre, sky), the default; **Neutral**, the grey look of
  before; **Contrast**, for poor sight. The default also counts for a theme that is
  gone: its rules match without any theme, and with no weight, so that all others win.
- **Light, dark or as the system,** per user, in `users.theme` and
  `users.color_mode`. The server does not know which themes there are. The `dark:` variant
  follows `data-mode` on `<html>`, not the media query; nothing needs it so far. A change
  reaches the other windows of the user as `preferences.changed`.
- **Before the first paint** `web/public/theme.js` sets `data-theme` and
  `data-mode` from what was chosen last on this device (`localStorage`). It is a
  file because the CSP allows no inline scripts, and the only place that reads and writes
  that entry. The app calls it when the server's choice is known (`web/src/look.ts`) and
  after logging out, which removes the entry. The login page uses the default theme and the
  system's mode. The colour of the browser's bar is `surface-side`.
- **The page for being offline** has the colours of the theme written into it, and no
  script: it is saved again whenever the theme, the mode or the language changes. The font
  comes from what the browser still has.
- **Accounts have a colour of their own,** which no theme can know. `web/src/themes/data.ts`
  calculates what is shown: the colour itself behind white initials, and for dots, tags and
  text the closest shade of it that can be seen on every surface of the theme. Nothing
  calculated is stored. New accounts and calendars take the next one of six colours; those
  that exist keep theirs.
- `themes.test.ts` has the list of what is shown on what, with a reason for each pair, and
  checks every theme: all tokens in both modes, text at least 4.5:1, borders, icons and focus
  rings at least 3:1 (WCAG 2.2), and 7:1 and 4.5:1 in Contrast. Only the borders of fields in
  Scrinium are fainter, by choice (`chosen` in the test). A new use of a colour
  belongs into that list. `line`, `line-soft` and `line-short` are not in it, because
  they are decoration: they never show alone where something is.
- **Messages are not themed.** The frame of a message looks as before (`themes/paper.ts`);
  themes change the app around it. Colours of calendars and address books come from
  the server, and the text on them is black or white, whichever reads better.
- **Type:** Inter for everything, from Scrinium itself (`web/src/fonts`), without optical
  sizing, as in the designs. Sizes are named by their pixels (`text-14`), in `rem`, so that
  they follow the settings of the browser.

### Building blocks

`web/src/ui/` has what screens are made of: buttons, chips, counts, dots, avatars, tags,
entries of the rail, rows for folders and messages, the toolbar, menus, fields, the search
field, a small month, attachments, and for phones entries that lead to a page of their own, the bar at the bottom, the drawer and the floating button. They were
measured from `docs/ui/`. They know neither the API nor the router: what they show and do is
passed to them.

- Targets are at least 44 px on computers and 48 px on phones. What looks smaller, such as the
  chips, takes the space around it. A test in a browser measures them.
- The arrow keys move within a toolbar and a menu, with `moveFocus` in `ui/focus.ts`.
- Icons are drawn with lines and have names (`ui/icons.ts`); the first ones are those of
  `docs/ui/icons.json`, and a test compares them. There is no icon package.
- `ui/classes.ts` has the boxes for errors and warnings, which most pages share.
- What a field or a box says below itself (`note`) belongs to the control for screen readers, too.
- **`/dev/ui`** shows every block with its states in each theme and mode, and with
  `?scene=desktop` (or `phone-list`, `phone-menu`, `phone-message`) a picture of `docs/ui/` put
  together from them. It exists only with `make dev-web`, needs neither the server nor a login,
  and is not in a release; a test looks for that.

## The interface (M11)

Planned in `docs/ui-plan.md`, with designs for mail on a computer and on a phone, light and
dark. All of it is built.

- **A narrow bar on the left** (the rail): refresh at the top, then "All
  accounts", one round button per account in its colour, and below a line one
  per share (M12) with the owner's initials and a mark for shared. Calendar,
  contacts and settings sit at its foot.
- **Beside it the folders of all accounts together**: inbox, starred, sent,
  drafts, archive, junk and trash, each with an arrow that opens it per account.
  "New message" sits above them, with a menu for other kinds. Choosing an
  account in the rail shows only its folders, its own ones included.
- **Then the list and the message.** The list has a search field and filters,
  and two lines and a preview for each message: a dot for unread, the sender,
  the account's colour, the time, the subject, attachment and star. The
  message has a bar of icons on top: reply, reply to all, forward, star,
  archive, junk, delete, more.
- **On phones** the parts (mail, calendar, contacts) move to a bar at the
  bottom, the rail and folders into a drawer with the accounts in a row on top,
  writing into a floating button, and the bar of a message to the bottom, in
  reach of the thumb. Junk is under "more" there.
- **Colours:** each part and each kind of folder has its own, from the icon
  (task 37 has the values). Unread counts are terracotta; the dot for unread is
  ink, so that it cannot be mistaken for an account.

**How it is built**

- **`web/src/place.ts` decides,** without React: which part, list and message an address shows,
  and what has its place where at which width. `layoutOf` is the one place for that; the
  components only ask it. Phones end at 768 px, and from 1200 px on the folders have a column.
  Both are in `rem`, so with larger text the page changes earlier.
- **Addresses:** `/` is all inboxes, `/all/sent` another kind, `/all/sent/3` the same of one
  account, `/mailbox/5` a folder, and each with `/m/7` for an open message. What is chosen in
  the rail follows from it: `/mailbox/5` is a folder of an account, the others are among all
  accounts. `/account/3` waits for the inbox of a new account. Filters are in the state of the
  history, as the search is.
- **`web/src/frame/`** is around every page: `Rail`, `Column` with the `Folders`, and for phones
  the parts at the bottom and the drawer. A page brings its `main`. What the column shows
  depends on the part (`ColumnContent`). `MenuButton` belongs at the
  start of the bar on top of a page and shows only where there is a drawer. While searching, the folders stay as they were.
- **The drawer is an entry in the history** (`web/src/router.ts`), so the back button and the
  back gesture close it. What is chosen in it takes the place of that entry. An account that is
  chosen there shows its folders, so the drawer stays open.
- **Leaving a page that would lose something** asks first: `useAskFirst` in `unsaved.ts`, over
  `holdPage` and `leave` in the router. Nothing can stop the back button, so the router goes to the page
  again and then asks. For that, every entry of the history has a number (`at` in its state), which
  says how far someone went. `usePageState` and `pageState` leave it out. The forms for events and contacts
  do it the other way round: they can be left, and a notice brings the input back.
- **`Reader.tsx`** has the bars of a message. What only the open message knows, such as whether it
  has plain text, reaches them through `CommandsContext`. In a conversation that is the active
  message, and every message has the same as a menu.
- **"Drafts" opens the page with all drafts,** not the view of the Drafts folders: what was
  written here may not be in any folder, or be older there. The arrow shows the folders.
- **The preview** comes a moment after the message, see [Previews](#previews-m11).
- **Keyboard:** Tab leads to one entry of the rail and one row of the list, and the arrow keys
  move there. The heading of the page (`h1`) is the subject of the open message, otherwise the
  name of the list. The list is a region beside `main`, except on phones, where it is `main`.

**The calendar**

- **The column** has "New event", a small month to jump with, and the calendars. The month marks
  today, the days in view and those with events of calendars that are shown; its own arrows leave
  the view alone. Between 768 and 1199 px all of it is in the drawer, which the title opens.
  Phones have a field for the date instead of the month.
- **An event and its form** (`Panel` in `web/src/frame`) are next to the view from 1024 px on (400 px), in its place
  below that, and fill the screen of a phone. The bar on top belongs to the whole page, so nothing
  moves up or down when an event opens. `layoutOf` has `beside` for it.
- **The column and the page** share what they know through hooks in `web/src/calendar/shown.ts`: the
  period follows from the address, and the events come from the same queries.
- **Swiping** goes to the next and previous period in the day and the three days of phones
  (`swipe.ts`, `useSwipe.ts`). Some browsers go back when a finger moves to the right anywhere on
  the page, so between the edges the calendar keeps the movement for itself. A finger that starts
  within 32 px of an edge belongs to the phone.
- **The keyboard of a phone** lies over the page. `useKeyboard` says how much of it is covered, and
  the form ends above that, so its buttons stay in reach.
- **Today's events next to the mail** (`TodayColumn`): from 1600 px on, next to an open message.
  `today.ts` decides what is over and what comes next, with a clock that also turns at midnight and
  when someone comes back to the page. Whole days last until midnight; cancelled and declined events
  show, but nobody waits for them. The device remembers when it is hidden, until the user logs out.
- **Smaller than other targets** are the days of the small month (35 by 36 px, because seven share the
  column), events between the hours, which are as high as they are long, and what is in a day of
  the month. The arrow keys, the list and the view of a day lead to the same.

**The contacts**

- **The column** has "New contact" and the address books. Between 768 and 1199 px it is in the drawer,
  which the title opens, and "New contact" is also a button next to the title.
- **The list** is as wide as that of the mail, with the filter and the order above it. `useRowFocus` has
  what both lists share: Tab leads to one row and the arrow keys to the others, and closing something leads
  back to its row. A list that was hidden behind what is open finds its place again there.
- **A contact and its form** are a `Panel`, too, but the `main` of the page: next to the list from 1024 px
  on, in its place below that, and on all of a phone. There, two large buttons write to the first address
  and call the first number.
- **The order in a contact:** name and position, addresses and numbers, the latest messages, then the rest.
- **The latest messages** open in their folder, with `fromContact` in the state of the history, so
  that closing them leads back to the contact. "All messages with …" opens the search with the first address.
  The search also finds longer addresses that contain it; the list does not.
- **Copying** (`copy.ts`) also works without HTTPS, where browsers have no clipboard.
- The avatar has the same colour as in a message, because both take it from the address.

**The form for writing**

- **It takes the place of what is open** (`Compose.tsx`): of the message, the contact or the event, next to the same
  list, and on all of a phone. Pages without a list, such as the drafts, have it in their place. There is one form at a time.
- **Its address is that of the page** with `/compose/7` at the end (`draftPath`, `besideForm` in `place.ts`): `/mailbox/5/compose/7`,
  `/search/compose/7`, `/contacts/3/compose/7`. `/compose/7` alone has the inbox beside it. What was open before is in the
  state of the history (`writing`), next to the state of the page, so filters and a search stay.
- **Closing goes back to the entry it was opened from** and gives it the state as it is now. So there is one step back for
  each page that was seen. Another message from the list takes the place of the form and of the message below it (`over` of
  `navigate`), as one message does with another.
- **Nothing that is written is lost.** `storing.ts` keeps every change until the server has it, apart from any page and
  without React, and `drafts.ts` connects it with the API. It stores two seconds after the last change and tries again after an
  error, also when the form is closed. `useStoreFirst` holds the page (`holdPage` in the router) while something is not
  stored: whatever leads away first stores the text and then goes on. That never asks. If it does not work, the form stays
  and says why. Whoever leaves all the same keeps the text in the window.

  | What leads away | With the server | Without it |
  |---|---|---|
  | Another message, folder, part, search or new message; closing; back and forward | stored, then it goes on; a notice leads back | the form stays and says why |
  | Logging out, loading a new version | stored first | the user stays logged in, the page stays |
  | A reload | the browser asks; the text is there afterwards | the same, once the server is back |
  | Closing the window | the browser asks; the request outlives the page (`keepalive`, up to 60 KB) | the browser asks |
  | Being logged out elsewhere | the text waits in memory for the same user | |
  | Switching to another app on a phone | stored | kept over a reload |

  What could not be stored is in `sessionStorage`, only until it is stored, and only while someone is logged in:
  the login page moves it into memory. It is read
  and stored before the draft is loaded, because an older text would be shown otherwise, and overwrite it.
- **Files on their way** go on when the form is left. The browser asks before the window is closed, and nobody can log out before they have arrived.
- **Sent or discarded in another window** while it is open here: the draft is gone from the list, and a question to the
  server confirms it. The form says so. What was written since then can be kept as a new draft, without its files and
  without the reference to the answered message.
- **Shortcuts** for messages, contacts and the calendar do nothing while the form is open. `/`, `c` and `?` still work: they store the text.
- **The text grows and all of the form scrolls.** The buttons for formatting are in a bar outside of that: below the one on top,
  and on phones above the keyboard. `caret.ts` keeps the line with the cursor in view; for plain text a hidden copy of
  the text says where that is.
- **Today's events** stay next to the form from 1600 px on, as next to a message, so that nothing moves when an answer begins.
- **The state** ("saved") is announced the first time, when storing fails, and when it works again.

**The settings**

- **The areas** are the table in `web/src/settings/areas.ts`: address, icon, and who sees it. A new one
  is an entry there, its page in `SettingsPage.tsx`, and its title and line under `areas` in the
  language files; the compiler asks for what is missing. An area that the user does not see is like one that does
  not exist: the settings begin at their start.
- **Addresses:** `/settings/<area>`, `/settings/accounts/new`, `/settings/accounts/3` and
  `/settings/accounts/3/senders`. `/settings` alone is the list on a phone and the first area on a computer,
  without another address, so the width of the window can change. Links from elsewhere lead to the area
  where something can be solved, those about a mail account to its form.
- **On a computer** the areas have the column at every width, because nothing is beside the open one, and there
  is no drawer. **On a phone** the list is a page with the parts at the bottom, and an area fills the
  screen. The drawer still has the accounts and folders there.
- **One level up** (`useUp`) is a step back in the history if the page was opened from there, and otherwise takes the
  place of the entry. So neither a form that was saved nor an area opened from elsewhere comes up again.
- **The focus** goes to the heading of an area, and on the way back to the entry that was open (`data-entry`).
- **What needs the user** (`attention.ts`) has a dot at its area: an account that has stopped, or without a
  password that can be read, a sign-in or a name for others, the login to the calendar server, and a passkey that
  may have a copy. An account that is tried again by itself has none.
- **Each preference is stored at once** and shows at once (`usePreferences`). If that fails, it goes back and says why.
- **Pausing an account is not part of its form,** so saving does not undo what another window did.

**The users and the invitation**

- **"Users"** (`Users.tsx`, `UserPage.tsx`) is an area that only administrators see. The list has the states, `/settings/users/3`
  everything that can be done with someone, and `/settings/users/new` the form. It leaves out what the server would refuse, and says
  why: for the last administrator, and without an address for invitations. The server checks all of it again.
- **One's own page there** leads to "Security" for the password, instead of resetting it: that would end the session that shows
  the link. Giving back one's own role and locking oneself ask first, because only someone else can undo that. Before
  administrators lock or delete themselves, what they have written is stored, as before logging out.
- **The list stays current** without events: it is loaded again every half a minute while the window is in view, when someone comes
  back to the window, after each action and after a new connection. Who has lost the role learns it from the
  next answer (`onlyAdministrators`), and the area goes away. Who has got it sees the area when they open the settings or come back to the window.
- **`useConfirmed`** (`confirmed.ts`) asks who is there if the server wants to know, and tries again.
- **A new link** is in the memory of its page and nowhere else. It is text and not a field, because some browsers keep what is
  in fields. The notice after copying does not show it.
- **The page of an invitation** (`Invite.tsx`) is at `/invite`, whoever is logged in. It takes the token from the fragment and sends it in the
  body of two requests. It stays in the address until it was used, so that a reload still works. Then the entry of the history gets
  another address, and a mark in its state for what happened. A link that is not complete asks the server nothing, because
  wrong ones count as failed logins.
- **If someone else is logged in** in this browser, the page says who, and offers to log them out, which stores their drafts first. It
  looks again right before the password is sent. Otherwise their windows would go on with the session of another user.

**Tests in a real browser:** `web/scripts/screens.test.mjs` opens the pages in a Chrome or
Chromium that is installed, over its DevTools protocol, so there is no package for it. Vite
serves them, and `web/src/dev/fakeApi.ts` plays the server with made-up data. Nothing in it waits
for a time, only for something to happen; the only exception is `quiet`, which waits until a page asks for nothing more. Everything but the mail has its tests in
`screens/`, which run in the same process, with the same browser. Without a browser it is skipped, unless
`SCRINIUM_TEST_BROWSER` is set, as in CI.

The pages show a change before the server has heard of it, and CI is several times slower than most computers. So what a test
wants to see in the made-up server goes into `happens`, not right into an `assert`. To find tests that look too early, set
`SCRINIUM_TEST_SLOW` to a number: pages run six times slower, and each answer is late by a time that depends on its address and
on that number. Another number gives another order, and the same one the same order again. For a new page, run its file with two or three numbers:
`cd web && SCRINIUM_TEST_SLOW=1 node --test scripts/screens/later.test.mjs`.

## Users and administrators (M10, M11)

Scrinium has had several users since M1, each with their own accounts, calendar
login and settings. Administrators manage them in the settings, and the command line can do the same. What the
pages do is under [The interface](#the-interface-m11).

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
  or invite a user again. It is the same confirmation as for [passkeys](#passkeys-and-logins-m9): the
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
- **Resetting a password** logs the user out everywhere. Passkeys (task 30) stay, unless the
  administrator also removes them, for example after a lost device.
- **Deleting a user** removes everything Scrinium has of them, drafts and outbox included. Mail
  stays on the mail servers and collections on the calendar server; Scrinium
  does not manage the users of the calendar server.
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

The user can connect a **mail account, a calendar or an address book read-only**, whatever the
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
- It cannot be the calendar for invitations: the switch clears `users.invitation_calendar`, and the dialog says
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
  folder, collection or user ends its shares. A folder that another
  program renames is a new folder and loses them, as it loses its cache.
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
- **Without a login** to a calendar server there are still shares: `status` is null then, and the pages show what others share
  (`useCollections` in `web/src/useShares.ts`).
- **The lists in the column** can be closed, one's own and that of each owner (`closedLists.ts`), which changes nothing about what shows. The device remembers
  it until the user logs out, because the names of others are in it.
- **Everything comes from the copy of the owner.** `davstore.Listed` and `Searchable` are the conditions for it in queries that are put
  together, and `working_shares` in the others.
- **Private events** are `busy` in the list: only start and end, without repetition or place. Their key is the start, because the
  original start of one that was moved says more. The search reads what it has found in a shared calendar before it
  counts it, so not even the number of hits says anything. They never remind. Cancelled ones are left out.
- **Changing** works with the login of the owner. The form offers only the calendars of the same owner for an event that is there, and
  no participants in one of someone else.
- **Taking back** belongs to whoever has deleted something (`Editor.By`). Each user can take back five things, whosever
  they were, so nobody pushes out what the owner has deleted. The share is asked again.
- **Reminders** come with `shares.remind`, in the time zone of the one who is reminded. `shares.changed` makes `push` look again.
- **Trouble:** `davstore.ForOthers` is to calendars what `mailsync.ForOthers` is to mail, and `owner.stopped` says that the owner has to connect again.
- **Live updates:** `shares.Watcher` passes on the events about calendars and contacts, which do not say which one has changed. Two who share
  with each other would send them back and forth, so what is passed on has `PassedOn` and is not passed on again.
- **Not for shared ones:** invitations are not stored there, imports do not go there, and "meanwhile" in an invitation only looks at one's own.

## Backup (M13)

`internal/backup` copies the database while Scrinium runs, and puts a copy back. For users of it, see
`docs/backup.md`.

- **Making one:** `VACUUM INTO` over a connection of its own, which reads one state while others
  write. SQLite writes into an empty file that exists already with the rights 0600. The copy says when
  it was made (`backup_made_at` in `settings`), is checked with `integrity_check`, and gets its name last.
- **Every night** (`Keeper`): a goroutine that looks every ten minutes whether there is a file for the last
  night, so a missed one is made up for. Only files with exactly its own names are deleted, and only after
  a new one is complete. After an error it waits an hour. Administrators see the state, never the files.
- **Who uses the database:** `db.Open` holds a shared lock on `scrinium.db.lock` until it is closed,
  `db.Reserve` an exclusive one. It is a file of its own, because closing any handle of the database would
  end the locks of SQLite. It works between containers. Earlier versions do not know it, so `Reserve`
  also tries to leave the WAL mode, which SQLite allows only without other connections.
- **Restoring** works on a copy next to the database: checked, brought up to date by the migrations, changed,
  and then exchanged by renaming. The backup itself never changes. The old database is kept; its `-wal`
  file is moved first, because a new database must never find an old one.
- **What does not come back** (`prepare`): logins, devices, invitations. Everything unsent in the outbox
  becomes `unclear`. Ids jump ahead by a million, because pages that are still open remember them.
- **What is compared** with the database that is there, if it can be read: who was locked or deleted since comes back
  locked, unless nobody could manage the users then. Shares and administrators are only named. Users
  are the same if id and time of creation are; if none is, it is another installation, and nothing is compared.
- **The key** is compared by its id in the sealed values (`Box.Matches`). Nothing is opened.
- **Radicale** is not Scrinium's to back up. If its volume is lost, `scrinium export --from` reads
  `dav_objects` of a backup, and the user imports the file. A running Scrinium is no help then: its sync
  empties the cache.

## Licensing notes

- Scrinium is MIT.
- **Radicale** is GPLv3. It runs as a separate process in its own container,
  so Scrinium's license is unaffected.
- **Kurrier** is MIT: its UI components may be copied, keeping its copyright
  notice in the copied files or in a NOTICE file.
- **Cypht** is LGPL-2.1: use it as a design reference only. Do not copy or
  port its code into this repository.
- **Inter** is under the SIL Open Font License 1.1. `web/src/fonts` has
  `InterVariable.woff2` unchanged from release 4.1 of `rsms/inter`, with its licence next to it. The
  licence is also in the font file itself, so it goes along in the binary. Whoever changes the
  file, for example to leave out scripts, has to keep the licence with it.

## Decision log

| Date | Decision | Why |
|------|----------|-----|
| 2026-12-21 | Go, not Rust | Code easy to review for one person; goroutines fit many long-lived IMAP connections; large standard library; fast builds |
| 2026-12-21 | One binary with API + embedded SPA | No benefit from separate deployments for self-hosting; strict API keeps the option open |
| 2026-12-21 | Radicale as calendar/contacts server | Mature and maintained; avoids owning DAV sync quirks with iOS/DAVx5; go-webdav's server side moves slowly |
| 2026-12-21 | go-message for MIME, enmime as fallback | Already pulled in by go-imap, fewer dependencies |
| 2026-12-21 | Full SQLite cache for calendar and contacts | Fast search, range queries and autocomplete; Radicale stays source of truth |
| 2026-12-21 | Test the DAV client against Radicale and RustiCal | Keeps Scrinium server-agnostic; RustiCal fits the one-binary/SQLite idea and may become the default once it reaches 1.0 |
| 2026-12-22 | Renamed from Poststelle to Scrinium | "Poststelle" only names mail; a *scrinium* held a Roman's letters and records, which fits mail, calendar and contacts. International and not taken by other software |
| 2026-12-23 | Trusted proxies are configured explicitly | Behind a proxy every client has the same address, so the per-address limiter needs `X-Forwarded-For`, which anyone can forge unless the sender is known |
| 2026-12-23 | Changing an account's server needs its password again | Otherwise anyone with access to an open session could send the stored password to a server of their own |
| 2026-12-23 | CONDSTORE without QRESYNC; deletions by comparing UIDs | go-imap has no QRESYNC, and patching it would mean maintaining a fork. The comparison only runs when message counts differ |
| 2026-12-23 | Two IMAP connections per account | IDLE blocks a connection, and new mail should arrive while older messages still load |
| 2026-12-23 | Images reach the message frame as `data:` URLs | Without `allow-same-origin` browsers block the frame's requests to Scrinium, and with it a mistake in the sanitizer would expose the app |
| 2026-12-23 | Multipart bodies are split by our own code | go-message stops at the first damaged part header and would hide the rest of the message; it still reads headers and decodes |
| 2026-12-23 | Drafts, attachments and unsent mail are stored in SQLite | They exist nowhere else, sending has to survive a restart, and one file stays enough for a backup |
| 2026-12-23 | A message whose delivery is unclear is not sent again automatically | SMTP cannot tell whether it arrived; a duplicate is worse than a question |
| 2026-12-23 | Our own fallback for servers without `MOVE` | go-imap's version marks and expunges messages even if copying them failed |
| 2026-12-23 | Message ids stay the same when moving and are never reused | Undo is a plain move back, and an outdated tab cannot delete the wrong message |
| 2026-12-23 | Message texts are searched by the IMAP servers, not in SQLite | Keeps the rule that bodies are never stored, and needs no full download; the price is that speed and results depend on the server |
| 2026-12-23 | The search index uses trigrams and is kept by triggers | Finds parts of words, for twice the space of an index of whole words; no code path can forget to update it |
| 2026-12-23 | Text searches send one command per word and combine the results with the cache | A single command misses messages with one word in the subject and another in the text, because servers match differently |
| 2026-12-23 | OAuth clients are configured with environment variables, not in the browser | There is no administrator role, and the client secret stays out of the database |
| 2026-12-23 | No `golang.org/x/oauth2` | The flow is two HTTP requests; what matters (when to renew, when to forget, whom to tell) would remain our own code |
| 2026-12-23 | An account is added even if Outlook.com does not open the mailbox yet | The fault comes and goes, so waiting for a good moment could take forever. The login for sending still has to work |
| 2026-12-23 | Our own DAV client instead of go-webdav | go-webdav 0.8.1 drops the original text of events, hides status codes such as 412 in an internal type, and reports an error after a successful `PUT` with a weak ETag. What we need is small, and M5 uses it, too |
| 2026-12-23 | Occurrences of repeating events are calculated, not stored | Fast enough, and saves a table, a daily job and a limit of two years |
| 2026-12-23 | Title and place of events are not stored a second time | Reading them from the raw text takes about 0.01 ms per event, and there is nothing that could get out of step. Search (M5) needs its own table anyway |
| 2026-12-23 | Hidden calendars are filtered in the browser | Showing them again takes no request, and the API stays simple |
| 2026-12-23 | Frontend tests run with Node's own test runner | No package needed. The few type declarations it lacks are in `web/src/calendar/node.d.ts` |
| 2026-12-23 | Calendar search comes with contacts in M5 | One search page for mail, events and contacts is designed once |
| 2026-12-23 | Events are changed line by line in the raw text | Writing them again with go-ical would lose the order and form of what other programs wrote, and it does not wrap long lines |
| 2026-12-23 | Undo of deleted events lives in memory | Two minutes do not justify a table, and the calendar server has no trash |
| 2026-12-23 | No go-vcard for contacts (M5) | Contacts are changed line by line in the raw text, like events. vCards have the same form of lines, so the existing text layer fits |
| 2026-12-23 | Photos of contacts that are only links are never loaded (M5) | They would tell their server when the user looks at someone |
| 2026-12-23 | Our own texts in TypeScript instead of a translation package | Two languages need no loading, no extraction tool and no message format: functions do plurals, and the compiler finds what is missing |
| 2026-12-23 | Calendar and contacts share login, sync and writing (`davstore`), but sync separately | The rules for tokens, ETags and conflicts are the same and hard to get right twice. One slow or broken part does not stop the other |
| 2026-12-23 | A change during the first load of a query loads it once more | TanStack Query joins the running request, whose answer may be older than the change (`web/src/reload.ts`) |
| 2026-12-24 | Contacts are sorted and filtered in the browser | It knows the order of each language, which SQLite does not, and answers at once |
| 2026-12-24 | Birthdays without a year in the form of Apple | Version 3.0 has none, and most programs that know them at all know this one |
| 2026-12-24 | Calendars and address books share their components in the browser | The list, the dialog, conflicts and unsaved input behave the same in both |
| 2026-12-24 | The index has a row for each changed occurrence, not one for each object | Otherwise a search could not tell which occurrence has the words |
| 2026-12-24 | Existing objects are indexed by a goroutine, not by the migration | Only Go can read iCalendar and vCard, and nobody has to wait for it at startup |
| 2026-12-24 | Everyday mail and invitations come before notifications and an installable app (M6) | Mail, calendar and contacts meet in an invitation, and that was the largest gap in daily use |
| 2026-12-24 | Sender addresses before invitations (M6) | An answer has to come from the address that was invited |
| 2026-12-24 | "Always load images" needs a sender confirmed by the mail server (M6) | Anyone can write any address into a message |
| 2026-12-24 | The address of an account is also a row in `senders`, kept by triggers | Everything that sends needs only one table, and no code can create an account without a sender |
| 2026-12-24 | Signatures are part of the draft, not added when sending | The user sees exactly what goes out, and can change it |
| 2026-12-24 | A `SENT-BY` counts only if it is in the stored event | Anyone can write it into a forged message |
| 2026-12-24 | Moving a series drops changed occurrences that the message does not repeat | RFC 5546, 4.4.7, says that they are lost, and a changed time from before may make no sense any more |
| 2026-12-24 | What participants know is stored in the event (`X-SCRINIUM-…`) | It has to survive a new copy, and another Scrinium with the same calendar needs it, too |
| 2026-12-24 | The server decides who has to be told, and asks | It compares with what everyone knows. The browser only knows what the user has just changed |
| 2026-12-24 | Events of others cannot be changed, but for what is private | Their organiser would overwrite it, and the others would never see it |
| 2026-12-24 | The user confirms the name of the mail server that checks senders | RFC 8601 wants it so, and the names of many servers have nothing in common with the provider |
| 2026-12-24 | Only the topmost `Authentication-Results` counts | Servers add theirs on top. Whether they remove forged ones below it is not certain |
| 2026-12-24 | Installable web app instead of apps for Android and iOS (M7) | One code base, no stores and no accounts with Apple or Google. Web Push works on both since iOS 16.4 |
| 2026-12-24 | Mail is not stored for reading offline (M7) | It would leave a copy on every device, and logging out has to leave nothing behind |
| 2026-12-24 | Reminders are off by default (M7) | The phone's calendar reads the same events and would remind a second time |
| 2026-12-24 | One time zone per user for reminders (M7) | With one per device, travelling would show the same reminder twice |
| 2026-12-24 | Conversations follow only what messages say about each other, not the subject (M8) | "Invoice" from two companies does not belong together |
| 2026-12-24 | In conversations, the frame of a message has our origin, but no scripts (M8) | Its height cannot be measured otherwise, and each message would have a scroll bar of its own |
| 2026-12-24 | Plain text stays the default for writing, and the server makes HTML and text from a draft (M8) | It works everywhere, and the browser does not have to be trusted |
| 2026-12-24 | "This and all following" splits the series: the new one is stored before the old one is shortened (M8) | Many programs ignore `RANGE=THISANDFUTURE`. If the second step fails, events are there twice instead of gone |
| 2026-12-24 | An import never sends mail and never overwrites without asking (M9) | A file can have hundreds of events with participants, and old versions of what exists already |
| 2026-12-24 | Drafts stay in SQLite, the mail server gets a copy (M9) | Writing has to work while the server does not answer. In doubt, there are two versions instead of none |
| 2026-12-24 | A version from another program becomes a draft of its own, and ours is hidden (M9) | Overwriting ours would lose what someone types in a window that is still open |
| 2026-12-24 | No header of our own in copies of drafts (M9) | Programs that keep unknown headers would make their version look like ours. UID and checksum are enough |
| 2026-12-24 | Scheduled messages are not sent by themselves more than a day late (M9) | "Good morning" the next evening helps nobody. Everything else is still tried without an end |
| 2026-12-24 | Passkeys come in addition to the password (M9) | Losing a device must not lock anyone out, and there is no administrator page to help |
| 2026-12-24 | Passkeys without a package and without attestation (M9) | Browsers give out the key in the ordinary form, so about 250 lines and the standard library are enough. Which device a passkey is on does not matter |
| 2026-12-24 | A passkey whose counter goes backwards still logs in (M9) | Most passkeys do not count at all, and a counter can be wrong without a copy. The user is told and decides |
| 2026-12-24 | `SCRINIUM_PUBLIC_URL` can be set without an OAuth provider (M9) | Passkeys belong to the address |
| 2026-12-24 | Imports use one standard request for each object (M9) | Radicale would take a whole calendar at once, but that replaces it and is not CalDAV. The price is time: minutes for thousands of events |
| 2026-12-24 | Groundwork without new screens (M10), then a new interface (M11), then sharing (M12) | Languages, access checks, users and read-only connections do not depend on how it looks. The screens of M11 and M12 are built once, on the new interface |
| 2026-12-24 | One JSON file per language, read by the browser and the server, and nothing of a language in the code (M10) | Contributors can translate without TypeScript, a new language needs no code, and the server has no German of its own any more. Replaces the TypeScript texts; still no translation package |
| 2026-12-24 | Language files also from the data directory (M10) | Whoever runs Scrinium can add or correct a language without building it. The browser therefore gets languages from the server |
| 2026-12-24 | Recognising uses the lists of all languages (M10) | A German mailbox has to be understood whatever language the user reads |
| 2026-12-24 | Our own parser for a small part of ICU MessageFormat (M10) | Placeholders, plurals and selections are all that is needed; packages for all of ICU are many times larger. Plural rules come from `Intl` and from `golang.org/x/text`, which is a dependency already |
| 2026-12-24 | Themes are CSS files of tokens; components have no colours (M11) | A new theme needs no code, and dark mode is decided in one place |
| 2026-12-24 | Administrators in the browser, without access to the data of others (M11) | A family should not need a terminal to add someone. An administrator who could read everyone's mail would have to be trusted by everyone |
| 2026-12-24 | Read-only is a choice of the user, on top of what the server allows (M10) | Some accounts should only be watched, for example an old one or someone else's calendar |
| 2026-12-24 | Shares are enforced by Scrinium, not by the calendar server (M12) | Works with every mail and calendar server. The price: phones that sync with Radicale do not see shared calendars and address books |
| 2026-12-24 | Write permission does not include sending as the owner (M12) | Sending in someone's name needs more trust than sorting their mail; it can become a permission of its own |
| 2026-12-24 | All access checks in `internal/access`, before shares exist (M10) | With shares, `WHERE user_id = ?` in each query is no longer the whole rule, and one forgotten query would show someone else's mail. Moved first, with no change in behaviour, the existing tests prove it |
| 2026-12-24 | The menu as in Hylki: accounts in a narrow bar, the folders of all accounts together beside it (M11) | The unified inbox comes first, and one click shows a single account. Calendar, contacts and settings sit at the foot of the bar; on phones the parts move to a bar at the bottom and the folders into a drawer |
| 2026-12-24 | The colours of the icon for the interface, with a colour for each part and each kind of folder (M11) | The app and its icon look like one thing, and folders are found by colour as well as by name. Light and dark were designed together |
| 2026-12-24 | Routes in one typed table, the browser's client generated from it (M10) | A wrong path, parameter or answer type no longer compiles. It is the same idea as `make types`, needs no package, and the test of all routes in task 33 is built on it. OpenAPI was considered: it would move the truth into a YAML file and add a package; it can be generated from the table later |
| 2026-12-24 | The types of a route are in the signature of its handler, and mistakes in its path stop the start (M10) | Reflection reads them once, so there is no second list and no code generator for Go. The compiler cannot check a path, but nothing with a wrong one ever runs |
| 2026-12-24 | Raw routes take their parameters like all others (M10) | A typo in `PathValue` gives an empty string there, too. What they answer stays their own business |
| 2026-12-24 | SQL checked by sqlc, if it can read our schema (M10) | Columns, parameters and `Scan` cannot drift apart, and the SQL stays SQL. The generated code needs only `database/sql`. sqlc's support for SQLite is its weakest, so task 34 tries one package first and stops if it fails. Jet was considered: a builder in Go is harder to read and review, and a package at runtime |
| 2026-12-24 | sqlc was taken: it reads all migrations, with FTS5, triggers and views (M10) | 251 queries are generated and 13 stay written by hand: 8 are put together at runtime, 5 belong to the migrations. The bytecode of old and new queries was compared, and where it differs, their results. sqlc is run with `go run` and a fixed version, because the `tool` directive would add its modules to `go.mod` |
| 2026-12-24 | One package of queries for each package that uses them, not one for all (M10) | Who may touch which table stays visible, names need no prefix, and a query is next to its code |
| 2026-12-24 | Lists of ids stay JSON arrays in queries (M10) | `sqlc.slice` makes one parameter of each value, and SQLite allows 32,766. An empty list would become `NULL`, with which `NOT IN` finds nothing |
| 2026-12-25 | The path decides that a route is for administrators, not its entry in the table (M10) | A new route is safe before anyone thinks about it |
| 2026-12-25 | Administrators confirm with the password or a passkey, like for passkeys (M10) | One rule for everything that lets someone in for good. A passkey proves more than a password |
| 2026-12-25 | Only administrators who can log in count as the last one (M10) | One who is locked, or has not used their invitation, cannot help anyone |
| 2026-12-25 | A locked user keeps everything, and their mail is still synced (M10) | Locking is about who gets in. It can be taken back at any time, and nothing is missing then |
| 2026-12-25 | Ids of users are never used again, with a trigger and `settings` (M10) | `AUTOINCREMENT` would need a new table, and dropping the old one would delete everything that refers to it |
| 2026-12-25 | Being read-only is checked by `internal/access` and again right before each change on a server (M10) | Copies of drafts, the outbox and imports run in the background and never ask `access`, and a switch can change between the question and the request |
| 2026-12-25 | Settings and contents are kinds of their own in `internal/access` (M10) | The owner of a read-only calendar may change the switch, but nothing in it. One more level would not do: here the settings allow more than the contents, and with a share it is the other way round |
| 2026-12-25 | A message that the server counts as read cannot be marked as unread in a read-only account (M10) | The table only knows what was read here. A second state would hide what other programs do in the mailbox |
| 2026-12-25 | Messages in the outbox do not keep an account from becoming read-only, but they wait for the user afterwards (M10) | Someone who turns it on wants it to count now. Sending something weeks later, when it is turned off again, would be a surprise |
| 2026-12-25 | One generated column for what the server and the user say about a collection (M10) | No query can forget one of the two |
| 2026-12-25 | Borders of fields and buttons are as faint as in the designs, in the theme Scrinium only (M11) | They have about 1.5:1, less than the 3:1 of WCAG 2.2, and look calmer. The owner has compared both and chosen this. Neutral keeps 3:1 and Contrast 4.5:1, for poor sight and bright light |
| 2026-12-25 | The whole Inter file instead of one cut down to Latin (M11) | 350 KB, loaded once. It is the released file, checked by whoever compares it, and names in Greek and Cyrillic have the same letters as the rest. Cutting would need a tool for fonts in the build |
| 2026-12-25 | The page for being offline has the colours in it instead of `theme.js` (M11) | Without a connection, a script may not load either |
| 2026-12-25 | Shades for accounts are calculated in TypeScript, not with CSS (M11) | Relative colours in CSS cannot promise a contrast. The tests check the same code that runs |
| 2026-12-25 | One route for all views across accounts, with the kind as a parameter (M11) | The unified inbox was the first of seven. Its own route is gone, nothing used it any more |
| 2026-12-25 | The account in the rail follows from the address, and is not stored (M11) | A reload, the back button and a link show the same. A stored choice could contradict the page |
| 2026-12-25 | The drawer is an entry in the history (M11) | Phones close things with the back gesture. Otherwise it would leave the page and keep the drawer open |
| 2026-12-25 | Pages are tested in an installed Chrome, without a package (M11) | What shows where, the keyboard and the size of targets can only be seen in a browser. Playwright would be a large dependency for that; what is needed of the protocol takes 200 lines |
| 2026-12-25 | No preview for messages that were never opened (M11) | Loading the start of every text would be a second first sync. The plan can still decide otherwise |
| 2026-12-25 | Previews also for messages that were never opened, but only for new ones, the newest of each folder and those in a list (M11) | Replaces the line above. New mail is what the preview is for. A few kilobytes for each, over a connection that is there anyway, and the rest of a large mailbox is only read when someone looks at it |
| 2026-12-25 | A finger that starts at the edge of a phone never moves the calendar (M11) | Phones go back from there. In between, the calendar keeps the browser from going back as well, which some do from anywhere: one movement would count twice |
| 2026-12-25 | Today's events next to the mail open in the calendar like those of the search (M11) | One step back leads to the message, whether with the button of the browser or by closing the event |
| 2026-12-25 | The days of the small month are smaller than 44 px (M11) | Seven of them share 248 px. They are above the 24 px of WCAG 2.2, and arrow keys, the arrows of the view and the list lead to the same days |
| 2026-12-25 | The latest messages with a contact compare whole addresses, after the index has found candidates (M11) | The index knows only parts of words. A table with the people of every message would answer faster, but would grow with all mail, and the slowest case takes 0.1 s |
| 2026-12-25 | A message from a contact opens in its folder, and closing it leads back to the contact (M11) | Everything that can be done with a message is there. The way back is in the history, as for contacts from the search |
| 2026-12-25 | The forms in the settings ask before they are left, instead of offering their input afterwards (M11) | They have passwords, which should not wait in memory for someone to come back. The forms for events and contacts stay as they are |
| 2026-12-25 | Entries of the history have numbers (M11) | After the back button, a page has to be shown again, and the browser does not say in which direction someone went. The Navigation API would know, but older phones do not have it |
| 2026-12-25 | `/settings` stays the address of the first area on a computer, instead of leading to it (M11) | A window can become narrower, and then it is the list. Notifications that are on a device keep this address |
| 2026-12-25 | The order of the contacts is two chips instead of a select (M11) | They look like the filters of the mail in the same place, and take one click |
| 2026-12-25 | Leaving the form for writing waits until the text is stored, instead of storing it afterwards (M11) | Only then can the form stay if it does not work. With a server that answers, nobody notices. The router can hold a page already |
| 2026-12-25 | What could not be stored is kept in `sessionStorage`, not in `localStorage` (M11) | It outlives a reload and a tab that a phone has thrown away, but not the window. Text of messages should not stay on a device that others use |
| 2026-12-25 | The form stays next to the calendar in the place of an event (M11) | Whoever takes a message back there often writes about a date. It is a little wider than an event, for its bar |
| 2026-12-25 | The list of users is loaded again every half a minute instead of being announced (M11) | Few people look at it, rarely, and the command line is another process that could not announce anything |
| 2026-12-25 | The token of an invitation stays in the address until it was used (M11) | Without it, a reload would need the message with the link again. Afterwards it opens nothing any more, and is taken out of the history all the same |
| 2026-12-25 | An invitation for someone else asks to log out first, instead of replacing the session (M11) | Other windows of the browser would go on as another user, and store drafts there |
| 2026-12-25 | Handlers refuse what others share unless they call `mayShared` (M12) | A forgotten handler then shows too little instead of someone else's mail. The tables of tests say for every route what it does |
| 2026-12-25 | What shares must not show is refused with the first of the three tasks, not with the pages (M12) | The routes are open as soon as there are shares, whatever the pages offer |
| 2026-12-25 | Private events do not exist for others until there is a page that shows them as busy (M12) | A title that was shown once cannot be taken back |
| 2026-12-25 | Shared accounts are not in the list of accounts (M12) | Every place that offers addresses or settings would have to leave them out, and a forgotten one would offer to write as someone else |
| 2026-12-25 | Taking back a move out of a shared folder is only in memory, for ten minutes (M12) | It is for the notice that has just come. The owner has the message in their trash and can always bring it back |
| 2026-12-25 | Hidden shared calendars stay in the column, unlike hidden mail (M12) | A calendar is turned on and off all the time, as one's own. Otherwise the way back would lead through the settings |
| 2026-12-25 | Hidden address books of others are not suggested, unlike one's own (M12) | Whoever hides what someone else shares does not want to meet it while writing |
| 2026-12-25 | Private events of others cannot be opened (M12) | There is nothing to see but the time, which the calendar shows already |
| 2026-12-26 | Backups are made by Scrinium itself, with `VACUUM INTO` (M13) | It works while Scrinium runs, needs no other tool in the container, and gives one file that can be checked |
| 2026-12-26 | Keeping order comes before new kinds of things, such as tasks (M13) | A good backup makes everything after it safer, and folders and newsletters concern everybody every day |
| 2026-12-26 | Users who were locked or deleted since a backup come back locked (M13) | Otherwise a restore would let someone in again who was put out for a reason. Unlocking takes one click |
| 2026-12-26 | Backups cannot be downloaded in the browser (M13) | An open session of an administrator would be enough to take everything of everybody |
| 2026-12-26 | On Gmail, deleting a folder leaves its messages alone (M13) | Moving them to the trash first, as elsewhere, would delete them from "All Mail" and all other labels |
| 2026-12-26 | The browser asks for one part after another when a folder is emptied or deleted (M13) | It needs no queue, shows how far it is, and whoever closes the page has stopped it |
| 2026-12-26 | Only the owner manages and empties folders (M13) | A share is about messages. What others delete goes to the owner's trash, and nobody else should be able to empty that at once |
| 2026-12-26 | What a DKIM signature covers is read from the message, not checked again (M13) | Checking it would need a new dependency and the DNS. If several signatures of a domain differ, there is no one click, so the result errs on the safe side |
| 2026-12-26 | A mail for unsubscribing counts once it was sent, and a page only as opened (M13) | Otherwise the message would say something that nobody knows |
| 2026-12-26 | Images are lines of their own, in three sizes (M13) | It fits into the flat structure, looks the same in every mail program, and works with a keyboard |
| 2026-12-26 | Images are made smaller in the browser, not on the server (M13) | Go's standard library neither reads WebP nor turns photos the right way round, and the place where a photo was taken stays on the device, unless someone attaches the original |
| 2026-12-26 | Tasks, putting mail away and rules live on the calendar and mail servers, and Scrinium only stores what they cannot (M14) | Phones and other programs have the same, and nothing is lost if Scrinium is |
| 2026-12-26 | A repeating task moves to its next date when it is done, and its finished dates are not kept (M14) | All programs understand what is stored then. The drawback is that they do not show among what is done |
| 2026-12-26 | Rules never forward mail to other addresses (M14) | Whoever gets into Scrinium for a minute could otherwise read all mail from then on |
| 2026-12-27 | The image `latest` is the last release, and `edge` is `main` | Both wrote to `latest` before, so updating by itself could install unfinished work, or go back to an older version after the database was updated |
| 2026-12-27 | The first user can be created in the browser, with a code that is only in the log | Needs no command in the container. A page without a code, or one that is open for some minutes after the start, would let a stranger be faster. The drawback is a secret in the log, which is worth nothing once there is a user |
