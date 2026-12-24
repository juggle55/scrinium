-- name: Calendars :many
SELECT id, name, color, read_only, hidden,
    (SELECT COUNT(*) FROM dav_objects AS o WHERE o.collection_id = dav_collections.id AND o.unreadable) AS unreadable
FROM dav_collections WHERE user_id = ? AND kind = 'calendar' ORDER BY name COLLATE NOCASE, id;

-- name: InvitationCalendar :one
-- The calendar of the last invitation, or else the first one that is visible and can
-- be changed, or 0.
SELECT CAST(COALESCE((SELECT c.id FROM dav_collections AS c JOIN users AS u ON u.invitation_calendar = c.id
        WHERE u.id = @user_id AND c.user_id = @user_id AND NOT c.read_only),
    (SELECT f.id FROM dav_collections AS f WHERE f.user_id = @user_id AND f.kind = 'calendar' AND NOT f.read_only
        ORDER BY f.hidden, f.name COLLATE NOCASE, f.id LIMIT 1), 0) AS INTEGER) AS id;

-- name: OwnAddresses :many
-- What the user can send from, the addresses of an account first.
SELECT s.id, s.address, COALESCE(s.name, '') AS name FROM senders AS s JOIN accounts AS a ON a.id = s.account_id
WHERE a.user_id = @user_id ORDER BY s.account_id = @first_account_id DESC, s.account_id, s.main DESC, s.id;

-- name: SetInvitationCalendar :exec
UPDATE users SET invitation_calendar = ? WHERE id = ?;
