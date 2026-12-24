-- 0015: indexes for searching events and contacts. The texts come from the
-- iCalendar and vCard objects, so Go fills them in the transaction that stores
-- an object, and later for those that were here before. See 0007 for trigrams.
-- Unlike there, the indexes keep their texts: words of one and two characters
-- are not in them.

-- The row ids are those of the objects. numbers has only the digits of the
-- phone numbers.
CREATE VIRTUAL TABLE contact_search USING fts5 (
    name, other, numbers, tokenize = "trigram remove_diacritics 1"
);

CREATE TRIGGER contact_search_delete AFTER DELETE ON contacts BEGIN
    DELETE FROM contact_search WHERE rowid = old.object_id;
END;

-- An object can have several events: a series, and those of its occurrences
-- that were changed on their own. key is the original start of such a one, and
-- empty otherwise.
CREATE TABLE event_texts (
    id        INTEGER PRIMARY KEY,
    object_id INTEGER NOT NULL REFERENCES events (object_id) ON DELETE CASCADE,
    key       TEXT    NOT NULL,
    repeats   INTEGER NOT NULL -- whether the time has to be calculated
);

CREATE INDEX event_texts_by_object ON event_texts (object_id);

-- The row ids are those of event_texts.
CREATE VIRTUAL TABLE event_search USING fts5 (
    text, tokenize = "trigram remove_diacritics 1"
);

CREATE TRIGGER event_search_delete AFTER DELETE ON event_texts BEGIN
    DELETE FROM event_search WHERE rowid = old.id;
END;
