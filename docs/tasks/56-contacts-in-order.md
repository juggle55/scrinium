# 56 · Contacts: groups, photos and duplicates

Write to a group at once, change photos, and make one contact of two.

Read "Contacts" in `docs/architecture.md` first, then `internal/contacts/vcard/edit.go`,
`internal/contacts/suggest.go`, `web/src/images.ts` and `web/src/contacts`.

## Facts

- **Groups are vCards** with members by their UID: `KIND:group` and `MEMBER` in version 4.0,
  `X-ADDRESSBOOKSERVER-KIND` and `X-ADDRESSBOOKSERVER-MEMBER` in 3.0, as Apple writes them. Scrinium
  keeps them, but shows nothing of them. Other programs write the names of groups into `CATEGORIES`
  of each contact.
- Photos are in the raw text, up to 1 MB or more, and lists never read that. New contacts are in
  version 3.0: `PHOTO;ENCODING=b;TYPE=JPEG:…`. Version 4.0 has a `data:` address.
- A write always replaces the whole object, so changing a photo sends all of the contact.

## Groups

- **In the list of contacts:** groups below the address books. Create, rename, delete; add and
  remove members in the group and in the contact. Deleting a group never deletes contacts.
- **An index** with the members, filled for what is stored already. A member can be in another
  address book, or not there at all: it is kept, and counted as unknown.
- `CATEGORIES` are shown as groups, too, and changed where they are, in the contact. Say in the plan
  how a page tells the two apart, or why it need not.
- **While writing:** a group is suggested by its name, and becomes its members with one address
  each, the preferred one. Those without an address are named. From 20 on, it asks whether the
  others should see each other, and offers "Bcc".
- The same in the form for events, for participants.
- Shared address books: whoever may only read can write to a group, but not change it.

## Photos

- Choose, take with the camera of a phone, or remove. The browser cuts a square and makes it 512
  pixels, as JPEG below 100 kB. `images.ts` removes what the camera has noted.
- The server checks it as it does images in messages (`mime.NewInlineImage`).
- Only the lines of the photo change, in the form of the version. `X-ABCROP-RECTANGLE` and the like
  go with the old one.
- The photo shows at messages of this sender, where the letters are today. A list must not load a
  hundred of them at once.

## Duplicates

- **Found** by the same address, the same number, or the same name, in address books that the user
  can change. "Not the same" is remembered.
- **Making one of two:** the page shows both, and what the new one will have. Nothing is dropped
  without being shown: different birthdays or names are a choice, and all addresses, numbers and
  notes are kept. Lines that Scrinium does not know are kept from both.
- First the one that stays is written, then the other one is deleted, each with its ETag. If the
  second step fails, there are two, and it says so. Groups point to the one that stays.
- Undo brings both back, as for deleting.
- Never by itself, and not many at once.

## Out of scope

Groups that share something, dynamic groups by a search, contacts of Google or Microsoft, photos
from the internet, such as Gravatar: they would tell their server whom the user writes to.

## New dependencies allowed

None.

## Tests

- Both servers. Groups as Apple, Nextcloud, Thunderbird and DAVx5 write them, in 3.0 and 4.0, there
  and back.
- A group with 500 members, one with itself inside, one whose members are gone.
- Photos in 2.1, 3.0 and 4.0, as a link, and as Apple crops them. No image, too large, turned.
- Making one of two with everything different, in different versions, in different address books,
  while someone changes one of them.
- 5,000 contacts: finding duplicates takes less than 0.5 s, and suggestions are as fast as before.
- Manual test in English and German, also at phone width.
