-- name: Mailboxes :many
SELECT b.id, b.account_id, b.name, COALESCE(b.delimiter, '') AS delimiter, COALESCE(b.role, '') AS role,
    (SELECT COUNT(*) FROM messages AS m WHERE m.mailbox_id = b.id AND m.seen = 0
        AND NOT EXISTS (SELECT 1 FROM seen_here AS h WHERE h.message_id = m.id AND h.user_id = a.user_id)) AS unread
FROM mailboxes AS b JOIN accounts AS a ON a.id = b.account_id
WHERE a.user_id = ?
ORDER BY a.position, b.account_id, b.name;

-- name: SharedMailboxes :many
-- The folders that others share with a user, unless they hide them. One can be shared alone and with
-- its whole account; it is there once, with the more generous of the two.
SELECT b.id, b.account_id, b.name, COALESCE(b.delimiter, '') AS delimiter, COALESCE(b.role, '') AS role,
    CAST(MAX(s.permission = 'write') AND NOT a.read_only AS BOOLEAN) AS writable,
    (SELECT COUNT(*) FROM messages AS m WHERE m.mailbox_id = b.id AND m.seen = 0
        AND NOT EXISTS (SELECT 1 FROM seen_here AS h WHERE h.message_id = m.id AND h.user_id = @user_id)) AS unread
FROM working_shares AS s JOIN mailboxes AS b ON s.mailbox_id = b.id OR s.account_id = b.account_id JOIN accounts AS a ON a.id = b.account_id
WHERE s.grantee_id = @user_id AND NOT s.hidden GROUP BY b.id ORDER BY b.account_id, b.name;

-- name: SharedInboxes :many
-- Those of them that the user wants among all inboxes.
SELECT b.id, (SELECT COUNT(*) FROM messages AS m WHERE m.mailbox_id = b.id AND m.seen = 0
    AND NOT EXISTS (SELECT 1 FROM seen_here AS h WHERE h.message_id = m.id AND h.user_id = @user_id)) AS unread
FROM mailboxes AS b JOIN accounts AS a ON a.id = b.account_id
WHERE a.enabled AND b.role = 'inbox' AND EXISTS (SELECT 1 FROM working_shares AS s
    WHERE s.grantee_id = @user_id AND s.in_inbox AND NOT s.hidden AND (s.mailbox_id = b.id OR s.account_id = b.account_id)) ORDER BY b.id;

-- name: HasMailbox :one
SELECT EXISTS (SELECT 1 FROM mailboxes AS b JOIN accounts AS a ON a.id = b.account_id
    WHERE b.id = ? AND a.user_id = ?);

-- name: ViewFolders :many
-- All folders of the enabled accounts, or of the one with an id if that is not 0.
SELECT b.id, COALESCE(b.role, '') AS role FROM mailboxes AS b JOIN accounts AS a ON a.id = b.account_id
WHERE a.user_id = @user_id AND iif(CAST(@account_id AS INTEGER) = 0, a.enabled, a.id = @account_id) ORDER BY b.id;

-- name: UnreadByRole :many
-- An account can have several folders with a role, and those without one count together.
SELECT b.account_id, COALESCE(b.role, '') AS role, CAST(SUM((SELECT COUNT(*) FROM messages AS m WHERE m.mailbox_id = b.id AND m.seen = 0
    AND NOT EXISTS (SELECT 1 FROM seen_here AS h WHERE h.message_id = m.id AND h.user_id = a.user_id))) AS INTEGER) AS unread
FROM mailboxes AS b JOIN accounts AS a ON a.id = b.account_id
WHERE a.user_id = ? AND a.enabled GROUP BY b.account_id, COALESCE(b.role, '') ORDER BY b.account_id;

-- name: UnreadStarred :many
-- Copies count once: Gmail has every message in "All Mail", too.
SELECT b.account_id, COUNT(DISTINCT COALESCE(NULLIF(m.message_id, ''), m.id)) AS unread
FROM messages AS m INDEXED BY messages_starred CROSS JOIN mailboxes AS b ON b.id = m.mailbox_id JOIN accounts AS a ON a.id = b.account_id
WHERE m.flagged = 1 AND m.seen = 0 AND a.user_id = ? AND a.enabled AND COALESCE(b.role, '') NOT IN ('junk', 'trash')
    AND NOT EXISTS (SELECT 1 FROM seen_here AS h WHERE h.message_id = m.id AND h.user_id = a.user_id)
GROUP BY b.account_id;

-- name: FoldersToSearch :many
-- All folders of the enabled accounts, with what others share, or only the one with an id if that is
-- not 0. The user is the owner of that one.
SELECT b.id, b.account_id, b.name, COALESCE(b.delimiter, '') AS delimiter, COALESCE(b.role, '') AS role
FROM mailboxes AS b JOIN accounts AS a ON a.id = b.account_id
WHERE iif(CAST(@mailbox_id AS INTEGER) = 0,
    a.enabled AND (a.user_id = @user_id OR EXISTS (SELECT 1 FROM working_shares AS s
        WHERE s.grantee_id = @user_id AND NOT s.hidden AND (s.mailbox_id = b.id OR s.account_id = b.account_id))),
    a.user_id = @user_id AND b.id = @mailbox_id);

