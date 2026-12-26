# 47 · Backup and restore

A backup while Scrinium runs, a check that it can be used, and a way back. Until now, the pod has
to stop, and two volumes are copied by hand.

Read "Pod layout" and "Security" in `docs/architecture.md` first, then "Backup" in
`docs/calendar.md`, `internal/db/db.go` and `cmd/scrinium/user.go`.

## Facts

- **`VACUUM INTO` copies the database while it is in use.** Tried with our driver: 150,000
  messages (74 MB) took 0.15 s, 3,490 writes went on meanwhile, and the slowest waited 8 ms. The
  copy passed `PRAGMA integrity_check`, and its search index worked.
- **The copy gets the rights 0644.** `protect` in `internal/db` only looks after the database
  itself.
- The copy has everything that Scrinium stores: users, sealed passwords, drafts, the outbox,
  shares, and every event and contact as the calendar server sent it (`dav_objects.data`). It does
  not have the secret key, on purpose.
- Mail is not in it, apart from the lists: it is on the mail servers, and is loaded again.
- Radicale's volume has its users and the calendars themselves. Scrinium's container does not see
  it.
- The container has a read-only root filesystem and no shell. `podman exec scrinium /scrinium …`
  works.

## Making one

- **`scrinium backup [file]`**, also while Scrinium runs. Without a file, it goes to stdout, so
  that `podman exec scrinium /scrinium backup > file` works. Progress and errors go to stderr.
- **By itself:** with `SCRINIUM_BACKUP_DIR`, Scrinium makes one every night and keeps the last
  seven (`SCRINIUM_BACKUP_KEEP`). It is a goroutine, as everything in the background. A missed
  night is made up for at the next start. The files are named `scrinium-2026-12-26.db`.
- It is written next to its place and renamed when it is complete, with the rights 0600 from the
  beginning. Too little room is found out before, not by a full disk. Only files with exactly such
  names are ever deleted.
- **Each one is checked** right after it was made: `integrity_check`, the version of the schema,
  and the number of users.
- Administrators see in the settings when the last one was made, and what went wrong. A failure is
  also in the log.

## Going back

- **`scrinium restore <file>`** only while Scrinium is stopped. It finds that out by itself, and
  refuses otherwise.
- It checks the file first, says what is in it (date, version, users), and asks for a yes. The
  database that is there is kept next to it under another name, never overwritten.
- A backup from a newer version is refused. One from an older version is brought up to date by the
  migrations, as at every start.
- **It says whether the key fits,** by opening one sealed password without showing it. Without the
  key, all mail passwords have to be entered again.

## What must not come back

A restored database is from yesterday, but the world is not.

- **The outbox:** what was waiting then may have gone out since. Nothing of it is sent by itself:
  all of it gets the state `unclear`, and the user decides.
- **Logins:** all sessions, devices for notifications and open invitations end. Somebody may have
  been logged out since for a good reason.
- **Shares, locked and deleted users, changed passwords** are as they were at that time. The
  command lists shares and users that are in the backup but not in the database that is there, and
  says so for administrators.
- Reminders that are over do not come.

## Calendars and contacts

- Radicale stays the source of truth, and its volume needs its own backup. The docs show it
  together with this one, with a unit and a timer for systemd.
- **If Radicale's volume is lost,** `scrinium export --from <backup> <user>` writes the ZIP with
  all calendars and address books that the settings also offer (`internal/transfer`). The user
  imports it there. There is no second way to write to Radicale.

## Security

- A backup is as sensitive as the database. The docs say so, and that the key belongs somewhere
  else.
- Nothing in the log or on the screen shows addresses, subjects or anything sealed.
- There is no download in the browser: an open session would be enough to take everything of
  everybody.

## Out of scope

Encrypting backups, copying them to other computers, backing up Radicale from Scrinium, backing up
mail, restoring a single user or a single thing.

## New dependencies allowed

None.

## Tests

- A backup while another process writes all the time, and one while a migration runs.
- There and back: the same rows in every table except those that must not come back.
- A full disk, a directory that cannot be written, a file that is cut off, no database at all, one
  of a newer version, a wrong key.
- Keeping seven: other files in the directory stay, also with similar names.
- Restoring while Scrinium runs is refused, also if it runs in another container on the same
  volume.
- A message in the outbox of the backup is not sent. A session from the backup does not log in.
- The rights of every file that is written.
- Manual test with the pod: backup by timer, losing both volumes, and getting everything back.
