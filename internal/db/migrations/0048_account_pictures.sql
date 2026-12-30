-- 0048: a picture of the user's own on the round button of an account, in place of the icon or the letter.
-- Only PNG, made by the browser: see internal/accounts/picture.go.

CREATE TABLE account_pictures (
    account_id INTEGER PRIMARY KEY REFERENCES accounts (id) ON DELETE CASCADE,
    version    TEXT    NOT NULL CONSTRAINT account_pictures_version CHECK (version <> ''), -- changes with the picture
    png        BLOB    NOT NULL
);
