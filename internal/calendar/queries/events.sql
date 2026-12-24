-- name: AddEvent :exec
INSERT INTO events (object_id, collection_id, first_at, last_at) VALUES (?, ?, ?, ?);

-- name: AddEventText :one
INSERT INTO event_texts (object_id, key, repeats) VALUES (?, ?, ?) RETURNING id;

-- name: IndexEventText :exec
INSERT INTO event_search (rowid, text) VALUES (CAST(@id AS INTEGER), CAST(@text AS TEXT));

-- name: EventsBetween :many
SELECT o.id, o.collection_id, o.data FROM dav_collections AS c
JOIN events AS e ON e.collection_id = c.id JOIN dav_objects AS o ON o.id = e.object_id
WHERE c.user_id = @user_id AND c.kind = 'calendar' AND e.first_at < @before AND (e.last_at IS NULL OR e.last_at >= CAST(@from AS INTEGER)) ORDER BY o.id;

-- name: EventsWithAlarms :many
SELECT o.id, o.collection_id, o.uid, o.data FROM dav_collections AS c
JOIN events AS e ON e.collection_id = c.id JOIN dav_objects AS o ON o.id = e.object_id
WHERE c.user_id = @user_id AND c.kind = 'calendar' AND NOT c.hidden AND e.first_at < @before AND (e.last_at IS NULL OR e.last_at >= CAST(@from AS INTEGER))
    AND instr(o.data, 'BEGIN:VALARM') > 0;

-- name: EventData :one
SELECT data FROM dav_objects WHERE id = ?;
