-- 0026: administrators, locked users, invitations.

ALTER TABLE users ADD COLUMN admin  INTEGER NOT NULL DEFAULT 0;
-- Cannot log in, and has no logins.
ALTER TABLE users ADD COLUMN locked INTEGER NOT NULL DEFAULT 0;

-- Someone has to be able to manage the others.
UPDATE users SET admin = 1 WHERE id = (SELECT id FROM users ORDER BY created_at, id LIMIT 1);

-- From now on, password_hash is empty for users who have to choose a password
-- first, with an invitation.

-- The administrators who can log in. One of them always has to be left.
CREATE VIEW working_admins AS
SELECT id FROM users WHERE admin AND NOT locked AND password_hash <> '';

-- Links with which a user chooses a password, at most one for each user. Only
-- the SHA-256 hash of the token is stored. Not the invitations to events, which
-- are in the calendar.
CREATE TABLE user_invitations (
    user_id    INTEGER PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    token_hash BLOB    NOT NULL UNIQUE,
    created_by INTEGER REFERENCES users (id) ON DELETE SET NULL, -- NULL: on the command line, or by someone who is gone
    created_at TEXT    NOT NULL,
    expires_at TEXT    NOT NULL,
    used_at    TEXT    NOT NULL DEFAULT ''
);

-- Until now, nobody could delete a user. The next one must not get the same id:
-- a request that is still running, or something in memory, would then belong to
-- someone else. The table cannot get AUTOINCREMENT any more without being built
-- anew, which would delete everything that refers to it.
CREATE TRIGGER users_keep_last_id AFTER DELETE ON users BEGIN
    INSERT INTO settings (key, value) VALUES ('last_user_id', old.id)
    ON CONFLICT (key) DO UPDATE SET value = max(CAST(value AS INTEGER), old.id);
END;
