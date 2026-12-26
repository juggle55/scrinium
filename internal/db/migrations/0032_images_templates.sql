-- 0032: images in the text of a message, and templates.

-- An image that belongs into the text and is no attachment. It stays until the draft goes, also
-- if it was removed from the text, so that the editor can bring it back.
ALTER TABLE uploads ADD COLUMN in_text INTEGER NOT NULL DEFAULT 0;
ALTER TABLE uploads ADD COLUMN width   INTEGER NOT NULL DEFAULT 0; -- in pixels, only for these

-- Texts that someone needs again and again.
CREATE TABLE templates (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name       TEXT    NOT NULL,
    subject    TEXT    NOT NULL,
    body       TEXT    NOT NULL,
    rich       TEXT,             -- like that of drafts, NULL for plain text
    updated_at TEXT    NOT NULL
);
CREATE INDEX templates_by_user ON templates (user_id);
