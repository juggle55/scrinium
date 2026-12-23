# 16 · Contacts

See, create, change, move and delete contacts and address books. The server gets
every change first, then the cache.

Read "Writes" under "Calendar and contacts" in `docs/architecture.md` first, and
see how task 14 did the same for events.

## Pages

- **List:** all contacts by name, with initials or photo. A field filters them
  while typing by name, organisation, address and phone number. 5000 contacts
  must scroll smoothly.
- **Sorting** follows the language, with umlauts where they belong. The user
  chooses whether the first or the last name counts.
- **Details** next to the list, on phones in its place. Email addresses open a
  new message, phone numbers use `tel:`, websites open in a new tab. Only `http`
  and `https` become links.
- **Address books** in the sidebar, to hide, show, create, rename and delete,
  like calendars. Deleting asks for the name. They have no colour: servers do
  not agree on one.
- **Photos** come from an address of their own, only if they are stored in the
  contact and are JPEG, PNG, GIF or WebP by their content. A photo that is only
  a link is never loaded: it would tell its server when the user looks at
  someone.
- **Shortcuts:** `c` creates a contact here, `/` goes to the filter, `j` and `k`
  move.
- **From a message:** a click on a sender or recipient shows the contact, or
  offers to create one with name and address filled in.

## Form

- First and last name, nickname, organisation, title; any number of email
  addresses, phone numbers, postal addresses and websites, each with its kind;
  birthday, with or without a year; note; address book.
- A name, an organisation or an email address is required, any one of them.
- Middle names, prefixes and suffixes stay if they exist. The form shows them
  only then.
- Kinds that others invented are shown and kept.
- Leaving with unsaved input works as for events.

## Writing

- **Nothing gets lost:** change single lines of the original text. Photos,
  groups, categories and unknown `X-` fields survive, also `X-ABLabel` lines of
  the same group. When a field is removed, the other lines of its group go, too.
- **Versions:** new contacts are vCard 3.0, the only version Radicale announces.
  Existing ones keep theirs. A 2.1 contact becomes 3.0 when it is changed, with
  its encodings translated.
- **Always write `FN` and `UID`:** Radicale refuses contacts without them. `FN`
  follows the name if the user changes it, unless it was something else before.
- **No empty fields:** RustiCal refuses them.
- **Conflicts, unclear results and undo** as for events, with the shared code of
  task 15. The conflict view compares field by field.
- **Moving** to another address book: create there, then delete. If the second
  step fails, say that the contact now exists twice.
- Limit the size and number of fields. Never log contents.

## API

- `GET /api/v1/contacts`: all contacts with what the list and its filter
  need.
- `GET /api/v1/contacts/{id}`: everything about one, with its ETag.
- `GET /api/v1/contacts/{id}/photo`
- `POST /api/v1/contacts`, `PUT` and `DELETE /api/v1/contacts/{id}`, undo, and
  the same for `/api/v1/address-books`. Conflicts are status 409 with the
  current version.

## Out of scope

Uploading or changing photos, showing or editing groups, merging duplicates,
import and export, birthdays in the calendar, sharing address books, search
across everything (task 17).

## New dependencies allowed

None. If the long list needs help, `content-visibility` or a small window of our
own comes before a package.

## Tests

- Against **Radicale and RustiCal:** create, change, move, delete, undo, and
  address books. After each, the cache equals what the server returns.
- Changing one field of the files from task 15 changes nothing else. Compare
  line by line, also with groups, photos and version 2.1.
- A fuzz test for changing contacts: the result can be read again and has the
  change.
- Conflicts, and no answer after a `PUT` that worked and one that did not.
- Text with line breaks, `;`, `,`, `\`, emoji, and long lines with umlauts.
- Photos: SVG and HTML that claim to be a JPEG are refused, and links are never
  loaded.
- Users cannot see or change contacts of others, their photos included.
- Manual test in the browser with both servers, in English and German, also at
  phone width.

End the summary with a checklist for real devices: a phone (iPhone or DAVx5) and
Thunderbird connected to the same Radicale. Create, change and delete contacts
on each side, and check photos, birthdays and kinds afterwards.
