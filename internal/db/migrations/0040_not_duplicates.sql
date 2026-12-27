-- 0040: which contacts look the same, but are not. Only Scrinium knows this, so it outlives the
-- copy of the contacts: they are named by their UID, as in contacts.uid. The first is the lesser one.
CREATE TABLE not_duplicates (
    user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    uid     TEXT    NOT NULL,
    other   TEXT    NOT NULL,
    PRIMARY KEY (user_id, uid, other),
    CHECK (uid < other)
) WITHOUT ROWID;
