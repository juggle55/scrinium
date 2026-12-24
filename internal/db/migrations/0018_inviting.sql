-- 0018: inviting others.

-- Every participant gets a message of their own. One copy in the Sent folder is
-- enough for all of them.
ALTER TABLE outbox ADD COLUMN save_copy INTEGER NOT NULL DEFAULT 1;
