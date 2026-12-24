# 15 · Contact sync and suggestions

Keep a complete copy of all contacts in SQLite and suggest them as recipients.
The contacts pages follow in task 16; here, contacts are only visible while
writing a message.

Read "Calendar and contacts" in `docs/architecture.md` first.

## Shared code first

Contacts need the same login, sync and safe writing as the calendar. Move what
is not about events out of `internal/calendar` before adding anything, in
commits of their own:

- login, collections, the sync loop, and writing: ETags, conflicts, unclear
  results, undo
- the line-preserving text layer of `internal/calendar/ics`. vCards have the
  same form of lines, plus a group in front of the name: `item1.TEL`.

The calendar behaves as before, and its tests only change where names do.

## Discovery

- **Address books can be somewhere else.** Radicale has one home for both.
  RustiCal has two: under `/caldav` it reports no `addressbook-home-set`; its
  address books are under `/carddav`, with a principal of their own.
- Look at the address books' home of the principal that is known already, then
  at `/.well-known/carddav`. The password still only goes to the configured
  host.
- A server without address books is fine: the calendar goes on working, and the
  settings say that there are none.

## Sync

- As for calendars: sync tokens, `addressbook-multiget`, comparing everything at
  the start and once a day. RustiCal answers an invalid token with the full list
  here, too.
- An error with contacts does not stop the calendar, and the other way round. A
  refused login stops both.
- **Photos** make contacts large: both servers accept 1 MB. The sync already
  halves a batch whose answer is too large; start with smaller ones here, so
  that this stays the exception. A contact over 10 MB counts as unreadable.

## Data

- `dav_objects` holds the original text, as for events.
- `contacts`: what lists and suggestions need, that is name, first and last name
  for sorting, nickname, organisation, phone numbers, and whether there is a
  photo. `contact_emails`: the addresses, indexed.
- Lists and suggestions never read the original text: with photos, that is slow.
- The tables can be dropped at any time; the next sync fills them again.

## Reading contacts

- **Versions 2.1, 3.0 and 4.0.** 2.1 has `QUOTED-PRINTABLE`, `CHARSET` and types
  without a name (`TEL;CELL:`).
- **Name:** `FN`, otherwise from `N`, then the organisation, then the first
  email address. Radicale refuses contacts without `FN`, RustiCal stores them.
- **Fields:** name, nickname, organisation, title, email addresses, phone
  numbers, postal addresses, websites, birthday, note, photo. Each with its kind
  (home, work, mobile, or a text of its own) and which is preferred.
- **Apple** writes the names of kinds into `X-ABLabel` of the same group, its
  own ones as `_$!<Mobile>!$_`.
- **Birthdays** may have no year (`--1210`, or `X-APPLE-OMIT-YEAR`) and are
  dates, not moments.
- **Groups** (`KIND:group`, `X-ADDRESSBOOKSERVER-KIND:group`) are kept, but are
  not contacts: no list or suggestion shows them.
- A missing `UID` must not matter: RustiCal stores such contacts. It also stores
  two contacts with the same UID in one address book.
- An unreadable contact is stored, counted in the settings and skipped.

## Suggestions

- `GET /api/v1/addresses` also searches contacts: the beginning of the address,
  of its domain, or of any part of the name, nickname or organisation. Case and
  accents do not matter for contacts.
- **Each address once.** If it is also known from mail, the name of the contact
  wins.
- **Order:** addresses the user has written to, then contacts, then all others.
  The preferred address of a contact comes before its other ones.
- Contacts work without any mail account and without mail from that person.

## Settings

The login is now for calendar and contacts, and the texts say so. Address books
are listed next to the calendars, with their number of contacts and unreadable
ones.

## Out of scope

Pages for contacts (task 16), writing, search (task 17), contacts at Google or
Microsoft, and searching the server's shared directories.

## New dependencies allowed

None. `go-vcard` does not keep the original text, which task 16 needs.

## Tests

- Table tests for every point under "Reading contacts", with files as Apple,
  Google, Outlook, Thunderbird and DAVx5 write them. Write them by hand after
  their pattern; no real data.
- A fuzz test for reading: no panic, and an answer in bounded time.
- **Radicale and RustiCal:** first sync, changed, new and deleted contacts, new,
  renamed and deleted address books, a rejected token, and 200 contacts with
  photos of 1 MB. RustiCal with `SCRINIUM_DAV_URL` ending in `/caldav`,
  `/carddav` and without a path.
- A server with calendars only, and one with address books only.
- Suggestions: order, the same address in mail and contacts, and users only get
  their own.
- Measure with 5000 contacts, 500 of them with photos: a suggestion should take
  less than 20 ms. Put the numbers in the PR.
- Names, addresses and other contents of contacts never appear in the log.
- Manual test in the browser: write a message to a contact, in English and
  German.
