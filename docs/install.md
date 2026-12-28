# Installing and updating

The [README](../README.md#install) has the shortest way, with Docker or with Podman. This page has everything after that, and what each of
those commands is for.

Scrinium and Radicale, the server for calendars and contacts, run next to each other in two containers, for PCs and servers
(amd64) and for a Raspberry Pi or a NAS with a 64-bit system (arm64). The containers and volumes have the same names with Docker and Podman, and so
almost everything in these pages is the same for both. **Where a command begins with `podman`, write `docker` if you use Docker.**

- [Docker](#docker)
- [Podman](#podman)
- [Keep the key](#keep-the-key)
- [After the installation](#after-the-installation)
- [Versions](#versions)
- [Notifications](#notifications)

## Docker

You need Docker with Compose 2.24 or newer (`docker compose version`). All commands belong into the folder with `compose.yaml`.

- **The key** can only be reached by you and root, because nobody else may open the folder `secrets`. The file in it has to stay readable, or
  Scrinium cannot use it.
- **Settings** go into a file `.env` in the same folder. [`.env.example`](../deploy/.env.example) has those to look at first; all of
  them are in [Settings](configuration.md). `docker compose up -d` applies a change.
- **For mail only,** without Radicale, also get [`compose.mail.yaml`](../deploy/compose.mail.yaml) and leave out the
  command for its user. The file says at the top what to write into `.env`.
- **With HTTPS:** [`compose.caddy.yaml`](../deploy/compose.caddy.yaml) and its [`Caddyfile`](../deploy/Caddyfile) add Caddy, which gets a
  certificate for your domain by itself. What belongs into `.env` is at the top of the first one.
- **Updates:** `docker compose pull && docker compose up -d`. Make a [backup](backup.md) first.
- **If a port is in use** ("port is already allocated"), choose another one with `SCRINIUM_PORT` or `RADICALE_PORT` in `.env`.

`podman compose` can use the same files, but the units below fit Podman better.

## Podman

Quadlet units let systemd run Scrinium and Radicale in one pod, without root. They are in [`deploy/`](../deploy), and the README copies them to
`~/.config/containers/systemd`.

- **The key** is a secret of Podman.
- **Settings** go into `~/.config/containers/systemd/scrinium.container`, as lines with `Environment=`. Then run
  `systemctl --user daemon-reload` and `systemctl --user restart scrinium-pod`.
- **For mail only,** without Radicale, see the comment in `deploy/scrinium.container`. The single container of earlier versions
  keeps working, too, and [Moving from the single container](calendar.md#moving-from-the-single-container) explains how to move from it.
- **Updates:** `podman auto-update` installs the next release, and `systemctl --user enable --now podman-auto-update.timer` does that every night.
- **If a port is in use,** change `PublishPort` in `scrinium.pod`.

## Keep the key

**Save the key** somewhere other than the data. With Docker, it is the file `secrets/scrinium.key`. With Podman, this shows it:

```sh
podman secret inspect --showsecret --format '{{.SecretData}}' scrinium-key
```

A backup does not contain it, on purpose: whoever gets hold of
one cannot read your mail passwords. If you lose the key, nothing else is
lost, but every mail password has to be entered again.

## After the installation

- **[Create the first user](users.md#the-first-user)** with the code from the log, and then the others.
- **[Reach it from other devices](reverse-proxy.md)** with a domain and HTTPS.
- **[Back it up](backup.md)** every night. The same page says how to go back, and how to move between Docker and Podman.
- **[Connect the calendar server](calendar.md)** and your phone.
- **[Sign in with Google or Microsoft](oauth.md),** if you use Google Workspace, Outlook.com or Microsoft 365. Personal Gmail
  accounts also work with an app password.
- **[All settings](configuration.md)** of the server.

## Versions

The images are at `ghcr.io/juggle55/scrinium`:

| Tag | |
|-----|---|
| `latest` | The last release. The files in `deploy/` use it |
| `0.13.0` | This release, and never another one |
| `edge` | What is in `main` right now, to try new things out. It may have mistakes |

Every version can update the database, and an older one may not be able to use it any more. So make a backup before you change to
`edge`, and only go back to `latest` once there is a release that is newer.

## Notifications

Phones and computers can show new mail and remind you of events while Scrinium is closed; turn it on on
each device, in the settings under "Notifications". Scrinium has to reach the push service of the browser over HTTPS, for example
`*.push.apple.com`, `fcm.googleapis.com` or `updates.push.services.mozilla.com`. If your server
may not connect to the internet freely, allow these. They cannot read the notifications.
