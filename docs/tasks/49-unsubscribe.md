# 49 · Unsubscribing from newsletters

A button that ends a newsletter, where the message says how.

Read "Security" in `docs/architecture.md` first, above all "Images in mail" and "Trusted senders",
then `internal/mail/mime/authres.go`, `internal/publicnet` and `internal/mail/images`.

## Facts

- `List-Unsubscribe` (RFC 2369) has one or more addresses in angle brackets: `https:`, `http:` or
  `mailto:`.
- `List-Unsubscribe-Post: List-Unsubscribe=One-Click` (RFC 8058) allows a `POST` to the `https`
  address, without anyone looking at a page. Large senders have to offer it, because Gmail and
  Yahoo want it. **Read the RFC before you begin:** what the request must contain and what it must
  not, and what it says about signatures.
- Without that second header, the address is a page for people. Calling it by a program can do
  anything or nothing.
- `Message.CheckSender` says whether a message is really from its sender, by the server that the
  user has confirmed.
- `publicnet.Transport` only connects to public addresses, also after redirects and whatever the
  DNS says.
- `mime.Parse` keeps only a few headers. These two and `List-Id` are new ones.

## What the user sees

- **"Unsubscribe"** next to the sender, only if there is a way that works. In a conversation, for
  each message.
- **It always asks first,** and says what will happen:
  - *One click:* Scrinium tells `example.org` that you want no more of this. The host is shown as
    it is, and in its ASCII form if it has other letters.
  - *By mail:* a message to this address, from the address the newsletter was sent to. It opens as
    a draft, with the subject and text of the link, and the user sends it.
  - *A page:* opens in a new tab, with the host shown before. Scrinium calls nothing.
- If there are several ways, one click comes first, then mail, then the page.
- Afterwards the message says when that was. Senders have up to two days, so a newsletter that
  still comes does not mean that it failed.
- If the server answers with an error, the user reads that, and gets the next way.

## When not

- **Never by itself,** never for several messages at once, and never for a message in the junk
  folder: an answer tells spammers that somebody reads there. There, the button is missing.
- **One click only if the sender is real** (`CheckSender`) and the RFC's conditions for the
  signature are met. Otherwise only the page or the mail is offered, with a sentence why.
- Not in mail that others share: the owner's subscriptions are theirs. The server refuses it.
- In a read-only account it works, because nothing changes on the mail server. The mail is written
  from another address, as answers are.

## The request

- `POST` from the server, only `https`, only public addresses, 10 seconds, at most a few KB of the
  answer are read, and none of it is shown or stored.
- **No redirects:** the RFC does not want them, and they could lead anywhere.
- No cookies, no `Referer`, no name of the user, and a `User-Agent` that says only "Scrinium". The
  address comes from the stored message on the server, never from the browser: the route takes the
  id of the message.
- A limit per user, so that nobody uses Scrinium to send requests to strangers.
- The address can contain who the user is. It is never in the log; the host may be.

## Storing

- A table for what was unsubscribed: user, `List-Id` or the sender's address, when, and how. It
  goes with the user. Nothing else of the message.

## Out of scope

A list of all newsletters, unsubscribing from many at once, blocking senders, guessing links in
the text of a message, rules.

## New dependencies allowed

None.

## Tests

- Headers as they come: folded, several addresses, comments, spaces inside, `http` only, broken,
  very long, twice, other letters in the host.
- The request against a server of the test: method, body, headers, no redirect followed, no
  private address, a slow and a very long answer.
- A message whose sender is not real, unclear or unchecked offers no one click. One in the junk
  folder offers nothing.
- The route with the id of someone else's message, with a shared one, and more often than the
  limit.
- Nothing in the log contains the address.
- The draft has the right sender, subject and text, also with odd values in the `mailto:` link.
- Manual test in English and German, also at phone width. Real newsletters go under "Not
  verified", with a checklist.
