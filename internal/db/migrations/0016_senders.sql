-- 0016: the addresses an account can send from.
--
-- The first one of every account is its own address. Triggers keep the two
-- together, so that no code can create an account without a sender.
-- AUTOINCREMENT, because browsers may still show one that was removed.
CREATE TABLE senders (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    account_id INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    address    TEXT    NOT NULL COLLATE NOCASE,
    name       TEXT,                          -- NULL: the user was not asked yet, '': wants none
    signature  TEXT    NOT NULL DEFAULT '',
    main       INTEGER NOT NULL DEFAULT 0,    -- the address of the account
    is_default INTEGER NOT NULL DEFAULT 0,    -- for new messages
    UNIQUE (account_id, address)
);
CREATE UNIQUE INDEX senders_main    ON senders (account_id) WHERE main = 1;
CREATE UNIQUE INDEX senders_default ON senders (account_id) WHERE is_default = 1;

INSERT INTO senders (account_id, address, main, is_default) SELECT id, email, 1, 1 FROM accounts ORDER BY id;

CREATE TRIGGER senders_add AFTER INSERT ON accounts BEGIN
    INSERT INTO senders (account_id, address, main, is_default) VALUES (new.id, new.email, 1, 1);
END;

CREATE TRIGGER senders_follow AFTER UPDATE OF email ON accounts WHEN new.email <> old.email BEGIN
    UPDATE senders SET address = new.email WHERE account_id = new.id AND main = 1;
END;

-- NULL if the address was removed. Then the user has to choose another one.
ALTER TABLE drafts ADD COLUMN sender_id INTEGER REFERENCES senders (id) ON DELETE SET NULL;
UPDATE drafts SET sender_id = (SELECT id FROM senders WHERE account_id = drafts.account_id);
CREATE INDEX drafts_by_sender ON drafts (sender_id);
