-- name: AddUser :execrows
INSERT INTO users (name, password_hash) VALUES (?, ?) ON CONFLICT (name) DO NOTHING;

-- name: SetPassword :execrows
UPDATE users SET password_hash = ?, updated_at = ? WHERE name = ?;

-- name: UserExists :one
SELECT EXISTS (SELECT 1 FROM users WHERE name = ?);

-- name: HasUsers :one
SELECT EXISTS (SELECT 1 FROM users);

-- name: UserByName :one
SELECT id, name, password_hash FROM users WHERE name = ?;

-- name: UserName :one
SELECT name FROM users WHERE id = ?;

-- name: PasswordIsStill :one
SELECT EXISTS (SELECT 1 FROM users WHERE id = ? AND password_hash = ?);

-- name: Preferences :one
SELECT mark_seen_on_open, language, contact_order, notify_detail, formatting, conversations, reminders, unread_badge, undo_seconds
FROM users WHERE id = ?;

-- name: SetPreferences :exec
UPDATE users SET undo_seconds = @undo_seconds, mark_seen_on_open = @mark_seen_on_open, language = @language,
    contact_order = @contact_order, notify_detail = @notify_detail, unread_badge = @unread_badge,
    conversations = @conversations, formatting = @formatting,
    -- What was due before is not made up for.
    reminders_since = iif(@reminders AND NOT reminders, CAST(@now AS INTEGER), reminders_since), reminders = @reminders
WHERE id = @id;
