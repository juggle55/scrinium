-- 0054: one form for times. Every time is an INTEGER with Unix milliseconds, and NULL if there is none. Until now there were
-- texts with and without milliseconds, and Unix seconds.
--
-- A day is no time, so mail_settings.reply_from and reply_until and contacts.birthday stay texts. So do schema_migrations.applied_at and
-- backup_made_at in settings, which are read before the database is up to date.
--
-- SQLite takes "now" and "12:00" for times, too, so only what looks like one of ours is read. What else may stand there is said
-- with each column, and counted in repairs.go. The checks keep out texts and seconds, but for what can be from any time.

-- Whatever names a table has to go before it. All of it comes back at the end, as it was.
DROP TRIGGER message_search_insert;
DROP TRIGGER message_search_delete;
DROP TRIGGER message_search_update;
DROP TRIGGER users_keep_last_id;
DROP TRIGGER shares_stay_where_they_are;
DROP TRIGGER task_search_delete;
DROP TRIGGER shares_only_ones_own;
DROP VIEW message_search_source;
DROP VIEW working_admins;
DROP VIEW working_shares;
DROP VIEW collections;

-- When a user wanted reminders first, and up to where they were looked for.
CREATE TABLE users_new (
    id                   INTEGER PRIMARY KEY,
    name                 TEXT    NOT NULL COLLATE NOCASE UNIQUE,
    password_hash        TEXT    NOT NULL,
    created_at           INTEGER NOT NULL DEFAULT (CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER)) CHECK (created_at BETWEEN 100000000000 AND 253402300799999),
    updated_at           INTEGER NOT NULL DEFAULT (CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER)) CHECK (updated_at BETWEEN 100000000000 AND 253402300799999),
    mark_seen_on_open    INTEGER NOT NULL DEFAULT 1,
    language             TEXT    NOT NULL DEFAULT '',
    contact_order        TEXT    NOT NULL DEFAULT 'last',
    invitation_calendar  INTEGER REFERENCES dav_collections (id) ON DELETE SET NULL,
    notify_detail        TEXT    NOT NULL DEFAULT 'subject',
    reminders            INTEGER NOT NULL DEFAULT 0,
    unread_badge         INTEGER NOT NULL DEFAULT 1,
    time_zone            TEXT    NOT NULL DEFAULT '',
    reminders_since      INTEGER CHECK (reminders_since BETWEEN 100000000000 AND 253402300799999),
    reminders_checked_at INTEGER CHECK (reminders_checked_at BETWEEN 100000000000 AND 253402300799999),
    conversations        INTEGER NOT NULL DEFAULT 1,
    formatting           INTEGER NOT NULL DEFAULT 0,
    undo_seconds         INTEGER NOT NULL DEFAULT 10,
    passkey_handle       BLOB,
    admin                INTEGER NOT NULL DEFAULT 0,
    locked               INTEGER NOT NULL DEFAULT 0,
    theme                TEXT    NOT NULL DEFAULT '',
    color_mode           TEXT    NOT NULL DEFAULT 'system',
    birthdays            INTEGER NOT NULL DEFAULT 0,
    birthdays_hidden     INTEGER NOT NULL DEFAULT 0,
    birthdays_remind     TEXT    NOT NULL DEFAULT '' CHECK (birthdays_remind IN ('', 'day', 'dayBefore')),
    tasks_in_calendar    INTEGER NOT NULL DEFAULT 1,
    sync_folders_minutes INTEGER NOT NULL DEFAULT 5 CONSTRAINT users_sync_folders CHECK (sync_folders_minutes IN (1, 2, 5, 15, 30, 60)),
    sync_dav_minutes     INTEGER NOT NULL DEFAULT 2 CONSTRAINT users_sync_dav CHECK (sync_dav_minutes IN (1, 2, 5, 15, 30, 60)),
    sync_feeds_minutes   INTEGER NOT NULL DEFAULT 0 CONSTRAINT users_sync_feeds CHECK (sync_feeds_minutes IN (0, 60, 360, 1440)),
    CONSTRAINT users_contact_order CHECK (contact_order IN ('last', 'first')),
    CONSTRAINT users_notify_detail CHECK (notify_detail IN ('subject', 'sender', 'none')),
    CONSTRAINT users_color_mode CHECK (color_mode IN ('system', 'light', 'dark'))
);
INSERT INTO users_new (id, name, password_hash, mark_seen_on_open, language, contact_order, invitation_calendar, notify_detail, reminders, unread_badge, time_zone, conversations, formatting, undo_seconds, passkey_handle, admin, locked, theme, color_mode, birthdays, birthdays_hidden, birthdays_remind, tasks_in_calendar, sync_folders_minutes, sync_dav_minutes, sync_feeds_minutes, created_at, updated_at, reminders_since, reminders_checked_at)
SELECT id, name, password_hash, mark_seen_on_open, language, contact_order, invitation_calendar, notify_detail, reminders, unread_badge, time_zone, conversations, formatting, undo_seconds, passkey_handle, admin, locked, theme, color_mode, birthdays, birthdays_hidden, birthdays_remind, tasks_in_calendar, sync_folders_minutes, sync_dav_minutes, sync_feeds_minutes,
    COALESCE(iif(created_at LIKE '____-__-__T%Z' AND created_at > '1974', CAST(round(unixepoch(created_at, 'subsec') * 1000) AS INTEGER), NULL), CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER)),
    COALESCE(iif(updated_at LIKE '____-__-__T%Z' AND updated_at > '1974', CAST(round(unixepoch(updated_at, 'subsec') * 1000) AS INTEGER), NULL), CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER)),
    iif(reminders_since BETWEEN 100000000 AND 253402300799, reminders_since * 1000, NULL),
    iif(reminders_checked_at BETWEEN 100000000 AND 253402300799, reminders_checked_at * 1000, NULL)
FROM users ORDER BY id;
DROP TABLE users;
ALTER TABLE users_new RENAME TO users;
CREATE UNIQUE INDEX users_by_passkey_handle ON users (passkey_handle);

