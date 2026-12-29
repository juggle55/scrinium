# Backup (M13)

`internal/backup` copies the database while Scrinium runs, and puts a copy back. For users of it, see
`docs/backup.md`.

- **Making one:** `VACUUM INTO` over a connection of its own, which reads one state while others
  write. SQLite writes into an empty file that exists already with the rights 0600. The copy says when
  it was made (`backup_made_at` in `settings`), is checked with `integrity_check`, and gets its name last.
- **Every night** (`Keeper`): a goroutine that looks every ten minutes whether there is a file for the last
  night, so a missed one is made up for. Only files with exactly its own names are deleted, and only after
  a new one is complete. After an error it waits an hour. Administrators see the state, never the files.
- **Who uses the database:** `db.Open` holds a shared lock on `scrinium.db.lock` until it is closed (`Close` waits for
  what Go still ends in the background),
  `db.Reserve` an exclusive one. It is a file of its own, because closing any handle of the database would
  end the locks of SQLite. It works between containers. Earlier versions do not know it, so `Reserve`
  also tries to leave the WAL mode, which SQLite allows only without other connections.
- **Restoring** works on a copy next to the database: checked, brought up to date by the migrations, changed,
  and then exchanged by renaming. The backup itself never changes. The old database is kept; its `-wal`
  file is moved first, because a new database must never find an old one.
- **What does not come back** (`prepare`): logins, devices, invitations. Everything unsent in the outbox
  becomes `unclear`. Ids jump ahead by a million, because pages that are still open remember them.
- **What is compared** with the database that is there, if it can be read: who was locked or deleted since comes back
  locked, unless nobody could manage the users then. Shares and administrators are only named. Users
  are the same if id and time of creation are; if none is, it is another installation, and nothing is compared.
- **The key** is compared by its id in the sealed values (`Box.Matches`). Nothing is opened.
- **Radicale** is not Scrinium's to back up. If its volume is lost, `scrinium export --from` reads
  `dav_objects` of a backup, and the user imports the file. A running Scrinium is no help then: its sync
  empties the cache.
