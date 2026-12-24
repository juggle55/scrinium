-- 0019: loading images of some senders without asking.

-- The name with which the user's mail server signs its checks of senders (RFC
-- 8601), once the user has confirmed it. '-' is a server that leaves it out.
ALTER TABLE accounts ADD COLUMN auth_server TEXT NOT NULL DEFAULT '';

CREATE TABLE image_senders (
    user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    address TEXT    NOT NULL, -- in lower case
    PRIMARY KEY (user_id, address)
) WITHOUT ROWID;
