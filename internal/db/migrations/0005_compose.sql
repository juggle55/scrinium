-- 0005: writing and sending.
--
-- Unlike received mail, what the user writes exists nowhere else until it is
-- sent. So drafts, their attachments and the outbox are stored here in full.

-- Whether to store sent mail in the Sent folder. Gmail does that by itself.
ALTER TABLE accounts ADD COLUMN save_sent INTEGER NOT NULL DEFAULT 1;
UPDATE accounts SET save_sent = 0 WHERE smtp_host IN ('smtp.gmail.com', 'smtp.googlemail.com');

-- Recipients are stored as typed, because a draft may be incomplete.
-- AUTOINCREMENT, because browsers may still show a draft that was deleted.
CREATE TABLE drafts (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id     INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    account_id  INTEGER REFERENCES accounts (id) ON DELETE SET NULL,
    to_text     TEXT    NOT NULL DEFAULT '',
    cc_text     TEXT    NOT NULL DEFAULT '',
    bcc_text    TEXT    NOT NULL DEFAULT '',
    subject     TEXT    NOT NULL DEFAULT '',
    body        TEXT    NOT NULL DEFAULT '',
    in_reply_to TEXT    NOT NULL DEFAULT '',
    refs        TEXT    NOT NULL DEFAULT '', -- space-separated message ids
    edited      INTEGER NOT NULL DEFAULT 0,  -- 0: opened, but nothing typed yet
    created_at  TEXT    NOT NULL,
    updated_at  TEXT    NOT NULL
);
CREATE INDEX drafts_by_user ON drafts (user_id);

-- Attachments of drafts.
CREATE TABLE uploads (
    id       INTEGER PRIMARY KEY AUTOINCREMENT,
    draft_id INTEGER NOT NULL REFERENCES drafts (id) ON DELETE CASCADE,
    name     TEXT    NOT NULL,
    type     TEXT    NOT NULL,
    size     INTEGER NOT NULL,
    data     BLOB    NOT NULL
);
CREATE INDEX uploads_by_draft ON uploads (draft_id);

-- Messages on their way out, ready to send. The draft is kept until the
-- server accepted the message, so that it can be edited again.
CREATE TABLE outbox (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id         INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    account_id      INTEGER NOT NULL REFERENCES accounts (id),
    draft_id        INTEGER UNIQUE REFERENCES drafts (id) ON DELETE SET NULL,
    message_id      TEXT    NOT NULL,
    sender          TEXT    NOT NULL,
    recipients      TEXT    NOT NULL, -- JSON array of addresses, with blind copies
    subject         TEXT    NOT NULL,
    bcc_header      BLOB,             -- for the copy in the Sent folder only
    message         BLOB    NOT NULL,
    -- queued:  waits for next_attempt_at
    -- sending: handed to the server, which has not answered yet
    -- unclear: the connection broke in that moment; the user decides
    -- failed:  refused for good; the user decides
    -- sent:    accepted, but not in the Sent folder yet
    state           TEXT    NOT NULL DEFAULT 'queued'
                    CHECK (state IN ('queued', 'sending', 'unclear', 'failed', 'sent')),
    error           TEXT    NOT NULL DEFAULT '', -- of the last attempt
    attempts        INTEGER NOT NULL DEFAULT 0,
    next_attempt_at TEXT    NOT NULL,
    created_at      TEXT    NOT NULL
);
CREATE INDEX outbox_by_user    ON outbox (user_id);
CREATE INDEX outbox_by_account ON outbox (account_id);

-- Addresses seen in messages, for suggesting recipients. Part of the cache.
CREATE TABLE addresses (
    account_id INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    addr       TEXT    NOT NULL COLLATE NOCASE,
    name       TEXT    NOT NULL,
    written    INTEGER NOT NULL, -- the user has written to it
    last_at    TEXT    NOT NULL,
    PRIMARY KEY (account_id, addr)
) WITHOUT ROWID;

INSERT INTO addresses (account_id, addr, name, written, last_at)
SELECT account_id, addr, MAX(COALESCE(name, '')), MAX(written), MAX(at) FROM (
    SELECT b.account_id, m.from_addr AS addr, m.from_name AS name, 0 AS written, m.received_at AS at
    FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id WHERE COALESCE(b.role, '') <> 'junk'
    UNION ALL
    SELECT b.account_id, json_extract(j.value, '$.addr'), json_extract(j.value, '$.name'), COALESCE(b.role, '') = 'sent', m.received_at
    FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id, json_each(m.to_json) AS j WHERE COALESCE(b.role, '') <> 'junk'
    UNION ALL
    SELECT b.account_id, json_extract(j.value, '$.addr'), json_extract(j.value, '$.name'), COALESCE(b.role, '') = 'sent', m.received_at
    FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id, json_each(m.cc_json) AS j WHERE COALESCE(b.role, '') <> 'junk'
) WHERE addr LIKE '%@%' GROUP BY account_id, addr COLLATE NOCASE;
