-- A login that has ended may still be in the table for an hour. Devices only count
-- while theirs is valid.

-- name: SignerKey :one
SELECT key_enc FROM push_key;

-- name: SetSignerKey :exec
INSERT OR REPLACE INTO push_key (id, key_enc) VALUES (1, ?);

-- name: DeleteAllDevices :exec
DELETE FROM push_devices;

-- name: DeleteOtherDevice :exec
-- The same browser with another login.
DELETE FROM push_devices WHERE endpoint_hash = ? AND session_id <> ?;

-- name: CountOtherDevices :one
SELECT COUNT(*) FROM push_devices WHERE user_id = ? AND session_id <> ?;

-- name: StartReminders :exec
-- Reminders start with the first device. What was due before is not made up for.
-- Without a time zone, the one from before stays.
UPDATE reminder_state SET time_zone = COALESCE(NULLIF(CAST(@time_zone AS TEXT), ''), time_zone),
    reminders_since = iif(EXISTS (SELECT 1 FROM push_devices AS d WHERE d.user_id = reminder_state.user_id), reminders_since, CAST(@now AS INTEGER))
WHERE reminder_state.user_id = @user_id;

-- name: PutDevice :exec
INSERT INTO push_devices (user_id, session_id, endpoint_hash, subscription_enc, contact, name, language, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (session_id) DO UPDATE SET endpoint_hash = excluded.endpoint_hash, subscription_enc = excluded.subscription_enc,
    contact = excluded.contact, name = excluded.name, language = excluded.language;

-- name: Devices :many
SELECT d.id, d.name, d.created_at, d.session_id = @session_id AS current
FROM push_devices AS d JOIN sessions AS s ON s.id = d.session_id WHERE s.expires_at > @now AND d.user_id = @user_id ORDER BY d.id;

-- name: DeleteDevice :exec
DELETE FROM push_devices WHERE user_id = ? AND id = ?;

-- name: DeviceOf :one
SELECT id FROM push_devices WHERE user_id = ? AND session_id = ?;

-- name: SilentAccounts :many
SELECT a.id FROM accounts AS a JOIN mail_settings AS s ON s.account_id = a.id WHERE a.user_id = ? AND NOT s.notify ORDER BY a.id;

-- name: SetNotify :exec
UPDATE mail_settings SET notify = @notify WHERE account_id = (SELECT a.id FROM accounts AS a WHERE a.id = @account_id AND a.user_id = @user_id);

-- name: DevicesToNotify :many
-- Of an account, or of nothing particular if account_id is 0.
SELECT d.id FROM push_devices AS d JOIN sessions AS s ON s.id = d.session_id
WHERE s.expires_at > @now AND d.user_id = @user_id AND (CAST(@account_id AS INTEGER) = 0 OR EXISTS (
    SELECT 1 FROM accounts AS a JOIN mail_settings AS m ON m.account_id = a.id WHERE a.id = @account_id AND a.user_id = d.user_id AND a.enabled AND m.notify) OR EXISTS (
    SELECT 1 FROM working_shares AS w JOIN accounts AS a ON a.id = @account_id LEFT JOIN mailboxes AS b ON b.id = w.mailbox_id
    WHERE w.grantee_id = d.user_id AND w.notify AND NOT w.hidden AND a.enabled AND (w.account_id = a.id OR (b.account_id = a.id AND b.role = 'inbox')))) ORDER BY d.id;

-- name: OthersToNotify :many
-- Who else wants to hear of new mail in the inbox of an account that is shared with them.
SELECT DISTINCT w.grantee_id FROM working_shares AS w LEFT JOIN mailboxes AS b ON b.id = w.mailbox_id
WHERE w.notify AND NOT w.hidden AND (w.account_id = CAST(@account_id AS INTEGER) OR (b.account_id = CAST(@account_id AS INTEGER) AND b.role = 'inbox'));

-- name: Target :one
-- unread is -1 if the user does not want to see it.
SELECT d.user_id, d.endpoint_hash, d.subscription_enc, d.contact,
    CAST((SELECT COALESCE(NULLIF(u.language, ''), d.language) FROM user_settings AS u WHERE u.user_id = d.user_id) AS TEXT) AS language,
    CAST((SELECT u.notify_detail FROM user_settings AS u WHERE u.user_id = d.user_id) AS TEXT) AS notify_detail,
    CAST((SELECT iif(u.unread_badge, (SELECT COUNT(*) FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id JOIN accounts AS a ON a.id = b.account_id JOIN mail_settings AS ms ON ms.account_id = a.id
        WHERE a.enabled AND ((a.user_id = u.user_id AND ms.notify) OR EXISTS (SELECT 1 FROM working_shares AS w
            WHERE w.grantee_id = u.user_id AND w.notify AND NOT w.hidden AND (w.account_id = a.id OR w.mailbox_id = b.id))) AND b.role = 'inbox' AND NOT m.seen
            AND NOT EXISTS (SELECT 1 FROM seen_here AS h WHERE h.message_id = m.id AND h.user_id = u.user_id)), -1) FROM user_settings AS u WHERE u.user_id = d.user_id) AS INTEGER) AS unread
FROM push_devices AS d JOIN sessions AS s ON s.id = d.session_id WHERE s.expires_at > @now AND d.id = @id;

-- name: ForgetSubscription :exec
-- Not if the browser has renewed it meanwhile.
DELETE FROM push_devices WHERE id = ? AND endpoint_hash = ?;

-- name: TimeZone :one
SELECT time_zone FROM reminder_state WHERE user_id = ?;

-- name: RemindedUsers :many
SELECT r.user_id, r.time_zone, r.reminders_checked_at, r.reminders_since FROM reminder_state AS r JOIN user_settings AS u ON u.user_id = r.user_id
WHERE u.reminders AND EXISTS (SELECT 1 FROM push_devices AS d JOIN sessions AS s ON s.id = d.session_id WHERE s.expires_at > @now AND d.user_id = r.user_id)
ORDER BY r.user_id;

-- name: MarkShown :execrows
INSERT OR IGNORE INTO shown_reminders (user_id, mark, at, expires_at) VALUES (?, ?, ?, ?);

-- name: RemindAgain :execrows
UPDATE shown_reminders SET again_at = @again_at, expires_at = MAX(expires_at, CAST(@expires_at AS INTEGER)) WHERE user_id = @user_id AND mark = @mark AND at IS NOT NULL;

-- name: RemindersAgain :many
SELECT mark, at, again_at FROM shown_reminders WHERE user_id = ? AND again_at IS NOT NULL ORDER BY again_at, mark;

-- name: TakeReminderAgain :execrows
UPDATE shown_reminders SET again_at = NULL WHERE user_id = ? AND mark = ? AND again_at = ?;

-- name: MayArchive :one
-- Whether a user can move messages of an inbox to the archive: it has one, and is not only to be read.
SELECT EXISTS (SELECT 1 FROM accounts AS a JOIN mailboxes AS b ON b.account_id = a.id AND b.role = 'archive'
    WHERE a.id = @account_id AND NOT a.read_only AND (a.user_id = @user_id OR EXISTS (
        SELECT 1 FROM working_shares AS w LEFT JOIN mailboxes AS i ON i.id = w.mailbox_id
        WHERE w.grantee_id = @user_id AND w.permission = 'write' AND (w.account_id = a.id OR (i.account_id = a.id AND i.role = 'inbox')))));

-- name: SetRemindersChecked :exec
UPDATE reminder_state SET reminders_checked_at = ? WHERE user_id = ?;

-- name: DeleteOldReminders :exec
DELETE FROM shown_reminders WHERE expires_at < @now;