-- A login that nobody can tell the end of is over.
CREATE TABLE sessions_new (
    id           INTEGER PRIMARY KEY,
    token_hash   BLOB    NOT NULL UNIQUE,
    user_id      INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at   INTEGER NOT NULL CHECK (created_at BETWEEN 100000000000 AND 253402300799999),
    last_seen_at INTEGER NOT NULL CHECK (last_seen_at BETWEEN 100000000000 AND 253402300799999),
    expires_at   INTEGER NOT NULL CHECK (expires_at BETWEEN 100000000000 AND 253402300799999),
    user_agent   TEXT    NOT NULL DEFAULT '',
    method       TEXT    NOT NULL DEFAULT 'password' CHECK (method IN ('password', 'passkey')),
    confirmed_at INTEGER CHECK (confirmed_at BETWEEN 100000000000 AND 253402300799999)
);
INSERT INTO sessions_new (id, token_hash, user_id, user_agent, method, created_at, last_seen_at, expires_at, confirmed_at)
SELECT id, token_hash, user_id, user_agent, method,
    COALESCE(iif(created_at LIKE '____-__-__T%Z' AND created_at > '1974', CAST(round(unixepoch(created_at, 'subsec') * 1000) AS INTEGER), NULL), CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER)),
    COALESCE(iif(last_seen_at LIKE '____-__-__T%Z' AND last_seen_at > '1974', CAST(round(unixepoch(last_seen_at, 'subsec') * 1000) AS INTEGER), NULL), CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER)),
    COALESCE(iif(expires_at LIKE '____-__-__T%Z' AND expires_at > '1974', CAST(round(unixepoch(expires_at, 'subsec') * 1000) AS INTEGER), NULL), 100000000000),
    iif(confirmed_at LIKE '____-__-__T%Z' AND confirmed_at > '1974', CAST(round(unixepoch(confirmed_at, 'subsec') * 1000) AS INTEGER), NULL)
FROM sessions ORDER BY id;
DROP TABLE sessions;
ALTER TABLE sessions_new RENAME TO sessions;
CREATE INDEX sessions_by_user ON sessions (user_id);
CREATE INDEX sessions_by_expires ON sessions (expires_at);

CREATE TABLE browsers_new (
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash BLOB    NOT NULL,
    last_login INTEGER NOT NULL CHECK (last_login BETWEEN 100000000000 AND 253402300799999),
    PRIMARY KEY (user_id, token_hash)
) WITHOUT ROWID;
INSERT INTO browsers_new (user_id, token_hash, last_login)
SELECT user_id, token_hash,
    COALESCE(iif(last_login LIKE '____-__-__T%Z' AND last_login > '1974', CAST(round(unixepoch(last_login, 'subsec') * 1000) AS INTEGER), NULL), 100000000000)
FROM browsers;
DROP TABLE browsers;
ALTER TABLE browsers_new RENAME TO browsers;

CREATE TABLE passkeys_new (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id       INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    credential_id BLOB    NOT NULL UNIQUE,
    public_key    BLOB    NOT NULL, -- DER SubjectPublicKeyInfo
    algorithm     INTEGER NOT NULL, -- of COSE: -7, -8 or -257
    rp_id         TEXT    NOT NULL, -- the domain it belongs to for good
    counter       INTEGER NOT NULL DEFAULT 0,
    copied        INTEGER NOT NULL DEFAULT 0, -- the counter once went backwards
    name          TEXT    NOT NULL,
    created_at    INTEGER NOT NULL CHECK (created_at BETWEEN 100000000000 AND 253402300799999),
    last_used_at  INTEGER CHECK (last_used_at BETWEEN 100000000000 AND 253402300799999)
);
INSERT INTO passkeys_new (id, user_id, credential_id, public_key, algorithm, rp_id, counter, copied, name, created_at, last_used_at)
SELECT id, user_id, credential_id, public_key, algorithm, rp_id, counter, copied, name,
    COALESCE(iif(created_at LIKE '____-__-__T%Z' AND created_at > '1974', CAST(round(unixepoch(created_at, 'subsec') * 1000) AS INTEGER), NULL), CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER)),
    iif(last_used_at LIKE '____-__-__T%Z' AND last_used_at > '1974', CAST(round(unixepoch(last_used_at, 'subsec') * 1000) AS INTEGER), NULL)
FROM passkeys ORDER BY id;
DELETE FROM sqlite_sequence WHERE name = 'passkeys_new';
INSERT INTO sqlite_sequence (name, seq) SELECT 'passkeys_new', seq FROM sqlite_sequence WHERE name = 'passkeys';
DROP TABLE passkeys;
ALTER TABLE passkeys_new RENAME TO passkeys;
CREATE INDEX passkeys_by_user ON passkeys (user_id);

CREATE TABLE second_factors_new (
    user_id    INTEGER PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    key_enc    BLOB    NOT NULL, -- sealed with the secret key
    last_step  INTEGER NOT NULL, -- of the last code that was used, so that none works twice
    created_at INTEGER NOT NULL CHECK (created_at BETWEEN 100000000000 AND 253402300799999)
);
INSERT INTO second_factors_new (user_id, key_enc, last_step, created_at)
SELECT user_id, key_enc, last_step,
    COALESCE(iif(created_at LIKE '____-__-__T%Z' AND created_at > '1974', CAST(round(unixepoch(created_at, 'subsec') * 1000) AS INTEGER), NULL), CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER))
FROM second_factors ORDER BY user_id;
DROP TABLE second_factors;
ALTER TABLE second_factors_new RENAME TO second_factors;

-- So is an invitation. One that was used stays used.
CREATE TABLE user_invitations_new (
    user_id    INTEGER PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    token_hash BLOB    NOT NULL UNIQUE,
    created_by INTEGER REFERENCES users (id) ON DELETE SET NULL, -- NULL: on the command line, or by someone who is gone
    created_at INTEGER NOT NULL CHECK (created_at BETWEEN 100000000000 AND 253402300799999),
    expires_at INTEGER NOT NULL CHECK (expires_at BETWEEN 100000000000 AND 253402300799999),
    used_at    INTEGER CHECK (used_at BETWEEN 100000000000 AND 253402300799999)
);
INSERT INTO user_invitations_new (user_id, token_hash, created_by, created_at, expires_at, used_at)
SELECT user_id, token_hash, created_by,
    COALESCE(iif(created_at LIKE '____-__-__T%Z' AND created_at > '1974', CAST(round(unixepoch(created_at, 'subsec') * 1000) AS INTEGER), NULL), CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER)),
    COALESCE(iif(expires_at LIKE '____-__-__T%Z' AND expires_at > '1974', CAST(round(unixepoch(expires_at, 'subsec') * 1000) AS INTEGER), NULL), 100000000000),
    iif(used_at = '', NULL, COALESCE(iif(used_at LIKE '____-__-__T%Z' AND used_at > '1974', CAST(round(unixepoch(used_at, 'subsec') * 1000) AS INTEGER), NULL), CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER)))
FROM user_invitations ORDER BY user_id;
DROP TABLE user_invitations;
ALTER TABLE user_invitations_new RENAME TO user_invitations;

CREATE TABLE pgp_keys_new (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id     INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    fingerprint TEXT    NOT NULL,
    public_key  BLOB    NOT NULL,
    key_enc     BLOB    NOT NULL,
    created_at  INTEGER NOT NULL CHECK (created_at BETWEEN 100000000000 AND 253402300799999),
    UNIQUE (user_id, fingerprint)
);
INSERT INTO pgp_keys_new (id, user_id, fingerprint, public_key, key_enc, created_at)
SELECT id, user_id, fingerprint, public_key, key_enc,
    COALESCE(iif(created_at LIKE '____-__-__T%Z' AND created_at > '1974', CAST(round(unixepoch(created_at, 'subsec') * 1000) AS INTEGER), NULL), CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER))
