-- name: Passkeys :many
SELECT id, name, created_at, last_used_at, rp_id <> @rp_id AS elsewhere, copied FROM passkeys WHERE user_id = @user_id ORDER BY id;

-- name: CredentialIDs :many
SELECT credential_id FROM passkeys WHERE user_id = ? AND rp_id = ? ORDER BY id;

-- name: CountPasskeys :one
SELECT COUNT(*) FROM passkeys WHERE user_id = ?;

-- name: PasskeyHandle :one
-- Sets the handle if there is none yet.
UPDATE users SET passkey_handle = COALESCE(passkey_handle, ?) WHERE id = ? RETURNING passkey_handle, name;

-- name: AddPasskey :execrows
INSERT INTO passkeys (user_id, credential_id, public_key, algorithm, rp_id, counter, name, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (credential_id) DO NOTHING;

-- name: RenamePasskey :execrows
UPDATE passkeys SET name = ? WHERE id = ? AND user_id = ?;

-- name: DeletePasskey :execrows
DELETE FROM passkeys WHERE id = ? AND user_id = ?;

-- name: DeletePasskeys :exec
DELETE FROM passkeys WHERE user_id = ?;

-- name: FindPasskey :one
-- Without a handle, nobody knows who it claims to be. A device that was told
-- which passkeys count may leave it out: then user_id is not 0.
SELECT k.id, k.public_key, k.algorithm, k.counter, u.id AS user_id, u.name, u.admin FROM passkeys AS k JOIN users AS u ON u.id = k.user_id
WHERE k.credential_id = @credential_id AND k.rp_id = @rp_id
    AND (u.passkey_handle = @handle OR CAST(@user_id AS INTEGER) <> 0 AND length(@handle) = 0) AND @user_id IN (0, u.id);

-- name: PasskeyUsed :exec
-- The highest counter stays, so that a copy that lags behind is noticed each time.
UPDATE passkeys SET counter = max(counter, CAST(@counter AS INTEGER)), copied = copied OR @copied, last_used_at = @last_used_at WHERE id = @id;
