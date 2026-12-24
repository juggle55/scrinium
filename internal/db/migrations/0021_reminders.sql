-- 0021: reminders of events, and the number of unread messages on the icon.

ALTER TABLE users ADD COLUMN reminders INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN unread_badge INTEGER NOT NULL DEFAULT 1;
-- Where the user is, as the last browser with notifications has said. Whole days
-- depend on it. Empty if unknown.
ALTER TABLE users ADD COLUMN time_zone TEXT NOT NULL DEFAULT '';
-- When reminders were turned on; earlier ones are not made up for.
ALTER TABLE users ADD COLUMN reminders_since INTEGER NOT NULL DEFAULT 0;
-- Until when Scrinium has looked for reminders, in Unix seconds.
ALTER TABLE users ADD COLUMN reminders_checked_at INTEGER NOT NULL DEFAULT 0;

-- Reminders that were shown, so that none is shown twice. The mark is a hash of
-- the event and its times. It is of no use once the event is over.
CREATE TABLE shown_reminders (
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    mark       BLOB    NOT NULL,
    expires_at INTEGER NOT NULL, -- Unix seconds
    PRIMARY KEY (user_id, mark)
) WITHOUT ROWID;