FROM pgp_keys ORDER BY id;
DELETE FROM sqlite_sequence WHERE name = 'pgp_keys_new';
INSERT INTO sqlite_sequence (name, seq) SELECT 'pgp_keys_new', seq FROM sqlite_sequence WHERE name = 'pgp_keys';
DROP TABLE pgp_keys;
ALTER TABLE pgp_keys_new RENAME TO pgp_keys;

CREATE TABLE pgp_others_new (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id     INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    address     TEXT    NOT NULL CONSTRAINT pgp_others_address CHECK (address <> '' AND address = lower(address)),
    fingerprint TEXT    NOT NULL,
    public_key  BLOB    NOT NULL,
    source      TEXT    NOT NULL CONSTRAINT pgp_others_source CHECK (source IN ('file', 'mail', 'domain')),
    verified    BOOLEAN NOT NULL DEFAULT 0, -- the user has compared the fingerprint
    added_at    INTEGER NOT NULL CHECK (added_at BETWEEN 100000000000 AND 253402300799999),
    UNIQUE (user_id, address)
);
INSERT INTO pgp_others_new (id, user_id, address, fingerprint, public_key, source, verified, added_at)
SELECT id, user_id, address, fingerprint, public_key, source, verified,
    COALESCE(iif(added_at LIKE '____-__-__T%Z' AND added_at > '1974', CAST(round(unixepoch(added_at, 'subsec') * 1000) AS INTEGER), NULL), CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER))
FROM pgp_others ORDER BY id;
DELETE FROM sqlite_sequence WHERE name = 'pgp_others_new';
INSERT INTO sqlite_sequence (name, seq) SELECT 'pgp_others_new', seq FROM sqlite_sequence WHERE name = 'pgp_others';
DROP TABLE pgp_others;
ALTER TABLE pgp_others_new RENAME TO pgp_others;

CREATE TABLE push_devices_new (
    id               INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id          INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    session_id       INTEGER NOT NULL UNIQUE REFERENCES sessions (id) ON DELETE CASCADE,
    endpoint_hash    BLOB    NOT NULL UNIQUE,
    subscription_enc BLOB    NOT NULL,
    contact          TEXT    NOT NULL, -- Scrinium's own address, for the push service
    name             TEXT    NOT NULL,
    language         TEXT    NOT NULL, -- of the browser
    created_at       INTEGER NOT NULL CHECK (created_at BETWEEN 100000000000 AND 253402300799999)
);
INSERT INTO push_devices_new (id, user_id, session_id, endpoint_hash, subscription_enc, contact, name, language, created_at)
SELECT id, user_id, session_id, endpoint_hash, subscription_enc, contact, name, language,
    COALESCE(iif(created_at LIKE '____-__-__T%Z' AND created_at > '1974', CAST(round(unixepoch(created_at, 'subsec') * 1000) AS INTEGER), NULL), CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER))
FROM push_devices ORDER BY id;
DELETE FROM sqlite_sequence WHERE name = 'push_devices_new';
INSERT INTO sqlite_sequence (name, seq) SELECT 'push_devices_new', seq FROM sqlite_sequence WHERE name = 'push_devices';
DROP TABLE push_devices;
ALTER TABLE push_devices_new RENAME TO push_devices;
CREATE INDEX push_devices_by_user ON push_devices (user_id);

-- mark has a time in it that only has to be the same again, so it stays as it is.
CREATE TABLE shown_reminders_new (
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    mark       BLOB    NOT NULL,
    expires_at INTEGER NOT NULL CHECK (expires_at BETWEEN 100000000000 AND 253402300799999),
    at         INTEGER CHECK (at BETWEEN 100000000000 AND 253402300799999),
    again_at   INTEGER CHECK (again_at BETWEEN 100000000000 AND 253402300799999),
    PRIMARY KEY (user_id, mark)
) WITHOUT ROWID;
INSERT INTO shown_reminders_new (user_id, mark, expires_at, at, again_at)
SELECT user_id, mark,
    iif(expires_at BETWEEN 100000000 AND 253402300799, expires_at * 1000, CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER)),
    iif(at BETWEEN 100000000 AND 253402300799, at * 1000, NULL),
    iif(again_at BETWEEN 100000000 AND 253402300799, again_at * 1000, NULL)
FROM shown_reminders;
DROP TABLE shown_reminders;
ALTER TABLE shown_reminders_new RENAME TO shown_reminders;

CREATE TABLE templates_new (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name       TEXT    NOT NULL,
    subject    TEXT    NOT NULL,
    body       TEXT    NOT NULL,
    rich       TEXT, -- like that of drafts, NULL for plain text
    updated_at INTEGER NOT NULL CHECK (updated_at BETWEEN 100000000000 AND 253402300799999)
);
INSERT INTO templates_new (id, user_id, name, subject, body, rich, updated_at)
SELECT id, user_id, name, subject, body, rich,
    COALESCE(iif(updated_at LIKE '____-__-__T%Z' AND updated_at > '1974', CAST(round(unixepoch(updated_at, 'subsec') * 1000) AS INTEGER), NULL), CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER))
FROM templates ORDER BY id;
DELETE FROM sqlite_sequence WHERE name = 'templates_new';
INSERT INTO sqlite_sequence (name, seq) SELECT 'templates_new', seq FROM sqlite_sequence WHERE name = 'templates';
DROP TABLE templates;
ALTER TABLE templates_new RENAME TO templates;
CREATE INDEX templates_by_user ON templates (user_id);

CREATE TABLE unsubscribed_new (
    user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    list    TEXT    NOT NULL, -- its List-Id or the address of the sender, see mime.Message.List
    way     TEXT    NOT NULL CHECK (way IN ('oneClick', 'mail', 'page')), -- page: it was only opened
    at      INTEGER NOT NULL CHECK (at BETWEEN 100000000000 AND 253402300799999),
    PRIMARY KEY (user_id, list)
) WITHOUT ROWID;
INSERT INTO unsubscribed_new (user_id, list, way, at)
SELECT user_id, list, way,
    COALESCE(iif(at LIKE '____-__-__T%Z' AND at > '1974', CAST(round(unixepoch(at, 'subsec') * 1000) AS INTEGER), NULL), CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER))
FROM unsubscribed;
DROP TABLE unsubscribed;
ALTER TABLE unsubscribed_new RENAME TO unsubscribed;

