-- 0036: putting messages away until later, and waiting for answers.

-- The folder for what was put away, as the server names it, and what its UIDs belong to. A folder
-- keeps that when another program renames it.
ALTER TABLE accounts ADD COLUMN later_folder TEXT;
ALTER TABLE accounts ADD COLUMN later_validity INTEGER;

-- When a message came back. In the lists, it stands where that puts it, and not where it was.
ALTER TABLE messages ADD COLUMN returned_at TEXT;
ALTER TABLE messages ADD COLUMN listed_at TEXT GENERATED ALWAYS AS (COALESCE(returned_at, received_at)) VIRTUAL;
-- Written by a program, such as a holiday reply. Messages from before are taken for those of people.
ALTER TABLE messages ADD COLUMN automatic INTEGER NOT NULL DEFAULT 0;

CREATE INDEX messages_by_mailbox_listed ON messages (mailbox_id, listed_at, id);
DROP INDEX messages_by_conversation;
CREATE INDEX messages_by_conversation ON messages (conversation, mailbox_id, listed_at);
DROP INDEX messages_starred;
CREATE INDEX messages_starred ON messages (listed_at, id) WHERE flagged = 1;

-- Columns of a view are those from the time it was made.
DROP VIEW unified_inbox;
CREATE VIEW unified_inbox AS
SELECT m.*, b.account_id
FROM messages AS m
JOIN mailboxes AS b ON b.id = m.mailbox_id
JOIN accounts AS a ON a.id = b.account_id
WHERE b.role = 'inbox' AND a.enabled = 1;

-- When messages come back. They are on the mail server, in the folder above; nothing here says
-- what they are about.
CREATE TABLE later (
    id         INTEGER PRIMARY KEY,
    account_id INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    cached_id  INTEGER NOT NULL,             -- in messages, as long as the cache has it. These ids are never used again.
    message_id TEXT    NOT NULL,             -- its Message-ID, or empty
    home_id    INTEGER REFERENCES mailboxes (id) ON DELETE SET NULL, -- where it was, otherwise it comes to the inbox
    since      TEXT    NOT NULL,             -- an answer that has arrived after that brings it back
    due_at     TEXT    NOT NULL,             -- or when it came back
    state      TEXT    NOT NULL DEFAULT 'away', -- away, returning (the server may have done it already), back
    told       INTEGER NOT NULL DEFAULT 0,   -- the user knows that it is back
    UNIQUE (account_id, cached_id)
);
CREATE INDEX later_by_message_id ON later (account_id, message_id);
CREATE INDEX later_by_home       ON later (home_id);

-- Messages that were sent and wait for an answer.
CREATE TABLE awaited (
    id         INTEGER PRIMARY KEY,
    account_id INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    message_id TEXT    NOT NULL,
    due_at     TEXT    NOT NULL,
    reminded   INTEGER NOT NULL DEFAULT 0,
    UNIQUE (account_id, message_id)
);

-- What the user has chosen while writing: so many seconds after sending, or a time.
ALTER TABLE drafts ADD COLUMN remind_after INTEGER NOT NULL DEFAULT 0;
ALTER TABLE drafts ADD COLUMN remind_at    TEXT    NOT NULL DEFAULT '';
