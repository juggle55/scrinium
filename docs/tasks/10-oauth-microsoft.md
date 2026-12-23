# 10 · Sign in with Microsoft

Connect Outlook.com and Microsoft 365 accounts with the sign-in from task 09.
Outlook.com requires OAuth for IMAP and SMTP, so these accounts could not be
used until now.

**Before starting,** the user should have an OAuth client: registering one needs
an Azure account with an active subscription. Without it the task can be built,
but not tried with a real account.

## Configuration

- `SCRINIUM_MICROSOFT_CLIENT_ID` and `SCRINIUM_MICROSOFT_CLIENT_SECRET_FILE`
- `SCRINIUM_MICROSOFT_TENANT`: `common` by default, for personal, work and
  school accounts. Others are `consumers`, `organizations` or the id of a
  directory.

## Behaviour

- **Signing in** works as with Google, with a "Sign in with Microsoft" button.
- **Fixed servers:** `outlook.office365.com:993` with TLS for IMAP. For SMTP,
  `smtp-mail.outlook.com:587` with STARTTLS is documented for Outlook.com. Check
  in the current documentation whether Microsoft 365 needs
  `smtp.office365.com:587`, and how to tell the two apart.
- **New refresh token:** Microsoft returns a new one with each renewal. Store it
  before using the access token, so that a restart cannot lose it. An older
  answer must never overwrite a newer token, or one from signing in again.
- **IMAP is off** by default in Outlook.com. If the login is refused right after
  signing in, say so: Settings, Mail, Forwarding and IMAP, "Let devices and apps
  use IMAP".
- **Work accounts:** a company can require its approval, or switch off IMAP or
  SMTP. Show what Microsoft says, and that the administrator has to change it.
- **Random refusals:** users report that Outlook.com sometimes answers "User is
  authenticated but not connected" to a valid token. Treat this as a temporary
  failure with the usual waiting times. It must not lead to "Sign in again".
- **Sent mail:** find out in the documentation whether the server stores sent
  messages by itself, and set `saveSent` accordingly. If it stays unclear, put
  it on the checklist for the real account.

## Protocol

- Endpoints: `https://login.microsoftonline.com/<tenant>/oauth2/v2.0/authorize`
  and `.../token`.
- Scopes, all in one request:
  `https://outlook.office.com/IMAP.AccessAsUser.All`,
  `https://outlook.office.com/SMTP.Send` and `offline_access`. Not
  `outlook.office365.com`, which is reported to fail for personal accounts.
- PKCE as in task 09. The answer names the granted scopes; compare them without
  regard to upper and lower case.

## API and frontend

`POST /api/v1/oauth/microsoft/start`, otherwise nothing new. If the address ends
in `outlook.com`, `hotmail.com`, `live.com` or `msn.com` and Microsoft is not
configured, the account form explains why a password will not work.

## Setup guide

Extend `docs/oauth.md`:

- What registering needs, and that some users report trouble doing so with a
  personal Outlook.com account.
- Which account types to choose, and which tenant setting belongs to each.
- The redirect address, as for Google. Plain HTTP only works with `localhost`;
  the port does not matter there.
- The client secret expires. Say how to replace it, and show the user a clear
  message when Microsoft answers `invalid_client`.
- Refresh tokens last 90 days, and each use brings a new one.

## Out of scope

Microsoft Graph, calendars and contacts, shared mailboxes, app-only access, the
device code flow, certificates instead of a client secret.

## New dependencies allowed

None.

## Tests

- The tests of task 09 also run with the settings for Microsoft.
- The new refresh token is stored: across a restart, with several renewals at
  once, and while the user signs in again. Failing to store it is reported.
- "User is authenticated but not connected" is retried, a real refusal stops.
- IMAP switched off, approval required, expired client secret: each has its own
  message.
- Manual test in the browser with the simulated provider.

End the summary with the checklist of task 09 for a real Outlook.com account,
and one for Microsoft 365, as far as the user has them.

## After this task

M3 is complete. Update the roadmap in the README and add `v0.3.0` to
`CHANGELOG.md`. The user merges and tags the release.
