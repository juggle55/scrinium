# Gmail and Outlook.com (M3): mail only

- Personal Gmail works from M1 with an **app password** over IMAP/SMTP.
- Outlook.com requires **OAuth2**, and Google Workspace accounts often have no
  app passwords. Scrinium uses IMAP/SMTP with **XOAUTH2**, not the Gmail or
  Graph APIs, so there is one mail code path.
- Each self-hoster registers their own OAuth client, set with environment
  variables. The sign-in is a redirect in the browser (authorization code with
  PKCE), because Google's device flow does not allow the scope for mail. Microsoft can also do it with a code, see below.
- **Google:** a client with the audience "Personal" only works for the account
  of its owner, without a warning or a time limit. For several users it has to
  be "External" and *In production*: in *Testing*, refresh tokens expire after 7
  days. Google shows an "unverified app" warning and allows 100 users.
- **Microsoft:** registering a client needs an Azure account with an active
  subscription. Refresh tokens last 90 days and are replaced with each use. The
  new one is stored before the access token is used, and only if the old one is
  still there, so it never overwrites one from signing in again.
- **Two SMTP servers at Microsoft:** Outlook.com and Microsoft 365 share the IMAP
  server, but not the one for sending. The ID token (scope `openid`) names the
  directory, which is always the same for personal accounts. Nothing else is
  taken from it.
- **"User is authenticated but not connected"** is what Outlook.com sometimes
  answers to a valid token. `connect` tries up to four more times, a second
  apart. After that it is a passing failure, never a reason to sign in again, and
  it does not keep an account from being added.
- **One place for logging in:** `internal/mail/connect` takes a password or a
  function that returns access tokens, so syncing, opening, searching and
  sending all work with both. If a server refuses a token, it asks for another
  one once.
- **Tokens:** the refresh token is stored like a password, but encrypted for
  another purpose, so neither can be used as the other. Access tokens stay in
  memory in `internal/accounts` and are renewed two minutes before they expire,
  by one request per account at a time.
- **When the permission ends** (`invalid_grant`), the refresh token is deleted,
  unless there is a newer one. So "Sign in again" survives a restart. All other
  failures keep it and are retried.
- **A refused login ends at the challenge.** With XOAUTH2 the server explains the
  refusal in a challenge and waits for an empty response. go-imap would send `=`,
  so Scrinium closes the connection instead of waiting for the final "no".
- **Signing in:** the state belongs to a session, works once and lives for ten
  minutes in memory. The callback checks the session itself, because it has to
  redirect to the login rather than answer with JSON. It stores an account only
  after logging in to both servers, and always redirects, so the code does not
  stay in the address bar. The result is kept in memory and
  `GET /api/v1/oauth/result` tells it once.
- **Signing in with a code** (RFC 8628, `oauth/code.go`), at Microsoft without a client secret: it needs no address to come back to.
  `POST /api/v1/oauth/{provider}/start` returns a code instead of an address, and the page that shows it asks
  `POST /api/v1/oauth/code` every two seconds. Nothing runs in the background: Scrinium only asks Microsoft when the page asks, and not more often than
  Microsoft wants, so closing the page gives up. A session has one code at a time. The tokens come only once, so what
  follows goes on even if the browser gives up, and the next question gets the result. The checks before storing an account are the same.
- **The servers are fixed** for such accounts, so an open session cannot send a
  token elsewhere.
- `internal/oauth/oauthtest` simulates Google and Microsoft with mail
  servers. The tests of the sign-in run for both, and for Microsoft with a code.
- **Out of scope:** calendars and contacts stored at Google or Microsoft.
  Google's CalDAV API requires OAuth, and Microsoft offers calendars only
  through the Graph API, not CalDAV.
