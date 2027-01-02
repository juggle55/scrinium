-- name: PutInvitation :exec
-- A new one replaces the one before.
INSERT INTO user_invitations (user_id, token_hash, created_by, created_at, expires_at) VALUES (?, ?, ?, ?, ?)
ON CONFLICT (user_id) DO UPDATE SET token_hash = excluded.token_hash, created_by = excluded.created_by,
    created_at = excluded.created_at, expires_at = excluded.expires_at, used_at = NULL;

-- name: OpenInvitation :one
SELECT u.id, u.name, u.admin, u.locked FROM user_invitations AS i JOIN users AS u ON u.id = i.user_id
WHERE i.token_hash = @token_hash AND i.used_at IS NULL AND i.expires_at > @now;

-- name: UseInvitation :exec
UPDATE user_invitations SET used_at = ? WHERE user_id = ?;

-- name: WithdrawInvitation :exec
DELETE FROM user_invitations WHERE user_id = ? AND used_at IS NULL;
