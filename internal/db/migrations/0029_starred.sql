-- 0029: the starred messages of all folders.

-- They are few among many, and are listed by date.
CREATE INDEX messages_starred ON messages (received_at, id) WHERE flagged = 1;
