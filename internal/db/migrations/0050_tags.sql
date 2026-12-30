-- 0050: tags of messages. Which message has one is on the mail server, as an IMAP keyword. The name and the colour
-- are only here.

CREATE TABLE tags (
    id       INTEGER PRIMARY KEY AUTOINCREMENT, -- never used again, because addresses of pages have them
    user_id  INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    keyword  TEXT    NOT NULL CONSTRAINT tags_keyword CHECK (keyword <> '' AND keyword = lower(keyword) AND instr(keyword, ' ') = 0),
    name     TEXT    NOT NULL CONSTRAINT tags_name CHECK (name <> ''),
    color    TEXT    NOT NULL, -- #rrggbb
    position INTEGER NOT NULL DEFAULT 0,
    -- The user has deleted it. Only for keywords that Scrinium would find again on the server and offer by itself.
    hidden   INTEGER NOT NULL DEFAULT 0,
    UNIQUE (user_id, keyword)
);

-- The keywords among the flags, without those of mail programs, in small letters and with a space between them. See
-- Flags.Keywords in internal/mail/cache/sync.go, which has the same rules.
ALTER TABLE messages ADD COLUMN keywords TEXT NOT NULL DEFAULT '';
UPDATE messages SET keywords = COALESCE((
    SELECT group_concat(keyword, ' ') FROM (
        SELECT DISTINCT lower(f.value) AS keyword FROM json_each('["' || replace(replace(replace(messages.flags, '\', '\\'), '"', '\"'), ' ', '","') || '"]') AS f
        WHERE f.value <> '' AND substr(f.value, 1, 1) <> '\' AND (substr(f.value, 1, 1) <> '$' OR lower(f.value) IN ('$label1', '$label2', '$label3', '$label4', '$label5'))
            AND lower(f.value) NOT IN ('junk', 'nonjunk', 'notjunk', 'forwarded', 'redirected') ORDER BY 1)), '')
WHERE replace(replace(replace(replace(replace(flags, '\Seen', ''), '\Answered', ''), '\Flagged', ''), '\Draft', ''), ' ', '') <> '';
-- Few messages have any, so this stays small.
CREATE INDEX messages_tagged ON messages (received_at, id) WHERE keywords <> '';
