# Security

- **Login:** the first user is created in the browser with a code from the log, or on the command
  line (`scrinium user add`), and the others there or by
  [administrators](users.md#users-and-administrators-m10-m11) in the settings. They log in
  with a password (Argon2id, RFC 9106's second recommended option), and a [code from an app](#the-second-factor) if they want,
  or with a [passkey](#passkeys-and-logins-m9). A reverse proxy's forward-auth header may come later.
- **Sessions:** a random token in an `HttpOnly`, `Secure`, `SameSite=Lax`
  cookie whose name starts with `__Host-`, so no other subdomain can set it;
  the database holds only its SHA-256 hash. They end after 30 days without use,
  on logout, when the user ends them from another browser, when the user is locked, and when the
  password changes. The one with which users change it themselves goes on.
- **Every `/api/` route except login and invitations needs a session.** The table of routes says
  for each who may call it, and nothing else registers routes. A test has the
  short list of those that anyone may call, so a new one there has to be meant.
- **Everything under `/api/v1/admin/` needs an administrator.** The path decides, not the table, so
  a new route there is protected even if its entry is wrong. The answer for others is a 403
  with the code `onlyAdministrators`; the code `confirmFirst` means something else, see below.
- **Every id from the browser is checked by `internal/access`** before a handler
  does anything with it. It names the owner, for whom the rest is done. What is
  not allowed gets the same answer as an id that never existed. That is 404,
  except where a missing thing has always meant something else: changing an event
  or a contact answers 409 "deleted meanwhile", so that it can be created again,
  turning off what is gone succeeds, and an import that has ended is a 400. The
  route test (`internal/server/routes_test.go`) calls every route of the table
  as a second user, compares the answers and the whole database, and checks that
  every handler asks. Then it does the same with an administrator. The routes under
  `/api/v1/admin/` do not ask: their ids are those of users, not of what users have.
- **CSRF:** requests other than GET and HEAD need an `Origin` (or `Referer`)
  that matches `Host`. Reverse proxies must pass `Host` through. GET requests
  change nothing, because a link on any website can send one: opening a message
  and marking it as read are two requests.
- **Login limiter:** in memory, per user name and per client address (IPv6 per
  /64). After five failures the wait doubles from one second, up to one minute
  per user name, so nobody can lock a user out for long, and up to 15 minutes
  per address. `X-Forwarded-For` counts only from `SCRINIUM_TRUSTED_PROXIES`.
  At most two passwords are checked at once, because each needs 64 MiB. The
  list of failures is limited. Refused attempts do not count, and the longest
  blocks are the last to be dropped, so nobody can push out their own. Wrong
  links of invitations count for the address.
- **Slow clients:** a request without a session has 30 seconds to arrive. With a
  session, 30 seconds without any data end it, so slow uploads work. Unused
  connections close after 3 minutes.
- **Files:** only the owner can read the database. Scrinium warns if others can
  read the secret key, except below `/run`, where containers get their secrets.
- **Other servers may send nonsense.** Lists of message numbers are checked
  before they are expanded, and a panic while talking to a server only ends
  that session, action or attempt (`internal/contain`), not Scrinium.
- **Stored secrets** (the passwords and OAuth refresh tokens of accounts, all in `logins`)
  are encrypted with AES-256-GCM. The key is *not* in
  the database: `SCRINIUM_SECRET_KEY_FILE` (a secret of Podman, or a file secret of Compose in a folder that only its owner can open). Each value starts
  with a version and a key id, so keys can be rotated later, and is bound to
  its row, so it cannot be copied to another account. Without a key Scrinium
  runs, but stores and reads no passwords. Cypht's idea of deriving the key
  from the user's password is an option to revisit.
- **A stored password only goes to the server it was entered for.** Changing
  host, port, encryption or user name requires entering it again, so an open
  session is not enough to send it elsewhere. `logins.hosts` has the places. A
  calendar server that points to another host gets nothing sent there until the
  user has allowed that host, see [accounts](accounts.md#where-a-password-goes).
- **Mail server connections** always verify certificates, and STARTTLS never
  falls back to plain text. "No encryption" has to be chosen explicitly.
  Logged-in users can make Scrinium connect to any host and port, also in the
  internal network: they are trusted, and home servers live there. The same holds
  for calendar and contacts servers.
- **HTML mail** passes three barriers, each of which should be enough:
  - The server keeps only listed elements, attributes and CSS properties.
    `<style>` blocks are dropped, so some newsletters look plainer.
  - The browser shows the result in an `<iframe sandbox>` without scripts and
    without an origin, so it can reach neither the app nor the API.
  - The frame's own CSP allows nothing but inline styles and `data:` images.
  - In a conversation, the frame has the origin of Scrinium, because its height has to be
    measured (`MessageFrame.tsx`). It still allows no scripts, no forms and no top-level
    navigation. If the server, the sandbox and the policy all failed, only the missing origin
    would have helped. Single messages do not need this and have none.
- **Images in mail:** browsers do not let a frame without an origin load
  anything from Scrinium, so the app around it fetches them and inserts them as
  `data:` URLs. Remote images are blocked until the user asks for them. The
  server then loads them, never the browser: only addresses that occur in that
  message, only public IP addresses (checked when connecting, so DNS and
  redirects cannot get around it), at most 10 MB, and only PNG, JPEG, GIF and
  WebP, judged by the data. The sender still learns that someone loaded them.
- **Trusted senders** (M6): images of chosen addresses are loaded without asking, but only if
  the message is really from them. That takes the header `Authentication-Results` (RFC 8601),
  which anyone can write into a message:
  - It counts only if it is the topmost one and has the name of the user's mail server.
    The user has to confirm that name. Scrinium finds it in the newest messages: nearly all
    of them must have it on top, from several domains. Only a name that was found can be
    confirmed. Another mailbox starts without one.
  - Microsoft may leave out the name. A header without one counts only for its accounts.
  - DMARC has to pass for the domain in `From`, or a DKIM signature of that domain or one
    above it, but not of a public suffix such as `co.uk`. More than one sender never counts.
  - What is not clearly right, such as an open comment, counts as nothing.
- **Earlier messages** are found before the sanitizer removes what identifies them, and
  marked with a random text that goes through it like any other. Only afterwards does it
  become `<details>` with an attribute that the sanitizer lets no message have. Folding
  works without scripts. When in doubt, nothing is folded (`mime/quotation.go`).
- **Printing** uses a frame of its own with the same HTML and policy. It has the origin of
  Scrinium, because otherwise the page could not call `print`, but still allows no scripts.
- **The original** is sent as `text/plain` with `nosniff` and the policy for attachments.
- **Attachments** are always offered for saving, as `application/octet-stream`.
  Only the four image types above may be displayed. What the message claims is
  shown as text and never used.
- The app sets a strict CSP, `nosniff`, `no-referrer` and `frame-ancestors
  'none'` on every response.

## Unsubscribing from newsletters (M13)

`internal/mail/mime/unsubscribe.go` reads the headers, `internal/mail/unsubscribe` makes the request, and
`internal/server/unsubscribe.go` decides what is offered.

- **Three ways,** from `List-Unsubscribe` (RFC 2369): one click, a mail, or a page. Nothing happens before the user has read
  what will, and to which host.
- **One click** (RFC 8058) is a `POST` from the server. It is only offered if the sender is real (`CheckSender`), if both headers are there
  exactly once with one `https` address, and if a valid DKIM signature covers both. The mail server only says which domains have
  signed, not what. So Scrinium reads that from the signatures: if a domain has several, all of them have to cover both headers,
  because nobody knows which one is the valid one.
- **The request** is `multipart/form-data` with the one field of the RFC, without cookies, only to public addresses, 10 seconds, and
  without following redirects. The address is taken from the message, never from the browser. It often contains who the user is, so it is
  in no log and no error; the host is. A user can make 20 requests in an hour, which is counted in memory.
- **A mail** opens as a draft in plain text without a signature, because a program reads it. Only the first recipient, the subject and the text of
  the `mailto:` link count.
- **A page** opens in a tab of its own. Scrinium calls nothing.
- **`unsubscribed`** has when and how, by the `List-Id` or else the address of the sender. A mail counts once it was sent:
  the draft knows its list (`drafts.unsubscribes`). For a page, it only says that it was opened, and that never replaces one of the others.
- **Not offered** in the junk folder, where an answer would tell that somebody reads there, nor for mail that others share. The server
  refuses both.

## The second factor

`internal/auth/factor.go` has the rules, and `totp.go` the codes.

- **Codes** are those of RFC 6238: SHA-1, six digits, 30 seconds, because apps ignore other values. The one before and the one after the current
  one count, too. `second_factors.last_step` makes each work once, also for turning it on.
- **After the password** there is no session, only a ticket in memory (`tickets.go`) that lasts five minutes. It belongs to the hash of the
  password, so a new password ends it. `start` in `sessions.go`, the only place that makes sessions, refuses a password without a code. So the link
  of an invitation does not get around it either.
- **What the first answer says:** whoever gets a ticket learns that the password is right. That a user is locked, they learn only after the code.
- **The limit** for codes is per user: after five wrong ones the wait doubles, up to 15 minutes, and they are forgotten only after a day. That is
  about 110 tries in a day, a chance of 1 in 3,000. The fifth one is announced on the user's devices.
- **Recovery codes** have 80 random bits, so the database has only their SHA-256, and they are deleted when used. They count only for the
  address: whoever knows the password can use up the limit for codes, but not lock the user out.
- **Confirming** takes the password and a code, or a passkey. Changing the password asks only for the old one, and so does not count as a
  confirmation if there is a second factor. Otherwise an open session and the password would be enough to add a passkey.
- **The key** is sealed with the secret key and bound to its user. Turning it on needs a confirmation, then the first code within 30 minutes, from
  the same login. Before that, nothing is stored.
- **A restored backup** has no recovery codes: which of them were used since, nobody knows.
- **The QR code** is made in the browser (`web/src/qr.ts`), dark on light in every theme.

## Passkeys and logins (M9)

- **Checked with the standard library** (`internal/webauthn`), after sections 7.1 and 7.2 of
  *Web Authentication Level 3*. No attestation is asked for, and the browser hands out the key as
  DER, so no CBOR has to be read. ES256, Ed25519 and RS256. Type, challenge, origin, domain, the
  flags for presence and verification, algorithm and signature all have to fit. The answer never
  says what did not; the log does, without ids, handles or challenges.
- **The domain** (RP ID) is the host of `SCRINIUM_PUBLIC_URL`, otherwise that of the page. It is
  stored with each passkey, because with another domain it is lost. With an IP address or without
  https there are none, and the settings say why.
- **Challenges** are in memory for five minutes, work once, and are for one purpose: logging in,
  adding or confirming, the last two for one user. An address or a user can have 100. After that
  their own oldest one goes, so a single address cannot push out those of others.
- **Whose passkey it is** says a random handle (`users.passkey_handle`), so nobody enters a name. A
  passkey that is known already is refused when adding: otherwise someone could take over one
  of another user, who would then log in to their account.
- **The counter** going backwards can mean that there is a copy. The user gets in, because the key
  is proven, but is told so now and in the settings. The highest number is kept, so a copy that
  lags behind is noticed each time.
- **The limiter** counts failures by address only. With the name, strangers could lock people out.
- **Adding and deleting needs a confirmation** (`sessions.confirmed_at`): the password (with a code, if there is a [second factor](#the-second-factor)) or a passkey,
  a login with a passkey, or a password that was chosen just now, in the last five minutes. So does
  what administrators do to let someone else in. An open window is not enough. Guessing the
  password there is limited like at the login.
- **The password stays,** also for getting back in after losing a device. Passkeys survive a new
  password.
- **Logging in** offers a button and suggestions in the field for the name (conditional mediation).
  The page renews the challenge of the suggestions every four minutes.
- **Ending a login** deletes the session and with it its notifications, and tells the hub, which
  sends `session.ended` to the open pages of this session and closes their streams. The pages
  forget what they have loaded. The command line is another process, so pages notice within
  25 seconds what it does.
- **New browsers:** a cookie of its own (`scrinium_browser`, 400 days) outlives the session and gives
  access to nothing. Only tokens that Scrinium has given out to this user count (table
  `browsers`), so nobody can pass for a known browser. A login without one is announced on
  the user's devices with notifications. No IP addresses are stored: behind a proxy or a mobile
  network they say little.
