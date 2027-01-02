-- name: Calendars :many
SELECT id, COALESCE(account_id, 0) AS account_id, name, color, writable, read_only, hidden, subscribed, COALESCE(s.host, '') AS host, s.last_success,
    COALESCE(s.error_text, '') AS error_text, COALESCE(s.left_out, 0) AS left_out, CAST(COALESCE(s.remind, 0) AS BOOLEAN) AS remind,
    EXISTS (SELECT 1 FROM user_settings AS u WHERE u.user_id = collections.user_id AND u.invitation_calendar = collections.id) AS invitations,
    (SELECT COUNT(*) FROM dav_objects AS o WHERE o.collection_id = collections.id AND o.unreadable) AS unreadable
FROM collections LEFT JOIN subscriptions AS s ON s.collection_id = collections.id WHERE user_id = CAST(@user_id AS INTEGER) AND kind = 'calendar' AND events ORDER BY name COLLATE NOCASE, id;

-- name: SharedCalendars :many
-- What others share with a user, also what they hide.
SELECT c.id, c.name, c.color, CAST(w.permission = 'write' AND c.writable AS BOOLEAN) AS writable, CAST(w.hidden AS BOOLEAN) AS hidden, w.id AS share_id, w.owner_id, o.name AS owner, COALESCE(c.account_id, 0) AS account_id
FROM working_shares AS w JOIN collections AS c ON c.id = w.collection_id JOIN users AS o ON o.id = w.owner_id
WHERE w.grantee_id = @user_id AND w.kind = 'calendar' AND c.events ORDER BY o.name, c.name COLLATE NOCASE, c.id;

-- name: InvitationCalendar :one
-- The calendar of the last invitation, or else the first one that is visible and can
-- be changed, or 0.
SELECT CAST(COALESCE((SELECT c.id FROM collections AS c JOIN user_settings AS u ON u.invitation_calendar = c.id
        WHERE u.user_id = @user_id AND c.user_id = @user_id AND c.writable AND c.events),
    (SELECT f.id FROM collections AS f WHERE f.user_id = @user_id AND f.kind = 'calendar' AND f.writable AND f.events
        ORDER BY f.hidden, f.name COLLATE NOCASE, f.id LIMIT 1), 0) AS INTEGER) AS id;

-- name: OwnAddresses :many
-- The addresses of the user, those of an account first. Nothing can be sent from those of a
-- read-only account, but they still are the user.
SELECT s.id, s.address, COALESCE(s.name, '') AS name, a.read_only FROM senders AS s JOIN accounts AS a ON a.id = s.account_id
WHERE a.user_id = @user_id ORDER BY s.account_id = @first_account_id DESC, a.position, s.account_id, s.main DESC, s.id;

-- name: SetInvitationCalendar :exec
UPDATE user_settings SET invitation_calendar = ? WHERE user_id = ?;
