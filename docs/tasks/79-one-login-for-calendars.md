# 79 · One login for the built-in calendar server

Radicale has users and passwords of its own. Whoever runs Scrinium creates them with `htpasswd` in a terminal, before the first start and again for each new user, and each user then enters that password in
Scrinium. Someone who was invited in the browser cannot use the calendar before the administrator has been at the terminal. Changing the password means the terminal, too.

**A new user should have a calendar without anyone doing anything,** and make a password for their phone in the settings.

**The owner decides first.** The task begins with a comparison and a trial, and nothing is built before that. Read [Calendar and contacts](../architecture/calendar.md), [Accounts](../architecture/accounts.md),
[Security](../architecture/security.md) and `docs/calendar.md` first.

## The ways

| | How | What speaks against it |
|---|---|---|
| **A. Scrinium writes the file with the users** | both containers see the file, and Radicale checks passwords as today | the rights of the file with Podman, Docker and rootless Docker. Two programs share a file |
| **B. Scrinium in front of Radicale** | phones talk to Scrinium, which checks the password and passes the request on, with the name of the user in a header (`http_x_remote_user`) | **whoever reaches Radicale by another way is anyone they want to be.** Scrinium has to be up for the phone to sync, and serves something that is not `/api/v1/` |
| **C. As today, with better instructions** | nothing changes | nothing gets easier |

B could later show phones what others share, which A never can. That is a task of its own, and no reason by itself. Say for each way what happens to the port 5232, to `/radicale/` in the proxy, and to the phones that
are set up already.

## What has to be true, whichever way

- **Nobody loses a calendar or has to set up their phone again.** Installations with their own `htpasswd` go on as they are, until the administrator changes over. Names in Radicale can be other ones than in Scrinium.
- **Passwords for devices are made by Scrinium,** long and random, one for each device, shown once and stored as a hash. They open calendars and contacts, and nothing else: no mail, no settings.
  They need no code of the second factor, and the page says so. The user sees when each was last used, and can end it.
- **Whoever is locked or deleted gets in nowhere,** at once, also not with a phone. A restored backup brings back no password that was ended since: `prepare` in `internal/backup/restore.go`.
- **Wrong passwords are slowed down** as those of the login, by address and name. A phone with an old password must not lock its user out of Scrinium.
- **Other servers stay as they are.** `SCRINIUM_DAV_URL` can be another server than Radicale, and mail only needs none at all. What only Radicale can do says so in a comment.
- Scrinium itself signs in at Radicale without a password that a person has to know.

## In the interface

- A new user finds the account with calendar and contacts, with one calendar and one address book, unless the administrator does not want that.
- In the settings: "Phones and other programs", with the address, the name, "New password", and the few steps for iPhone, DAVx⁵ and Thunderbird.

## Out of scope

A calendar server inside of Scrinium. Shares on phones. Passwords for mail programs. Radicale's own sharing.

## New dependencies allowed

None.

## Tests

- Against Radicale with the files in `deploy/`: Quadlet, Compose with Docker, rootless and with Podman, from nothing to the first event (`make compose-test`).
- An update of an installation with `htpasswd` and two users, one of whom has another name there.
- For B: a header with a user's name that comes from outside is removed. Radicale cannot be reached but through Scrinium. Large files, `PROPFIND`, `REPORT` and `If-Match` pass through unchanged.
- A locked user, a deleted one, a password that was ended, and one from an old backup.
- By hand: an iPhone, DAVx⁵ and Thunderbird.
