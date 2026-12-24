-- 0020: notifications on phones and computers.

-- The key with which Scrinium signs what it sends to push services. Sealed, see
-- internal/secrets. With another secret key, a new one is made, and all devices
-- have to be registered again.
CREATE TABLE push_key (
    id      INTEGER PRIMARY KEY CHECK (id = 1),
    key_enc BLOB NOT NULL
);

-- Browsers that want notifications. They belong to a login: once it ends,
-- nothing may arrive there any more. Whoever knows the address of a browser at
-- its push service can send something there, so it is sealed, and only its hash
-- can be compared.
CREATE TABLE push_devices (
    id               INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id          INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    session_id       INTEGER NOT NULL UNIQUE REFERENCES sessions (id) ON DELETE CASCADE,
    endpoint_hash    BLOB    NOT NULL UNIQUE,
    subscription_enc BLOB    NOT NULL,
    contact          TEXT    NOT NULL, -- Scrinium's own address, for the push service
    name             TEXT    NOT NULL,
    language         TEXT    NOT NULL, -- of the browser
    created_at       TEXT    NOT NULL,
    last_sent_at     TEXT    NOT NULL DEFAULT ''
);

CREATE INDEX push_devices_by_user ON push_devices (user_id);

-- Which accounts notify, and how much is said: 'subject', 'sender' or 'none'.
ALTER TABLE accounts ADD COLUMN notify INTEGER NOT NULL DEFAULT 1;
ALTER TABLE users ADD COLUMN notify_detail TEXT NOT NULL DEFAULT 'subject';
