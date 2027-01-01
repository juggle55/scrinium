-- 0053: what users have chosen outlives the copy of the mail.

-- What a user has read (seen_here) of a folder that the server has given new UIDs, such as after it was restored. It waits
-- here until the messages are loaded again, and is deleted once the folder is complete.
CREATE TABLE seen_again (
    mailbox_id INTEGER NOT NULL REFERENCES mailboxes (id) ON DELETE CASCADE,
    message_id TEXT    NOT NULL CHECK (message_id <> ''), -- Message-ID, as in messages
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    PRIMARY KEY (mailbox_id, message_id, user_id)
) WITHOUT ROWID;
CREATE INDEX seen_again_user ON seen_again (user_id);

-- Shares of folders that have ended because another program has deleted the folder, or because nobody can tell whether it
-- still is the same. The owner has not ended them, and sees them until they say that they have read it.
CREATE TABLE ended_shares (
    id         INTEGER PRIMARY KEY,
    owner_id   INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    account_id INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    grantee_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    folder     TEXT    NOT NULL, -- its name then
    since      TEXT    NOT NULL, -- created_at of the share
    at         TEXT    NOT NULL
);
CREATE INDEX ended_shares_owner ON ended_shares (owner_id);
CREATE INDEX ended_shares_account ON ended_shares (account_id);
CREATE INDEX ended_shares_grantee ON ended_shares (grantee_id);

-- The folder for later is recognised like every other one now, by its messages on the server.
ALTER TABLE mail_settings DROP COLUMN later_validity;
