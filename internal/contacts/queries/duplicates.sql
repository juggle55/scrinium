-- name: OwnUIDs :many
-- The contacts that a user can change.
SELECT k.object_id, CAST(COALESCE(k.uid, '') AS TEXT) AS uid, COALESCE(c.account_id, 0) AS account_id FROM contacts AS k JOIN collections AS c ON c.id = k.collection_id
WHERE c.user_id = ? AND c.writable;

-- name: NotDuplicates :many
SELECT uid, other FROM not_duplicates WHERE user_id = ?;

-- name: AddNotDuplicate :exec
INSERT INTO not_duplicates (user_id, uid, other) VALUES (?, ?, ?) ON CONFLICT DO NOTHING;

-- name: GroupsWith :many
-- The groups of an account that have a member and can be changed.
SELECT DISTINCT g.object_id FROM contact_group_members AS m JOIN contact_groups AS g ON g.object_id = m.group_id JOIN collections AS c ON c.id = g.collection_id
WHERE m.uid = @uid AND m.uid <> '' AND c.account_id = CAST(@account_id AS INTEGER) AND c.writable ORDER BY g.object_id;
