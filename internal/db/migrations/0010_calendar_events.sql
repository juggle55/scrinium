-- 0010: a copy of all calendar objects. Everything here can be loaded again:
-- deleting the rows and emptying the tokens is enough.

-- The server's token for what the copy holds, and the one the list of calendars
-- showed at that time. Servers write them differently, so only the second one
-- can tell whether something changed.
ALTER TABLE dav_collections ADD COLUMN sync_token TEXT NOT NULL DEFAULT '';
ALTER TABLE dav_collections ADD COLUMN seen_token TEXT NOT NULL DEFAULT '';

CREATE TABLE dav_objects (
    id            INTEGER PRIMARY KEY AUTOINCREMENT, -- never used again
    collection_id INTEGER NOT NULL REFERENCES dav_collections (id) ON DELETE CASCADE,
    path          TEXT    NOT NULL, -- on the server, escaped
    etag          TEXT    NOT NULL,
    uid           TEXT    NOT NULL,
    data          TEXT    NOT NULL, -- as the server sent it
    unreadable    INTEGER NOT NULL DEFAULT 0,
    UNIQUE (collection_id, path)
);

-- When an event takes place, to find those that matter for a period. The rest
-- is read from the object.
CREATE TABLE events (
    object_id     INTEGER PRIMARY KEY REFERENCES dav_objects (id) ON DELETE CASCADE,
    collection_id INTEGER NOT NULL REFERENCES dav_collections (id) ON DELETE CASCADE,
    first_at      INTEGER NOT NULL, -- Unix seconds, for a series the first start
    last_at       INTEGER           -- the last end, NULL if the series has none
);

CREATE INDEX events_by_time ON events (collection_id, first_at);
