-- name: AddEvent :exec
INSERT INTO events (object_id, collection_id, first_at, last_at) VALUES (?, ?, ?, ?);

-- name: AddEventText :one
INSERT INTO event_texts (object_id, key, repeats) VALUES (?, ?, ?) RETURNING id;

-- name: IndexEventText :exec
INSERT INTO event_search (rowid, text) VALUES (CAST(@id AS INTEGER), CAST(@text AS TEXT));

-- SQLite would like to start with the objects, because their order is wanted, and would read those of
-- all users. CROSS JOIN keeps it to the order that is written here: the calendars come first.

-- name: EventsBetween :many
-- With those that others share, unless the user hides them.
SELECT o.id, o.collection_id, o.data, CAST(c.user_id <> @user_id AS BOOLEAN) AS shared, c.subscribed,
    CAST(c.user_id = @user_id AND c.read_only AND NOT c.subscribed AND NOT c.hidden AS BOOLEAN) AS made_by_server FROM dav_collections AS c
CROSS JOIN events AS e ON e.collection_id = c.id CROSS JOIN dav_objects AS o ON o.id = e.object_id
WHERE (c.user_id = @user_id OR EXISTS (SELECT 1 FROM working_shares AS w WHERE w.grantee_id = @user_id AND w.collection_id = c.id AND NOT w.hidden)) AND c.kind = 'calendar' AND e.first_at < @before AND (e.last_at IS NULL OR e.last_at >= CAST(@from AS INTEGER)) ORDER BY o.id;

-- name: EventsWithAlarms :many
-- Those that others share and those from an address only if the user wants that.
SELECT o.id, o.collection_id, o.uid, o.data, CAST(c.user_id <> @user_id AS BOOLEAN) AS shared FROM dav_collections AS c
CROSS JOIN events AS e ON e.collection_id = c.id CROSS JOIN dav_objects AS o ON o.id = e.object_id
WHERE ((c.user_id = @user_id AND NOT c.hidden AND NOT EXISTS (SELECT 1 FROM subscriptions AS s WHERE s.collection_id = c.id AND NOT s.remind)) OR EXISTS (SELECT 1 FROM working_shares AS w WHERE w.grantee_id = @user_id AND w.collection_id = c.id AND NOT w.hidden AND w.remind)) AND c.kind = 'calendar' AND e.first_at < @before AND (e.last_at IS NULL OR e.last_at >= CAST(@from AS INTEGER))
    AND instr(o.data, 'BEGIN:VALARM') > 0;

-- name: EventData :one
SELECT data FROM dav_objects WHERE id = ?;
