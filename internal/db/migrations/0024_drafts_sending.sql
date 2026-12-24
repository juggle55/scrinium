-- 0024: drafts on the mail server, sending later, taking back.

ALTER TABLE accounts ADD COLUMN save_drafts INTEGER NOT NULL DEFAULT 1;

-- Seconds in which a message can be taken back, 0 for not at all.
ALTER TABLE users ADD COLUMN undo_seconds INTEGER NOT NULL DEFAULT 10;

-- The Message-ID of the copies on the server. It stays the same for a draft.
ALTER TABLE drafts ADD COLUMN message_id    TEXT    NOT NULL DEFAULT '';
-- Goes up with every change. copied is the version on the server, -1 for none.
ALTER TABLE drafts ADD COLUMN version       INTEGER NOT NULL DEFAULT 0;
ALTER TABLE drafts ADD COLUMN copied        INTEGER NOT NULL DEFAULT -1;
ALTER TABLE drafts ADD COLUMN copy_digest   TEXT    NOT NULL DEFAULT ''; -- of the last copy
ALTER TABLE drafts ADD COLUMN copy_at       TEXT    NOT NULL DEFAULT ''; -- not before
-- What to tell the user, see Notice in internal/mail/send.
ALTER TABLE drafts ADD COLUMN notice        TEXT    NOT NULL DEFAULT '';
-- The draft with a newer version from another program. This one is hidden, and
-- comes back if someone still has it open and changes it. No reference, because
-- it must not come back when the other one is sent.
ALTER TABLE drafts ADD COLUMN superseded_by INTEGER NOT NULL DEFAULT 0;
ALTER TABLE drafts ADD COLUMN superseded_at TEXT    NOT NULL DEFAULT '';

-- Copies on the mail servers. They outlive their draft until they are deleted
-- there. uid is 0 while the server has not confirmed that it has the message.
CREATE TABLE draft_copies (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    account_id  INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    draft_id    INTEGER REFERENCES drafts (id) ON DELETE SET NULL,
    message_id  TEXT    NOT NULL,
    digest      TEXT    NOT NULL,            -- SHA-256 of the message
    mailbox     TEXT    NOT NULL DEFAULT '',
    uidvalidity INTEGER NOT NULL DEFAULT 0,
    uid         INTEGER NOT NULL DEFAULT 0,
    adopted     INTEGER NOT NULL DEFAULT 0,  -- written by another program
    later       TEXT    NOT NULL DEFAULT ''  -- do not try to delete it before
);
CREATE INDEX draft_copies_by_draft ON draft_copies (draft_id);
CREATE INDEX draft_copies_by_place ON draft_copies (account_id, mailbox, uid);

-- When the user wants a message to go out, or empty for at once. Until then,
-- the column message is empty: it is built from the draft when it is due.
ALTER TABLE outbox ADD COLUMN send_at TEXT NOT NULL DEFAULT '';
