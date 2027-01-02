-- name: AddUser :one
-- The first user is an administrator. No id is used twice, see migration 0026.
INSERT INTO users (id, name, password_hash, admin) VALUES (
    1 + max(COALESCE((SELECT MAX(id) FROM users), 0), COALESCE((SELECT CAST(value AS INTEGER) FROM settings WHERE key = 'last_user_id'), 0)),
    @name, @password_hash, CAST(@admin AS BOOLEAN) OR NOT EXISTS (SELECT 1 FROM users)
) ON CONFLICT (name) DO NOTHING RETURNING id;

-- name: SetPassword :execrows
UPDATE users SET password_hash = ?, updated_at = ? WHERE id = ?;

-- name: SetAdmin :execrows
UPDATE users SET admin = ?, updated_at = ? WHERE id = ?;

-- name: SetLocked :execrows
UPDATE users SET locked = ?, updated_at = ? WHERE id = ?;

-- name: DeleteUser :execrows
-- Everything else of a user goes with them, see TestDeletingAUserLeavesNothing.
DELETE FROM users WHERE id = ?;

-- name: Users :many
SELECT u.id, u.name, u.admin, u.locked,
    CAST(COALESCE((SELECT MAX(s.last_seen_at) FROM sessions AS s WHERE s.user_id = u.id), 0) AS INTEGER) AS last_seen_at,
    CAST(COALESCE((SELECT i.expires_at FROM user_invitations AS i WHERE i.user_id = u.id AND i.used_at IS NULL AND i.expires_at > @now), 0) AS INTEGER) AS invited_until,
    EXISTS (SELECT 1 FROM working_admins AS a WHERE a.id = u.id AND (SELECT COUNT(*) FROM working_admins) = 1) AS last_admin,
    EXISTS (SELECT 1 FROM second_factors AS f WHERE f.user_id = u.id) AS second_factor
FROM users AS u ORDER BY u.name;

-- name: IsLastAdmin :one
-- Whether nobody else could manage users.
SELECT EXISTS (SELECT 1 FROM working_admins WHERE id = CAST(@id AS INTEGER) AND (SELECT COUNT(*) FROM working_admins) = 1);

-- name: AccountsOf :many
SELECT id FROM accounts WHERE user_id = ? ORDER BY id;

-- name: HasUsers :one
SELECT EXISTS (SELECT 1 FROM users);

-- name: UserByName :one
SELECT id, name, admin, password_hash FROM users WHERE name = ?;

-- name: UserName :one
SELECT name FROM users WHERE id = ?;

-- name: IsLocked :one
SELECT locked FROM users WHERE id = ?;

-- name: PasswordIsStill :one
SELECT EXISTS (SELECT 1 FROM users WHERE id = ? AND password_hash = ?);

-- name: Preferences :one
SELECT mark_seen_on_open, language, contact_order, notify_detail, formatting, conversations, reminders, unread_badge, undo_seconds,
    theme, color_mode, tasks_in_calendar, sync_folders_minutes, sync_dav_minutes, sync_feeds_minutes
FROM user_settings WHERE user_id = ?;

-- name: BeginReminders :exec
-- Before SetPreferences turns reminders on. What was due until now is not made up for.
UPDATE reminder_state SET reminders_since = @now
WHERE reminder_state.user_id = @user_id AND NOT EXISTS (SELECT 1 FROM user_settings AS s WHERE s.user_id = reminder_state.user_id AND s.reminders);

-- name: SetPreferences :exec
UPDATE user_settings SET undo_seconds = @undo_seconds, mark_seen_on_open = @mark_seen_on_open, language = @language,
    contact_order = @contact_order, notify_detail = @notify_detail, unread_badge = @unread_badge,
    conversations = @conversations, formatting = @formatting, theme = @theme, color_mode = @color_mode, tasks_in_calendar = @tasks_in_calendar,
    sync_folders_minutes = @sync_folders_minutes, sync_dav_minutes = @sync_dav_minutes, sync_feeds_minutes = @sync_feeds_minutes, reminders = @reminders
WHERE user_id = @user_id;