CREATE TABLE accounts_new (
    id                   INTEGER PRIMARY KEY AUTOINCREMENT, -- never used again, because browsers remember them
    user_id              INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name                 TEXT    NOT NULL CONSTRAINT accounts_name CHECK (name <> ''),
    color                TEXT    NOT NULL, -- #rrggbb
    enabled              INTEGER NOT NULL DEFAULT 1, -- otherwise nothing is synced
    read_only            INTEGER NOT NULL DEFAULT 0, -- Scrinium changes nothing on its servers
    created_at           INTEGER NOT NULL DEFAULT (CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER)) CHECK (created_at BETWEEN 100000000000 AND 253402300799999),
    updated_at           INTEGER NOT NULL DEFAULT (CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER)) CHECK (updated_at BETWEEN 100000000000 AND 253402300799999),
    sync_folders_minutes INTEGER NOT NULL DEFAULT 0 CONSTRAINT accounts_sync_folders CHECK (sync_folders_minutes IN (0, 1, 2, 5, 15, 30, 60)),
    sync_dav_minutes     INTEGER NOT NULL DEFAULT 0 CONSTRAINT accounts_sync_dav CHECK (sync_dav_minutes IN (0, 1, 2, 5, 15, 30, 60)),
    position             INTEGER NOT NULL DEFAULT 0,
    icon                 TEXT    NOT NULL DEFAULT '' CONSTRAINT accounts_icon CHECK (icon IN (
    '', 'home', 'work', 'people', 'family', 'school', 'shop', 'travel', 'money', 'health', 'sport', 'music', 'star', 'globe', 'letter', 'tool', 'leaf',
    'gmail', 'outlook', 'posteo', 'mailboxorg', 'fastmail', 'gmx', 'webde')),
    UNIQUE (id, user_id)
);
INSERT INTO accounts_new (id, user_id, name, color, enabled, read_only, sync_folders_minutes, sync_dav_minutes, position, icon, created_at, updated_at)
SELECT id, user_id, name, color, enabled, read_only, sync_folders_minutes, sync_dav_minutes, position, icon,
    COALESCE(iif(created_at LIKE '____-__-__T%Z' AND created_at > '1974', CAST(round(unixepoch(created_at, 'subsec') * 1000) AS INTEGER), NULL), CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER)),
    COALESCE(iif(updated_at LIKE '____-__-__T%Z' AND updated_at > '1974', CAST(round(unixepoch(updated_at, 'subsec') * 1000) AS INTEGER), NULL), CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER))
FROM accounts ORDER BY id;
DELETE FROM sqlite_sequence WHERE name = 'accounts_new';
INSERT INTO sqlite_sequence (name, seq) SELECT 'accounts_new', seq FROM sqlite_sequence WHERE name = 'accounts';
DROP TABLE accounts;
ALTER TABLE accounts_new RENAME TO accounts;
CREATE INDEX accounts_by_user ON accounts (user_id);

CREATE TABLE addresses_new (
    account_id INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    addr       TEXT    NOT NULL COLLATE NOCASE,
    name       TEXT    NOT NULL,
    written    INTEGER NOT NULL, -- the user has written to it
    last_at    INTEGER NOT NULL CHECK (typeof(last_at) = 'integer'),
    PRIMARY KEY (account_id, addr)
) WITHOUT ROWID;
INSERT INTO addresses_new (account_id, addr, name, written, last_at)
SELECT account_id, addr, name, written,
    COALESCE(iif(last_at LIKE '____-__-__T%Z', CAST(round(unixepoch(last_at, 'subsec') * 1000) AS INTEGER), NULL), 0)
FROM addresses;
DROP TABLE addresses;
ALTER TABLE addresses_new RENAME TO addresses;

CREATE TABLE mailboxes_new (
    id             INTEGER PRIMARY KEY,
    account_id     INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    name           TEXT    NOT NULL,
    delimiter      TEXT,
    -- Folder role from SPECIAL-USE (RFC 6154) or a name heuristic:
    -- inbox, sent, drafts, trash, junk, archive, or NULL for normal folders.
    role           TEXT,
    uidvalidity    INTEGER,
    uidnext        INTEGER,
    highestmodseq  INTEGER,
    last_synced_at INTEGER CHECK (last_synced_at BETWEEN 100000000000 AND 253402300799999),
    UNIQUE (account_id, name),
    CONSTRAINT mailboxes_role CHECK (role IN ('inbox', 'sent', 'drafts', 'trash', 'junk', 'archive', 'later'))
);
INSERT INTO mailboxes_new (id, account_id, name, delimiter, role, uidvalidity, uidnext, highestmodseq, last_synced_at)
SELECT id, account_id, name, delimiter, role, uidvalidity, uidnext, highestmodseq,
    iif(last_synced_at LIKE '____-__-__T%Z' AND last_synced_at > '1974', CAST(round(unixepoch(last_synced_at, 'subsec') * 1000) AS INTEGER), NULL)
FROM mailboxes ORDER BY id;
DROP TABLE mailboxes;
ALTER TABLE mailboxes_new RENAME TO mailboxes;
CREATE INDEX mailboxes_by_role ON mailboxes (role);

-- This one is large, but only a copy. Mail can be older than any computer, so its time can be any number.
-- Ids are never used again, because later.cached_id counts on it: see the numbers at the end of each table.
CREATE TABLE messages_new (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    mailbox_id      INTEGER NOT NULL REFERENCES mailboxes (id) ON DELETE CASCADE,
    uid             INTEGER NOT NULL,
    message_id      TEXT,
    in_reply_to     TEXT,
    thread_key      TEXT,
    subject         TEXT,
    from_name       TEXT,
    from_addr       TEXT,
    to_json         TEXT, -- JSON array of {"name", "addr"}
    cc_json         TEXT,
    received_at     INTEGER NOT NULL CHECK (typeof(received_at) = 'integer'), -- IMAP INTERNALDATE
    size            INTEGER,
    flags           TEXT    NOT NULL DEFAULT '', -- space-separated IMAP flags
    seen            INTEGER NOT NULL DEFAULT 0,
    flagged         INTEGER NOT NULL DEFAULT 0,
    has_attachments INTEGER NOT NULL DEFAULT 0,
    snippet         TEXT,
    conversation    INTEGER,
    returned_at     INTEGER CHECK (returned_at BETWEEN 100000000000 AND 253402300799999),
    listed_at       INTEGER GENERATED ALWAYS AS (COALESCE(returned_at, received_at)) VIRTUAL,
    automatic       INTEGER NOT NULL DEFAULT 0,
    keywords        TEXT    NOT NULL DEFAULT '',
    UNIQUE (mailbox_id, uid)
);
INSERT INTO messages_new (id, mailbox_id, uid, message_id, in_reply_to, thread_key, subject, from_name, from_addr, to_json, cc_json, size, flags, seen, flagged, has_attachments, snippet, conversation, automatic, keywords, received_at, returned_at)
SELECT id, mailbox_id, uid, message_id, in_reply_to, thread_key, subject, from_name, from_addr, to_json, cc_json, size, flags, seen, flagged, has_attachments, snippet, conversation, automatic, keywords,
    COALESCE(iif(received_at LIKE '____-__-__T%Z', unixepoch(received_at) * 1000, NULL), 0),
    iif(returned_at LIKE '____-__-__T%Z' AND returned_at > '1974', unixepoch(returned_at) * 1000, NULL)
