-- 0003: indexes for paging through message lists and counting unread mail.
-- The id is part of the sort order, so it belongs into the index too.
DROP INDEX messages_by_received;
DROP INDEX messages_by_mailbox_received;

CREATE INDEX messages_by_received         ON messages (received_at, id);
CREATE INDEX messages_by_mailbox_received ON messages (mailbox_id, received_at, id);
CREATE INDEX messages_unread              ON messages (mailbox_id) WHERE seen = 0;
