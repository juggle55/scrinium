# 23 · Notifications for new mail

A device shows a notification when new mail arrives, also when Scrinium is closed.
Needs task 22.

Read "Sync engine" and "Security" in `docs/architecture.md` first, then RFC 8030, 8291 and
8292, and <https://webkit.org/blog/13878/web-push-for-web-apps-on-ios-and-ipados/>.

## How it works

The browser gives Scrinium an address at the push service of its maker (Apple, Google or
Mozilla) and two keys. Scrinium encrypts a message for this device, signs the request and
sends it there. The push service wakes the service worker, which shows the notification.

- **The push service cannot read the content.** It sees that this server sends something to
  this device, when, and about how much. Say this when the user turns it on.
- **Everything needed is in Go's standard library:** `crypto/ecdh`, `crypto/hkdf`,
  `crypto/aes`, `crypto/cipher` and `crypto/ecdsa`. Check the encryption against the example in
  RFC 8291.
- `TTL` is mandatory (RFC 8030). A push service has to take bodies up to 4096 bytes, which
  leaves 3993 for the text.
- **Apple's rules for servers could not be read** when this was written. Look them up
  first: whether `sub` in the signature is mandatory, how long a signature may be valid,
  and which answers mean that a device is gone. RFC 8292 makes `sub` optional. If Apple
  wants it, use the address in `SCRINIUM_PUBLIC_URL`, **never the email address of a user**.

## Turning it on

- In the settings, section "Notifications", **per device**. It is off until the user turns
  it on. The browser asks for permission only after a click on this button; iPhones insist
  on that.
- On an iPhone outside of the installed app: say that it has to be installed first, with a
  link to the section "App".
- If the user has refused in the browser, say where to change that. Scrinium cannot ask
  again.
- **Per account:** which ones notify. All that are not paused by default.
- **How much it says:** sender and subject (default), only the sender, or only "New mail". The
  lock screen can be seen by others.
- A list of all devices, with name, since when, and a button to remove each. A button
  "Send a test" for the current one.

## What notifies

- New, unread messages in the **inbox** of an account. Never junk, never other folders,
  never what the user has moved there.
- **Nothing during a first sync,** after a new login, after `uidvalidity` changed, or for
  messages that arrived more than an hour ago. Otherwise a restart after a week away means
  hundreds of notifications.
- Several messages at once are one notification: "5 new messages", with the first
  senders. At most one per account every 30 seconds.
- **Not while Scrinium is in front of the user:** if a window of this user is visible, on any
  device, wait a minute and only send what is still unread then. Decide with the event
  stream, and let the browser say whether it is visible.
- A tap opens the message, in a window that is open already if there is one. If the
  session has ended, the login comes first and then the message.
- The text is in the language of the user. If it is "automatic", in that of the device.

## What does not work

- Safari allows no push without a visible notification, and can take the permission away
  otherwise. So Scrinium cannot silently remove a notification after the message was read
  somewhere else. The service worker can do it while it runs anyway.
- Nobody guarantees that a notification arrives, or when.

## Storing

- Table `push_devices`: user, address, both keys, name, language, when it was added and
  last used. **The address is a secret:** whoever has it can send something. Never log it and
  never return it to the browser.
- The key for signing is made once and sealed like passwords. Without a secret key, there
  are no notifications, and the settings say so. With a new one, all devices have to turn
  them on again.
- **Logging out removes the device,** and so do deleting the user and changing the
  password. Otherwise the next person at this device reads the subjects.
- 404 and 410 mean that the device is gone: delete it. After other errors, try again a few
  times within the `TTL`, then give up. Respect `Retry-After`.

## Security

- **The address comes from the browser, so it can be anything.** Only `https`, only public IP
  addresses, checked when connecting, no redirects. `internal/mail/images` already has this;
  share it instead of copying it.
- At most 20 devices per user.
- What a notification shows comes from strangers. It is text everywhere, and the address to
  open is made by Scrinium, from an id.
- Sending is a goroutine of its own. A slow push service must not hold up the sync.
- Never log subjects, senders or addresses of devices.

## Out of scope

Events and invitations (task 24), answering or archiving from the notification, sounds, quiet
hours, rules per sender, mail about new mail, a push service of one's own.

## New dependencies allowed

None.

## Tests

- The encryption against the example in RFC 8291, and decrypted again by code written for the
  test. The signature checked with the public key.
- A push service of our own for tests: accepted, 404, 410, 413, 429 with `Retry-After`, no
  answer, a redirect, an address in the local network.
- **What notifies:** a table for each rule above, among them a first sync, a restart, a moved
  message, one read meanwhile, and 500 at once. Also with GreenMail and Dovecot.
- Logging out, another user on the same device, a new secret key.
- No device or subject in the log.
- Manual test in the browser in English and German. Real push services and phones go
  under "Not verified".

End the summary with a checklist for real devices: Chrome and Firefox on a computer, an
Android phone, an iPhone. Does it arrive with the app closed? Does the tap open the right
message? Does it stop after logging out?
