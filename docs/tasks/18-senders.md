# 18 · Sender addresses and signatures

An account can send from several addresses, each with a name and a signature.
Until now there is one address per account, and mail goes out without a name.

Read "Writing and sending" in `docs/architecture.md` first.

## Sender addresses

- **Each account has a list:** address, name, signature. The account's own
  address is always the first one and cannot be removed. One of the list is the
  default for new messages.
- A migration creates the first entry of every account, without a name. The
  settings ask for the name once, because mail without one looks strange to
  others.
- **Replies come from the address the message was sent to.** Look for it in
  `To` and `Cc`, then in `Delivered-To` and `X-Original-To`, among the addresses
  of the account the message is in. If none is found, use the default one.
  - `me+shop@example.org` belongs to `me@example.org` if that is in the list.
  - A reply to one's own message uses the address it was sent from.
- **Reply to all** leaves out every address of every account of the user, not
  only the main ones.
- **Choosing:** the field "From" lists all addresses of all enabled accounts. If
  only one exists, it is shown as text.
- A draft remembers its address. If that was removed meanwhile, sending asks for
  another one instead of choosing silently.
- The address is also the envelope sender, and its domain is the one in the
  `Message-ID`.

## What providers do

Scrinium cannot know which addresses a server accepts. The settings say so next
to the list, for the providers it knows:

- **Gmail** only sends from addresses that are set up there under "Send mail as".
  For any other, it is reported to replace the sender with the account's own
  address, without an error.
- **Microsoft** refuses unknown senders ("Client does not have permissions to send
  as this sender"). The message stays in the outbox with an explanation of our
  own and can be edited. Sending from aliases is generally available in
  Exchange Online since October 2026 if an administrator allows it, but Microsoft
  only names Outlook apps and says nothing about SMTP.

Check both statements again before writing the texts, and put what could not be
checked under "Not verified".

## Signatures

- Plain text, several lines, per address. No HTML and no images.
- A new message starts with an empty line and the signature, after a line with
  `-- ` (with the space). In replies and forwards it stands above the quoted
  text, below the place to write.
- Changing "From" replaces the signature, unless the user has edited it.
- A draft that only has a signature counts as untouched.
- The signature is part of the draft's text from then on: the server adds nothing
  when sending, so the user sees what goes out.
- Quoting a message leaves out its signature.

## API

- The list is part of each account in `GET /api/v1/accounts`.
- `POST /api/v1/accounts/{id}/senders`, `PATCH` and `DELETE
  /api/v1/accounts/{id}/senders/{sender}`.
- Drafts get a `senderId` next to `accountId`.

## Out of scope

HTML mail, a `Reply-To` of one's own, a sender address with its own SMTP server,
reading the list from Gmail or Microsoft, checking that an address belongs to the
user, S/MIME and PGP.

## New dependencies allowed

None.

## Tests

- The migration: accounts, drafts and messages in the outbox from before.
- Which address a reply gets: `To`, `Cc`, `Delivered-To`, plus addresses, upper
  case, several matches, none, one's own message, a message to a mailing list.
- Names with umlauts, quotation marks, commas and line breaks: the header is right
  and nothing can add another one.
- Signatures: replacing, an edited one, none, replies, forwards, and quoting
  without the other's signature.
- A server that refuses the sender. The message can be edited and sent again.
- Users cannot use or see the addresses of others.
- Manual test in the browser in English and German, also at phone width.
