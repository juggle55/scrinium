-- 0033: birthdays from the contacts, and calendars that are loaded from an address.

-- A day like 1990-12-10, or --12-10 without a year, and empty without a birthday. NULL
-- means that nobody has looked yet: what was stored before is read once in the background.
ALTER TABLE contacts ADD COLUMN birthday TEXT;
CREATE INDEX contacts_with_birthday ON contacts (collection_id) WHERE birthday <> '';

-- The calendar with the birthdays is only calculated.
ALTER TABLE users ADD COLUMN birthdays        INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN birthdays_hidden INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN birthdays_remind TEXT    NOT NULL DEFAULT '' CHECK (birthdays_remind IN ('', 'day', 'dayBefore'));

-- Calendars from an address are among the others, so that lists, the search, shares and
-- reminders have them, too. They are always read_only, and the sync with the calendar server
-- leaves them alone. Someone without a login there has a row in dav_accounts with an empty
-- user name, because collections belong to one.
ALTER TABLE dav_collections ADD COLUMN subscribed INTEGER NOT NULL DEFAULT 0;

CREATE TABLE subscriptions (
    collection_id INTEGER PRIMARY KEY REFERENCES dav_collections (id) ON DELETE CASCADE,
    address_enc   BLOB    NOT NULL, -- sealed like a password: who knows it can read the calendar
    host          TEXT    NOT NULL, -- all that is shown of it
    etag          TEXT    NOT NULL DEFAULT '', -- both as the server has sent them
    last_modified TEXT    NOT NULL DEFAULT '',
    next_at       INTEGER NOT NULL, -- Unix seconds
    every_seconds INTEGER NOT NULL DEFAULT 21600, -- as often as the file wants
    failures      INTEGER NOT NULL DEFAULT 0, -- since it has worked
    last_success  TEXT    NOT NULL DEFAULT '',
    error_text    TEXT    NOT NULL DEFAULT '', -- like that of the outbox
    left_out      INTEGER NOT NULL DEFAULT 0, -- damaged events
    remind        INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX subscriptions_by_time ON subscriptions (next_at);
