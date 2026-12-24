-- 0025: passkeys, and what is known about logins.

-- What passkeys know the user by. Random, because it leaves Scrinium. NULL until
-- the first passkey.
ALTER TABLE users ADD COLUMN passkey_handle BLOB;
CREATE UNIQUE INDEX users_by_passkey_handle ON users (passkey_handle);

-- AUTOINCREMENT, because browsers may still show one that was deleted.
CREATE TABLE passkeys (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id       INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    credential_id BLOB    NOT NULL UNIQUE,
    public_key    BLOB    NOT NULL,            -- DER SubjectPublicKeyInfo
    algorithm     INTEGER NOT NULL,            -- of COSE: -7, -8 or -257
    rp_id         TEXT    NOT NULL,            -- the domain it belongs to for good
    counter       INTEGER NOT NULL DEFAULT 0,
    copied        INTEGER NOT NULL DEFAULT 0,  -- the counter once went backwards
    name          TEXT    NOT NULL,
    created_at    TEXT    NOT NULL,
    last_used_at  TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX passkeys_by_user ON passkeys (user_id);

ALTER TABLE sessions ADD COLUMN method TEXT NOT NULL DEFAULT 'password' CHECK (method IN ('password', 'passkey'));
-- When the user has last proven who they are, for changing passkeys.
ALTER TABLE sessions ADD COLUMN confirmed_at TEXT NOT NULL DEFAULT '';

-- Browsers that a user has logged in with before, by the hash of a cookie that
-- outlives the login. A login with any other one is worth a notification.
CREATE TABLE browsers (
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash BLOB    NOT NULL,
    last_login TEXT    NOT NULL,
    PRIMARY KEY (user_id, token_hash)
) WITHOUT ROWID;
