-- 0030: what users share with each other, and what others change in it.

-- One row for each target and grantee. The owner is that of the target: the triggers
-- below see to it, so that nobody can share what belongs to someone else.
CREATE TABLE shares (
    id            INTEGER PRIMARY KEY AUTOINCREMENT, -- never used again, because browsers remember them
    owner_id      INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    grantee_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind          TEXT    NOT NULL,
    account_id    INTEGER REFERENCES accounts (id) ON DELETE CASCADE,
    mailbox_id    INTEGER REFERENCES mailboxes (id) ON DELETE CASCADE,
    collection_id INTEGER REFERENCES dav_collections (id) ON DELETE CASCADE,
    permission    TEXT    NOT NULL CHECK (permission IN ('read', 'write')),
    created_at    TEXT    NOT NULL,
    -- What the grantee has chosen. Everything is off at first.
    hidden        INTEGER NOT NULL DEFAULT 0,
    in_inbox      INTEGER NOT NULL DEFAULT 0, -- among all inboxes
    notify        INTEGER NOT NULL DEFAULT 0, -- of new mail
    remind        INTEGER NOT NULL DEFAULT 0, -- of events
    CHECK (grantee_id <> owner_id),
    CHECK (CASE kind
        WHEN 'account'     THEN account_id IS NOT NULL AND mailbox_id IS NULL AND collection_id IS NULL
        WHEN 'mailbox'     THEN mailbox_id IS NOT NULL AND account_id IS NULL AND collection_id IS NULL
        WHEN 'calendar'    THEN collection_id IS NOT NULL AND account_id IS NULL AND mailbox_id IS NULL
        WHEN 'addressbook' THEN collection_id IS NOT NULL AND account_id IS NULL AND mailbox_id IS NULL
        ELSE 0 END)
);
-- For deleting a target, and for asking what someone may do with it.
CREATE UNIQUE INDEX shares_account ON shares (account_id, grantee_id) WHERE account_id IS NOT NULL;
CREATE UNIQUE INDEX shares_mailbox ON shares (mailbox_id, grantee_id) WHERE mailbox_id IS NOT NULL;
CREATE UNIQUE INDEX shares_collection ON shares (collection_id, grantee_id) WHERE collection_id IS NOT NULL;
CREATE INDEX shares_grantee ON shares (grantee_id);
CREATE INDEX shares_owner ON shares (owner_id);

CREATE TRIGGER shares_only_ones_own BEFORE INSERT ON shares BEGIN
    SELECT RAISE(ABORT, 'only owners can share') WHERE new.owner_id IS NOT (
        SELECT CASE new.kind
            WHEN 'account' THEN (SELECT user_id FROM accounts WHERE id = new.account_id)
            WHEN 'mailbox' THEN (SELECT a.user_id FROM mailboxes AS b JOIN accounts AS a ON a.id = b.account_id WHERE b.id = new.mailbox_id)
            ELSE (SELECT user_id FROM dav_collections WHERE id = new.collection_id AND kind = new.kind) END);
END;
-- A share is ended and made anew instead.
CREATE TRIGGER shares_stay_where_they_are BEFORE UPDATE OF owner_id, grantee_id, kind, account_id, mailbox_id, collection_id ON shares BEGIN
    SELECT RAISE(ABORT, 'a share keeps its target');
END;

-- What others have changed. Never subjects, titles or texts. It outlives the share and
-- its target, so the names are those of that time, and goes with the owner.
CREATE TABLE share_log (
    id          INTEGER PRIMARY KEY,
    at          TEXT    NOT NULL,
    owner_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    actor_id    INTEGER REFERENCES users (id) ON DELETE SET NULL, -- NULL: someone who is gone
    actor_name  TEXT    NOT NULL,
    kind        TEXT    NOT NULL CHECK (kind IN ('account', 'mailbox', 'calendar', 'addressbook')),
    target_id   INTEGER NOT NULL,
    target_name TEXT    NOT NULL,
    action      TEXT    NOT NULL,
    count       INTEGER NOT NULL CHECK (count > 0) -- of messages, events or contacts
);
CREATE INDEX share_log_owner ON share_log (owner_id, id);
CREATE INDEX share_log_actor ON share_log (actor_id);
CREATE INDEX share_log_at ON share_log (at);

-- The shares that count. Someone who is locked keeps theirs, but reaches nothing.
CREATE VIEW working_shares AS
SELECT s.* FROM shares AS s JOIN users AS u ON u.id = s.grantee_id WHERE NOT u.locked;
