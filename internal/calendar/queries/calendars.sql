-- name: Calendars :many
SELECT id, name, color, writable, read_only, hidden,
    EXISTS (SELECT 1 FROM users AS u WHERE u.id = dav_collections.user_id AND u.invitation_calendar = dav_collections.id) AS invitations,
    (SELECT COUNT(*) FROM dav_objects AS o WHERE o.collection_id = dav_collections.id AND o.unreadable) AS unreadable
FROM dav_collections WHERE user_id = ? AND kind = 'calendar' ORDER BY name COLLATE NOCASE, id;

-- name: InvitationCalendar :one
-- The calendar of the last invitation, or else the first one that is visible and can
-- be changed, or 0.
SELECT CAST(COALESCE((SELECT c.id FROM dav_collections AS c JOIN users AS u ON u.invitation_calendar = c.id
        WHERE u.id = @user_id AND c.user_id = @user_id AND c.writable),
    (SELECT f.id FROM dav_collections AS f WHERE f.user_id = @user_id AND f.kind = 'calendar' AND f.writable
        ORDER BY f.hidden, f.name COLLATE NOCASE, f.id LIMIT 1), 0) AS INTEGER) AS id;

-- name: OwnAddresses :many
-- The addresses of the user, those of an account first. Nothing can be sent from those of a
-- read-only account, but they still are the user.
SELECT s.id, s.address, COALESCE(s.name, '') AS name, a.read_only FROM senders AS s JOIN accounts AS a ON a.id = s.account_id
WHERE a.user_id = @user_id ORDER BY s.account_id = @first_account_id DESC, s.account_id, s.main DESC, s.id;

-- name: SetInvitationCalendar :exec
UPDATE users SET invitation_calendar = ? WHERE id = ?;
