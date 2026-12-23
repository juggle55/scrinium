# 05 · Writing and sending

Write new messages, reply, reply all and forward, and send them over SMTP.
A message that fails to send is never lost.

## Behaviour

- **Compose:** plain text in M1 (rich text comes later). From = the
  account's address; the account is chosen automatically when replying (the
  account the original arrived in) and selectable for new messages.
- **Reply / reply all / forward:** correct `Subject` prefixes (`Re:`,
  `Fwd:`, not stacked), `In-Reply-To` and `References`, quoted original in
  plain text, forwarded attachments carried over.
- **Recipients:** autocomplete from addresses seen in cached envelopes
  (contacts from CardDAV come in M5).
- **Building the message** with `go-message/mail`: `Message-ID` on the
  account's domain, `Date`, UTF-8 everywhere, attachments as
  `multipart/mixed`. Uploads are limited in size (configurable, default
  25 MB total).
- **Sending** with `go-smtp`: implicit TLS on 465 or STARTTLS on 587 as
  configured, SASL PLAIN or LOGIN, certificate verification always on.
- **Outbox:** the built message goes into an `outbox` table **before** the
  first send attempt. On failure: retry with backoff, show the message and
  the error in an "Outbox" view, allow "retry now" and "discard". Remove it
  from the outbox only after the server accepted it.
- **Sent copy:** after a successful send, `APPEND` to the Sent folder with
  `\Seen`, unless the account setting says the provider saves sent mail
  itself (Gmail does: default off for Gmail presets).
- **Drafts:** autosave every few seconds to a `drafts` table locally; saving
  to the server's Drafts folder can come later.

## API

`POST /api/v1/messages/send`, `GET/POST/PUT/DELETE /api/v1/drafts`,
`GET /api/v1/outbox`, `POST /api/v1/outbox/{id}/retry`,
`DELETE /api/v1/outbox/{id}`, `POST /api/v1/uploads` for attachments.

## Out of scope

Rich text and Markdown, scheduled sending, aliases and identities, signatures,
PGP.

## Tests

- Unit tests for subject prefixes, reference headers, quoting and MIME
  structure (golden files).
- Integration tests with go-smtp's server in-process: success, temporary
  failure then success, permanent failure; the message must survive a
  restart while in the outbox.
- Manual test with GreenMail: send to `alice@example.test` and see it arrive
  in the unified inbox and in Sent.
