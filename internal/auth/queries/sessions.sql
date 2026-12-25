-- name: AddSession :one
INSERT INTO sessions (token_hash, user_id, created_at, last_seen_at, expires_at, user_agent, method, confirmed_at)
VALUES (@token_hash, @user_id, @now, @now, @expires_at, @user_agent, @method, @confirmed_at) RETURNING id;

-- name: SessionUser :one
SELECT u.id, u.name, s.last_seen_at
FROM sessions AS s JOIN users AS u ON u.id = s.user_id
WHERE s.token_hash = @token_hash AND s.expires_at > @now;

-- name: ExtendSession :exec
UPDATE sessions SET last_seen_at = ?, expires_at = ? WHERE token_hash = ?;

-- name: SessionID :one
SELECT id FROM sessions WHERE token_hash = ?;

-- name: ConfirmedAt :one
SELECT confirmed_at FROM sessions WHERE id = ? AND user_id = ?;

-- name: Confirm :execrows
UPDATE sessions SET confirmed_at = ? WHERE id = ? AND user_id = ?;

-- name: Logins :many
SELECT s.id, s.user_agent, s.created_at, s.last_seen_at, s.method, s.id = @current_id AS current,
    COALESCE(d.id, 0) AS device_id, COALESCE(d.name, '') AS device_name
FROM sessions AS s LEFT JOIN push_devices AS d ON d.session_id = s.id
WHERE s.user_id = @user_id AND s.expires_at > @now ORDER BY current DESC, s.last_seen_at DESC, s.id DESC;

-- name: Logout :exec
DELETE FROM sessions WHERE token_hash = ?;

-- name: EndLogin :execrows
DELETE FROM sessions WHERE id = ? AND user_id = ?;

-- name: EndOthers :many
DELETE FROM sessions WHERE user_id = @user_id AND id <> @current_id RETURNING id;

-- name: EndSessions :exec
DELETE FROM sessions WHERE user_id = (SELECT id FROM users WHERE name = ?);

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions WHERE expires_at <= @now;

-- name: KnowsBrowser :one
-- Whether a browser has a token that Scrinium has given out, and whether it is
-- new to this user.
SELECT EXISTS (SELECT 1 FROM browsers AS b WHERE b.token_hash = @token_hash) AS given,
    NOT EXISTS (SELECT 1 FROM browsers AS b WHERE b.token_hash = @token_hash AND b.user_id = @user_id) AS new;

-- name: RememberBrowser :exec
INSERT INTO browsers (user_id, token_hash, last_login) VALUES (?, ?, ?)
ON CONFLICT (user_id, token_hash) DO UPDATE SET last_login = excluded.last_login;

-- name: ForgetBrowsers :exec
DELETE FROM browsers WHERE user_id = (SELECT id FROM users WHERE name = ?);

-- name: DeleteOldBrowsers :exec
DELETE FROM browsers WHERE last_login <= @before;
