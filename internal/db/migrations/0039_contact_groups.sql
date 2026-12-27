-- 0039: groups of contacts. All of it is read from the vCards, and can be thrown away.

-- The UID without "urn:uuid:" and in lower case, as groups name their members. NULL means that
-- nobody has looked yet: what was stored before is read once in the background.
ALTER TABLE contacts ADD COLUMN uid TEXT;
CREATE INDEX contacts_by_uid ON contacts (uid);

-- vCards that are a list of other contacts.
CREATE TABLE contact_groups (
    object_id     INTEGER PRIMARY KEY REFERENCES dav_objects (id) ON DELETE CASCADE,
    collection_id INTEGER NOT NULL REFERENCES dav_collections (id) ON DELETE CASCADE,
    name          TEXT    NOT NULL
);
CREATE INDEX contact_groups_by_collection ON contact_groups (collection_id);

-- A member is a contact, which may not be there, or only an address.
CREATE TABLE contact_group_members (
    group_id INTEGER NOT NULL REFERENCES contact_groups (object_id) ON DELETE CASCADE,
    position INTEGER NOT NULL,
    uid      TEXT    NOT NULL, -- as in contacts, or empty
    addr     TEXT    NOT NULL,
    PRIMARY KEY (group_id, position)
) WITHOUT ROWID;

-- The names of groups that a contact has itself.
CREATE TABLE contact_categories (
    object_id INTEGER NOT NULL REFERENCES contacts (object_id) ON DELETE CASCADE,
    name      TEXT    NOT NULL,
    PRIMARY KEY (object_id, name)
) WITHOUT ROWID;
