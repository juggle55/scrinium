-- name: AddTask :exec
INSERT INTO tasks (object_id, collection_id, done, done_at, parent) VALUES (?, ?, ?, ?, ?);

-- name: IndexTask :exec
INSERT INTO task_search (rowid, text) VALUES (CAST(@id AS INTEGER), CAST(@text AS TEXT));

-- name: TaskWasRead :exec
DELETE FROM tasks_to_read WHERE object_id = ?;

-- The lists come first, see events.sql for CROSS JOIN.

-- name: OpenTasks :many
-- With those that others share, unless the user hides them.
SELECT o.id, o.collection_id, o.etag, o.data, CAST(c.user_id <> @user_id AS BOOLEAN) AS shared, CAST(COALESCE((SELECT p.id FROM dav_objects AS p JOIN tasks AS pt ON pt.object_id = p.id
        WHERE t.parent <> '' AND p.uid = t.parent AND p.collection_id = o.collection_id AND p.id <> o.id LIMIT 1), 0) AS INTEGER) AS parent_id
FROM dav_collections AS c CROSS JOIN tasks AS t ON t.collection_id = c.id CROSS JOIN dav_objects AS o ON o.id = t.object_id
WHERE (c.user_id = @user_id OR EXISTS (SELECT 1 FROM working_shares AS w WHERE w.grantee_id = @user_id AND w.collection_id = c.id AND NOT w.hidden)) AND NOT t.done ORDER BY o.id;

-- name: DoneTasks :many
-- The same for what is done, the latest first.
SELECT o.id, o.collection_id, o.etag, o.data, CAST(c.user_id <> @user_id AS BOOLEAN) AS shared, CAST(COALESCE((SELECT p.id FROM dav_objects AS p JOIN tasks AS pt ON pt.object_id = p.id
        WHERE t.parent <> '' AND p.uid = t.parent AND p.collection_id = o.collection_id AND p.id <> o.id LIMIT 1), 0) AS INTEGER) AS parent_id
FROM dav_collections AS c CROSS JOIN tasks AS t ON t.collection_id = c.id CROSS JOIN dav_objects AS o ON o.id = t.object_id
WHERE (c.user_id = @user_id OR EXISTS (SELECT 1 FROM working_shares AS w WHERE w.grantee_id = @user_id AND w.collection_id = c.id AND NOT w.hidden)) AND t.done ORDER BY t.done_at DESC, o.id DESC LIMIT @max_tasks;

-- name: TaskParent :one
-- The id of the task that another one belongs to.
SELECT p.id FROM dav_objects AS p JOIN tasks AS t ON t.object_id = p.id WHERE p.collection_id = @collection_id AND p.uid = @uid AND p.id <> @id LIMIT 1;

-- name: TaskFamily :many
-- By which task the others in a list belong to: enough to find everything below one.
SELECT o.id, o.uid, t.parent FROM tasks AS t JOIN dav_objects AS o ON o.id = t.object_id WHERE t.collection_id = ? AND t.parent <> '' ORDER BY o.id;

-- name: TasksWithAlarms :many
SELECT o.id, o.uid, o.data, CAST(c.user_id <> @user_id AS BOOLEAN) AS shared FROM dav_collections AS c
CROSS JOIN tasks AS t ON t.collection_id = c.id CROSS JOIN dav_objects AS o ON o.id = t.object_id
WHERE ((c.user_id = @user_id AND NOT c.hidden) OR EXISTS (SELECT 1 FROM working_shares AS w WHERE w.grantee_id = @user_id AND w.collection_id = c.id AND NOT w.hidden AND w.remind))
    AND NOT t.done AND instr(o.data, 'BEGIN:VALARM') > 0;

-- name: SetRepeatsLost :exec
UPDATE dav_collections SET repeats_lost = ? WHERE id = ?;

-- name: TaskLists :many
SELECT id, COALESCE(account_id, 0) AS account_id, name, color, writable, read_only, hidden, repeats_lost, (SELECT COUNT(*) FROM tasks AS t WHERE t.collection_id = collections.id AND NOT t.done) AS open,
    (SELECT COUNT(*) FROM dav_objects AS o WHERE o.collection_id = collections.id AND o.unreadable) AS unreadable
FROM collections WHERE user_id = ? AND kind = 'calendar' AND tasks ORDER BY name COLLATE NOCASE, id;

-- name: SharedTaskLists :many
SELECT c.id, c.name, c.color, CAST(w.permission = 'write' AND c.writable AS BOOLEAN) AS writable, CAST(w.hidden AS BOOLEAN) AS hidden, c.repeats_lost,
    (SELECT COUNT(*) FROM tasks AS t WHERE t.collection_id = c.id AND NOT t.done) AS open, w.id AS share_id, w.owner_id, o.name AS owner, COALESCE(c.account_id, 0) AS account_id
FROM working_shares AS w JOIN collections AS c ON c.id = w.collection_id JOIN users AS o ON o.id = w.owner_id
WHERE w.grantee_id = @user_id AND w.kind = 'calendar' AND c.tasks ORDER BY o.name, c.name COLLATE NOCASE, c.id;
