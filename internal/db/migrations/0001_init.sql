-- 0001: core mail schema.
--
-- The IMAP server stays the source of truth. These tables cache only what the
-- interface needs to list, sort, search and merge messages across accounts.
-- Message bodies are fetched on demand and never stored here.

-- Key/value settings for the instance (theme, sync intervals, ...).
CREATE TABLE settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

-- One row per connected mail account.
-- secret_enc holds the password or OAuth refresh token, encrypted by the
-- application before it is stored. The key lives outside the database.
CREATE TABLE accounts (
    id            INTEGER PRIMARY KEY,
    display_name  TEXT    NOT NULL,
    email         TEXT    NOT NULL,
    color         TEXT,
    imap_host     TEXT    NOT NULL,
    imap_port     INTEGER NOT NULL DEFAULT 993,
    imap_security TEXT    NOT NULL DEFAULT 'tls'
                  CHECK (imap_security IN ('tls', 'starttls', 'none')),
    smtp_host     TEXT    NOT NULL,
    smtp_port     INTEGER NOT NULL DEFAULT 465,
    smtp_security TEXT    NOT NULL DEFAULT 'tls'
                  CHECK (smtp_security IN ('tls', 'starttls', 'none')),
    username      TEXT    NOT NULL,
    auth_method   TEXT    NOT NULL DEFAULT 'password'
                  CHECK (auth_method IN ('password', 'xoauth2')),
    secret_enc    BLOB,
    enabled       INTEGER NOT NULL DEFAULT 1,
    created_at    TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at    TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

-- One row per IMAP folder. uidvalidity, uidnext and highestmodseq are the
-- sync engine's bookmarks (RFC 9051, CONDSTORE/QRESYNC in RFC 7162).
-- If uidvalidity changes, every cached message in the folder is invalid.
CREATE TABLE mailboxes (
    id             INTEGER PRIMARY KEY,
    account_id     INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    name           TEXT    NOT NULL,
    delimiter      TEXT,
    -- Folder role from SPECIAL-USE (RFC 6154) or a name heuristic:
    -- inbox, sent, drafts, trash, junk, archive, or NULL for normal folders.
    role           TEXT,
    subscribed     INTEGER NOT NULL DEFAULT 1,
    uidvalidity    INTEGER,
    uidnext        INTEGER,
    highestmodseq  INTEGER,
    last_synced_at TEXT,
    UNIQUE (account_id, name)
);

-- Cached envelope data for one message in one folder.
CREATE TABLE messages (
    id              INTEGER PRIMARY KEY,
    mailbox_id      INTEGER NOT NULL REFERENCES mailboxes (id) ON DELETE CASCADE,
    uid             INTEGER NOT NULL,
    modseq          INTEGER,
    message_id      TEXT,
    in_reply_to     TEXT,
    thread_key      TEXT,
    subject         TEXT,
    from_name       TEXT,
    from_addr       TEXT,
    to_json         TEXT,              -- JSON array of {"name", "addr"}
    cc_json         TEXT,
    sent_at         TEXT,              -- Date header, RFC 3339 UTC
    received_at     TEXT    NOT NULL,  -- IMAP INTERNALDATE, RFC 3339 UTC
    size            INTEGER,
    flags           TEXT    NOT NULL DEFAULT '', -- space-separated IMAP flags
    seen            INTEGER NOT NULL DEFAULT 0,
    flagged         INTEGER NOT NULL DEFAULT 0,
    has_attachments INTEGER NOT NULL DEFAULT 0,
    snippet         TEXT,
    UNIQUE (mailbox_id, uid)
);

CREATE INDEX messages_by_received        ON messages (received_at DESC);
CREATE INDEX messages_by_mailbox_received ON messages (mailbox_id, received_at DESC);
CREATE INDEX messages_by_thread          ON messages (thread_key);
CREATE INDEX messages_by_message_id      ON messages (message_id);
CREATE INDEX mailboxes_by_role           ON mailboxes (role);

-- The reason this app exists: every account's inbox as one list.
CREATE VIEW unified_inbox AS
SELECT m.*, b.account_id
FROM messages AS m
JOIN mailboxes AS b ON b.id = m.mailbox_id
JOIN accounts AS a ON a.id = b.account_id
WHERE b.role = 'inbox' AND a.enabled = 1;
