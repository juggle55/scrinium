-- 0006: moving and deleting messages.

-- The folder the user picked for archiving, if the server names none.
ALTER TABLE accounts ADD COLUMN archive_folder TEXT;

-- AUTOINCREMENT, so that ids are never used again. Otherwise a browser that
-- still shows a deleted message could delete the one that got its id. SQLite
-- can only add this by building the table anew.
DROP VIEW unified_inbox;

CREATE TABLE messages_new (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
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

INSERT INTO messages_new (id, mailbox_id, uid, modseq, message_id, in_reply_to, thread_key, subject, from_name, from_addr,
    to_json, cc_json, sent_at, received_at, size, flags, seen, flagged, has_attachments, snippet)
SELECT id, mailbox_id, uid, modseq, message_id, in_reply_to, thread_key, subject, from_name, from_addr,
    to_json, cc_json, sent_at, received_at, size, flags, seen, flagged, has_attachments, snippet
FROM messages;

DROP TABLE messages;
ALTER TABLE messages_new RENAME TO messages;

CREATE INDEX messages_by_received         ON messages (received_at, id);
CREATE INDEX messages_by_mailbox_received ON messages (mailbox_id, received_at, id);
CREATE INDEX messages_unread              ON messages (mailbox_id) WHERE seen = 0;
CREATE INDEX messages_by_thread           ON messages (thread_key);
CREATE INDEX messages_by_message_id       ON messages (message_id);

CREATE VIEW unified_inbox AS
SELECT m.*, b.account_id
FROM messages AS m
JOIN mailboxes AS b ON b.id = m.mailbox_id
JOIN accounts AS a ON a.id = b.account_id
WHERE b.role = 'inbox' AND a.enabled = 1;
