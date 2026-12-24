-- 0011: calendars a user does not want to see. Only Scrinium knows this, not
-- the calendar server.
ALTER TABLE dav_collections ADD COLUMN hidden INTEGER NOT NULL DEFAULT 0;
