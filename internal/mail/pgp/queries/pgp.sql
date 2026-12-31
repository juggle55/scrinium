-- name: OwnKeys :many
SELECT id, fingerprint, public_key, created_at FROM pgp_keys WHERE user_id = ? ORDER BY id DESC;

-- name: PrivateKeys :many
SELECT id, key_enc FROM pgp_keys WHERE user_id = ? ORDER BY id DESC;

-- name: PrivateKey :one
SELECT key_enc FROM pgp_keys WHERE id = ? AND user_id = ?;

-- name: AddOwnKey :execrows
INSERT INTO pgp_keys (user_id, fingerprint, public_key, key_enc, created_at) VALUES (?, ?, ?, ?, ?) ON CONFLICT (user_id, fingerprint) DO NOTHING;

-- name: DeleteOwnKey :execrows
DELETE FROM pgp_keys WHERE id = ? AND user_id = ?;

-- name: OtherKeys :many
SELECT id, address, fingerprint, public_key, source, verified, added_at FROM pgp_others WHERE user_id = ? ORDER BY address;

-- name: OtherFingerprint :one
SELECT fingerprint FROM pgp_others WHERE user_id = ? AND address = ?;

-- name: PutOtherKey :exec
-- The same key again can be a newer version of it, and is still the one that the user has compared.
INSERT INTO pgp_others (user_id, address, fingerprint, public_key, source, added_at) VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (user_id, address) DO UPDATE SET public_key = excluded.public_key,
    verified = pgp_others.verified AND pgp_others.fingerprint = excluded.fingerprint,
    source = iif(pgp_others.fingerprint = excluded.fingerprint, pgp_others.source, excluded.source),
    added_at = iif(pgp_others.fingerprint = excluded.fingerprint, pgp_others.added_at, excluded.added_at), fingerprint = excluded.fingerprint;

-- name: SetVerified :execrows
UPDATE pgp_others SET verified = ? WHERE id = ? AND user_id = ?;

-- name: DeleteOtherKey :execrows
DELETE FROM pgp_others WHERE id = ? AND user_id = ?;

-- name: LiveSessions :many
SELECT id FROM sessions WHERE expires_at > @now;
