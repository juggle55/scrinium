-- name: SecondFactor :one
SELECT key_enc, created_at, (SELECT COUNT(*) FROM recovery_codes AS r WHERE r.user_id = f.user_id) AS codes_left
FROM second_factors AS f WHERE f.user_id = ?;

-- name: HasSecondFactor :one
SELECT EXISTS (SELECT 1 FROM second_factors WHERE user_id = ?);

-- name: PutSecondFactor :exec
-- One that another window has added a moment ago is replaced.
INSERT INTO second_factors (user_id, key_enc, last_step, created_at) VALUES (?, ?, ?, ?)
ON CONFLICT (user_id) DO UPDATE SET key_enc = excluded.key_enc, last_step = excluded.last_step, created_at = excluded.created_at;

-- name: UseStep :execrows
-- Changes nothing for a code that was used, or that is older than one.
UPDATE second_factors SET last_step = @step WHERE user_id = @user_id AND last_step < @step;

-- name: DeleteSecondFactor :execrows
DELETE FROM second_factors WHERE user_id = ?;

-- name: AddRecoveryCode :exec
INSERT INTO recovery_codes (user_id, code_hash) VALUES (?, ?);

-- name: UseRecoveryCode :execrows
DELETE FROM recovery_codes WHERE user_id = ? AND code_hash = ?;

-- name: DeleteRecoveryCodes :exec
DELETE FROM recovery_codes WHERE user_id = ?;

-- name: CountRecoveryCodes :one
SELECT COUNT(*) FROM recovery_codes WHERE user_id = ?;
