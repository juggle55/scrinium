-- 0031: which newsletters someone has unsubscribed from.

CREATE TABLE unsubscribed (
    user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    list    TEXT    NOT NULL, -- its List-Id or the address of the sender, see mime.Message.List
    way     TEXT    NOT NULL CHECK (way IN ('oneClick', 'mail', 'page')), -- page: it was only opened
    at      TEXT    NOT NULL,
    PRIMARY KEY (user_id, list)
) WITHOUT ROWID;

-- The list that a draft unsubscribes from. It counts once the message was sent.
ALTER TABLE drafts ADD COLUMN unsubscribes TEXT NOT NULL DEFAULT '';
