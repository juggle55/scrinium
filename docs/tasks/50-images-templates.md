# 50 · Images in the text, and templates

Put images into a message where they belong, and keep texts that are needed again and again.

Read "Writing and sending" in `docs/architecture.md` first, then `internal/mail/rich`,
`internal/mail/mime/compose.go`, `web/src/RichEditor.tsx`, `richText.ts` and `richDom.ts`.

## Facts

- A formatted text is a flat list of blocks (`rich.Doc`). What does not fit does not exist, so an
  image needs a kind of its own, in Go and in TypeScript.
- Attachments are rows in `uploads`, sent as `multipart/mixed`. Images in the text need
  `multipart/related` around the HTML, with a `Content-ID` for each.
- `rich.FromHTML` leaves images out: of what is pasted, and of messages that are quoted.
- Copies of drafts on the mail server are built from the draft, and drafts of other programs are
  read into one (`internal/mail/mime/draft.go`). Both have to know images.
- `SCRINIUM_MAX_UPLOAD_MB` is the limit for all attachments of a message together.
- Photos of phones have several MB, and say in their EXIF data where they were taken.

## Images

- **A block of its own,** `image`, between two lines: which upload, a description, and the width
  to show it in. Not next to text in the same line.
- **Ways in:** a button, pasting, and dropping into the text. Dropping elsewhere still attaches
  the file, and so does an image in a plain message. The form shows where it would go.
- **Made smaller in the browser:** at most 1600 pixels at the longer side, then JPEG or PNG,
  whichever fits. This also removes the EXIF data with the place; turned photos stay the right way
  round. "Attach the original instead" is one click. Animated GIFs stay as they are.
- PNG, JPEG, GIF and WebP only, judged by the data on the server, as for reading. WebP is stored
  as one of the others, because older mail programs do not know it. SVG never: it can contain
  scripts.
- **A description** is asked for, but can be left empty. The plain version of the message has it
  in brackets.
- An image that was removed from the text is deleted with the draft, not at once, so that undo in
  the editor can bring it back. It is not sent.
- Quoted messages: their images still stay out, with a sentence where they were.
- Sizes: small, medium, as wide as the text. No pulling at corners.

## Templates

- **A name, a subject and a text,** plain or formatted, without images and attachments. Up to 100
  per user.
- "Save as template" in the menu of the form, and "Insert template" there and in the menu of "New
  message".
- **Inserting puts the text where the cursor is,** and never deletes what was written. The subject
  is only filled in if it is empty. The signature stays that of the address.
- A template with formatted text in a plain message becomes plain, as switching does.
- Managing them: in the settings, under "Reading and writing". The form there is the same editor.
- They are what the user writes, so they are stored in SQLite, in a table of their own, and go
  with the user.

## Out of scope

Images in signatures, placing text next to images, cropping and turning, tables, placeholders such
as a name, sharing templates, images of quoted messages, attachments in templates.

## New dependencies allowed

None. The browser makes images smaller with a canvas.

## Tests

- What is sent: the structure of the parts for text only, with images, with attachments, and with
  both. The names of the images say nothing about the computer they are from.
- There and back: a draft with images as a copy on the mail server and read again, by hand-made
  drafts of Thunderbird, Apple Mail and Outlook.
- A file that says it is an image and is none, 50 images, one over the limit, an SVG, a damaged
  one.
- The EXIF data are gone, checked in the message that was sent.
- `Clean` with images that belong to another draft or another user: they are left out. This is a
  check of its own, because `internal/access` only sees ids in the request, and here they are
  inside of the text.
- The fuzz test of `rich` with images. Undo in the editor after removing one.
- Someone who writes with a screen reader or without a mouse can add one and describe it.
- Manual test in Chromium **and Firefox**: the editor was only tried in Chromium so far. At phone
  width, with a photo from a phone if possible.