-- name: Target :one
SELECT b.id, b.account_id, b.name, COALESCE(b.role, '') AS role FROM mailboxes AS b JOIN accounts AS a ON a.id = b.account_id
WHERE b.id = ? AND a.user_id = ?;

-- name: RoleTarget :one
SELECT id, account_id, name, COALESCE(role, '') AS role FROM mailboxes WHERE account_id = ? AND role = CAST(@role AS TEXT) ORDER BY id;

-- name: ArchiveFolder :one
SELECT COALESCE(archive_folder, '') AS archive_folder FROM mail_settings WHERE account_id = ?;

-- name: LaterFolder :one
SELECT COALESCE(later_folder, '') AS later_folder FROM mail_settings WHERE account_id = ?;

-- name: SetLaterFolder :exec
UPDATE mail_settings SET later_folder = ? WHERE account_id = ?;

-- name: SetArchiveFolder :exec
UPDATE mail_settings SET archive_folder = ? WHERE account_id = ?;

-- name: SetArchiveRole :exec
UPDATE mailboxes SET role = iif(id = @id, 'archive', NULL) WHERE id = @id OR (account_id = @account_id AND role = 'archive');

-- name: SyncBoxes :many
SELECT id, name, COALESCE(delimiter, '') AS delimiter, COALESCE(role, '') AS role,
    COALESCE(uidvalidity, 0) AS uidvalidity, COALESCE(uidnext, 0) AS uidnext, COALESCE(highestmodseq, 0) AS highestmodseq
FROM mailboxes WHERE account_id = ? ORDER BY id;

-- name: PutMailbox :one
INSERT INTO mailboxes (account_id, name, delimiter, role) VALUES (?, ?, ?, ?)
ON CONFLICT (account_id, name) DO UPDATE SET delimiter = excluded.delimiter, role = excluded.role
RETURNING id;

-- name: RecordEndedShares :exec
-- Those of a folder that are about to end without the owner.
INSERT INTO ended_shares (owner_id, account_id, grantee_id, folder, since, at)
SELECT s.owner_id, b.account_id, s.grantee_id, b.name, s.created_at, @at FROM shares AS s JOIN mailboxes AS b ON b.id = s.mailbox_id WHERE b.id = @mailbox_id;

-- name: EndSharesOfMailbox :exec
DELETE FROM shares WHERE mailbox_id = ?;

-- name: DeleteMailbox :exec
DELETE FROM mailboxes WHERE id = ?;

-- name: Bookmark :one
SELECT COALESCE(uidvalidity, 0) AS uidvalidity, COALESCE(uidnext, 0) AS uidnext, COALESCE(highestmodseq, 0) AS highestmodseq
FROM mailboxes WHERE id = ?;

-- name: SetBookmark :exec
UPDATE mailboxes SET uidvalidity = ?, uidnext = ?, highestmodseq = ?, last_synced_at = ? WHERE id = ?;

-- name: ClearBookmark :exec
UPDATE mailboxes SET uidvalidity = NULL, uidnext = NULL, highestmodseq = NULL WHERE id = ?;

-- name: StartValidity :exec
UPDATE mailboxes SET uidvalidity = ? WHERE id = ? AND uidvalidity IS NULL;

-- name: HasValidity :one
SELECT EXISTS (SELECT 1 FROM mailboxes WHERE id = ? AND uidvalidity = ?);

-- name: MailboxWithValidity :one
SELECT id FROM mailboxes WHERE account_id = ? AND name = ? AND uidvalidity = ?;

-- name: MailboxAccount :one
SELECT account_id FROM mailboxes WHERE id = ?;

-- name: LastSynced :one
SELECT CAST(COALESCE(MAX(last_synced_at), 0) AS INTEGER) AS at FROM mailboxes WHERE account_id = ?;

-- name: RenameMailboxes :exec
-- A folder and those inside of it, whose names begin with prefix. They keep their ids.
UPDATE mailboxes SET name = CAST(@new_name AS TEXT) || substr(name, length(@old_name) + 1)
WHERE account_id = @account_id AND (name = @old_name OR substr(name, 1, length(@prefix)) = @prefix);

-- name: RenameArchiveFolder :exec
UPDATE mail_settings SET archive_folder = CAST(@new_name AS TEXT) || substr(archive_folder, length(@old_name) + 1)
WHERE account_id = @account_id AND (archive_folder = @old_name OR substr(archive_folder, 1, length(@prefix)) = @prefix);

-- name: RenameLaterFolder :exec
UPDATE mail_settings SET later_folder = CAST(@new_name AS TEXT) || substr(later_folder, length(@old_name) + 1)
WHERE account_id = @account_id AND (later_folder = @old_name OR substr(later_folder, 1, length(@prefix)) = @prefix);

-- name: RenameDraftCopies :exec
-- Where the copies of drafts are on the server.
UPDATE draft_copies SET mailbox = CAST(@new_name AS TEXT) || substr(mailbox, length(@old_name) + 1)
WHERE account_id = @account_id AND (mailbox = @old_name OR substr(mailbox, 1, length(@prefix)) = @prefix);
