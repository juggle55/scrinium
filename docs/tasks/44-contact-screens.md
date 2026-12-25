# 44 · The contact screens

Contacts in the new shape, on a computer and on a phone, with the latest messages of a person.
Needs task 38.

Read "The interface" and "Calendar and contacts" in `docs/architecture.md` and sections 3, 5
and 6 of `docs/ui-plan.md` first, then `web/src/contacts/` and `internal/mail/cache/search.go`.
**There are no pictures of these screens.** The pictures in `docs/ui/` show how the parts look;
use the building blocks of `web/src/ui/` and the tokens, and put screenshots into the PR.

## Facts

- `ContactsPage.tsx` loads all contacts at once, filters them in the browser and draws only the
  rows on screen. An open contact has an address (`/contacts/7`).
- `ContactDetails.tsx` shows mail addresses and phone numbers first already, then postal
  addresses, websites, nickname, birthday, note and address book.
- `messages` has the sender in `from_addr` and the recipients as JSON (`to_json`, `cc_json`). The
  index for the search takes addresses apart, so it finds candidates quickly, but also others
  that only look similar.
- The conditions of a search are always all needed. There is no "this address or that one".

## On a computer (1200 px and wider)

- **The rail** as in the mail, with the contacts as the chosen part.
- **The column** (272 px): the title "Contacts", "New contact", then the address books, each with a
  switch to show it and the dialog of today. The lock of read-only address books (task 36) shows
  here.
- **The list** (400 to 440 px): the number of contacts, the filter field (`/` as today), the order
  by first or last name, and the rows with avatar, name and second line. "Search everywhere for …"
  stays above the rows while filtering.
- **The contact** beside it, in the order below.

## Between 768 and 1199 px

The rail stays; the column becomes a drawer, opened from the title. List and contact side by side
from 1024 px on; below that, a contact takes the place of the list, as today.

## On phones (below 768 px)

- A bar with the menu, the title and the number of contacts; the filter field below it. A floating
  button creates a contact.
- A contact and the form fill the screen, with "back" on top. "Edit" is in the bar, "delete" under
  "more".
- Under the name, two large buttons: write to the first mail address, call the first number
  (`tel:`). They are only there if there is something to write to or call.

## A contact

1. Photo or initials, name, position and company.
2. **Mail addresses and phone numbers.** An address starts a message, a number calls. Each has a
   button to copy it.
3. **The latest messages** with this person, see below.
4. Everything else, as today.

## The latest messages

- `GET /api/v1/contacts/{id}/messages`: the five newest messages that are from one of the
  contact's addresses, or to one of them (To and Cc), in all folders of the user's enabled
  accounts, except junk, trash and drafts. The same message in two folders counts once.
- **The address has to be the same,** regardless of upper and lower case. `anna@example.org` must not
  find `joanna@example.org` or `anna@example.org.uk`. The index may find the candidates, the
  comparison decides.
- It asks `internal/access` about the contact, and only looks into the user's own mail. That stays
  so when contacts are shared (task 42).
- It is a query on the cache; nothing new is loaded from the mail servers. Measure it with 100,000
  messages, for an address that is common and for one that never occurs, and write the times into
  the PR.
- Each row shows whether the message came or went, the subject, the date and the account's dot. A
  click opens it; back leads to the contact.
- "All messages with anna@example.org" opens the search with this address. With several addresses, it
  takes the first; the text names it.
- New mail reloads the list (`mailbox.changed`). Without a mail account, without an address or without
  messages, the whole section is missing.

## What stays

All shortcuts (`contactShortcuts`), the filter, undo after deleting, moving to another address
book, conflicts with changes from elsewhere, photos, and the way back to the search. If something
has to go, the PR says so before it is merged.

## Access

`nav` for the rail and the column, `main` for the contact, one `h1`. The buttons to copy say what
they copy, and the status line says that it worked. Targets as in task 38.

## Out of scope

Groups, merging contacts, favourites, a birthday calendar, events with this person, shared address
books (task 42).

## New dependencies allowed

None.

## Tests

- The route: exact addresses, upper and lower case, From, To and Cc, several addresses, junk, trash
  and drafts left out, one message in two folders, a paused account, someone else's contact and
  someone else's mail.
- What shows where at 390, 768, 1024, 1280 and 1440 px.
- A contact without addresses, without messages, and with a name and addresses that are very long.
- Back from a message to the contact, and from a contact to the search.
- All existing tests pass, the shortcuts included.
- Manual test on a phone and a computer, in English and German, light and dark, with
  screenshots in the PR.

## After this task

Mark the contacts in section 5 of `docs/ui-plan.md` as built. Update "The interface" in
`docs/architecture.md`.
