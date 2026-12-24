# 30 · Passkeys and devices

Log in with a fingerprint, a face or a security key instead of the password. See where one is
logged in, and end single logins.

Read "Security" in `docs/architecture.md` first, then `internal/auth`, `internal/server/auth.go`
and the W3C recommendation *Web Authentication Level 3*, sections 6.1, 7.1 and 7.2.

## Facts

- Checked for this brief, except where it says otherwise:
  - With attestation `none`, **no CBOR has to be read:** the browser gives the key in the
    ordinary form (`getPublicKey()`, DER SubjectPublicKeyInfo) and the binary
    `getAuthenticatorData()`. Browsers have to support this for ES256, RS256 and Ed25519. All of
    it is in Go's standard library: `crypto/x509`, `ecdsa`, `rsa`, `ed25519`.
  - Authenticator data: SHA-256 of the RP ID (32 bytes), flags (1), counter (4, big-endian).
  - What is signed: authenticator data followed by the SHA-256 of `clientDataJSON`. ES256
    signatures are ASN.1 DER, RS256 is PKCS #1 v1.5.
  - The RP ID is a domain. **IP addresses do not work,** and passkeys are only there with HTTPS
    or on `localhost`. A passkey belongs to its RP ID for good: with another domain, all are lost.
- **Read section 7.2 before you write the check.** The last steps of it could not be read for
  this brief.
- Sessions store the browser's name (`user_agent`), the time of the login and of the last use.

## Passkeys

- In the settings: add, name, see when it was last used, delete. Up to 20 per user. Adding and
  deleting asks for the password, or for a passkey if one was used within the last minutes.
- **The password keeps working.** So a lost device locks nobody out, and `scrinium user passwd`
  stays the way back. Turning the password off is not part of this task; say in the settings what
  that means for the security.
- **Logging in:** a button "Log in with a passkey", and suggestions in the field for the name where
  the browser offers them (`autocomplete="username webauthn"`). No name has to be entered: the
  passkey says who it is (`userHandle`).
- User verification is `required`: the device asks for a finger, a face or a PIN.
- The user handle is random and stored, not the number or name of the user.
- The RP ID is the host of `SCRINIUM_PUBLIC_URL`, otherwise that of the request, which is checked
  like `Origin` today. It is stored with the passkey. If the address of Scrinium has changed, the
  settings say that the old ones do not work any more.
- Without HTTPS, or with an IP address, the settings say why it does not work.

## Checking

- **A challenge** is random, 32 bytes, lives for five minutes, works once, and belongs to its purpose:
  adding for this user, or logging in. It stays in memory, with a limit on their number.
- Compared are: type, challenge, origin, the hash of the RP ID, the flags for presence and
  verification, the algorithm that was offered, and the signature. All of them have to fit.
- `crossOrigin` has to be false or missing.
- The counter: if it goes backwards, a copy may exist. Many passkeys always say 0. Write it into the
  log, tell the user, and let them in: they have proven the key.
- Failures count for the login limiter by address. They do not block the user name, otherwise
  strangers could lock someone out.
- An unknown passkey and a wrong signature get the same answer.
- Never log keys, handles or challenges.

## Devices

- A list in the settings: browser and system (`deviceName.ts`), first login, last use, by
  password or passkey, and whether it gets notifications (task 23 has its own list today: make it one).
- "Log out" for each, and "Log out everywhere else". It works at once, also for open pages: the
  event stream ends, and what was loaded is forgotten.
- IP addresses are not stored. Say in the plan if there is a good reason to change that.
- **After a login on a new device,** the others with notifications get one: "New login: Firefox,
  Linux". New is a browser without a cookie of an earlier login. No mail, since that would need an
  account that Scrinium may send from by itself.
- After changing the password, all logins end as today. Passkeys stay, and the settings say so.

## Out of scope

Turning the password off, codes from an app (TOTP), logging in through other services (OIDC,
forward-auth), recovery codes, roles and administrators, creating users in the browser.

## New dependencies allowed

None. If a check needs CBOR after all, ask first.

## Tests

- A software authenticator of our own for the tests: adding and logging in with ES256, RS256 and
  Ed25519.
- **Each check on its own:** wrong type, old, used or foreign challenge, another origin, RP ID, missing
  flags, a changed signature, a key of another user, `crossOrigin`, a key not on the curve, data
  that is too short. For each, that the login fails.
- The challenge store: limits, end of life, use at the same time.
- Ending a session closes its streams, notifications and pages.
- In Chromium with its virtual authenticator (`WebAuthn.addVirtualAuthenticator`): adding, logging in,
  suggestions, deleting, in English and German, also at phone width.
- iPhone, Android, Windows Hello, a security key, and passkeys from a password manager go under
  "Not verified", with a checklist for the user.

## After this task

M9 is complete. Update the roadmap and status in the README, and add `v0.9.0` to
`CHANGELOG.md`. The user merges and tags the release.
