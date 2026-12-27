-- 0034: tasks, which are in calendars, too.

-- What a calendar on the server can hold. A list of tasks is one that holds nothing else. What
-- is right for those that are here already is known after the next sync.
ALTER TABLE dav_collections ADD COLUMN events INTEGER NOT NULL DEFAULT 1;
ALTER TABLE dav_collections ADD COLUMN tasks  INTEGER NOT NULL DEFAULT 0;
-- Whether the server has lost or refused a repetition: some store no repeating tasks.
ALTER TABLE dav_collections ADD COLUMN repeats_lost INTEGER NOT NULL DEFAULT 0;

-- One row for each object with a task.
CREATE TABLE tasks (
    object_id     INTEGER PRIMARY KEY REFERENCES dav_objects (id) ON DELETE CASCADE,
    collection_id INTEGER NOT NULL REFERENCES dav_collections (id) ON DELETE CASCADE,
    done          INTEGER NOT NULL, -- a series only once all of it is
    done_at       INTEGER NOT NULL, -- Unix seconds, 0 if nobody knows
    parent        TEXT    NOT NULL  -- the UID of the task that it belongs to, or empty
);
CREATE INDEX tasks_by_collection ON tasks (collection_id, done, done_at);

-- The row ids are those of the objects.
CREATE VIRTUAL TABLE task_search USING fts5 (
    text, tokenize = "trigram remove_diacritics 1"
);
CREATE TRIGGER task_search_delete AFTER DELETE ON tasks BEGIN
    DELETE FROM task_search WHERE rowid = old.object_id;
END;

-- Tasks that were stored before this. They are read once in the background.
CREATE TABLE tasks_to_read (
    object_id INTEGER PRIMARY KEY REFERENCES dav_objects (id) ON DELETE CASCADE
);
INSERT INTO tasks_to_read SELECT o.id FROM dav_objects AS o JOIN dav_collections AS c ON c.id = o.collection_id
WHERE c.kind = 'calendar' AND NOT o.unreadable AND instr(o.data, 'BEGIN:VTODO') > 0;
