-- Lists of messages are in the Go code, see Store.page.

-- name: Locate :many
SELECT sqlc.embed(m), b.account_id, b.name AS mailbox, COALESCE(b.uidvalidity, 0) AS uidvalidity, COALESCE(b.role, '') AS role
FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id JOIN accounts AS a ON a.id = b.account_id
WHERE m.id IN (SELECT value FROM json_each(CAST(@ids AS TEXT))) AND a.user_id = @user_id ORDER BY m.id;

-- name: ReplaceMessage :execrows
INSERT OR REPLACE INTO messages (id, mailbox_id, uid, modseq, message_id, in_reply_to, thread_key, subject, from_name, from_addr,
    to_json, cc_json, sent_at, received_at, size, flags, seen, flagged, has_attachments, snippet, conversation)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: SeenHere :many
-- Who has read messages without the server knowing it.
SELECT user_id, message_id FROM seen_here WHERE message_id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: MarkSeenHere :execrows
INSERT OR IGNORE INTO seen_here (user_id, message_id) VALUES (?, ?);

-- name: MarkUnseenHere :execrows
DELETE FROM seen_here WHERE user_id = ? AND message_id = ?;

-- name: SaveMessage :execrows
INSERT INTO messages (mailbox_id, uid, modseq, message_id, in_reply_to, thread_key, subject, from_name, from_addr,
    to_json, cc_json, sent_at, received_at, size, flags, seen, flagged, has_attachments)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (mailbox_id, uid) DO UPDATE SET
    modseq = excluded.modseq, flags = excluded.flags, seen = excluded.seen, flagged = excluded.flagged
WHERE flags <> excluded.flags;

-- name: UpdateFlags :execrows
UPDATE messages SET modseq = @modseq, flags = @flags, seen = @seen, flagged = @flagged
WHERE mailbox_id = @mailbox_id AND uid = @uid AND flags <> @flags;

-- name: SaveAddress :execrows
INSERT INTO addresses (account_id, addr, name, written, last_at)
SELECT b.account_id, CAST(@addr AS TEXT), CAST(@name AS TEXT), CAST(@receiver AS BOOLEAN) AND COALESCE(b.role, '') = 'sent', CAST(@at AS TEXT) FROM mailboxes AS b
WHERE b.id = CAST(@mailbox_id AS INTEGER) AND COALESCE(b.role, '') NOT IN ('junk', 'drafts')
ON CONFLICT (account_id, addr) DO UPDATE SET
    name = iif(name = '' OR (excluded.name <> '' AND excluded.last_at > last_at), excluded.name, name),
    written = MAX(written, excluded.written), last_at = MAX(last_at, excluded.last_at)
WHERE excluded.last_at > last_at OR excluded.written > written OR name = '';

-- The snippet is NULL until someone has looked for it, and empty if there is none.

-- name: SetSnippet :exec
UPDATE messages SET snippet = @snippet WHERE mailbox_id = @mailbox_id AND uid = @uid AND snippet IS NOT @snippet;

-- name: AddSnippet :execrows
UPDATE messages SET snippet = @snippet WHERE id = @id AND mailbox_id = @mailbox_id AND uid = @uid AND snippet IS NULL;

-- name: WithoutSnippet :many
-- Those of the newest messages in a folder that nobody has looked at yet.
SELECT n.id, b.id AS mailbox_id, b.name AS mailbox, COALESCE(b.uidvalidity, 0) AS uidvalidity, n.uid, COALESCE(n.subject, '') AS subject
FROM (SELECT m.id, m.mailbox_id, m.uid, m.subject, m.received_at, m.snippet FROM messages AS m
    WHERE m.mailbox_id = @mailbox_id ORDER BY m.received_at DESC, m.id DESC LIMIT @newest) AS n JOIN mailboxes AS b ON b.id = n.mailbox_id
WHERE n.snippet IS NULL ORDER BY n.received_at DESC, n.id DESC LIMIT @max;

-- name: WithoutSnippetByID :many
SELECT m.id, b.id AS mailbox_id, b.name AS mailbox, COALESCE(b.uidvalidity, 0) AS uidvalidity, m.uid, COALESCE(m.subject, '') AS subject
FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id
WHERE m.id IN (SELECT value FROM json_each(CAST(@ids AS TEXT))) AND b.account_id = @account_id AND m.snippet IS NULL
ORDER BY m.received_at DESC, m.id DESC;

-- name: DeleteMessages :exec
DELETE FROM messages WHERE mailbox_id = @mailbox_id AND uid IN (SELECT value FROM json_each(CAST(@uids AS TEXT)));

-- name: ClearMailbox :exec
DELETE FROM messages WHERE mailbox_id = ?;

-- name: CountMessages :one
SELECT COUNT(*) FROM messages WHERE mailbox_id = ?;

-- name: UIDs :many
SELECT uid FROM messages WHERE mailbox_id = ?;

-- name: MessageID :one
SELECT id FROM messages WHERE mailbox_id = ? AND uid = ?;

-- name: Newest :many
SELECT b.id, b.name, COALESCE(b.uidvalidity, 0) AS uidvalidity, m.uid FROM mailboxes AS b JOIN messages AS m ON m.mailbox_id = b.id
WHERE b.account_id = @account_id AND b.role = CAST(@role AS TEXT) ORDER BY m.received_at DESC, m.id DESC LIMIT @max;

-- name: IsKnown :one
-- Whether a message is in the folder, or in another one of the account that counts.
SELECT CAST(EXISTS (SELECT 1 FROM messages WHERE messages.mailbox_id = @mailbox_id AND messages.uid = @uid)
    OR CAST(@message_id AS TEXT) <> '' AND EXISTS (
        SELECT 1 FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id
        WHERE m.message_id = @message_id AND b.account_id = @account_id AND COALESCE(b.role, '') NOT IN ('sent', 'drafts', CAST(@without AS TEXT))) AS BOOLEAN) AS known;

-- name: StillNew :many
SELECT m.id, COALESCE(NULLIF(m.from_name, ''), m.from_addr, '') AS sender, COALESCE(m.from_addr, '') AS address, COALESCE(m.subject, '') AS subject
FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id JOIN accounts AS a ON a.id = b.account_id
WHERE m.id IN (SELECT value FROM json_each(CAST(@ids AS TEXT))) AND b.account_id = @account_id AND b.role = 'inbox' AND NOT m.seen
    AND NOT EXISTS (SELECT 1 FROM seen_here AS h WHERE h.message_id = m.id AND h.user_id = a.user_id)
ORDER BY m.received_at DESC, m.id DESC;

-- name: MissesUIDs :one
-- Whether any of the UIDs is not in the cache.
SELECT EXISTS (SELECT 1 FROM json_each(CAST(@uids AS TEXT))
    WHERE value NOT IN (SELECT uid FROM messages WHERE mailbox_id = @mailbox_id));
