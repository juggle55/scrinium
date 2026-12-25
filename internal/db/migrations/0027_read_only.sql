-- 0027: mail accounts, calendars and address books that Scrinium only reads.

-- Because the user wants it so, whatever the server would allow. The SMTP
-- columns can be empty then.
ALTER TABLE accounts ADD COLUMN read_only INTEGER NOT NULL DEFAULT 0;

-- The same for calendars and address books. read_only is what the server says:
-- the sync changes it, and never this one.
ALTER TABLE dav_collections ADD COLUMN user_read_only INTEGER NOT NULL DEFAULT 0;
-- Both together. Everything that changes a collection, or offers to, asks only this.
ALTER TABLE dav_collections ADD COLUMN writable INTEGER NOT NULL GENERATED ALWAYS AS (NOT read_only AND NOT user_read_only) VIRTUAL;

-- What a user has read of messages that Scrinium must not mark as read on the
-- server. A message counts as read if the server or this table says so. The user is
-- part of it because others can get to read a folder, too.
CREATE TABLE seen_here (
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    message_id INTEGER NOT NULL REFERENCES messages (id) ON DELETE CASCADE,
    PRIMARY KEY (message_id, user_id) -- in this order for deleting messages
) WITHOUT ROWID;
