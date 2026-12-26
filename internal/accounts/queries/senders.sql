-- name: Senders :many
-- Those of one account, or of all of a user if account_id is 0. The account's own
-- is the first.
SELECT s.account_id, s.id, s.address, COALESCE(s.name, '') AS name, s.signature, s.main, s.is_default, s.name IS NULL AS needs_name
FROM senders AS s JOIN accounts AS a ON a.id = s.account_id
WHERE a.user_id = @user_id AND (CAST(@account_id AS INTEGER) = 0 OR a.id = @account_id) ORDER BY s.main DESC, s.id;

-- name: AddSender :one
INSERT INTO senders (account_id, address, name, signature) VALUES (?, ?, ?, ?) RETURNING id;

-- name: ChangeSender :exec
-- NULL stays as it is.
UPDATE senders SET name = COALESCE(sqlc.narg(name), name), signature = COALESCE(sqlc.narg(signature), signature) WHERE id = @id;

-- name: ClearDefaultSender :exec
UPDATE senders SET is_default = 0 WHERE account_id = ? AND is_default = 1;

-- name: SetDefaultSender :exec
UPDATE senders SET is_default = 1 WHERE id = ?;

-- name: DeleteSender :exec
DELETE FROM senders WHERE id = ?;

-- name: ImageSenders :many
SELECT address FROM image_senders WHERE user_id = ? ORDER BY address;

-- name: AddImageSender :exec
INSERT INTO image_senders (user_id, address)
SELECT @user_id, @address WHERE (SELECT COUNT(*) FROM image_senders AS i WHERE i.user_id = @user_id) < CAST(@max AS INTEGER) ON CONFLICT DO NOTHING;

-- name: RemoveImageSender :exec
DELETE FROM image_senders WHERE user_id = ? AND address = ?;

-- name: LoadsImages :one
SELECT EXISTS (SELECT 1 FROM image_senders WHERE user_id = ? AND address = ?);

-- name: Unsubscribed :one
SELECT way, at FROM unsubscribed WHERE user_id = ? AND list = ?;

-- name: SetUnsubscribed :exec
-- That a page was opened says less than what is there already.
INSERT INTO unsubscribed (user_id, list, way, at) VALUES (?, ?, ?, ?)
ON CONFLICT (user_id, list) DO UPDATE SET way = excluded.way, at = excluded.at WHERE excluded.way <> 'page' OR unsubscribed.way = 'page';