FROM messages ORDER BY id;
DELETE FROM sqlite_sequence WHERE name = 'messages_new';
INSERT INTO sqlite_sequence (name, seq) SELECT 'messages_new', seq FROM sqlite_sequence WHERE name = 'messages';
DROP TABLE messages;
ALTER TABLE messages_new RENAME TO messages;
CREATE INDEX messages_by_received ON messages (received_at, id);
CREATE INDEX messages_by_mailbox_received ON messages (mailbox_id, received_at, id);
CREATE INDEX messages_unread ON messages (mailbox_id) WHERE seen = 0;
CREATE INDEX messages_by_message_id ON messages (message_id);
CREATE INDEX messages_by_mailbox_listed ON messages (mailbox_id, listed_at, id);
CREATE INDEX messages_by_conversation ON messages (conversation, mailbox_id, listed_at);
CREATE INDEX messages_starred ON messages (listed_at, id) WHERE flagged = 1;
CREATE INDEX messages_tagged ON messages (received_at, id) WHERE keywords <> '';

-- What nobody can tell the time of comes back now, and does not stay away for ever.
CREATE TABLE later_new (
    id         INTEGER PRIMARY KEY,
    account_id INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    cached_id  INTEGER NOT NULL, -- in messages, as long as the cache has it. These ids are never used again.
    message_id TEXT    NOT NULL, -- its Message-ID, or empty
    home_id    INTEGER REFERENCES mailboxes (id) ON DELETE SET NULL, -- where it was, otherwise it comes to the inbox
    since      INTEGER NOT NULL CHECK (since BETWEEN 100000000000 AND 253402300799999), -- an answer that has arrived after that brings it back
    due_at     INTEGER NOT NULL CHECK (due_at BETWEEN 100000000000 AND 253402300799999), -- or when it came back
    state      TEXT    NOT NULL DEFAULT 'away', -- away, returning (the server may have done it already), back
    told       INTEGER NOT NULL DEFAULT 0, -- the user knows that it is back
    UNIQUE (account_id, cached_id),
    CONSTRAINT later_state CHECK (state IN ('away', 'returning', 'back'))
);
INSERT INTO later_new (id, account_id, cached_id, message_id, home_id, state, told, since, due_at)
SELECT id, account_id, cached_id, message_id, home_id, state, told,
    COALESCE(iif(since LIKE '____-__-__T%Z' AND since > '1974', CAST(round(unixepoch(since, 'subsec') * 1000) AS INTEGER), NULL), CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER)),
    COALESCE(iif(due_at LIKE '____-__-__T%Z' AND due_at > '1974', CAST(round(unixepoch(due_at, 'subsec') * 1000) AS INTEGER), NULL), CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER))
FROM later ORDER BY id;
DROP TABLE later;
ALTER TABLE later_new RENAME TO later;
CREATE INDEX later_by_message_id ON later (account_id, message_id);
CREATE INDEX later_by_home ON later (home_id);

CREATE TABLE awaited_new (
    id         INTEGER PRIMARY KEY,
    account_id INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    message_id TEXT    NOT NULL,
    due_at     INTEGER NOT NULL CHECK (due_at BETWEEN 100000000000 AND 253402300799999),
    reminded   INTEGER NOT NULL DEFAULT 0,
    UNIQUE (account_id, message_id)
);
INSERT INTO awaited_new (id, account_id, message_id, reminded, due_at)
SELECT id, account_id, message_id, reminded,
    COALESCE(iif(due_at LIKE '____-__-__T%Z' AND due_at > '1974', CAST(round(unixepoch(due_at, 'subsec') * 1000) AS INTEGER), NULL), CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER))
FROM awaited ORDER BY id;
DROP TABLE awaited;
ALTER TABLE awaited_new RENAME TO awaited;

-- updated_at can be that of another program, and as old as it says.
CREATE TABLE drafts_new (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id       INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    account_id    INTEGER REFERENCES accounts (id) ON DELETE SET NULL,
    to_text       TEXT    NOT NULL DEFAULT '',
    cc_text       TEXT    NOT NULL DEFAULT '',
    bcc_text      TEXT    NOT NULL DEFAULT '',
    subject       TEXT    NOT NULL DEFAULT '',
    body          TEXT    NOT NULL DEFAULT '',
    in_reply_to   TEXT    NOT NULL DEFAULT '',
    refs          TEXT    NOT NULL DEFAULT '', -- space-separated message ids
    edited        INTEGER NOT NULL DEFAULT 0, -- 0: opened, but nothing typed yet
    created_at    INTEGER NOT NULL CHECK (created_at BETWEEN 100000000000 AND 253402300799999),
    updated_at    INTEGER NOT NULL CHECK (typeof(updated_at) = 'integer'),
    sender_id     INTEGER REFERENCES senders (id) ON DELETE SET NULL,
    rich          TEXT,
    message_id    TEXT    NOT NULL DEFAULT '',
    version       INTEGER NOT NULL DEFAULT 0,
    copied        INTEGER NOT NULL DEFAULT -1,
    copy_digest   TEXT    NOT NULL DEFAULT '',
    copy_at       INTEGER CHECK (copy_at BETWEEN 100000000000 AND 253402300799999),
    notice        TEXT    NOT NULL DEFAULT '',
    superseded_by INTEGER NOT NULL DEFAULT 0,
    superseded_at INTEGER CHECK (superseded_at BETWEEN 100000000000 AND 253402300799999),
    unsubscribes  TEXT    NOT NULL DEFAULT '',
    remind_after  INTEGER NOT NULL DEFAULT 0,
    remind_at     INTEGER CHECK (remind_at BETWEEN 100000000000 AND 253402300799999),
    encrypt       BOOLEAN NOT NULL DEFAULT 0,
    sign          BOOLEAN NOT NULL DEFAULT 0,
    quotes_secret BOOLEAN NOT NULL DEFAULT 0,
    CONSTRAINT drafts_notice CHECK (notice IN ('', 'changedElsewhere', 'changedTwice', 'notOnServer', 'copyRefused', 'copyUnknown')),
    CONSTRAINT drafts_one_reminder CHECK (remind_after = 0 OR remind_at IS NULL)
);
INSERT INTO drafts_new (id, user_id, account_id, to_text, cc_text, bcc_text, subject, body, in_reply_to, refs, edited, sender_id, rich, message_id, version, copied, copy_digest, notice, superseded_by, unsubscribes, remind_after, encrypt, sign, quotes_secret, created_at, updated_at, copy_at, superseded_at, remind_at)
SELECT id, user_id, account_id, to_text, cc_text, bcc_text, subject, body, in_reply_to, refs, edited, sender_id, rich, message_id, version, copied, copy_digest, notice, superseded_by, unsubscribes, remind_after, encrypt, sign, quotes_secret,
    COALESCE(iif(created_at LIKE '____-__-__T%Z' AND created_at > '1974', CAST(round(unixepoch(created_at, 'subsec') * 1000) AS INTEGER), NULL), CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER)),
    COALESCE(iif(updated_at LIKE '____-__-__T%Z', CAST(round(unixepoch(updated_at, 'subsec') * 1000) AS INTEGER), NULL), CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER)),
    iif(copy_at LIKE '____-__-__T%Z' AND copy_at > '1974', CAST(round(unixepoch(copy_at, 'subsec') * 1000) AS INTEGER), NULL),
    iif(superseded_by = 0, NULL, COALESCE(iif(superseded_at LIKE '____-__-__T%Z' AND superseded_at > '1974', CAST(round(unixepoch(superseded_at, 'subsec') * 1000) AS INTEGER), NULL), CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER))),
    iif(remind_at LIKE '____-__-__T%Z' AND remind_at > '1974', CAST(round(unixepoch(remind_at, 'subsec') * 1000) AS INTEGER), NULL)
