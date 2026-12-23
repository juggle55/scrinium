# 09 · Sign in with Google

Connect a Google account without a password: OAuth 2.0 for the permission,
XOAUTH2 for IMAP and SMTP. Task 10 adds Microsoft with the same code, so keep
what is special about a provider in one place.

Read "Gmail and Outlook.com" and "Stored secrets" in `docs/architecture.md`
first.

## Configuration

- `SCRINIUM_PUBLIC_URL`: the address users open, such as
  `https://mail.example.org`. Must be HTTPS, or `http` for `localhost` and
  `127.0.0.1`.
- `SCRINIUM_GOOGLE_CLIENT_ID` and `SCRINIUM_GOOGLE_CLIENT_SECRET_FILE` (a file,
  like the secret key).
- With none of them, everything stays as it is. An incomplete or invalid
  combination stops the start with a clear message.

## Behaviour

- **Signing in:** "Sign in with Google" in the account form. The user enters the
  email address, agrees at Google and returns to the settings. The account is
  only saved after logging in to IMAP and SMTP has worked.
- **Fixed servers:** `imap.gmail.com:993` and `smtp.gmail.com:465`, both TLS.
  The user cannot change them for such an account. The user name is the address,
  and `saveSent` is off.
- **Existing accounts:** a Gmail account with an app password can switch to
  Google sign-in and back. Address and servers stay the same, so the cache is
  kept.
- **Wrong account:** if the user picks another address at Google, the login
  fails. Say which address was expected.
- **Missing permission:** Google lets users untick permissions. Check the
  `scope` of the answer, and that there is a refresh token.
- **Lost permission:** if Google answers `invalid_grant`, syncing stops and the
  account shows "Sign in again" with a button. Messages stay in the outbox and
  can be sent after that. All other failures (network, status 5xx) are retried
  like an unreachable server.
- **App passwords** keep working and stay the default without configuration.

## Protocol

- Authorization code flow with PKCE (`S256`, RFC 7636). Request
  `access_type=offline`, `prompt=consent` and `login_hint`.
- The only scope is `https://mail.google.com/`. The device flow does not allow
  it.
- Endpoints: `https://accounts.google.com/o/oauth2/v2/auth` and
  `https://oauth2.googleapis.com/token`.
- **XOAUTH2** is a small `sasl.Client` of our own. If the server refuses, it
  sends an error as a challenge. Treat that as a refused login and close the
  connection: go-imap cannot send the empty response that Google expects.
- If the server refuses an access token that should still be valid, get a new
  one once. If that is refused, too, treat it like a wrong password.

## Safety

- **`state`** is random, belongs to the session that started, works once and for
  ten minutes. It is kept in memory, with the PKCE verifier. The callback is a
  GET request that changes something, so this is its only CSRF protection.
- **The refresh token** is encrypted in `accounts.secret_enc`, bound to its row
  like a password. A password must never be used as a token or the other way
  round.
- **Access tokens** stay in memory and are renewed shortly before they expire,
  by one request per account at a time.
- **Tokens only go to the provider:** to its token endpoint and to the fixed
  mail servers, never without TLS.
- Never log or return codes, tokens, `state` or the client secret. The callback
  redirects to an address without any of them. Error texts from the provider
  are shortened and shown as text.

## API

- `GET /api/v1/oauth/providers`: the configured ones
- `POST /api/v1/oauth/google/start` with `{email, displayName, color}` or
  `{accountId}`: returns `{url}`, where the browser goes
- `GET /api/v1/oauth/callback`: for all providers, redirects to the settings
- `GET /api/v1/oauth/result`: how the last sign-in of this session ended, once
- Accounts get `authMethod` (`password` or `xoauth2`), `provider` and
  `needsSignIn`.

The column `auth_method` exists already. Add the provider in a new migration.

## Setup guide

Add `docs/oauth.md`, linked from the README, with these steps for Google:

- Create a project and an OAuth client of the type "Web application". The
  redirect address is `<public URL>/api/v1/oauth/callback`. It needs HTTPS and a
  public domain ending; `localhost` is the exception.
- Choose the audience: "Personal" for one's own account only, or "External" for
  several users. An external client must be "In production": in "Testing",
  access ends after 7 days. Google then warns about an unverified app and allows
  100 users.
- Google shows the client secret only once, and deletes clients that were not
  used for six months.
- Access also ends after a password change and after six months without use.

## Out of scope

Microsoft (task 10), other providers, logging in to Scrinium with Google, the
Gmail API, calendars and contacts, Workspace service accounts. Scrinium does
not revoke access when an account is deleted; tell the user where to do that.

## New dependencies allowed

None. The flow is two HTTP requests, and `golang.org/x/oauth2` would not cover
the parts that matter here.

## Tests

- A simulated provider and mail servers with XOAUTH2: signing in, switching from
  an app password and back, renewal, `invalid_grant`, status 500, a missing
  scope or refresh token, a denied permission, the wrong address. Endpoints and
  hosts are only replaceable in tests.
- `state`: missing, unknown, used twice, expired, from another session or user.
- Several connections at once lead to one renewal. Run with the race detector.
- Neither the log nor any answer of the API contains a token, code or secret.
- An open session cannot send a stored token to another server by editing the
  account.
- Manual test in the browser with the simulated provider.

Nobody but the user can test the real thing. End the summary with a checklist
for a real account: sign in, sync, send, search texts, wait more than an hour,
restart, remove the permission at Google, sign in again.
