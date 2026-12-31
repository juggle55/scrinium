# Backup

Three things belong together, and none of them is enough without the others:

| | What is in it | How |
|---|---|---|
| **The key** | reads your mail and calendar passwords | once, see the [Keep the key](install.md#keep-the-key) |
| **Scrinium's database** | users, accounts, settings, shares, drafts, unsent messages, and a copy of your calendars and contacts | `scrinium backup` |
| **Radicale's volume** | your calendars and contacts, and Radicale's users | a copy of its files |

Mail is on your mail servers and is not in a backup. Scrinium loads its lists again.

**A backup is as sensitive as the database:** drafts, contacts and calendars can be read in it.
Keep the key somewhere else, so that nobody who finds a backup gets your passwords, too.

**Where a command begins with `podman`, write `docker` if you use Docker.** Commands with `docker compose` belong into the folder with
`compose.yaml`.

- [Every night](#every-night)
- [By hand](#by-hand)
- [Going back](#going-back)
- [Moving between Docker and Podman](#moving-between-docker-and-podman)
- [When Radicale's volume is lost](#when-radicales-volume-is-lost)

## Every night

Do one of these, or both.

**On another disk (recommended).** A timer on the host saves both, without stopping anything. The script finds out by itself whether you
use Podman or Docker. In a copy of this repository:

```sh
mkdir -p ~/.local/bin ~/.config/systemd/user
install -m 755 deploy/scrinium-backup ~/.local/bin/
cp deploy/scrinium-backup.service deploy/scrinium-backup.timer ~/.config/systemd/user/
systemctl --user daemon-reload
systemctl --user enable --now scrinium-backup.timer
systemctl --user start scrinium-backup   # try it now
ls -l ~/scrinium-backups
```

It keeps 14 days in `~/scrinium-backups`. To choose another directory, such as one on a second disk,
use `systemctl --user edit scrinium-backup` and enter:

```ini
[Service]
Environment=SCRINIUM_BACKUPS=/mnt/backup/scrinium
```

With Docker, your user has to be allowed to use it (`docker ps`). If only root may, call the script every night as root, for example
in `/etc/cron.d/scrinium`:

```
0 4 * * * root SCRINIUM_BACKUPS=/var/backups/scrinium /usr/local/bin/scrinium-backup
```

**By Scrinium itself.** With `SCRINIUM_BACKUP_DIR`, Scrinium copies its database every night after
three, checks the copy, and keeps the last seven (`SCRINIUM_BACKUP_KEEP`). `deploy/compose.yaml` and `deploy/scrinium.container`
do that, with a volume of its own. Administrators see in the settings, under
"Users", when the last one was made. This helps against mistakes, but not against a broken disk, and
does not save Radicale's volume.

The time is that of the container, which is UTC unless you set `TZ=Europe/Berlin` in `.env` (Docker) or `Timezone=local` in the unit (Podman).

## By hand

```sh
podman exec scrinium /scrinium backup > scrinium.db
podman cp radicale:/var/lib/radicale/. - > radicale-data.tar
```

Scrinium keeps running. The copy is complete and was checked when the command ends without an error.
To see later what is in a backup, without changing anything:

```sh
podman exec -i scrinium /scrinium restore - < scrinium.db
```

It says when the backup was made, whether the key fits, and what restoring it would undo.

## Going back

Everything goes back to the time of the backup, so look first at what is in it, as above. Then, with **Docker**:

```sh
docker compose down
docker compose run --rm -T scrinium restore --yes - < scrinium.db
docker compose up -d
```

With **Podman**:

```sh
systemctl --user stop scrinium-pod
podman run --rm -i -v scrinium-data:/data --secret scrinium-key \
  -e SCRINIUM_SECRET_KEY_FILE=/run/secrets/scrinium-key \
  ghcr.io/juggle55/scrinium restore --yes - < scrinium.db
systemctl --user start scrinium-pod
```

For a backup that Scrinium has made by itself, use its volume. Then the command also asks
before it does anything. With Docker, in place of the second command:

```sh
docker compose run --rm scrinium restore /backups/scrinium-2026-12-26.db
```

With Podman:

```sh
podman run --rm -it -v scrinium-data:/data -v scrinium-backups:/backups --secret scrinium-key \
  -e SCRINIUM_SECRET_KEY_FILE=/run/secrets/scrinium-key \
  ghcr.io/juggle55/scrinium restore /backups/scrinium-2026-12-26.db
```

On a new server, put back the key you have saved before the first of these commands: as `secrets/scrinium.key` with Docker, with the rights as in the
[README](../README.md#with-docker), or with `podman secret create scrinium-key key.txt`. Without it, everything else comes back,
but all mail and calendar passwords have to be entered again.

What was in the database before is kept next to it, as `scrinium-before-….db`.

**What is different afterwards:**

- Everyone has to log in again, turn notifications on again, and open invitations no longer work.
- Messages that were waiting to be sent are not sent. Each user decides in the outbox, because they may
  have gone out since.
- Who was locked or deleted since the backup comes back locked. An administrator can unlock or delete
  them.
- What was shared at that time is shared again, and passwords, second factors and passkeys are those of that time.
  [Recovery codes](users.md#login-in-two-steps) do not work any more, because nobody knows which of them were used since: everyone makes new ones in the settings. If
  you have changed a password because someone else knew it, change it again.
- A draft that was sent since can be there again as a draft.

The command can compare this only if the database that is there can still be read. Otherwise it says so:
then check who can log in, and what is shared.

Backups from a newer version of Scrinium are refused. Those from an earlier one are brought up to date.

**Radicale's volume** comes back like this, while both are stopped as above. The first command deletes the calendars and contacts that are there now:

```sh
podman volume rm radicale-data
podman run --rm -i -v radicale-data:/var/lib/radicale --entrypoint tar ghcr.io/kozea/radicale:3.9.4 -x -C /var/lib/radicale < radicale-data.tar
```

## Moving between Docker and Podman

Each has its own volumes, also if both are on one computer. So make a backup [by hand](#by-hand) with the one, stop it, set up the other one as in the
[README](../README.md#install), but with your key in place of a new one and without the command for Radicale's user, and [go back](#going-back) to that backup
there before the first start. What is different afterwards is the same as after every restore.

Between the units and `podman compose`, nothing has to move: they use the same volumes. Only never run both at once, and copy the key into the file
that Compose wants.

## When Radicale's volume is lost

Scrinium's backup has a copy of all calendars and contacts. Do not take the running database for this:
Scrinium empties its copy when it finds an empty server.

1. Write the calendars and contacts of each user to a file:

   ```sh
   podman exec -i scrinium /scrinium export --from - alice < scrinium.db > alice.zip
   ```

2. Create Radicale's users again, see [calendar.md](calendar.md).
3. Each user enters the login in the settings, under "Accounts", if it is another one, and
   imports their file under "Calendar and contacts".

What was shared of them has to be shared again: the calendars are new ones.