FROM drafts ORDER BY id;
DELETE FROM sqlite_sequence WHERE name = 'drafts_new';
INSERT INTO sqlite_sequence (name, seq) SELECT 'drafts_new', seq FROM sqlite_sequence WHERE name = 'drafts';
DROP TABLE drafts;
ALTER TABLE drafts_new RENAME TO drafts;
CREATE INDEX drafts_by_user ON drafts (user_id);
CREATE INDEX drafts_by_sender ON drafts (sender_id);

CREATE TABLE draft_copies_new (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    account_id  INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    draft_id    INTEGER REFERENCES drafts (id) ON DELETE SET NULL,
    message_id  TEXT    NOT NULL,
    digest      TEXT    NOT NULL, -- SHA-256 of the message
    mailbox     TEXT    NOT NULL DEFAULT '',
    uidvalidity INTEGER NOT NULL DEFAULT 0,
    uid         INTEGER NOT NULL DEFAULT 0,
    adopted     INTEGER NOT NULL DEFAULT 0, -- written by another program
    later       INTEGER CHECK (later BETWEEN 100000000000 AND 253402300799999) -- do not try to delete it before
);
INSERT INTO draft_copies_new (id, account_id, draft_id, message_id, digest, mailbox, uidvalidity, uid, adopted, later)
SELECT id, account_id, draft_id, message_id, digest, mailbox, uidvalidity, uid, adopted,
    iif(later LIKE '____-__-__T%Z' AND later > '1974', CAST(round(unixepoch(later, 'subsec') * 1000) AS INTEGER), NULL)
FROM draft_copies ORDER BY id;
DELETE FROM sqlite_sequence WHERE name = 'draft_copies_new';
INSERT INTO sqlite_sequence (name, seq) SELECT 'draft_copies_new', seq FROM sqlite_sequence WHERE name = 'draft_copies';
DROP TABLE draft_copies;
ALTER TABLE draft_copies_new RENAME TO draft_copies;
CREATE INDEX draft_copies_by_draft ON draft_copies (draft_id);
CREATE INDEX draft_copies_by_place ON draft_copies (account_id, mailbox, uid);

-- What nobody can tell the time of does not go out by itself: the user decides.
CREATE TABLE outbox_new (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id         INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    account_id      INTEGER NOT NULL REFERENCES accounts (id),
    draft_id        INTEGER UNIQUE REFERENCES drafts (id) ON DELETE SET NULL,
    message_id      TEXT    NOT NULL,
    sender          TEXT    NOT NULL,
    recipients      TEXT    NOT NULL, -- JSON array of addresses, with blind copies
    subject         TEXT    NOT NULL,
    bcc_header      BLOB, -- for the copy in the Sent folder only
    message         BLOB    NOT NULL,
    -- queued:  waits for next_attempt_at
    -- sending: handed to the server, which has not answered yet
    -- unclear: the connection broke in that moment; the user decides
    -- failed:  refused for good; the user decides
    -- sent:    accepted, but not in the Sent folder yet
    state           TEXT    NOT NULL DEFAULT 'queued'
    CHECK (state IN ('queued', 'sending', 'unclear', 'failed', 'sent')),
    attempts        INTEGER NOT NULL DEFAULT 0,
    next_attempt_at INTEGER NOT NULL CHECK (next_attempt_at BETWEEN 100000000000 AND 253402300799999),
    created_at      INTEGER NOT NULL CHECK (created_at BETWEEN 100000000000 AND 253402300799999),
    error_text      TEXT    NOT NULL DEFAULT '',
    save_copy       INTEGER NOT NULL DEFAULT 1,
    send_at         INTEGER CHECK (send_at BETWEEN 100000000000 AND 253402300799999)
);
INSERT INTO outbox_new (id, user_id, account_id, draft_id, message_id, sender, recipients, subject, bcc_header, message, state, attempts, error_text, save_copy, next_attempt_at, created_at, send_at)
SELECT id, user_id, account_id, draft_id, message_id, sender, recipients, subject, bcc_header, message,
    iif(state = 'queued' AND NOT COALESCE(next_attempt_at LIKE '____-__-__T%Z' AND next_attempt_at > '1974' AND unixepoch(next_attempt_at), 0), 'failed', state), attempts,
    iif(state = 'queued' AND NOT COALESCE(next_attempt_at LIKE '____-__-__T%Z' AND next_attempt_at > '1974' AND unixepoch(next_attempt_at), 0), '[{"code":"tooLateToSend","text":"Scrinium does not know any more when to send this message. Decide whether it should still go out."}]', error_text), save_copy,
    COALESCE(iif(next_attempt_at LIKE '____-__-__T%Z' AND next_attempt_at > '1974', CAST(round(unixepoch(next_attempt_at, 'subsec') * 1000) AS INTEGER), NULL), CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER)),
    COALESCE(iif(created_at LIKE '____-__-__T%Z' AND created_at > '1974', CAST(round(unixepoch(created_at, 'subsec') * 1000) AS INTEGER), NULL), CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER)),
    iif(send_at LIKE '____-__-__T%Z' AND send_at > '1974', CAST(round(unixepoch(send_at, 'subsec') * 1000) AS INTEGER), NULL)
