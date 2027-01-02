-- 0055: what is written by other code at other times gets a table of its own. users keeps who someone is, and drafts what was written.
--
-- Columns are dropped where they are, so no text of a draft is copied. Every user and every draft has its row in the new tables from the
-- beginning, by a trigger, so nothing has to think of one that is missing.

CREATE TABLE before_0055 (users INTEGER NOT NULL, drafts INTEGER NOT NULL, letters INTEGER NOT NULL);
INSERT INTO before_0055 SELECT (SELECT COUNT(*) FROM users), COUNT(*), COALESCE(SUM(length(body) + length(COALESCE(rich, ''))), 0) FROM drafts;

-- What users choose for themselves.
CREATE TABLE user_settings (
    user_id              INTEGER PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    mark_seen_on_open    INTEGER NOT NULL DEFAULT 1,
    language             TEXT    NOT NULL DEFAULT '',     -- '': that of the browser
    contact_order        TEXT    NOT NULL DEFAULT 'last' CONSTRAINT settings_contact_order CHECK (contact_order IN ('last', 'first')),
    invitation_calendar  INTEGER REFERENCES dav_collections (id) ON DELETE SET NULL, -- that of the last invitation
    notify_detail        TEXT    NOT NULL DEFAULT 'subject' CONSTRAINT settings_notify_detail CHECK (notify_detail IN ('subject', 'sender', 'none')),
    reminders            INTEGER NOT NULL DEFAULT 0,
    unread_badge         INTEGER NOT NULL DEFAULT 1,
    conversations        INTEGER NOT NULL DEFAULT 1,
    formatting           INTEGER NOT NULL DEFAULT 0,
    undo_seconds         INTEGER NOT NULL DEFAULT 10,
    theme                TEXT    NOT NULL DEFAULT '',     -- '': the default one
    color_mode           TEXT    NOT NULL DEFAULT 'system' CONSTRAINT settings_color_mode CHECK (color_mode IN ('system', 'light', 'dark')),
    birthdays            INTEGER NOT NULL DEFAULT 0,
    birthdays_hidden     INTEGER NOT NULL DEFAULT 0,
    birthdays_remind     TEXT    NOT NULL DEFAULT '' CONSTRAINT settings_birthdays_remind CHECK (birthdays_remind IN ('', 'day', 'dayBefore')),
    tasks_in_calendar    INTEGER NOT NULL DEFAULT 1,
    sync_folders_minutes INTEGER NOT NULL DEFAULT 5 CONSTRAINT settings_sync_folders CHECK (sync_folders_minutes IN (1, 2, 5, 15, 30, 60)),
    sync_dav_minutes     INTEGER NOT NULL DEFAULT 2 CONSTRAINT settings_sync_dav CHECK (sync_dav_minutes IN (1, 2, 5, 15, 30, 60)),
    sync_feeds_minutes   INTEGER NOT NULL DEFAULT 0 CONSTRAINT settings_sync_feeds CHECK (sync_feeds_minutes IN (0, 60, 360, 1440)) -- 0: as their file says
);
INSERT INTO user_settings (user_id, mark_seen_on_open, language, contact_order, invitation_calendar, notify_detail, reminders, unread_badge, conversations, formatting, undo_seconds,
    theme, color_mode, birthdays, birthdays_hidden, birthdays_remind, tasks_in_calendar, sync_folders_minutes, sync_dav_minutes, sync_feeds_minutes)
SELECT id, mark_seen_on_open, language, contact_order, invitation_calendar, notify_detail, reminders, unread_badge, conversations, formatting, undo_seconds,
    theme, color_mode, birthdays, birthdays_hidden, birthdays_remind, tasks_in_calendar, sync_folders_minutes, sync_dav_minutes, sync_feeds_minutes
FROM users;

-- How far the reminders of a user are. The time zone is what the last device said.
CREATE TABLE reminder_state (
    user_id              INTEGER PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    time_zone            TEXT    NOT NULL DEFAULT '',
    reminders_since      INTEGER CHECK (reminders_since BETWEEN 100000000000 AND 253402300799999),     -- nothing that was due before
    reminders_checked_at INTEGER CHECK (reminders_checked_at BETWEEN 100000000000 AND 253402300799999) -- everything until then was looked at
);
INSERT INTO reminder_state (user_id, time_zone, reminders_since, reminders_checked_at) SELECT id, time_zone, reminders_since, reminders_checked_at FROM users;

