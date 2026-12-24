# 21 · Reading comfortably

Small things that matter every day: folded quotations, images from people one
trusts, the original of a message, and printing. Independent of tasks 18 to 20.

Read "Mail: data model and sync" and "Security" in `docs/architecture.md` first.

## Folding quotations

- What was quoted from earlier messages is folded behind a button "Show earlier
  messages". The state is not stored.
- **Plain text:** lines that begin with `>` at the end of the message, with the line
  before that introduces them ("On … wrote:", "Am … schrieb …:"). Quotations with
  answers between them stay open.
- **HTML:** `blockquote` at the end, and the markers of Gmail (`gmail_quote`), Outlook
  (`divRplyFwdMsg`, `appendonsend`), Apple Mail and Thunderbird. Find them on the
  server, before sanitizing removes the class names, and mark the place with an
  attribute of our own that messages cannot set.
- If nothing but a quotation would be left, or it is a forwarded message, fold
  nothing. When in doubt, fold nothing: hiding something important is worse than
  showing too much.
- Folding works without scripts in the frame, for example with `details`.
- Replies still quote the whole message.

## Images from trusted senders

- Next to "Load them": "Always for this sender". The settings list these senders and
  let the user remove them.
- **Only if the sender is real:** anyone can use any address. The choice applies only
  to a message whose `Authentication-Results` header says that DMARC has passed, or
  DKIM for the domain of the sender. The header counts only if the user's own mail
  server has written it: the topmost one, whose name belongs to the account's
  provider. Everything else asks as before, and says why.
- If a server writes no such header, the choice is not offered. Find out what common
  servers write, and show in the settings of an account whether it works there.
- Contacts are not trusted by themselves.
- Loading works as today: through Scrinium, never from the browser. Whoever sends
  images still learns that the message was opened, and the button says so.

## The original

- "Show original" opens the source as plain text in a new tab, with `text/plain`,
  `nosniff` and the policy for attachments. "Download" saves it as `.eml`.
- Loaded from the mail server for this, up to the usual limit, and not stored.
- A summary above it shows sender, `Return-Path`, date, and what the server says about
  SPF, DKIM and DMARC.

## Printing

- Prints the open message: subject, people, date, text and the names of the
  attachments. No sidebar, no list, no buttons; dark mode prints dark on white.
- The text is in a frame without scripts, which browsers print only in part. Print a
  page of its own with the same sanitized HTML and the same policy.
- Images only if they are loaded in the message. Folded quotations stay folded.
- The browser's own print command (`Ctrl+P`) gives the same result, if possible.

## API

- `GET /api/v1/messages/{id}/source`, with `?download=1` for the file.
- `GET`, `POST` and `DELETE /api/v1/image-senders`. The address is in the body, never in
  the path.

## Out of scope

Conversations, translating, reading aloud, trusting whole domains, checking DKIM
ourselves, warnings about phishing, exporting several messages.

## New dependencies allowed

None.

## Tests

- Folding with messages of the programs above, German and English: answers above,
  below and between, forwarded, only a quotation, nested ten times, and broken HTML.
- No message can set the marker itself or hide text with it.
- `Authentication-Results`: passed, failed, missing, several, written by the sender
  itself, with comments, folded lines, and another server's name.
- The source of a message with HTML and scripts is shown as text. Users cannot open
  messages of others.
- Existing tests for sanitizing pass unchanged.
- Manual test in the browser in English and German: printing in Firefox, Chrome and
  Safari as far as available, the rest goes under "Not verified".

## After this task

If tasks 18 to 20 are done, too, M6 is complete. Update the roadmap and status in the README, and add `v0.6.0` to
`CHANGELOG.md`. The user merges and tags the release.
