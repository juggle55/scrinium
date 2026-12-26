-- name: AddSubscription :exec
INSERT INTO subscriptions (collection_id, address_enc, host, next_at) VALUES (?, ?, ?, ?);

-- name: CountSubscriptions :one
SELECT COUNT(*) FROM dav_collections WHERE user_id = ? AND subscribed;

-- name: NextSubscription :one
-- The one that waits the longest.
SELECT s.collection_id, c.user_id, s.address_enc, s.host, s.etag, s.last_modified, s.next_at, s.every_seconds, s.failures
FROM subscriptions AS s JOIN dav_collections AS c ON c.id = s.collection_id JOIN users AS u ON u.id = c.user_id
WHERE NOT u.locked ORDER BY s.next_at, s.collection_id LIMIT 1;

-- name: SetLoaded :exec
UPDATE subscriptions SET etag = ?, last_modified = ?, every_seconds = ?, next_at = ?, failures = 0, last_success = ?, error_text = '', left_out = ? WHERE collection_id = ?;

-- name: SetUnchanged :exec
UPDATE subscriptions SET next_at = ?, failures = 0, last_success = ?, error_text = '' WHERE collection_id = ?;

-- name: SetFailed :exec
UPDATE subscriptions SET next_at = ?, failures = failures + 1, error_text = ? WHERE collection_id = ?;

-- name: SetRemind :exec
UPDATE subscriptions SET remind = ? WHERE collection_id = ?;
