-- 0009: the login to the calendar server, and the calendars there.

-- One per user. password_enc is sealed, see internal/secrets.
CREATE TABLE dav_accounts (
    user_id      INTEGER PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    username     TEXT NOT NULL,
    password_enc BLOB NOT NULL
);

-- A copy of what the server has; it can be loaded again at any time. Ids are
-- never used again, so an outdated tab cannot mean another calendar.
CREATE TABLE dav_collections (
    id        INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id   INTEGER NOT NULL REFERENCES dav_accounts (user_id) ON DELETE CASCADE,
    kind      TEXT    NOT NULL CHECK (kind IN ('calendar', 'addressbook')),
    path      TEXT    NOT NULL, -- on the server, escaped
    name      TEXT    NOT NULL,
    color     TEXT    NOT NULL, -- #rrggbb, #rrggbbaa or empty
    read_only INTEGER NOT NULL,
    UNIQUE (user_id, path)
);