FROM outbox ORDER BY id;
DELETE FROM sqlite_sequence WHERE name = 'outbox_new';
INSERT INTO sqlite_sequence (name, seq) SELECT 'outbox_new', seq FROM sqlite_sequence WHERE name = 'outbox';
DROP TABLE outbox;
ALTER TABLE outbox_new RENAME TO outbox;
CREATE INDEX outbox_by_user ON outbox (user_id);
CREATE INDEX outbox_by_account ON outbox (account_id);

-- Events can be at any time. So can the end of a task, and nobody knows that of some.
CREATE TABLE events_new (
    object_id     INTEGER PRIMARY KEY REFERENCES dav_objects (id) ON DELETE CASCADE,
    collection_id INTEGER NOT NULL REFERENCES dav_collections (id) ON DELETE CASCADE,
    first_at      INTEGER NOT NULL CHECK (typeof(first_at) = 'integer'), -- for a series the first start
    last_at       INTEGER CHECK (typeof(last_at) IN ('integer', 'null')) -- the last end, NULL if the series has none
);
INSERT INTO events_new (object_id, collection_id, first_at, last_at)
SELECT object_id, collection_id,
    first_at * 1000,
    last_at * 1000
FROM events ORDER BY object_id;
DROP TABLE events;
ALTER TABLE events_new RENAME TO events;
CREATE INDEX events_by_time ON events (collection_id, first_at);

CREATE TABLE tasks_new (
    object_id     INTEGER PRIMARY KEY REFERENCES dav_objects (id) ON DELETE CASCADE,
    collection_id INTEGER NOT NULL REFERENCES dav_collections (id) ON DELETE CASCADE,
    done          INTEGER NOT NULL, -- a series only once all of it is
    done_at       INTEGER CHECK (typeof(done_at) IN ('integer', 'null')), -- NULL if nobody knows
    parent        TEXT    NOT NULL -- the UID of the task that it belongs to, or empty
);
INSERT INTO tasks_new (object_id, collection_id, done, parent, done_at)
SELECT object_id, collection_id, done, parent,
    NULLIF(done_at, 0) * 1000
FROM tasks ORDER BY object_id;
DROP TABLE tasks;
ALTER TABLE tasks_new RENAME TO tasks;
CREATE INDEX tasks_by_collection ON tasks (collection_id, done, done_at);

CREATE TABLE subscriptions_new (
    collection_id INTEGER PRIMARY KEY REFERENCES dav_collections (id) ON DELETE CASCADE,
    address_enc   BLOB    NOT NULL, -- sealed like a password: who knows it can read the calendar
    host          TEXT    NOT NULL, -- all that is shown of it
    etag          TEXT    NOT NULL DEFAULT '', -- both as the server has sent them
    last_modified TEXT    NOT NULL DEFAULT '',
    next_at       INTEGER NOT NULL CHECK (next_at BETWEEN 100000000000 AND 253402300799999),
    every_seconds INTEGER NOT NULL DEFAULT 21600, -- as often as the file wants
    failures      INTEGER NOT NULL DEFAULT 0, -- since it has worked
    last_success  INTEGER CHECK (last_success BETWEEN 100000000000 AND 253402300799999),
    error_text    TEXT    NOT NULL DEFAULT '', -- like that of the outbox
    left_out      INTEGER NOT NULL DEFAULT 0, -- damaged events
    remind        INTEGER NOT NULL DEFAULT 0
);
INSERT INTO subscriptions_new (collection_id, address_enc, host, etag, last_modified, every_seconds, failures, error_text, left_out, remind, next_at, last_success)
SELECT collection_id, address_enc, host, etag, last_modified, every_seconds, failures, error_text, left_out, remind,
    iif(next_at BETWEEN 100000000 AND 253402300799, next_at * 1000, CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER)),
    iif(last_success LIKE '____-__-__T%Z' AND last_success > '1974', CAST(round(unixepoch(last_success, 'subsec') * 1000) AS INTEGER), NULL)
FROM subscriptions ORDER BY collection_id;
DROP TABLE subscriptions;
ALTER TABLE subscriptions_new RENAME TO subscriptions;
CREATE INDEX subscriptions_by_time ON subscriptions (next_at);

CREATE TABLE shares_new (
    id            INTEGER PRIMARY KEY AUTOINCREMENT, -- never used again, because browsers remember them
    owner_id      INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    grantee_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind          TEXT    NOT NULL,
    account_id    INTEGER REFERENCES accounts (id) ON DELETE CASCADE,
    mailbox_id    INTEGER REFERENCES mailboxes (id) ON DELETE CASCADE,
    collection_id INTEGER REFERENCES dav_collections (id) ON DELETE CASCADE,
    permission    TEXT    NOT NULL CHECK (permission IN ('read', 'write')),
    created_at    INTEGER NOT NULL CHECK (created_at BETWEEN 100000000000 AND 253402300799999),
    -- What the grantee has chosen. Everything is off at first.
    hidden        INTEGER NOT NULL DEFAULT 0,
    in_inbox      INTEGER NOT NULL DEFAULT 0, -- among all inboxes
    notify        INTEGER NOT NULL DEFAULT 0, -- of new mail
    remind        INTEGER NOT NULL DEFAULT 0, -- of events
    CHECK (grantee_id <> owner_id),
    CHECK (CASE kind
        WHEN 'account'     THEN account_id IS NOT NULL AND mailbox_id IS NULL AND collection_id IS NULL
        WHEN 'mailbox'     THEN mailbox_id IS NOT NULL AND account_id IS NULL AND collection_id IS NULL
        WHEN 'calendar'    THEN collection_id IS NOT NULL AND account_id IS NULL AND mailbox_id IS NULL
        WHEN 'addressbook' THEN collection_id IS NOT NULL AND account_id IS NULL AND mailbox_id IS NULL
        ELSE 0 END)
);
INSERT INTO shares_new (id, owner_id, grantee_id, kind, account_id, mailbox_id, collection_id, permission, hidden, in_inbox, notify, remind, created_at)
SELECT id, owner_id, grantee_id, kind, account_id, mailbox_id, collection_id, permission, hidden, in_inbox, notify, remind,
    COALESCE(iif(created_at LIKE '____-__-__T%Z' AND created_at > '1974', CAST(round(unixepoch(created_at, 'subsec') * 1000) AS INTEGER), NULL), CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER))
FROM shares ORDER BY id;
DELETE FROM sqlite_sequence WHERE name = 'shares_new';
INSERT INTO sqlite_sequence (name, seq) SELECT 'shares_new', seq FROM sqlite_sequence WHERE name = 'shares';
DROP TABLE shares;
ALTER TABLE shares_new RENAME TO shares;
CREATE UNIQUE INDEX shares_account ON shares (account_id, grantee_id) WHERE account_id IS NOT NULL;
CREATE UNIQUE INDEX shares_mailbox ON shares (mailbox_id, grantee_id) WHERE mailbox_id IS NOT NULL;
CREATE UNIQUE INDEX shares_collection ON shares (collection_id, grantee_id) WHERE collection_id IS NOT NULL;
CREATE INDEX shares_grantee ON shares (grantee_id);
CREATE INDEX shares_owner ON shares (owner_id);

