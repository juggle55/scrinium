-- name: Mailboxes :many
SELECT b.id, b.account_id, b.name, COALESCE(b.delimiter, '') AS delimiter, COALESCE(b.role, '') AS role,
    (SELECT COUNT(*) FROM messages AS m WHERE m.mailbox_id = b.id AND m.seen = 0
        AND NOT EXISTS (SELECT 1 FROM seen_here AS h WHERE h.message_id = m.id AND h.user_id = a.user_id)) AS unread
FROM mailboxes AS b JOIN accounts AS a ON a.id = b.account_id
WHERE a.user_id = ?
ORDER BY b.account_id, b.name;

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
-- All folders of the enabled accounts, or only the one with an id if that is not 0.
SELECT b.id, b.account_id, b.name, COALESCE(b.delimiter, '') AS delimiter, COALESCE(b.role, '') AS role
FROM mailboxes AS b JOIN accounts AS a ON a.id = b.account_id
WHERE a.user_id = @user_id AND iif(CAST(@mailbox_id AS INTEGER) = 0, a.enabled, b.id = @mailbox_id);

-- name: Target :one
SELECT b.id, b.account_id, b.name, COALESCE(b.role, '') AS role FROM mailboxes AS b JOIN accounts AS a ON a.id = b.account_id
WHERE b.id = ? AND a.user_id = ?;

-- name: RoleTarget :one
SELECT id, account_id, name, COALESCE(role, '') AS role FROM mailboxes WHERE account_id = ? AND role = CAST(@role AS TEXT) ORDER BY id;

-- name: ArchiveFolder :one
SELECT COALESCE(archive_folder, '') AS archive_folder FROM accounts WHERE id = ?;

-- name: SetArchiveFolder :exec
UPDATE accounts SET archive_folder = ? WHERE id = ?;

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
SELECT CAST(COALESCE(MAX(last_synced_at), '') AS TEXT) AS at FROM mailboxes WHERE account_id = ?;
