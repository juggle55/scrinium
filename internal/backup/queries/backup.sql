-- name: SetMadeAt :exec
INSERT INTO settings (key, value) VALUES ('backup_made_at', ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value;

-- name: MadeAt :one
SELECT value FROM settings WHERE key = 'backup_made_at';

-- name: ForgetMadeAt :exec
DELETE FROM settings WHERE key = 'backup_made_at';

-- name: CountUsers :one
SELECT COUNT(*) FROM users;

-- name: Users :many
-- can_manage is whether they are administrators who can log in.
SELECT id, name, created_at, admin, locked, CAST(admin AND NOT locked AND password_hash <> '' AS BOOLEAN) AS can_manage FROM users ORDER BY id;

-- name: Shares :many
SELECT s.id, o.name AS owner, g.name AS grantee, s.kind, s.permission
FROM shares AS s JOIN users AS o ON o.id = s.owner_id JOIN users AS g ON g.id = s.grantee_id ORDER BY s.id;

-- name: Sealed :many
-- Everything that needs the secret key, apart from what a restore removes or Scrinium makes anew.
SELECT CAST(secret_enc AS BLOB) AS sealed FROM logins WHERE secret_enc IS NOT NULL
UNION ALL SELECT address_enc FROM subscriptions UNION ALL SELECT key_enc FROM pgp_keys;

-- name: LockUser :exec
UPDATE users SET locked = 1 WHERE id = ?;

-- name: EndSessions :exec
DELETE FROM sessions;

-- name: EndDevices :exec
DELETE FROM push_devices;

-- name: EndInvitations :exec
DELETE FROM user_invitations;

-- name: EndRecoveryCodes :exec
-- Which of them were used since, nobody knows any more. The app still works.
DELETE FROM recovery_codes;

-- name: HoldBack :execrows
-- Those that are sent only wait for their copy, which is looked for before it is stored.
UPDATE outbox SET state = 'unclear', error_text = ? WHERE state <> 'sent';

-- name: LastUserID :one
SELECT CAST(value AS INTEGER) AS id FROM settings WHERE key = 'last_user_id';

-- name: SetLastUserID :exec
INSERT INTO settings (key, value) VALUES ('last_user_id', @id)
ON CONFLICT (key) DO UPDATE SET value = max(CAST(value AS INTEGER), CAST(excluded.value AS INTEGER));
