-- 0022: conversations.

-- Which conversation a message belongs to, in its account. Scrinium fills it
-- when it saves a message, and at the start for those from before. Messages
-- that name no others and cannot be named have the negative id of their own.
ALTER TABLE messages ADD COLUMN conversation INTEGER;

CREATE INDEX messages_by_conversation     ON messages (conversation, mailbox_id, received_at);
CREATE INDEX messages_without_conversation ON messages (mailbox_id) WHERE conversation IS NULL;

-- Every message id that was seen or named, so that it does not matter in which
-- order messages come, or whether all of them are there.
CREATE TABLE conversation_ids (
    account_id   INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    message_id   TEXT    NOT NULL,
    conversation INTEGER NOT NULL,
    PRIMARY KEY (account_id, message_id)
) WITHOUT ROWID;

CREATE INDEX conversation_ids_by_conversation ON conversation_ids (conversation);

-- Columns of a view are those from the time it was made.
DROP VIEW unified_inbox;
CREATE VIEW unified_inbox AS
SELECT m.*, b.account_id
FROM messages AS m
JOIN mailboxes AS b ON b.id = m.mailbox_id
JOIN accounts AS a ON a.id = b.account_id
WHERE b.role = 'inbox' AND a.enabled = 1;

ALTER TABLE users ADD COLUMN conversations INTEGER NOT NULL DEFAULT 1;
