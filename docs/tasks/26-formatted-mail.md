# 26 · Formatted mail

Writing with bold, italics, lists, links and quotations. Plain text stays the default.

Read "Writing and sending" and "HTML mail" in `docs/architecture.md` first, then
`web/src/Compose.tsx`, `internal/mail/send/drafts.go` and
`internal/mail/mime/{compose,sanitize,quotation,signature}.go`.

## Facts

- Drafts, signatures, quotations and the outbox only know plain text. `mime.Outgoing` has one
  `Text`, and `multipart/alternative` exists only for invitations.
- What the user writes is stored in SQLite until it is sent. That stays so.
- `sanitize.go` allows what messages from others may contain. For writing, much less is needed.

## What can be written

- Bold, italics, strikethrough, headings of one size, lists with dots and numbers, quotations,
  links, and code in a fixed font. Nothing else: no colours, fonts, tables or images in the
  text.
- A small bar with these, and the usual shortcuts (Ctrl+B and so on). Buttons say whether they
  are active, for screen readers, too.
- **Pasting** keeps what is on the list above and drops the rest. Ctrl+Shift+V pastes plain
  text. Nothing pasted is ever loaded from another server.
- Links: only `http`, `https` and `mailto`. The address can be seen before sending.

## The editor

- Built with the browser's own means (`contenteditable`), without a package. The document is
  read into a structure of our own after each change. What does not fit into it does not
  exist: neither for the draft nor for sending.
- Undo works, also after using the buttons. Writing with an input method (Chinese,
  Japanese) and with the suggestions of phone keyboards works.
- **If this is not reliable** in Chromium, Firefox and Safari, stop and ask before adding a
  package. Then name the options with size, licence and what they need.

## When it is formatted

- A new message is plain text. "Formatting" turns it on for this message; a setting makes it the
  default.
- An answer to a formatted message starts like the setting says, not like the message.
- Turning it off again asks if something would be lost.
- **If nothing is formatted, the message is sent as plain text,** whatever the switch says.
- Drafts from before stay what they are.

## Quoting

- The quoted message comes from the sanitizer, reduced to what can be written. Images and
  tables become text. Remote images never get into an answer: they would tell others
  something.
- Signatures stay plain text, and become paragraphs in a formatted message. The signature of
  the other person is left out, as today. The earlier messages of long conversations are
  recognised by other programs and by Scrinium itself (`quotation.go`).

## Sending

- `multipart/alternative` with plain text first, then HTML. With attachments, inside of
  `multipart/mixed`.
- **The server makes both** from the draft, through a strict list of elements. It does not
  trust the browser. The plain text is good to read by itself: `*bold*`, `- ` for lists, `> ` for
  quotations, addresses of links behind the text.
- The HTML is simple: no classes, no `<style>`, only a few inline styles that mail programs know.
- Invitations stay plain text.
- Search, preview and notifications use the plain text.

## Security

- A draft is shown again in the page of Scrinium itself, not in a sandboxed frame. So it must
  never become HTML by way of a string: build it from the structure, node by node.
- The same for what is pasted and for quotations. Test with the attacks that the sanitizer is
  tested with.
- The CSP stays as it is.

## Out of scope

Images in the text, colours and fonts, tables, templates, HTML signatures, writing Markdown,
checking the spelling, following links to preview them.

## New dependencies allowed

None. See "The editor" for when to ask.

## Tests

- From structure to HTML and text and back, with a fuzz test: what is written comes back the
  same.
- Pasted text from Word, Google Docs, LibreOffice and web pages, with recorded samples.
- Quoting the messages in `testdata`. Our own messages are folded correctly when read.
- Old drafts, drafts opened in two windows, switching back and forth.
- Messages arrive with both parts through GreenMail and Dovecot.
- Manual test in the browser in English and German, also at phone width. Firefox, Safari, phone
  keyboards and how the mail looks in Gmail, Outlook and Apple Mail go under "Not verified",
  with a checklist for the user.
