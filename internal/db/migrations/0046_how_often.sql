-- 0046: how often Scrinium asks the servers, in minutes. The choices are also in
-- internal/pace/pace.go.

ALTER TABLE users ADD COLUMN sync_folders_minutes INTEGER NOT NULL DEFAULT 5 CONSTRAINT users_sync_folders CHECK (sync_folders_minutes IN (1, 2, 5, 15, 30, 60));
ALTER TABLE users ADD COLUMN sync_dav_minutes     INTEGER NOT NULL DEFAULT 2 CONSTRAINT users_sync_dav CHECK (sync_dav_minutes IN (1, 2, 5, 15, 30, 60));
-- For calendars from an address. 0 is as often as the file says.
ALTER TABLE users ADD COLUMN sync_feeds_minutes   INTEGER NOT NULL DEFAULT 0 CONSTRAINT users_sync_feeds CHECK (sync_feeds_minutes IN (0, 60, 360, 1440));

-- 0 is what the user has chosen for all accounts.
ALTER TABLE accounts ADD COLUMN sync_folders_minutes INTEGER NOT NULL DEFAULT 0 CONSTRAINT accounts_sync_folders CHECK (sync_folders_minutes IN (0, 1, 2, 5, 15, 30, 60));
ALTER TABLE accounts ADD COLUMN sync_dav_minutes     INTEGER NOT NULL DEFAULT 0 CONSTRAINT accounts_sync_dav CHECK (sync_dav_minutes IN (0, 1, 2, 5, 15, 30, 60));
