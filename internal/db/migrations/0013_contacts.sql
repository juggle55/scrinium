-- 0013: what lists and suggestions need to know about contacts. The rest is in
-- dav_objects, which is slow to read because of the photos. Everything here can
-- be loaded again, see 0010.

-- Lists of contacts (KIND:group) are only in dav_objects.
CREATE TABLE contacts (
    object_id     INTEGER PRIMARY KEY REFERENCES dav_objects (id) ON DELETE CASCADE,
    collection_id INTEGER NOT NULL REFERENCES dav_collections (id) ON DELETE CASCADE,
    name          TEXT    NOT NULL, -- as it is shown
    first_name    TEXT    NOT NULL,
    last_name     TEXT    NOT NULL,
    nickname      TEXT    NOT NULL,
    organization  TEXT    NOT NULL,
    phones        TEXT    NOT NULL, -- numbers in a JSON array
    has_photo     INTEGER NOT NULL
);

CREATE INDEX contacts_by_collection ON contacts (collection_id);

CREATE TABLE contact_emails (
    object_id INTEGER NOT NULL REFERENCES contacts (object_id) ON DELETE CASCADE,
    position  INTEGER NOT NULL, -- 0 is the preferred one
    addr      TEXT    NOT NULL COLLATE NOCASE,
    domain    TEXT    NOT NULL COLLATE NOCASE,
    PRIMARY KEY (object_id, position)
) WITHOUT ROWID;

CREATE INDEX contact_emails_by_addr ON contact_emails (addr);
CREATE INDEX contact_emails_by_domain ON contact_emails (domain);

-- The words of names and organisations, without case and accents. Row ids are
-- those of the objects.
CREATE VIRTUAL TABLE contact_words USING fts5 (
    words,
    content = '', contentless_delete = 1, prefix = '1 2 3', tokenize = "unicode61 remove_diacritics 2"
);

CREATE TRIGGER contact_words_delete AFTER DELETE ON contacts BEGIN
    DELETE FROM contact_words WHERE rowid = old.object_id;
END;

-- Settings count them. Without it, that would read every object.
CREATE INDEX dav_objects_unreadable ON dav_objects (collection_id) WHERE unreadable;
