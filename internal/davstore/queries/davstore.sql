-- An account without a user name is no login. It only holds calendars from other addresses,
-- see migration 0033.

-- name: Login :one
SELECT username, password_enc FROM dav_accounts WHERE user_id = ? AND username <> '';

-- name: LoginIsStill :one
SELECT EXISTS (SELECT 1 FROM dav_accounts WHERE user_id = ? AND username <> '' AND password_enc = ?);

-- name: DeleteOfOtherLogin :exec
DELETE FROM dav_collections WHERE user_id = CAST(@user_id AS INTEGER) AND NOT subscribed
    AND NOT EXISTS (SELECT 1 FROM dav_accounts AS a WHERE a.user_id = @user_id AND a.username = CAST(@username AS TEXT));

-- name: SaveLogin :exec
INSERT INTO dav_accounts (user_id, username, password_enc) VALUES (?, ?, ?)
ON CONFLICT (user_id) DO UPDATE SET username = excluded.username, password_enc = excluded.password_enc;

-- name: DeleteFromServer :exec
DELETE FROM dav_collections WHERE user_id = ? AND NOT subscribed;

-- name: ForgetLogin :exec
UPDATE dav_accounts SET username = '', password_enc = x'' WHERE user_id = ?;

-- name: AddWithoutLogin :exec
INSERT INTO dav_accounts (user_id, username, password_enc) VALUES (?, '', x'') ON CONFLICT (user_id) DO NOTHING;

-- name: DeleteUnused :exec
DELETE FROM dav_accounts WHERE dav_accounts.user_id = ? AND username = ''
    AND NOT EXISTS (SELECT 1 FROM dav_collections AS c WHERE c.user_id = dav_accounts.user_id);

-- name: AddSubscribed :one
INSERT INTO dav_collections (user_id, kind, path, name, color, read_only, subscribed) VALUES (?, ?, ?, ?, ?, 1, 1) RETURNING id;

-- name: DeleteSubscribed :execrows
DELETE FROM dav_collections WHERE id = ? AND user_id = ? AND subscribed;

-- name: ChangeSubscribed :execrows
-- What is NULL stays.
UPDATE dav_collections SET name = COALESCE(sqlc.narg('name'), name), color = COALESCE(sqlc.narg('color'), color)
WHERE id = @id AND user_id = @user_id AND subscribed;

-- name: UsersWithLogin :many
SELECT user_id FROM dav_accounts WHERE username <> '';

-- name: Collections :many
SELECT id, path, name, writable, sync_token, seen_token FROM dav_collections WHERE user_id = ? AND kind = ? AND NOT subscribed ORDER BY id;

-- name: Collection :one
SELECT id, path, name, writable, events, tasks FROM dav_collections WHERE id = ? AND user_id = ? AND kind = ?;

-- name: CollectionsAsListed :many
-- As the server lists them, so without what only Scrinium knows.
SELECT path, name, color, read_only, events, tasks FROM dav_collections WHERE user_id = ? AND kind = ? AND NOT subscribed;

-- name: CollectionNames :many
-- All of a kind on the server, or only the one with an id if that is not 0.
SELECT id, name, color FROM dav_collections WHERE user_id = @user_id AND kind = @kind AND NOT subscribed AND (CAST(@id AS INTEGER) = 0 OR id = @id)
ORDER BY name COLLATE NOCASE, id;

-- name: PutCollection :exec
INSERT INTO dav_collections (user_id, kind, path, name, color, read_only, events, tasks) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (user_id, path) DO UPDATE SET name = excluded.name, color = excluded.color, read_only = excluded.read_only, events = excluded.events, tasks = excluded.tasks;

-- name: DeleteCollection :exec
DELETE FROM dav_collections WHERE user_id = ? AND path = ?;

-- name: SetHidden :execrows
UPDATE dav_collections SET hidden = ? WHERE id = ? AND user_id = ? AND kind = ?;

-- name: SetReadOnly :execrows
UPDATE dav_collections SET user_read_only = ? WHERE id = ? AND user_id = ? AND kind = ?;

-- name: ForgetInvitationCalendar :exec
UPDATE users SET invitation_calendar = NULL WHERE id = ? AND invitation_calendar = ?;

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
SELECT o.uid, o.id, o.collection_id, o.path, o.etag FROM dav_objects AS o
JOIN dav_collections AS c ON c.id = o.collection_id WHERE c.user_id = ? AND c.kind = ? AND NOT c.subscribed AND o.uid <> '' ORDER BY o.id;

-- name: ObjectData :one
SELECT o.data FROM dav_objects AS o JOIN dav_collections AS c ON c.id = o.collection_id WHERE o.id = ? AND c.user_id = ?;
