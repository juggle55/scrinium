# The database

One SQLite file, `scrinium.db`, with everything that Scrinium knows. This page says what each table is for,
and why it is as it is. **A new table gets a line here;** `TestEveryTableIsDescribed` in `internal/db` finds one that is missing.
How the parts use it is on the pages in [`architecture/`](architecture.md#topics), and making copies of it in
[Backup](backup.md).

- [What can be thrown away](#what-can-be-thrown-away)
- [The tables](#the-tables)
- [Rules](#rules)
- [Changing the schema](#changing-the-schema)
- [How it runs](#how-it-runs)
- [What was looked at and stays](#what-was-looked-at-and-stays)

## What can be thrown away

**Cache** means that the rows come from a mail or calendar server and are loaded again if they are gone. **Only
copy** means that they exist nowhere else: what users write, choose and share, their logins, and what Scrinium has to
remember. A mistake in a migration of the first costs time, one in the second costs somebody's work.

```mermaid
flowchart LR
    users --> sessions --> push_devices
    users --> accounts & drafts & shares & templates & tags
    accounts --> logins & mail_settings & dav_settings & account_pictures
    accounts --> senders & later & awaited & draft_copies & outbox
    drafts --> uploads & draft_sync
    accounts --> mailboxes --> messages
    accounts --> conversation_ids & addresses
    accounts & users --> dav_collections --> dav_objects
    dav_collections --> subscriptions
    dav_objects --> events & tasks & contacts & contact_groups
    events --> event_texts
    contacts --> contact_emails & contact_categories
    contact_groups --> contact_group_members

    classDef cache fill:#dbeafe,stroke:#3b82f6,color:#111
    classDef only fill:#fde68a,stroke:#b45309,color:#111
    classDef both fill:#e9d5ff,stroke:#7e22ce,color:#111
    class mailboxes,messages,conversation_ids,addresses,dav_objects,events,tasks,contacts,contact_groups,event_texts,contact_emails,contact_categories,contact_group_members cache
    class users,sessions,push_devices,accounts,drafts,shares,templates,tags,logins,mail_settings,dav_settings,account_pictures,senders,later,awaited,draft_copies,draft_sync,outbox,uploads,subscriptions only
    class dav_collections both
```

Blue is cache, yellow the only copy, and purple has both. An arrow means that the rows go with what they belong to
(`ON DELETE CASCADE`), except from `accounts` to `outbox`: an account cannot be deleted while something is unsent. Tables
that hang only from `users` are left out. `dav_collections` hangs from an account, or, for a calendar from an address, from its user.

## The tables

Sizes are for 50,000 messages, 5,000 events and 700 contacts with small photos, 75 MB in all.

### Users and logins: the only copy

| Table | What for | Belongs to | How large, and what cleans it up |
|-------|----------|------------|----------------------------------|
| `users` | who can log in: name, password, administrator, locked | – | a row each |
| `user_settings` | what users choose for themselves | user | exactly one each, by a trigger |
| `reminder_state` | how far the reminders are, and the time zone that the last device said | user | exactly one each, by a trigger |
| `user_invitations` | the link to choose a password | user | at most one each. Does not come back from a backup |
| `sessions` | logged-in browsers | user | expired ones every hour. Does not come back from a backup |
| `browsers` | browsers that someone has used before | user | old ones every hour |
| `passkeys` | public keys | user | a few |
| `second_factors` | the key of an app for codes, encrypted, and which code was used last | user | none or one |
| `recovery_codes` | hashes of codes for when the app is lost. A restored backup has none | user | up to 10 |
| `pgp_keys` | the user's own keys for encrypted mail. The private one is locked with a passphrase, and encrypted on top of that | user | a few |
| `pgp_others` | public keys of others, one for each address | user | as many as somebody adds |
| `push_devices` | browsers that want notifications | session | goes with the session |
| `push_key` | the key that signs notifications | everyone | one row |
| `shown_reminders` | which reminders were shown | user | once the event is over |
| `settings` | what is about the whole installation: `last_user_id` and, in a backup, `backup_made_at` | everyone | two rows |
| `schema_migrations` | which migrations have run | everyone | a row each |

### Accounts and their logins: the only copy

An account is what the user sees and owns. It has mail, calendars and contacts, or both, and says nothing about servers.

| Table | What for | Belongs to | How large, and what cleans it up |
|-------|----------|------------|----------------------------------|
| `accounts` | name, colour, icon, place in the order, how often to look, and whether it is paused or read-only | user | a row each |
| `account_pictures` | the picture on the round button, as PNG of 160 pixels | account | one for each that has one, up to 110 kB |
| `logins` | how Scrinium signs in: user name, sealed secret, and the places that it was entered for | account | one or two each. Mail and calendars can share one |
| `mail_settings` | the address, the servers, and what is only about mail: folders by name, what was last seen of the rules | account | a row for each that has mail |
| `dav_settings` | the address of the calendar server, or that it is the built-in one | account | a row for each that has calendars and contacts |

### Mail

| Table | | What for | Belongs to | How large, and what cleans it up |
|-------|-|----------|------------|----------------------------------|
| `senders` | only copy | addresses to write from, with name and signature. The first is that of `mail_settings`, kept by triggers | account | a few |
| `mailboxes` | cache | folders, and how far each is synced | account | with the folder on the server. What is shared with it goes too |
| `messages` | cache | what lists show of a message | folder | 16 MB, and 9 MB for its indexes. With the message on the server |
| `message_search` | cache | index of texts | message. New ones and previews by `Store` in `internal/mail/cache`, deleting by a trigger | 28 MB, the largest of all: trigrams find parts of words |
| `conversation_ids` | cache | which message ids belong together | account | 5 MB. Once a day, those of conversations without any message |
| `addresses` | cache | suggestions while writing | account | 1 MB. Stays when the message goes, on purpose |
| `seen_here` | only copy | what someone has read where Scrinium must not say so on the server | user, message | with the message |
| `seen_again` | only copy | `seen_here` of a folder that the server has given new UIDs | mailbox, user | until the messages of the folder are loaded again. Names them by Message-ID |
| `image_senders` | only copy | whose images are loaded without asking | user | has a limit |
| `unsubscribed` | only copy | which newsletters someone has ended | user | a row each |
| `drafts` | only copy | what is being written | user | those nobody typed into after a day, those with a newer version elsewhere after a week, once the user writes again |
| `draft_sync` | only copy | how the copy of a draft on the mail server is doing: what was copied, what to tell the user, and whether another program has a newer version | draft | exactly one each, by a trigger |
| `uploads` | only copy | attachments and images of drafts | draft | as large as the files |
| `draft_copies` | only copy | where copies of drafts are on the servers | account | once they are deleted there. Outlives the draft |
| `outbox` | only copy | what is on its way | user | once it is sent |
| `templates` | only copy | texts for messages | user | has a limit |
| `tags` | only copy | names and colours of tags. Which message has one is on the mail server, as a keyword | user | has a limit |
| `later` | only copy | when messages come back that were put away | account | 30 days after they are back |
| `awaited` | only copy | which sent messages wait for an answer | account | with the answer, or when the user ends it |

### Calendar and contacts

| Table | | What for | Belongs to | How large, and what cleans it up |
|-------|-|----------|------------|----------------------------------|
| `dav_collections` | both | calendars, task lists and address books. `hidden`, `user_read_only` and the row of a subscribed calendar are the only copy | account, or user | with the collection on the server |
| `subscriptions` | only copy | the address of a calendar that is no one's on the server, and how loading it went | collection | a row each |
| `dav_objects` | cache | events, tasks and contacts as the server has them | collection | a few KB each, contacts with photos up to 1 MB. Never read it for a list |
| `events` | cache | when an event takes place | object | |
| `event_texts`, `event_search` | cache | what the search looks at | event | |
| `tasks`, `task_search` | cache | whether a task is done, and its texts | object | |
| `tasks_to_read` | cache | tasks from before 0034, for an update | object | empty after the first start |
| `contacts` | cache | what lists show of a contact | object | |
| `contact_emails`, `contact_words`, `contact_search` | cache | addresses and names for suggestions and the search | contact | |
| `contact_categories` | cache | the groups that a contact names itself | contact | |
| `contact_groups`, `contact_group_members` | cache | contacts that are a list of others | object | |
| `not_duplicates` | only copy | which contacts look the same, but are not | user | a pair each. Names contacts by UID, to outlive the cache |

### Sharing: the only copy

| Table | What for | Belongs to | How large, and what cleans it up |
|-------|----------|------------|----------------------------------|
| `shares` | who shares what with whom, and what the other one has chosen for it | owner, grantee and target | a row each |
| `ended_shares` | shares of folders that have ended because another program has deleted or replaced the folder | owner, account and grantee | until the owner has read it |
| `share_log` | what others have changed | owner | after 90 days. Outlives the share, so it has names of that time |

**Views:** `collections` (`dav_collections`, and whether something can be changed there: that takes the server, the user and the account to agree), `working_admins` (who can manage users), `working_shares` (shares that count, because nobody is locked), and
`message_search_source` (what the index has of a message).

## Rules

- **What must never be is refused by the database,** not only by Go: `CHECK` for values from a list, `NOT NULL`, `UNIQUE`,
  foreign keys. A list that Go and SQL both have is a `CHECK` with a name (`settings_color_mode`), so that the error says
  which. What changes without a migration stays free text: languages, themes.
- **No value** is `NULL` where the row refers to something or where "nobody has looked yet" is not the same as "there is none"
  (`messages.snippet`, `contacts.birthday`, `senders.name`), and for every time that there is not. Everywhere else it is an empty text or 0.
- **Every time is an `INTEGER` with Unix milliseconds,** and `NULL` if there is none: `db.Time` and `db.MaybeTime` in Go, which sqlc uses for these columns. A check keeps out texts and seconds,
  and `TestEveryTimeHasOneForm` fails for a new column without them. Mail times have no fractions of a second, because lists are paged by the time as the browser has it. A day is no time and stays
  a text (`mail_settings.reply_from` and `reply_until`, `contacts.birthday`), and so do `schema_migrations.applied_at` and `backup_made_at` in `settings`, which are read before an update.
- **Ids that a browser remembers** are never used again: `AUTOINCREMENT`, and `settings.last_user_id` for users.
- **A table is divided where its parts are written by other code at other times,** and not because it is long. What is always read and written together stays together. So settings are not next to the
  password, and the sync of drafts does not touch the table with the only copy of their text. `mail_settings` stays whole: it has nothing that exists nowhere else, and is read as one. So does `outbox`: the
  message and its state have to fit together, or something would go out twice or never. With 20 MB, each change of the state writes the message again, which takes 45 ms and is rare.
- **A part that always has to be there comes by a trigger** (`users_begin`, `drafts_begin`, and `senders_add` for the first address), so no query has to think of one that is missing.
- **Something is in two places** only if a trigger, a generated column or one single function keeps them together, and it says so
  here:
  - `mail_settings.email` and the first of `senders`: triggers.
  - `dav_collections.user_id` repeats the owner of the account, so that queries can start with the collections of a user. Without
    it, SQLite would read those of all users. A foreign key over both columns refuses any other user.
  - `message_search` repeats the texts of `messages`, for the search: a trigger for what is deleted, and for all else the four functions of `Store` that [Search](architecture/search.md) names.
  - `messages.seen`, `flagged` and `keywords` repeat `flags`, for the indexes. `Store.Save` and `Store.UpdateFlags` write all four. `keywords` has only what can be a tag.
  - `collection_id` in `events`, `tasks`, `contacts` and `contact_groups` repeats that of the object, for the indexes. An object never
    changes its collection: moving makes a new one.
  - `shares.owner_id` repeats the owner of the target: a trigger refuses any other.
- **Foreign keys** have an index on their side, unless the table is small: `drafts.account_id`, `seen_here.user_id`,
  `user_settings.invitation_calendar` and `user_invitations.created_by` are only looked at when an account, a user or a calendar is deleted.
- **No query reads a whole large table.** `TestNoQueryReadsALargeTable` asks SQLite for its plan of each, and lists the exceptions with the
  reason. Queries about a user's calendars and contacts start with `dav_collections` and go on with `CROSS JOIN`. Otherwise SQLite
  starts with the objects, and reads those of all users.

## Changing the schema

- **Only new files** at the end of `internal/db/migrations`. Released ones are never edited.
- **All or nothing:** everything that is pending runs in one transaction. After a mistake, a full disk or a power failure there is the old
  state, and the older version of Scrinium still starts with it.
- **Foreign keys are off meanwhile,** and checked before the end. With them, `DROP TABLE` would delete all that refers to a table that is
  only being built anew. So nothing cascades in a migration: it deletes by itself what belongs to a row.
- **A new `CHECK` needs no new table:** `ALTER TABLE … ADD CONSTRAINT … CHECK (…)`. It fails if a row does not fit. `DROP CONSTRAINT` and `DROP COLUMN` do not need one either, so 0055 has divided tables without copying a text.
- **Where the only copy of something moves, count it** before and after in the migration, and let a `CHECK` end the update if anything is missing, see 0055.
- **What does not fit is repaired before, and counted:** the `UPDATE` is in the migration, and `internal/db/repairs.go` has a query for each,
  whose number goes to the log.
- **A migration can go on in Go** (`steps` in `internal/db/secrets.go`), in the same transaction, for what SQL cannot do. Secrets are sealed
  with their row, so moving one means opening and sealing it again.
- **That needs the secret key,** which everyone who opens the database hands over (`db.WithKey`). Without a key, an update that has passwords to move
  changes nothing (`db.ErrKeyNeeded`). Those that another key has sealed could not be read before either: they are left out, counted in the log, and
  entered again. Only copies of a backup go on without a key (`db.Without`), because the backup still has them.
- **An older Scrinium does not open a newer database** (`db.ErrNewer`), from the version with migration 0043 on. The way back is a
  backup from before the update.
- **Tests:** `dbtest.Filled` makes databases of earlier versions with something in every table, and `TestUpdateLosesNothing` compares them row
  by row. A new table gets rows in `filling` there, and in `everything` in `internal/auth/users_test.go`.
- With 50,000 messages, the update from v0.13.0 takes 0.2 seconds. Nothing is loaded again. Measure again with
  `SCRINIUM_MEASURE=1 go test ./internal/db -run MeasureUpdate -v`.

## How it runs

- **One connection,** so one thing at a time, reading or writing. It is enough while transactions are short: nothing waits for a server inside
  of one, and large changes go in steps. See [Mail](architecture/mail.md) for numbers.
- **`journal_mode=WAL`** and **`synchronous=NORMAL`:** after a power failure, the last moments may be missing, but nothing is damaged.
  **`foreign_keys`**, **`recursive_triggers`** (for the index of texts) and **`busy_timeout`** are in `internal/db/driver.go`.
- **`journal_size_limit`** of 16 MB: the `-wal` file grows with a large change, 63 MB for deleting a user, and is cut again with the next one.
- **Space after deleting** stays in the file, and SQLite fills it again. If more than half of the file and at least 50 MB are empty when Scrinium
  starts, it builds the file anew (`db.Shrink`): from 97 to 19 MB in 65 ms. Backups never have empty space.
- **What was deleted can be found in the file** until it is overwritten, with tools for that. Whoever can read the file can
  read everything else in it, too.
- **A full disk:** SQLite refuses the change, and everything is as before. Users read that the disk is full (`db.IsFull`), and the syncs
  try again later. Lists and reading go on, and deleting makes room again.
- **Deleting** a user with 40,000 messages takes 1.7 seconds, an account with 13,000 half a second, and everyone waits meanwhile.

## What was looked at and stays

From task 59, with the reasons, so that nobody has to look again:

- **No statistics for SQLite** (`ANALYZE`, `PRAGMA optimize`): plans would depend on what is in the database, and a query that is fast in a test
  could be slow for someone else. Now they are the same everywhere, and can be tested.
- **Booleans are plain integers,** without `CHECK (x IN (0, 1))`: only typed Go code writes them. `STRICT` tables would need all
  tables to be built anew, for the same reason.
- **Ids are `int64` in Go,** not a type for each kind. They all come through `internal/access`, which asks for the kind, and the route test calls
  every route with ids of someone else.
- **`later.cached_id` and `draft_sync.superseded_by` refer to nothing by a foreign key,** because they have to outlive what they name. The same goes for the
  target in `share_log`.
- **`later.due_at`** is when a message comes back, and later when it came back. Nothing needs both.
- **`push_devices.user_id`** is that of its session. Both are written by one function from the same login.
- **`Address` and `Suggestion`** look the same in the API, but only by accident: one is from a message, the other a guess.
- **The state of a sync** is in memory, for mail as for calendars. After a restart everything is compared anyway, and a login that was refused is tried
  three times more. What has to last is in the rows it is about: `last_synced_at` of folders, and the tokens of collections.
- **`logins` has no server for the OAuth provider.** Its id says it all: the addresses are in `internal/oauth`.
- **`accounts.updated_at`** and `users.updated_at` are written and never read, except by people who look for a mistake.
- **`Status.schemaVersion`** is read by no page, but by people who look for a mistake.
- **The slowest queries** are those that look for text in `addresses` (2.5 ms) and for the newest messages for previews (5 ms), and stay that way.

| Query, with 50,000 messages | Before | After |
|---|---|---|
| messages that came back (`MarkReturned`), 20 of them | 7.5 ms | 0.3 ms |
| open tasks | 1.7 ms | 0.15 ms |
| events of six weeks | 1.8 ms | 1.1 ms |
| birthdays | 0.41 ms | 0.33 ms |
