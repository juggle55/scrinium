# Signing in without a password

Scrinium can ask your mail provider for permission instead of storing a
password. That needs an *OAuth client*, a registration of your Scrinium at the
provider. Everyone who runs Scrinium creates their own.

So far this works with Google. Personal Gmail accounts can use an app password
instead and need nothing of this.

## Before you start

- Scrinium needs an address that starts with `https://` and has a public domain
  ending, such as `https://mail.example.org`. It does not have to be reachable
  from the internet: only your browser goes there. The exception is
  `http://localhost:8080` on your own computer. IP addresses and names like
  `scrinium.lan` are not accepted by Google.
- Always open Scrinium at this address when you sign in.

## Google

1. Open the [Google Cloud console](https://console.cloud.google.com/), create a
   project, and set up the consent screen (Google Auth Platform).
2. Choose the **audience**:
   - **Personal** if only you use it, with the Google account that owns the
     project. There is no warning and no time limit. You cannot change this
     choice later.
   - **External** if several people use it. Then set the publishing status to
     **In production**. In *Testing*, access ends after 7 days. Google warns
     about an unverified app, which each user has to confirm, and allows 100
     users.
3. Create an **OAuth client** of the type **Web application**, with this
   authorized redirect URI (your own address in front):
   `https://mail.example.org/api/v1/oauth/callback`
4. Copy the client ID and the **client secret**. Google shows the secret only
   once.
5. Give both to Scrinium. With Podman:

   ```sh
   printf %s 'the client secret' | podman secret create scrinium-google -
   ```

   In `~/.config/containers/systemd/scrinium.container`:

   ```ini
   Secret=scrinium-google
   Environment=SCRINIUM_PUBLIC_URL=https://mail.example.org
   Environment=SCRINIUM_GOOGLE_CLIENT_ID=1234-abc.apps.googleusercontent.com
   Environment=SCRINIUM_GOOGLE_CLIENT_SECRET_FILE=/run/secrets/scrinium-google
   ```

   Then run `systemctl --user daemon-reload` and restart Scrinium. If a setting
   is missing or wrong, it does not start, and its log says why.
6. In the settings, add an account and choose Gmail, or edit an existing Gmail
   account. Both offer **Sign in with Google**. An account that already uses its
   full address as user name keeps its loaded mail.

### When access ends

Scrinium then shows **Sign in again** in the settings. Messages in the outbox
stay there; press "Retry" after signing in. Access ends when

- you change your Google password,
- Scrinium did not use the account for six months,
- you remove Scrinium from the
  [connected apps](https://myaccount.google.com/connections),
- the client is in *Testing* and 7 days are over.

Google also deletes clients that nobody used for six months, after a warning by
email.

Deleting an account in Scrinium removes the stored token, but the permission at
Google stays until you remove it on the page above.

### If signing in fails

| Message | What to do |
|---|---|
| `redirect_uri_mismatch` (at Google) | The redirect URI must match exactly. Changes can take a few hours |
| Google did not let Scrinium into ... | Choose the address you entered. For work or school accounts, IMAP may be switched off |
| Scrinium was not allowed to use your mail | Tick the permission for Gmail on Google's page |
| Google refused the request. It says: `invalid_client` | Check the client ID and the secret |

These rules are from Google's documentation of December 2026:
[audience](https://support.google.com/cloud/answer/15549945),
[clients](https://support.google.com/cloud/answer/15549257),
[tokens](https://developers.google.com/identity/protocols/oauth2).
