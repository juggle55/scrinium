# Calendar and contacts (M4, M5)

The calendar servers are the source of truth, Radicale in the pod by default. An
[account](accounts.md) has calendars and contacts, and there can be several. Scrinium is a CalDAV/CardDAV client with a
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
   Radicale reads all objects of a new or restored collection again before it can name its `sync-token`. So only
   the sync asks for it (`Client.States`), and gives each answer two minutes. Adding an account and changing a collection
   ask for the rest (`Client.Collections`), and wait 30 seconds at most.
3. If a token is new, ask with `sync-collection` (RFC 6578) what changed since the
   last time, and `multiget` it in batches of 100 (contacts: 20,
   because of their photos). Each batch is stored at once,
   the token with the last one, so an interrupted sync continues where it stopped.
   The token of the report is stored next to the one of the overview, because
   RustiCal writes them differently. If there are changes, `Client.Changes` asks twice and keeps the
   first token with the second list: RustiCal 0.20.3 reads the list and the token in two steps, and what
   is stored in between would be missing until everything is compared.
4. At startup, once a day and if a token is rejected, compare everything:
   `sync-collection` without a token lists all items with their ETags (`PROPFIND`
   does on servers without tokens). Load what differs, delete what is missing.
   Changes alone are not enough: RustiCal 0.20.3 answers an invalid token with the
   full list, which does not say what was deleted.
5. Run at startup, every two minutes or as often as the user has chosen (`sync_dav_minutes`, see
   [Mail](mail.md)), when the settings are opened, and right after Scrinium's own writes.
6. If the user changes something through Scrinium while a sync is running, that sync
   stores nothing more and starts again: its answers may be from before the change.

Each account has one goroutine for its calendars and one for its contacts, each with a state of its own: trouble with one, or
a slow server, does not hold up the others. Only
a refused login stops both of an account. After an error, it waits
10 seconds, then longer and longer, up to 15 minutes. If a login that worked before
is refused three times in a row, the sync stops until the login is changed.

An item that cannot be read, is too large or is missing in the answer is stored as
unreadable, counted in the settings, and loaded again only when it changes.

**Status 500** is a mistake of the server with one request, and another one may work (mailbox.org has answered like that):

- The list with tokens: the list without them, and then each collection is asked for changes.
- `sync-collection`: everything with a `PROPFIND`, as on servers without tokens.
- `multiget`: half of the objects, and so on, down to a `GET` for a single one. An object that fails with that, too, ends
  the sync with an error the first time, because it may be over in a moment. The second time, it is left out: a new one counts as
  unreadable, and of a known one the last version stays. It is tried again once a day, when everything is compared. Ten in a row
  are taken for a server in trouble.

The log says what was asked (`question` in `dav.go`), and never an address, because names can be in it.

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
| `dav_collections` | calendars and address books: path, name, colour, both sync tokens, whether the user hides it, and whether the server or the user makes it [read-only](users.md#read-only-connections-m10) |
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

## Moving events with a pointer (M13)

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

## Birthdays (M13)

- **A calculated calendar** (`calendar/birthdays.go`): it has no row in `dav_collections`, its id is 0, and that of its events, too. What
  differs is in `Occurrence.Birthday`: the contact and the age. A click opens the contact.
- **`contacts.birthday`** is a column of the index, because lists never read vCards. `NULL` means that nobody has looked yet, and the indexing
  in the background (`davstore/index.go`) finds those rows. 5,000 birthdays take 6 ms for six weeks.
- **Of which contacts:** those in address books that the user has not hidden, also of those that others share. The same name on the same day
  counts once. The 29th of February is on the 28th in other years.
- **RustiCal 0.20.3 has such calendars already,** one for each address book, and no standard property says so. So ours leaves out a birthday if a
  calendar that the server lets nobody change has something with that name on this whole day, every year. If the user hides that calendar, ours has it again.
  When a birthday is removed from a contact, RustiCal does not announce that its own event is gone; the daily comparison finds out.
- **Reminders** are one choice for all, at 9:00 on the day or the day before (`user_settings.birthdays_remind`).

## Calendars from an address (M13)

`internal/calendar/feeds` subscribes to calendar files, such as school holidays, and loads them again and again.

- **They are in `dav_collections`,** marked as `subscribed` and always read-only. So the list, the periods, the search, shares, reminders and what
  is private work as for all others. `subscriptions` has the address and the state of loading.
- **The sync with the server leaves them alone,** and so does removing or changing an account: the queries in `davstore.sql` say `NOT subscribed`
  wherever they are about the server. Imports, exports and invitations do not look at them either.
- **No account is needed.** They belong to their user, and their `account_id` is empty.
- **The address can be a secret,** so it is sealed like a password. Only its host is shown and logged, and no error of `net/http` is passed on, because these
  name the address. It cannot be shown again or changed.
- **Only `https` and only public addresses** (`publicnet`), also after each of at most five redirects. No addresses with a password.
  30 attempts per user and hour, 30 calendars per user.
- **How often:** as the user has chosen (`user_settings.sync_feeds_minutes`), or else every six hours or as the file says (`REFRESH-INTERVAL`, `X-PUBLISHED-TTL`), between one hour and a week. `every_seconds` keeps
  what the file says. Another choice counts from the last time, so changing it back and forth asks nobody more often. Always with `If-None-Match` and
  `If-Modified-Since`. After errors, after one hour, two, four, up to a day. The old events stay, and the list says since when.
- **Up to 5 MB,** also after unpacking, and 10,000 events, which take less than a second to store. `ics.ReadFile` takes the file apart; what is damaged is left
  out and counted. Events that say the same as before keep their row and id, whatever `DTSTAMP` says.
- **Whatever the file says, nobody has invited the user:** no answers, no participants to tell. Its alarms only remind if the user wants that.

## Tasks (M14)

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

## Contacts (M5)

- **Reading** accepts vCard 2.1, 3.0 and 4.0 as Apple, Google, Outlook, Thunderbird and
  DAVx5 write them. Groups are kept but are not contacts. A missing `UID` or name does not matter.
- **Suggestions** match the beginning of an address, of its domain, or of any part of
  the name, nickname or organisation, regardless of case and accents. "ø" and "ł" are
  letters of their own. They never read the raw text: with 5000 contacts, 500 of them
  with photos of 1 MB, and 20,000 addresses from mail, they take 4 to 15 ms. Contacts in
  hidden address books are suggested, too.
- **Changing** works like for events: `vcard/edit.go` and `entries.go` replace single lines of the raw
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

## Invitations (M6)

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
- **Inviting** (`calendar/ics/organize.go` for who is invited, `versions.go`, `notices.go`, `messages.go` and
  `answers.go` next to it for who knows what, and `calendar/organize.go`):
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
`dev/services.sh`): two implementations never behave exactly alike, and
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

## Import and export (M9)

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