CREATE TABLE ended_shares_new (
    id         INTEGER PRIMARY KEY,
    owner_id   INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    account_id INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    grantee_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    folder     TEXT    NOT NULL, -- its name then
    since      INTEGER NOT NULL CHECK (since BETWEEN 100000000000 AND 253402300799999), -- created_at of the share
    at         INTEGER NOT NULL CHECK (at BETWEEN 100000000000 AND 253402300799999)
);
INSERT INTO ended_shares_new (id, owner_id, account_id, grantee_id, folder, since, at)
SELECT id, owner_id, account_id, grantee_id, folder,
    COALESCE(iif(since LIKE '____-__-__T%Z' AND since > '1974', CAST(round(unixepoch(since, 'subsec') * 1000) AS INTEGER), NULL), CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER)),
    COALESCE(iif(at LIKE '____-__-__T%Z' AND at > '1974', CAST(round(unixepoch(at, 'subsec') * 1000) AS INTEGER), NULL), CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER))
FROM ended_shares ORDER BY id;
DROP TABLE ended_shares;
ALTER TABLE ended_shares_new RENAME TO ended_shares;
CREATE INDEX ended_shares_owner ON ended_shares (owner_id);
CREATE INDEX ended_shares_account ON ended_shares (account_id);
CREATE INDEX ended_shares_grantee ON ended_shares (grantee_id);

CREATE TABLE share_log_new (
    id          INTEGER PRIMARY KEY,
    at          INTEGER NOT NULL CHECK (at BETWEEN 100000000000 AND 253402300799999),
    owner_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    actor_id    INTEGER REFERENCES users (id) ON DELETE SET NULL, -- NULL: someone who is gone
    actor_name  TEXT    NOT NULL,
    kind        TEXT    NOT NULL CHECK (kind IN ('account', 'mailbox', 'calendar', 'addressbook')),
    target_id   INTEGER NOT NULL,
    target_name TEXT    NOT NULL,
    action      TEXT    NOT NULL,
    count       INTEGER NOT NULL CHECK (count > 0) -- of messages, events or contacts
);
INSERT INTO share_log_new (id, owner_id, actor_id, actor_name, kind, target_id, target_name, action, count, at)
SELECT id, owner_id, actor_id, actor_name, kind, target_id, target_name, action, count,
    COALESCE(iif(at LIKE '____-__-__T%Z' AND at > '1974', CAST(round(unixepoch(at, 'subsec') * 1000) AS INTEGER), NULL), CAST(round(unixepoch('now', 'subsec') * 1000) AS INTEGER))
FROM share_log ORDER BY id;
DROP TABLE share_log;
ALTER TABLE share_log_new RENAME TO share_log;
CREATE INDEX share_log_owner ON share_log (owner_id, id);
CREATE INDEX share_log_actor ON share_log (actor_id);
CREATE INDEX share_log_at ON share_log (at);

-- As before.
CREATE VIEW message_search_source AS
SELECT m.id,
    COALESCE(m.subject, '') AS subject,
    COALESCE(m.from_name, '') || ' ' || COALESCE(m.from_addr, '') AS sender,
    COALESCE((
        SELECT group_concat(COALESCE(json_extract(value, '$.name'), '') || ' ' || COALESCE(json_extract(value, '$.addr'), ''), ' ')
        FROM (SELECT value FROM json_each(COALESCE(m.to_json, '[]')) UNION ALL SELECT value FROM json_each(COALESCE(m.cc_json, '[]')))
    ), '') AS recipients,
    COALESCE(m.snippet, '') AS snippet
FROM messages AS m;
CREATE VIEW working_admins AS
SELECT id FROM users WHERE admin AND NOT locked AND password_hash <> '';
CREATE VIEW working_shares AS
SELECT s.* FROM shares AS s JOIN users AS u ON u.id = s.grantee_id WHERE NOT u.locked;
CREATE VIEW collections AS
SELECT c.id, c.user_id, c.account_id, c.kind, c.path, c.name, c.color, c.read_only, c.user_read_only, c.hidden, c.events, c.tasks, c.repeats_lost, c.subscribed,
    NOT c.read_only AND NOT c.user_read_only AND COALESCE(a.enabled AND NOT a.read_only, 1) AS writable
FROM dav_collections AS c LEFT JOIN accounts AS a ON a.id = c.account_id;
CREATE TRIGGER message_search_insert AFTER INSERT ON messages BEGIN
    INSERT INTO message_search (rowid, subject, sender, recipients, snippet)
    SELECT id, subject, sender, recipients, snippet FROM message_search_source WHERE id = new.id;
END;
CREATE TRIGGER message_search_delete AFTER DELETE ON messages BEGIN
    DELETE FROM message_search WHERE rowid = old.id;
END;
CREATE TRIGGER message_search_update AFTER UPDATE OF snippet ON messages BEGIN
    INSERT OR REPLACE INTO message_search (rowid, subject, sender, recipients, snippet)
    SELECT id, subject, sender, recipients, snippet FROM message_search_source WHERE id = new.id;
END;
CREATE TRIGGER users_keep_last_id AFTER DELETE ON users BEGIN
    INSERT INTO settings (key, value) VALUES ('last_user_id', old.id)
    ON CONFLICT (key) DO UPDATE SET value = max(CAST(value AS INTEGER), old.id);
END;
CREATE TRIGGER shares_stay_where_they_are BEFORE UPDATE OF owner_id, grantee_id, kind, account_id, mailbox_id, collection_id ON shares BEGIN
    SELECT RAISE(ABORT, 'a share keeps its target');
END;
CREATE TRIGGER task_search_delete AFTER DELETE ON tasks BEGIN
    DELETE FROM task_search WHERE rowid = old.object_id;
END;
CREATE TRIGGER shares_only_ones_own BEFORE INSERT ON shares BEGIN
    SELECT RAISE(ABORT, 'only owners can share') WHERE new.owner_id IS NOT (
        SELECT CASE new.kind
            WHEN 'account' THEN (SELECT a.user_id FROM accounts AS a JOIN mail_settings AS s ON s.account_id = a.id WHERE a.id = new.account_id)
            WHEN 'mailbox' THEN (SELECT a.user_id FROM mailboxes AS b JOIN accounts AS a ON a.id = b.account_id WHERE b.id = new.mailbox_id)
            ELSE (SELECT user_id FROM dav_collections WHERE id = new.collection_id AND kind = new.kind) END);
END;
