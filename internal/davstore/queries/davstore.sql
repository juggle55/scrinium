-- name: LoginIsStill :one
-- Whether an account still has the server and the login that something was loaded with. The secret differs
-- each time that a password is entered.
SELECT EXISTS (SELECT 1 FROM dav_settings AS s JOIN logins AS l ON l.id = s.login_id
    WHERE s.account_id = @account_id AND l.username = @username AND l.secret_enc = @secret_enc AND s.address = @address AND s.contacts_address = @contacts_address);

-- name: AddSubscribed :one
INSERT INTO dav_collections (user_id, kind, path, name, color, read_only, subscribed) VALUES (?, ?, ?, ?, ?, 1, 1) RETURNING id;

-- name: DeleteSubscribed :execrows
DELETE FROM dav_collections WHERE id = ? AND user_id = ? AND subscribed;

-- name: ChangeSubscribed :execrows
-- What is NULL stays.
UPDATE dav_collections SET name = COALESCE(sqlc.narg('name'), name), color = COALESCE(sqlc.narg('color'), color)
WHERE id = @id AND user_id = @user_id AND subscribed;

-- name: Collections :many
SELECT id, path, name, sync_token, seen_token FROM dav_collections WHERE account_id = CAST(@account_id AS INTEGER) AND kind = @kind ORDER BY id;

-- name: Collection :one
SELECT id, COALESCE(account_id, 0) AS account_id, path, name, writable, events, tasks FROM collections WHERE id = ? AND user_id = ? AND kind = ?;

-- name: CollectionsAsListed :many
-- As the server lists them, so without what only Scrinium knows.
SELECT path, name, color, read_only, events, tasks FROM dav_collections WHERE account_id = CAST(@account_id AS INTEGER) AND kind = @kind;

-- name: CollectionNames :many
-- All of a kind on the server, or only the one with an id if that is not 0.
SELECT id, name, color FROM dav_collections WHERE user_id = @user_id AND kind = @kind AND NOT subscribed AND (CAST(@id AS INTEGER) = 0 OR id = @id)
ORDER BY name COLLATE NOCASE, id;

-- name: PutCollection :exec
INSERT INTO dav_collections (user_id, account_id, kind, path, name, color, read_only, events, tasks) VALUES (?, CAST(@account_id AS INTEGER), ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (account_id, kind, path) DO UPDATE SET name = excluded.name, color = excluded.color, read_only = excluded.read_only, events = excluded.events, tasks = excluded.tasks;

-- name: DeleteCollection :exec
DELETE FROM dav_collections WHERE account_id = CAST(@account_id AS INTEGER) AND kind = @kind AND path = @path;

-- name: SetHidden :execrows
UPDATE dav_collections SET hidden = ? WHERE id = ? AND user_id = ? AND kind = ?;

-- name: SetReadOnly :execrows
UPDATE dav_collections SET user_read_only = ? WHERE id = ? AND user_id = ? AND kind = ?;

-- name: ForgetInvitationCalendar :exec
UPDATE user_settings SET invitation_calendar = NULL WHERE user_id = ? AND invitation_calendar = ?;

-- name: SetTokens :exec
UPDATE dav_collections SET sync_token = ?, seen_token = ? WHERE id = ?;

-- name: PutObject :one
INSERT INTO dav_objects (collection_id, path, etag, uid, data, unreadable) VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (collection_id, path) DO UPDATE SET etag = excluded.etag, uid = excluded.uid, data = excluded.data, unreadable = excluded.unreadable
RETURNING id;

-- name: DeleteObject :exec
DELETE FROM dav_objects WHERE collection_id = ? AND path = ?;

-- name: ObjectID :one
SELECT id FROM dav_objects WHERE collection_id = ? AND path = ?;

-- name: ObjectVersions :many
SELECT path, etag FROM dav_objects WHERE collection_id = ?;

-- name: ObjectToIndex :one
SELECT collection_id, data FROM dav_objects WHERE id = ? AND NOT unreadable;

-- name: ObjectsAfter :many
SELECT id, data FROM dav_objects WHERE collection_id = @collection_id AND id > @after ORDER BY id LIMIT 50;

-- name: KnownObjects :many
SELECT o.uid, o.id, o.collection_id, COALESCE(c.account_id, 0) AS account_id, o.path, o.etag FROM dav_objects AS o
JOIN dav_collections AS c ON c.id = o.collection_id WHERE c.user_id = ? AND c.kind = ? AND NOT c.subscribed AND o.uid <> '' ORDER BY o.id;

-- name: ObjectData :one
SELECT o.data FROM dav_objects AS o JOIN dav_collections AS c ON c.id = o.collection_id WHERE o.id = ? AND c.user_id = ?;
