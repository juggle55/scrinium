-- 0052: encrypted mail with OpenPGP: the keys, and what the user wants for a message.

-- The user's own keys. The private one is locked with a passphrase that Scrinium does not have, and sealed with the
-- secret key on top of that.
CREATE TABLE pgp_keys (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id     INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    fingerprint TEXT    NOT NULL,
    public_key  BLOB    NOT NULL,
    key_enc     BLOB    NOT NULL,
    created_at  TEXT    NOT NULL,
    UNIQUE (user_id, fingerprint)
);

-- The public keys of others, one for each address.
CREATE TABLE pgp_others (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id     INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    address     TEXT    NOT NULL CONSTRAINT pgp_others_address CHECK (address <> '' AND address = lower(address)),
    fingerprint TEXT    NOT NULL,
    public_key  BLOB    NOT NULL,
    source      TEXT    NOT NULL CONSTRAINT pgp_others_source CHECK (source IN ('file', 'mail', 'domain')),
    verified    BOOLEAN NOT NULL DEFAULT 0, -- the user has compared the fingerprint
    added_at    TEXT    NOT NULL,
    UNIQUE (user_id, address)
);

ALTER TABLE drafts ADD COLUMN encrypt BOOLEAN NOT NULL DEFAULT 0;
ALTER TABLE drafts ADD COLUMN sign BOOLEAN NOT NULL DEFAULT 0;
-- It quotes something that was encrypted.
ALTER TABLE drafts ADD COLUMN quotes_secret BOOLEAN NOT NULL DEFAULT 0;
