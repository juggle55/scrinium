<div align="center">

<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/logo-dark.svg">
    <img src="docs/images/logo-light.svg" width="338" height="96" alt="Scrinium">
  </picture>
</h1>

**All your mail, calendars and contacts in one small self-hosted app.**

[![CI](https://github.com/juggle55/scrinium/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/juggle55/scrinium/actions/workflows/ci.yml)
[![Version](https://img.shields.io/github/v/tag/juggle55/scrinium?label=version&sort=semver)](CHANGELOG.md)
[![License: MIT](https://img.shields.io/github/license/juggle55/scrinium)](LICENSE)

<!-- Once the demo is online (docs/demo.md), put its address here and remove this comment:
**[Try the demo](https://DEMO-ADDRESS)**: made-up mail, no login, nothing to install
-->

[Install](#install) · [How far it is](#how-far-it-is) · [Documentation](docs/README.md) · [Changelog](CHANGELOG.md)

</div>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/mail-dark.png">
  <img src="docs/images/mail-light.png" alt="Mail on a computer: the inboxes of all accounts together, with the accounts on the left and an open message on the right">
</picture>

Scrinium shows the mail accounts you already have in one inbox, with your calendars, tasks and contacts next to them. It is made for one person, a
family or a few friends who run it on a small server of their own.

- **You keep your providers.** Mail stays on your mail servers, and calendars and contacts on a calendar server: that of your provider, or
  [Radicale](https://radicale.org/), which runs next to Scrinium.
- **It is small.** One program with one SQLite file, and about 40 MB of memory after the start. It also runs on a Raspberry Pi.
- **It is private.** No AI features, and no images from strangers until you allow them.

> [!NOTE]
> Scrinium is young: the first version is from December 2026, and nobody from outside has reviewed its security. Most of its code was written with an AI.
> [How far it is](#how-far-it-is) says what that means for you.

## What it can do

<table>
<tr>
<td width="33%" valign="top">

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/icons/mail-dark.svg"><img src="docs/images/icons/mail-light.svg" width="28" height="28" alt=""></picture>

**Mail**<br>
All inboxes in one, or each account by itself, with tags across all of them. Send later, put mail away until you need it, and let rules sort it.

</td>
<td width="33%" valign="top">

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/icons/calendar-dark.svg"><img src="docs/images/icons/calendar-light.svg" width="28" height="28" alt=""></picture>

**Calendar**<br>
Month, week, day and list. Move events with the mouse or a finger, invite others, and answer invitations.

</td>
<td width="33%" valign="top">

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/icons/contacts-dark.svg"><img src="docs/images/icons/contacts-light.svg" width="28" height="28" alt=""></picture>

**Contacts**<br>
With photos and groups to write to. Duplicates become one, and names are suggested while you write.

</td>
</tr>
<tr>
<td valign="top">

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/icons/tasks-dark.svg"><img src="docs/images/icons/tasks-light.svg" width="28" height="28" alt=""></picture>

**Tasks**<br>
Lists with due dates and reminders. Any message can become a task.

</td>
<td valign="top">

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/icons/search-dark.svg"><img src="docs/images/icons/search-light.svg" width="28" height="28" alt=""></picture>

**Search**<br>
One field for messages, events, tasks and contacts, with results while you type.

</td>
<td valign="top">

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/icons/sharing-dark.svg"><img src="docs/images/icons/sharing-light.svg" width="28" height="28" alt=""></picture>

**Sharing**<br>
Share a mail folder, a calendar or an address book with others on the same Scrinium, to read or to write.

</td>
</tr>
<tr>
<td valign="top">

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/icons/phone-dark.svg"><img src="docs/images/icons/phone-light.svg" width="28" height="28" alt=""></picture>

**On your phone**<br>
Install it from the browser, with notifications. Swipe messages, or hold and drag them onto folders. Your phone's own calendar can use the same calendars.

</td>
<td valign="top">

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/icons/security-dark.svg"><img src="docs/images/icons/security-light.svg" width="28" height="28" alt=""></picture>

**Security**<br>
Encrypted mail with OpenPGP, passkeys, codes from an app after the password, encrypted mail passwords, and no images from strangers until you allow them.

</td>
<td valign="top">

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/icons/backup-dark.svg"><img src="docs/images/icons/backup-light.svg" width="28" height="28" alt=""></picture>

**Backup**<br>
A copy of the database every night while it runs, and one command to go back.

</td>
</tr>
</table>

In English and German, and [open to more languages](docs/translating.md). With three themes, each light and dark, one of them for poor sight.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/calendar-dark.png">
  <img src="docs/images/calendar-light.png" alt="A week in the calendar: on the left the calendars of each account and those that others share, on the right the events and tasks in their colours">
</picture>

<p align="center">
  <img src="docs/images/phone-light.png" width="300" alt="The inbox on a phone, light, with buttons for mail, calendar, tasks and contacts at the bottom">
  &nbsp;&nbsp;
  <img src="docs/images/phone-dark.png" width="300" alt="The same inbox on a phone, dark">
</p>

## Install

Scrinium and Radicale run in two containers, on a PC, a server, a NAS or a Raspberry Pi with a 64-bit system.

### With Docker

You need Docker with Compose 2.24 or newer. In a new folder:

```sh
curl -O https://raw.githubusercontent.com/juggle55/scrinium/main/deploy/compose.yaml

# Once: the key that encrypts your mail passwords
mkdir -m 700 secrets
docker run --rm ghcr.io/juggle55/scrinium keygen > secrets/scrinium.key
chmod 644 secrets/scrinium.key

# Once: the first user of the calendar and contacts server, asks for a password
docker compose run --rm --entrypoint htpasswd radicale -B -c /var/lib/radicale/users me

docker compose up -d
```

### With Podman

Without root, started by systemd, and with updates by itself if you like:

```sh
git clone https://github.com/juggle55/scrinium.git && cd scrinium

# Once: the key that encrypts your mail passwords
podman run --rm ghcr.io/juggle55/scrinium keygen | podman secret create scrinium-key -

# Once: the first user of the calendar and contacts server, asks for a password
podman run --rm -it -v radicale-data:/var/lib/radicale --entrypoint htpasswd \
  ghcr.io/kozea/radicale:3.9.4 -B -c /var/lib/radicale/users me

mkdir -p ~/.config/containers/systemd
cp deploy/scrinium.pod deploy/*.container ~/.config/containers/systemd/
systemctl --user daemon-reload
systemctl --user start scrinium-pod
loginctl enable-linger "$USER"   # keeps it running after you log out
```

### Then

1. **Open `http://localhost:8080`** on the same computer. It asks for a setup code, which is in the log (with Podman, write `podman`):

   ```sh
   docker logs scrinium 2>&1 | grep setup_code | tail -1
   ```

2. **Add your accounts** in the settings. For the calendars in Radicale, log in with the user `me` and the password from above.
3. **[Save the key](docs/install.md#keep-the-key)** somewhere else. Without it, all mail passwords have to be entered again.

[Installing and updating](docs/install.md) explains each step, mail without calendars, and versions. To use Scrinium from your phone and other computers, it needs
[a domain with HTTPS](docs/reverse-proxy.md).

## What it needs

- **Memory:** about 40 MB after the start, and 65 MB with a mailbox of 20,000 messages. While it loads such a mailbox for the first time, up to 180 MB for a
  moment. Radicale comes on top.
- **Disk:** about 25 MB for the program, and 20 MB for the lists of 20,000 messages. The messages themselves stay on the mail server.
- **Mail accounts with IMAP and SMTP.** Google Workspace, Outlook.com and Microsoft 365 need [a sign-in that you set up once](docs/oauth.md); personal Gmail accounts also work with
  an app password, and the form for a new account shows how.
- **A domain with HTTPS,** as soon as you want to use it from another device.

## What it is not

- **Not a mail server.** It needs accounts somewhere else.
- **Not a help desk:** messages cannot be assigned to someone, and there are no tickets.
- **Not an AI assistant.** Nothing in it reads, sorts or writes your mail with a language model.

## How far it is

**Everything above works,** but there is no version 1.0 yet. Make [backups](docs/backup.md), and read the [changelog](CHANGELOG.md) before you update.

**It is written with an AI.** Nearly every commit is made together with Claude, and says so. [`CLAUDE.md`](CLAUDE.md) has the rules it works by, and
[the task briefs](docs/tasks/README.md) say what was built and why.

**Each change is tested** with real mail and calendar servers (Dovecot, GreenMail, Radicale and RustiCal), and the pages in Chrome, Firefox and the engine of Safari. You can see
the results [on GitHub](https://github.com/juggle55/scrinium/actions).

**Nobody from outside has reviewed its security.** Scrinium has the passwords of your mail accounts, encrypted with a key that you keep apart from the data. If you want to be careful:

- Begin with an account that is not your most important one.
- Use an app password where your provider has them. You can take it back at any time.
- Let Scrinium be reached only in your own network or through a VPN. Other devices need [HTTPS](docs/reverse-proxy.md) there, too.

Something does not work, or something is missing? [Open an issue](https://github.com/juggle55/scrinium/issues). If it is about security, please
[tell it in private](SECURITY.md) first.

## Developing

With Go 1.27, Node 24, and Podman or Docker:

```sh
make deps                       # once
make services-up && make seed   # mail and calendar servers to try things out, with a few messages
make dev-api                    # terminal 1
make dev-web                    # terminal 2, then open http://localhost:5173
```

[Developing Scrinium](docs/development.md) has the logins for these servers, the tests, and where things are. [The architecture](docs/architecture.md) says why they are that way.

## Thanks

Ideas came from [Cypht](https://github.com/cypht-org/cypht) (views of all accounts together) and [Kurrier](https://github.com/kurrier-org/kurrier) (a modern
interface for mail, calendar and contacts). Scrinium is built on the Go libraries for mail and DAV by [emersion](https://github.com/emersion), and
works with [Radicale](https://radicale.org/).

A *scrinium* was the case in which Romans kept their letters and documents.

[MIT license](LICENSE)
