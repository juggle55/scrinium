-- 0004: whether opening a message marks it as read, per user.
ALTER TABLE users ADD COLUMN mark_seen_on_open INTEGER NOT NULL DEFAULT 1;
