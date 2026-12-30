# Signing in without a password

Scrinium can ask your mail provider for permission instead of storing a
password. That needs an *OAuth client*, a registration of your Scrinium at the
provider. Everyone who runs Scrinium creates their own.

This works with [Google](#google) and [Microsoft](#microsoft); you can set up one
or both. Personal Gmail accounts can use an app password instead and need nothing
of this. Outlook.com and Microsoft 365 accept no passwords.

## Before you start

This is for Google, and for Microsoft [with a client secret](#work-accounts-with-a-client-secret). Signing in to Microsoft
with a code needs none of it.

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
5. Give both to Scrinium. With Docker, next to `compose.yaml`:

   ```sh
   printf %s 'the client secret' > secrets/google.secret && chmod 644 secrets/google.secret
   ```

   In a new file `compose.oauth.yaml`:

   ```yaml
   services:
     scrinium:
       secrets: [scrinium-google]
   secrets:
     scrinium-google:
       file: ./secrets/google.secret
   ```

   In `.env`, with the other files that you use:

   ```ini
   COMPOSE_FILE=compose.yaml:compose.oauth.yaml
   SCRINIUM_PUBLIC_URL=https://mail.example.org
   SCRINIUM_GOOGLE_CLIENT_ID=1234-abc.apps.googleusercontent.com
   SCRINIUM_GOOGLE_CLIENT_SECRET_FILE=/run/secrets/scrinium-google
   ```

   Then run `docker compose up -d`. With Podman:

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
6. In the settings, under **Accounts**, add an account and choose Gmail, or edit an
   existing Gmail account. Both offer **Sign in with Google**. An account that already uses its
   full address as user name keeps its loaded mail.

### When access ends

Scrinium then shows **Sign in again** in the settings, under **Accounts**. Messages in the outbox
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
| Google does not accept Scrinium's client ID or secret | Check both |

These rules are from Google's documentation of December 2026:
[audience](https://support.google.com/cloud/answer/15549945),
[clients](https://support.google.com/cloud/answer/15549257),
[tokens](https://developers.google.com/identity/protocols/oauth2).

## Microsoft

This covers Outlook.com (also Hotmail, Live and MSN) and Microsoft 365. There are two ways:

| | With a code | With a client secret |
|---|---|---|
| Good for | personal accounts | work and school accounts |
| Signing in | Scrinium shows a code, which you enter on Microsoft's page | Microsoft's page leads back to Scrinium |
| Address of Scrinium | any, also `http://192.168.1.5:8080` | `https://`, or `localhost` |
| Client secret | none | a new one every 24 months at most |

Microsoft [advises companies](https://learn.microsoft.com/en-us/entra/identity/conditional-access/policy-block-authentication-flows) to block signing in with a code. That is why work accounts are better off with a secret.

**Both need an Azure account** with an active subscription. Microsoft wants a phone number and a credit or debit card for it, and says that signing up costs
nothing. With a personal account that has none, the admin center says that the account "does not exist in tenant 'Microsoft Services'": create a
[free Azure account](https://azure.microsoft.com/free/) first, in a private window of the browser.

### Personal accounts, with a code

1. Open the [Microsoft Entra admin center](https://entra.microsoft.com/) and go to
   **Entra ID > App registrations > New registration**. As the supported account types, choose **Personal accounts only**.
2. Under **Authentication**, turn on **Allow public client flows**. You need neither a redirect URI nor a secret.
3. Give the application (client) ID to Scrinium. With Docker, in `.env` next to `compose.yaml`:

   ```ini
   SCRINIUM_MICROSOFT_CLIENT_ID=11111111-2222-3333-4444-555555555555
   SCRINIUM_MICROSOFT_TENANT=consumers
   ```

   Then run `docker compose up -d`. With Podman, in `~/.config/containers/systemd/scrinium.container`:

   ```ini
   Environment=SCRINIUM_MICROSOFT_CLIENT_ID=11111111-2222-3333-4444-555555555555
   Environment=SCRINIUM_MICROSOFT_TENANT=consumers
   ```

   Then run `systemctl --user daemon-reload` and restart Scrinium.
4. In Outlook.com, switch on IMAP: **Settings > Mail > Forwarding and IMAP**,
   "Let devices and apps use IMAP".
5. In Scrinium's settings, under **Accounts**, add an account and choose Outlook.com / Microsoft 365. Scrinium shows a code. Open Microsoft's
   page from there, enter the code, and sign in. Keep Scrinium open meanwhile: it adds the account by itself.

**Only enter a code that you see in your own Scrinium.** Someone who sends you a code wants access to your mail.

### Work accounts, with a client secret

1. In the [Microsoft Entra admin center](https://entra.microsoft.com/), go to
   **Entra ID > App registrations > New registration**.
2. Choose the **supported account types**. Scrinium has to know your choice:

   | Account types | `SCRINIUM_MICROSOFT_TENANT` |
   |---|---|
   | Any Entra ID Tenant + Personal Microsoft accounts | `common` (the default) |
   | Personal accounts only | `consumers` |
   | Multiple Entra ID tenants | `organizations` |
   | Single tenant only | the directory (tenant) ID from the overview page |

3. Under **Authentication**, add a redirect URI for the platform **Web** (your
   own address in front): `https://mail.example.org/api/v1/oauth/callback`.
   Plain HTTP only works with `localhost`, where the port does not matter.
4. Under **Certificates & secrets**, create a **client secret** and copy its
   *Value*, which is shown only once. Note when it expires: after 24 months at
   most.
5. Give the application (client) ID and the secret to Scrinium. With Docker, next to `compose.yaml`:

   ```sh
   printf %s 'the client secret' > secrets/microsoft.secret && chmod 644 secrets/microsoft.secret
   ```

   In a new file `compose.oauth.yaml`:

   ```yaml
   services:
     scrinium:
       secrets: [scrinium-microsoft]
   secrets:
     scrinium-microsoft:
       file: ./secrets/microsoft.secret
   ```

   In `.env`, with the other files that you use:

   ```ini
   COMPOSE_FILE=compose.yaml:compose.oauth.yaml
   SCRINIUM_PUBLIC_URL=https://mail.example.org
   SCRINIUM_MICROSOFT_CLIENT_ID=11111111-2222-3333-4444-555555555555
   SCRINIUM_MICROSOFT_CLIENT_SECRET_FILE=/run/secrets/scrinium-microsoft
   ```

   Then run `docker compose up -d`. With Podman:

   ```sh
   printf %s 'the client secret' | podman secret create scrinium-microsoft -
   ```

   In `~/.config/containers/systemd/scrinium.container`:

   ```ini
   Secret=scrinium-microsoft
   Environment=SCRINIUM_PUBLIC_URL=https://mail.example.org
   Environment=SCRINIUM_MICROSOFT_CLIENT_ID=11111111-2222-3333-4444-555555555555
   Environment=SCRINIUM_MICROSOFT_CLIENT_SECRET_FILE=/run/secrets/scrinium-microsoft
   Environment=SCRINIUM_MICROSOFT_TENANT=common
   ```

   Then run `systemctl --user daemon-reload` and restart Scrinium.
6. In Outlook.com, switch on IMAP: **Settings > Mail > Forwarding and IMAP**,
   "Let devices and apps use IMAP".
7. In Scrinium's settings, under **Accounts**, add an account and choose Outlook.com / Microsoft 365.

With a work or school account, the administrator may have to approve Scrinium,
and to allow IMAP and "Authenticated SMTP" for the mailbox.

### When the client secret expires

Scrinium then says so for every Microsoft account. Nobody has to sign in again,
unless it takes longer than 90 days. Create a new secret as in step 4. With Docker, write it into `secrets/microsoft.secret` as in step 5, and run
`docker compose restart scrinium`. With Podman:

```sh
podman secret rm scrinium-microsoft
printf %s 'the new client secret' | podman secret create scrinium-microsoft -
systemctl --user restart scrinium
```

### When access to an account ends

Microsoft's permission lasts 90 days, and Scrinium gets a new one with each use.
So it ends if an account is paused, or Scrinium is not running, for 90 days. You
can end it yourself in the
[apps with access](https://account.microsoft.com/privacy/app-access) of a personal
account, or in [My Apps](https://myapps.microsoft.com/) or through the
administrator for a work account. Then press **Sign in again** in the settings,
under **Accounts**.

### If signing in with Microsoft fails

| Message | What to do |
|---|---|
| Microsoft accepted the sign-in, but does not open the mailbox | Check the address and that IMAP is on. Otherwise it is a [known fault](https://learn.microsoft.com/en-us/answers/questions/5673167/imap-oauth-regression-user-is-authenticated-but-no) at Outlook.com that comes and goes. Scrinium keeps trying |
| Microsoft did not let Scrinium into ... | Choose the address you entered, and switch on IMAP |
| Microsoft does not let Scrinium send mail | The administrator has to allow [Authenticated SMTP](https://learn.microsoft.com/en-us/exchange/clients-and-mobile-in-exchange-online/authenticated-client-smtp-submission) for the mailbox |
| The administrator may have to approve Scrinium | Ask the administrator of your organisation |
| Microsoft does not accept Scrinium's client ID or secret | Copy the *Value* of the secret, not its ID |
| Microsoft does not know the client ID of Scrinium | Check the ID, and that `SCRINIUM_MICROSOFT_TENANT` matches the account types |
| Microsoft does not allow signing in with a code | Turn on **Allow public client flows**, see step 2 for personal accounts |
| The sign-in has expired | A code is valid for 15 minutes. Start again for a new one |
| `AADSTS50194` (at Microsoft) | The tenant setting does not match the account types, see step 2 for work accounts |

These rules are from Microsoft's documentation of December 2026:
[registering](https://learn.microsoft.com/en-us/entra/identity-platform/quickstart-register-app),
[redirect addresses](https://learn.microsoft.com/en-us/entra/identity-platform/reply-url),
[signing in with a code](https://learn.microsoft.com/en-us/entra/identity-platform/v2-oauth2-device-code),
[secrets](https://learn.microsoft.com/en-us/entra/identity-platform/how-to-add-credentials),
[tokens](https://learn.microsoft.com/en-us/entra/identity-platform/refresh-tokens).