ALTER TABLE users DROP CONSTRAINT users_contact_order;
ALTER TABLE users DROP CONSTRAINT users_notify_detail;
ALTER TABLE users DROP CONSTRAINT users_color_mode;
ALTER TABLE users DROP COLUMN mark_seen_on_open;
ALTER TABLE users DROP COLUMN language;
ALTER TABLE users DROP COLUMN contact_order;
ALTER TABLE users DROP COLUMN invitation_calendar;
ALTER TABLE users DROP COLUMN notify_detail;
ALTER TABLE users DROP COLUMN reminders;
ALTER TABLE users DROP COLUMN unread_badge;
ALTER TABLE users DROP COLUMN conversations;
ALTER TABLE users DROP COLUMN formatting;
ALTER TABLE users DROP COLUMN undo_seconds;
ALTER TABLE users DROP COLUMN theme;
ALTER TABLE users DROP COLUMN color_mode;
ALTER TABLE users DROP COLUMN birthdays;
ALTER TABLE users DROP COLUMN birthdays_hidden;
ALTER TABLE users DROP COLUMN birthdays_remind;
ALTER TABLE users DROP COLUMN tasks_in_calendar;
ALTER TABLE users DROP COLUMN sync_folders_minutes;
ALTER TABLE users DROP COLUMN sync_dav_minutes;
ALTER TABLE users DROP COLUMN sync_feeds_minutes;
ALTER TABLE users DROP COLUMN time_zone;
ALTER TABLE users DROP COLUMN reminders_since;
ALTER TABLE users DROP COLUMN reminders_checked_at;

-- How the copy of a draft on the mail server is doing. Where its copies are is in draft_copies.
CREATE TABLE draft_sync (
    draft_id      INTEGER PRIMARY KEY REFERENCES drafts (id) ON DELETE CASCADE,
    message_id    TEXT    NOT NULL DEFAULT '', -- of all its copies
    version       INTEGER NOT NULL DEFAULT 0,  -- goes up with every change
    copied        INTEGER NOT NULL DEFAULT -1, -- the version that was copied last
    copy_digest   TEXT    NOT NULL DEFAULT '', -- of the last copy
    copy_at       INTEGER CHECK (copy_at BETWEEN 100000000000 AND 253402300799999), -- not before that, as long as someone writes
    notice        TEXT    NOT NULL DEFAULT '' CONSTRAINT draft_sync_notice CHECK (notice IN ('', 'changedElsewhere', 'changedTwice', 'notOnServer', 'copyRefused', 'copyUnknown')),
    superseded_by INTEGER NOT NULL DEFAULT 0,  -- the draft with what another program has written. It can be gone already.
    superseded_at INTEGER CHECK (superseded_at BETWEEN 100000000000 AND 253402300799999)
);
INSERT INTO draft_sync (draft_id, message_id, version, copied, copy_digest, copy_at, notice, superseded_by, superseded_at)
SELECT id, message_id, version, copied, copy_digest, copy_at, notice, superseded_by, superseded_at FROM drafts;

ALTER TABLE drafts DROP CONSTRAINT drafts_notice;
ALTER TABLE drafts DROP COLUMN message_id;
ALTER TABLE drafts DROP COLUMN version;
ALTER TABLE drafts DROP COLUMN copied;
ALTER TABLE drafts DROP COLUMN copy_digest;
ALTER TABLE drafts DROP COLUMN copy_at;
ALTER TABLE drafts DROP COLUMN notice;
ALTER TABLE drafts DROP COLUMN superseded_by;
ALTER TABLE drafts DROP COLUMN superseded_at;

CREATE TRIGGER users_begin AFTER INSERT ON users BEGIN
    INSERT INTO user_settings (user_id) VALUES (new.id);
    INSERT INTO reminder_state (user_id) VALUES (new.id);
END;
CREATE TRIGGER drafts_begin AFTER INSERT ON drafts BEGIN
    INSERT INTO draft_sync (draft_id) VALUES (new.id);
END;

-- The texts of drafts exist nowhere else. If anything is missing, the update ends here and nothing was changed.
CREATE TABLE lost_0055 (n INTEGER NOT NULL, CONSTRAINT nothing_is_lost CHECK (n = 0));
INSERT INTO lost_0055 SELECT b.users - (SELECT COUNT(*) FROM users) FROM before_0055 AS b;
INSERT INTO lost_0055 SELECT b.users - (SELECT COUNT(*) FROM user_settings) FROM before_0055 AS b;
INSERT INTO lost_0055 SELECT b.users - (SELECT COUNT(*) FROM reminder_state) FROM before_0055 AS b;
INSERT INTO lost_0055 SELECT b.drafts - (SELECT COUNT(*) FROM drafts) FROM before_0055 AS b;
INSERT INTO lost_0055 SELECT b.drafts - (SELECT COUNT(*) FROM draft_sync) FROM before_0055 AS b;
INSERT INTO lost_0055 SELECT b.letters - (SELECT COALESCE(SUM(length(body) + length(COALESCE(rich, ''))), 0) FROM drafts) FROM before_0055 AS b;
DROP TABLE lost_0055;
DROP TABLE before_0055;
