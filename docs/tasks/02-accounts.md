# 02 · Accounts and encrypted credentials

A user can add, edit and remove mail accounts. Passwords are stored
encrypted with a key that is not in the database.

## Decisions already made

- **Key:** `SCRINIUM_SECRET_KEY_FILE` points to a file holding 32 random
  bytes, base64-encoded. `scrinium keygen` prints a new key, for example to
  create a Podman secret:
  `scrinium keygen | podman secret create scrinium-key -`.
  Without a key, the server starts but refuses to store or read credentials
  and says so in the UI and the log.
- **Cipher:** AES-256-GCM from the standard library, random 12-byte nonce per
  value. Stored value: version byte, key id, nonce, ciphertext. Associated
  data binds the value to its row and column (for example `account:42:secret`),
  so ciphertexts cannot be swapped between rows.
- **Key rotation:** not implemented now, but the stored format must allow it
  (version byte and key id).
- Credentials are never returned by the API and never logged.

## Scope

- Package `internal/secrets`: load key, seal, open; tests with fixed vectors
  and tamper detection.
- API (all scoped to the logged-in user):
  - `GET /api/v1/accounts`, `POST /api/v1/accounts`,
    `PATCH /api/v1/accounts/{id}`, `DELETE /api/v1/accounts/{id}`.
  - `POST /api/v1/accounts/test`: try an IMAP login and an SMTP AUTH with the
    given settings, without saving, and report each result separately with a
    readable error (wrong password, TLS problem, host not reachable, ...).
- Presets for common providers (Gmail with app password, Posteo,
  mailbox.org, Fastmail, GMX, Web.de, generic) as plain data in the
  frontend: they only prefill host, port and security.
- Frontend: account list in the settings, a form to add or edit an account
  with "test connection", colour per account, delete with confirmation.
- Wire the Quadlet unit: `Secret=scrinium-key` and the environment variable,
  documented in the README.

## Out of scope

OAuth (M3), automatic server discovery (autoconfig, SRV records), aliases and
several identities per account.

## New dependencies allowed

`github.com/emersion/go-imap/v2` (pin the exact beta version),
`github.com/emersion/go-smtp`, `github.com/emersion/go-sasl`.

## Done when

- Tests cover the secrets package, the account API including access by
  another user (must be 404), and the connection test against GreenMail.
- Manual check: add the GreenMail account (`alice@example.test`, any password)
  through the UI, test it, edit it, delete it.
