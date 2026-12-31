-- 0051: a second factor for the login with a password: codes from an app (TOTP, RFC 6238).

CREATE TABLE second_factors (
    user_id    INTEGER PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    key_enc    BLOB    NOT NULL, -- sealed with the secret key
    last_step  INTEGER NOT NULL, -- of the last code that was used, so that none works twice
    created_at TEXT    NOT NULL
);

-- For when the app is lost. A code that was used is deleted. A restored backup has none, because it does not know which
-- of them were used since.
CREATE TABLE recovery_codes (
    user_id   INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    code_hash BLOB    NOT NULL, -- SHA-256 is enough for 80 random bits
    PRIMARY KEY (user_id, code_hash)
) WITHOUT ROWID;
