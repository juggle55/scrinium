-- 0002: users and login sessions.

-- One row per person who can log in. Created with `scrinium user add`.
-- password_hash is an Argon2id hash in PHC string format, so the parameters
-- can be raised later without breaking existing hashes.
CREATE TABLE users (
    id            INTEGER PRIMARY KEY,
    name          TEXT NOT NULL COLLATE NOCASE UNIQUE,
    password_hash TEXT NOT NULL,
    created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

-- One row per logged-in browser. Only the SHA-256 hash of the cookie's token
-- is stored, so a leaked database does not contain usable sessions.
CREATE TABLE sessions (
    id           INTEGER PRIMARY KEY,
    token_hash   BLOB    NOT NULL UNIQUE,
    user_id      INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at   TEXT    NOT NULL,
    last_seen_at TEXT    NOT NULL,
    expires_at   TEXT    NOT NULL,
    user_agent   TEXT    NOT NULL DEFAULT ''
);

CREATE INDEX sessions_by_user    ON sessions (user_id);
CREATE INDEX sessions_by_expires ON sessions (expires_at);

-- Every mail account belongs to a user. SQLite accepts NOT NULL without a
-- default only while the table is empty, which it is: nothing before this
-- migration could create an account.
ALTER TABLE accounts ADD COLUMN user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE;

CREATE INDEX accounts_by_user ON accounts (user_id);
