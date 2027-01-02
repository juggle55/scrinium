-- name: BirthdaySettings :one
SELECT birthdays AS shown, birthdays_hidden AS hidden, birthdays_remind AS remind FROM user_settings WHERE user_id = ?;

-- name: SetBirthdays :exec
UPDATE user_settings SET birthdays = ?, birthdays_hidden = ?, birthdays_remind = ? WHERE user_id = ?;

-- name: Birthdays :many
-- Of the address books that the user has not hidden, also those that others share. It must not
-- read the vCards, because photos make them large. The address books come first, see events.sql for
-- CROSS JOIN.
SELECT k.object_id AS id, k.name, CAST(k.birthday AS TEXT) AS birthday FROM dav_collections AS c CROSS JOIN contacts AS k ON k.collection_id = c.id
WHERE k.birthday <> '' AND ((c.user_id = @user_id AND NOT c.hidden)
    OR EXISTS (SELECT 1 FROM working_shares AS w WHERE w.grantee_id = @user_id AND w.collection_id = c.id AND NOT w.hidden))
ORDER BY c.user_id <> @user_id, k.object_id;
