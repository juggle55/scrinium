-- 0007: an index for searching messages.
--
-- Trigrams find parts of words. The index holds no copy of the texts, and its
-- row ids are those of the messages. Triggers keep it current. For the rows
-- that INSERT OR REPLACE removes, they need PRAGMA recursive_triggers.
CREATE VIRTUAL TABLE message_search USING fts5 (
    subject, sender, recipients, snippet,
    content = '', contentless_delete = 1, tokenize = "trigram remove_diacritics 1"
);

-- What the index should hold of each message.
CREATE VIEW message_search_source AS
SELECT m.id,
    COALESCE(m.subject, '') AS subject,
    COALESCE(m.from_name, '') || ' ' || COALESCE(m.from_addr, '') AS sender,
    COALESCE((
        SELECT group_concat(COALESCE(json_extract(value, '$.name'), '') || ' ' || COALESCE(json_extract(value, '$.addr'), ''), ' ')
        FROM (SELECT value FROM json_each(COALESCE(m.to_json, '[]')) UNION ALL SELECT value FROM json_each(COALESCE(m.cc_json, '[]')))
    ), '') AS recipients,
    COALESCE(m.snippet, '') AS snippet
FROM messages AS m;

INSERT INTO message_search (rowid, subject, sender, recipients, snippet)
SELECT id, subject, sender, recipients, snippet FROM message_search_source;

CREATE TRIGGER message_search_insert AFTER INSERT ON messages BEGIN
    INSERT INTO message_search (rowid, subject, sender, recipients, snippet)
    SELECT id, subject, sender, recipients, snippet FROM message_search_source WHERE id = new.id;
END;

CREATE TRIGGER message_search_delete AFTER DELETE ON messages BEGIN
    DELETE FROM message_search WHERE rowid = old.id;
END;

-- Nothing else of a message ever changes, except its flags.
CREATE TRIGGER message_search_update AFTER UPDATE OF snippet ON messages BEGIN
    INSERT OR REPLACE INTO message_search (rowid, subject, sender, recipients, snippet)
    SELECT id, subject, sender, recipients, snippet FROM message_search_source WHERE id = new.id;
END;
