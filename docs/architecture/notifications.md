# The installed app and its notifications

## Installed as an app (M7)

- `web/public/manifest.json` and the icons make Scrinium installable. The settings say how it
  works on this device (`web/src/install.ts`). Nothing offers it unasked.
- **The service worker** (`web/public/sw.js`) steps in only when a page is loaded and Scrinium
  does not answer, or a proxy answers with 502, 503 or 504. It then shows one page, which the
  app has put into the browser's cache in the user's language. Nothing else is stored, and
  requests to `/api/` never pass through it.
- It takes over at once, because nothing depends on an older one. After going back to a
  Scrinium without it, it stays in the browser and does no harm. To get rid of it for good, a
  version would have to ship a `sw.js` that unregisters itself.
- **New versions:** when the event stream connects again, the app compares its own script with
  the one in the server's `index.html`, and offers to load the new one. It never does so by
  itself. Forms with something unsaved ask before the page is left.
- Missing files are answered with 404, not with `index.html`: everything under `assets/`, and
  names with a dot in the first part of the path. Routes of the frontend must not have one.

## Notifications (M7)

- **Web Push** (RFC 8030, 8291, 8292) without a dependency: Go's standard library has all of
  it (`internal/push`). The push services of Apple, Google and Mozilla pass encrypted messages
  on. They cannot read them, but see when this server sends something to a device. Texts are
  padded to 1 or 2 kB, so their length says little. It is off until the user turns it on, per
  device.
- **New mail** is what the sync finds in the inbox after a bookmark, so a first sync and a new
  `uidvalidity` announce nothing. It has to be unread, less than an hour old and unknown: a
  message whose `Message-ID` is already in another folder was only moved. Copies in Sent do
  not count, nor those in Gmail's "All Mail".
  Loading older messages leaves everything after the bookmark to the sync. Otherwise mail that
  arrives in that moment would be stored without being announced.
- **Sending** waits two seconds for more, and 30 seconds since the last notification of the
  account. While a window of the user is visible, it waits a minute. Only what is still unread
  in the inbox then is announced, and several messages together.
- **Visibility:** each window names itself when it opens the event stream, and tells whether
  it is visible. It is forgotten with its stream.
- **A device belongs to a session** (`ON DELETE CASCADE`). Logging out, a new password and 30
  days without opening Scrinium end its notifications. It is loaded again before every
  attempt, so a late retry does not reach someone who has logged out.
- **Addresses of devices** come from the browser and are treated like those of images: only
  HTTPS, only public IP addresses, checked when connecting (`internal/publicnet`), and no
  redirects. Whoever knows one can send something there, so they are sealed in the database,
  never returned and never logged.
- **The signing key** is made once and sealed with the secret key. With another secret key, a
  new one is made and all devices are forgotten, because browsers only accept the old one.
- **Apple requires a contact** in the signature. It is `SCRINIUM_PUBLIC_URL`, otherwise the
  address the browser used, and never the email address of a user. The signature is used for
  six hours: Apple wants no new one more than once an hour.
- **404 and 410** remove a device. After 429, 5xx or no answer, it is tried three more times
  within about six minutes. What cannot be sent is lost, but the mail is still there.
- **Limits of Safari:** only installed apps get notifications, and each push has to show one.
  So a notification stays although the message was read elsewhere.
- The text is written by the server in the user's language (`internal/phrase`), because the
  service worker has no translations. It still never stores mail, events or contacts.

### Buttons in notifications (M14)

- **One new message** has "Archive" and "Mark as read", several have only the second, up to 50 of them. "Archive" is missing if the account has no archive folder or can only
  be read. A reminder has "In 10 minutes".
- **The push message has ids and the texts of the buttons,** nothing else, and nothing that logs in. The service worker calls
  `POST /api/v1/notifications/messages` or `/again`, and the browser adds its login. These two addresses are written into `sw.js`, which cannot use `apiClient.ts`; a test
  compares them. If a notification gets too long for a push, it goes without buttons.
- **Archiving happens only from the folder where the message was then** (`OnlyIn`). If someone has put it elsewhere, or deleted it, that stays so and counts as done. So pressing
  twice, or on two devices, does no harm.
- **If it does not work** (logged out, no network, refused), the service worker opens the message with `?failed=`, and the page says what did not work as soon as someone is logged
  in. If the browser does not let it open a page any more, because the answer took too long, the notification comes back and says so.
- **"In 10 minutes"** is in the database (`again_at` in `shown_reminders`), so a restart does not lose it. When it is due, the reminder is looked up again by its hash: of an event
  that was moved, deleted or cancelled meanwhile, there is nothing to say. It goes to all devices of the user.
- **Which browsers have buttons** (December 2026): Chrome and Edge, on computers and Android, show two. Firefox has them since version 152. Safari has none, neither on Macs nor
  on iPhones; there, everything is as before.
- `sw.js` replaces itself at once, so a click can reach a newer version than the one that has shown the notification. All that it needs is with the notification, and old ones
  only have a path.

### Reminders

- **What counts** are the alarms in the events (`ics/remind.go`), except those that send mail or
  were dismissed in another program (`ACKNOWLEDGED`). Hidden calendars, cancelled events and
  declined ones do not remind.
- **One goroutine** (`push/reminders.go`) calculates the next six hours for each user who wants
  reminders and has a device, and sleeps until the first one. It looks again when the calendar,
  the settings or the time zone change. There is no table of future reminders, because a series
  can be endless. After a start it waits 15 seconds, so that the calendar is current.
- **Exactly once:** before sending, a hash of the event's UID, the times of event and reminder
  goes into `shown_reminders`. So a reminder comes again only if one of them moves, and neither
  a restart, a new sync nor another time zone repeats it. A crash at that moment loses it.
- **Late ones:** up to 15 minutes, because other programs tell the calendar server first. After
  a pause also older ones, if the event has not begun. Nothing from before they were turned on.
- **The time zone** is that of the last browser with notifications that was opened. Whole days
  and times without a zone depend on it.
- At most 30 an hour per user, in case of a calendar full of nonsense.
- A push service keeps a reminder only until the event starts, but at least 15 minutes.

### Invitations in notifications

- The sync notes where the calendar object of a new message is (`BODYSTRUCTURE`), up to 1 MB.
  Right before a notification about a single message, only this part is loaded, for at most
  five seconds, and not kept.
- The rules are those of the message view (see [Invitations](calendar.md#invitations-m6)). With any doubt about the sender,
  or for answers from someone who was not invited, the notification has the subject. Nothing in
  the calendar changes.

### The number on the icon

- Unread messages in the inboxes that notify. The server sends it with every notification, and
  the app sets it while it is open. Android shows a dot of its own instead. A push must show a
  notification, so reading elsewhere does not lower the number at once.
