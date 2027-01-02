-- Lists of messages are in the Go code, see Store.page.

-- name: Locate :many
SELECT sqlc.embed(m), b.account_id, b.name AS mailbox, COALESCE(b.uidvalidity, 0) AS uidvalidity, COALESCE(b.role, '') AS role
FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id JOIN accounts AS a ON a.id = b.account_id
WHERE m.id IN (SELECT value FROM json_each(CAST(@ids AS TEXT))) AND a.user_id = @user_id ORDER BY m.id;

-- name: ReplaceMessage :execrows
INSERT OR REPLACE INTO messages (id, mailbox_id, uid, message_id, in_reply_to, thread_key, subject, from_name, from_addr,
    to_json, cc_json, received_at, size, flags, seen, flagged, has_attachments, snippet, conversation, returned_at, automatic, keywords)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: SeenHere :many
-- Who has read messages without the server knowing it.
SELECT user_id, message_id FROM seen_here WHERE message_id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: MarkSeenHere :execrows
INSERT OR IGNORE INTO seen_here (user_id, message_id) VALUES (?, ?);

-- name: MarkUnseenHere :execrows
DELETE FROM seen_here WHERE user_id = ? AND message_id = ?;

-- name: SeenHereIn :many
-- What a user has read in a folder without the server knowing it.
SELECT m.uid FROM seen_here AS h JOIN messages AS m ON m.id = h.message_id WHERE m.mailbox_id = ? AND h.user_id = ?;

-- name: FolderReach :one
-- The UID after the last one that is here.
SELECT CAST(COALESCE(b.uidvalidity, 0) AS INTEGER) AS uidvalidity, CAST(COALESCE((SELECT MAX(m.uid) FROM messages AS m WHERE m.mailbox_id = b.id), 0) + 1 AS INTEGER) AS uidnext
FROM mailboxes AS b WHERE b.id = ?;

-- name: UnreadIn :many
SELECT m.uid FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id
WHERE m.mailbox_id = @mailbox_id AND COALESCE(b.uidvalidity, 0) = CAST(@uidvalidity AS INTEGER) AND m.uid < @before AND NOT m.seen
    AND NOT EXISTS (SELECT 1 FROM seen_here AS h WHERE h.message_id = m.id AND h.user_id = @user_id)
ORDER BY m.uid;

-- name: MarkAllSeenHere :exec
INSERT OR IGNORE INTO seen_here (user_id, message_id)
SELECT CAST(@user_id AS INTEGER), m.id FROM messages AS m WHERE m.mailbox_id = @mailbox_id AND m.uid IN (SELECT value FROM json_each(CAST(@uids AS TEXT)));

-- name: MarkAllUnseenHere :exec
DELETE FROM seen_here WHERE user_id = @user_id AND message_id IN (
    SELECT m.id FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id
    WHERE m.mailbox_id = @mailbox_id AND COALESCE(b.uidvalidity, 0) = CAST(@uidvalidity AS INTEGER) AND m.uid IN (SELECT value FROM json_each(CAST(@uids AS TEXT))));

-- name: SaveMessage :execrows
INSERT INTO messages (mailbox_id, uid, message_id, in_reply_to, thread_key, subject, from_name, from_addr,
    to_json, cc_json, received_at, size, flags, seen, flagged, has_attachments, automatic, keywords)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (mailbox_id, uid) DO UPDATE SET
    flags = excluded.flags, seen = excluded.seen, flagged = excluded.flagged, keywords = excluded.keywords
WHERE flags <> excluded.flags;

-- name: LastMessage :one
-- Ids are never used again, so what is stored after this one has a higher id.
SELECT CAST(COALESCE(MAX(id), 0) AS INTEGER) AS id FROM messages;

-- name: IndexAfter :exec
-- Whatever adds messages or changes their previews has to tell the search index, in the same transaction and all at once: after many
-- single changes, SQLite would put the parts of the index together again each time. What is deleted leaves it by a trigger.
INSERT INTO message_search (rowid, subject, sender, recipients, snippet)
SELECT s.id, s.subject, s.sender, s.recipients, s.snippet FROM message_search_source AS s WHERE s.id > @id;

-- name: IndexAgain :exec
-- The same for messages that are known.
INSERT OR REPLACE INTO message_search (rowid, subject, sender, recipients, snippet)
SELECT s.id, s.subject, s.sender, s.recipients, s.snippet FROM message_search_source AS s WHERE s.id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: UpdateFlags :execrows
UPDATE messages SET flags = @flags, seen = @seen, flagged = @flagged, keywords = @keywords
WHERE mailbox_id = @mailbox_id AND uid = @uid AND flags <> @flags;

-- name: SaveAddress :execrows
INSERT INTO addresses (account_id, addr, name, written, last_at)
SELECT b.account_id, CAST(@addr AS TEXT), CAST(@name AS TEXT), CAST(@receiver AS BOOLEAN) AND COALESCE(b.role, '') = 'sent', CAST(@at AS INTEGER) FROM mailboxes AS b
WHERE b.id = CAST(@mailbox_id AS INTEGER) AND COALESCE(b.role, '') NOT IN ('junk', 'drafts')
ON CONFLICT (account_id, addr) DO UPDATE SET
    name = iif(name = '' OR (excluded.name <> '' AND excluded.last_at > last_at), excluded.name, name),
    written = MAX(written, excluded.written), last_at = MAX(last_at, excluded.last_at)
WHERE excluded.last_at > last_at OR excluded.written > written OR name = '';

-- The snippet is NULL until someone has looked for it, and empty if there is none.

-- name: SetSnippet :many
UPDATE messages SET snippet = @snippet WHERE mailbox_id = @mailbox_id AND uid = @uid AND snippet IS NOT @snippet RETURNING id;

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

-- name: Evidence :many
-- Some messages of a folder, the newest and the oldest, to find out whether another one is the same.
SELECT uid, CAST(message_id AS TEXT) AS message_id FROM messages
WHERE uid IN (SELECT n.uid FROM messages AS n WHERE n.mailbox_id = @mailbox_id AND n.message_id <> '' ORDER BY n.uid DESC LIMIT CAST(@each AS INTEGER))
    AND mailbox_id = @mailbox_id AND message_id <> ''
UNION
SELECT uid, CAST(message_id AS TEXT) AS message_id FROM messages
WHERE uid IN (SELECT o.uid FROM messages AS o WHERE o.mailbox_id = @mailbox_id AND o.message_id <> '' ORDER BY o.uid LIMIT CAST(@each AS INTEGER))
    AND mailbox_id = @mailbox_id AND message_id <> '';

-- name: KeepSeen :exec
-- What was read here of a folder whose messages are about to go, until they are loaded again.
INSERT OR IGNORE INTO seen_again (mailbox_id, message_id, user_id)
SELECT m.mailbox_id, m.message_id, h.user_id FROM messages AS m JOIN seen_here AS h ON h.message_id = m.id WHERE m.mailbox_id = ? AND m.message_id <> '';

-- name: SeenAgain :exec
INSERT OR IGNORE INTO seen_here (user_id, message_id)
SELECT s.user_id, m.id FROM seen_again AS s JOIN messages AS m ON m.mailbox_id = s.mailbox_id AND m.message_id = s.message_id WHERE s.mailbox_id = ?;

-- name: ForgetSeen :exec
DELETE FROM seen_again WHERE mailbox_id = ?;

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
-- For the user who is told about them, who need not be the owner.
SELECT m.id, COALESCE(NULLIF(m.from_name, ''), m.from_addr, '') AS sender, COALESCE(m.from_addr, '') AS address, COALESCE(m.subject, '') AS subject, m.mailbox_id
FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id
WHERE m.id IN (SELECT value FROM json_each(CAST(@ids AS TEXT))) AND b.account_id = @account_id AND b.role = 'inbox' AND NOT m.seen
    AND NOT EXISTS (SELECT 1 FROM seen_here AS h WHERE h.message_id = m.id AND h.user_id = @user_id)
ORDER BY m.received_at DESC, m.id DESC;

-- name: Arrivals :many
-- The same for messages wherever they are, also if they were read.
SELECT m.id, COALESCE(NULLIF(m.from_name, ''), m.from_addr, '') AS sender, COALESCE(m.from_addr, '') AS address, COALESCE(m.subject, '') AS subject, m.mailbox_id
FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id JOIN accounts AS a ON a.id = b.account_id
WHERE m.id IN (SELECT value FROM json_each(CAST(@ids AS TEXT))) AND a.user_id = @user_id ORDER BY m.received_at DESC, m.id DESC;

-- name: ForgetLater :exec
-- A message that is moved out of the folder for later does not come back any more.
DELETE FROM later WHERE state <> 'back' AND cached_id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: MissesUIDs :one
-- Whether any of the UIDs is not in the cache.
SELECT EXISTS (SELECT 1 FROM json_each(CAST(@uids AS TEXT))
    WHERE value NOT IN (SELECT uid FROM messages WHERE mailbox_id = @mailbox_id));

-- name: MessageByMessageID :one
-- One of the copies of a message, of the user's own accounts. Those that were thrown away come last.
SELECT m.id, m.mailbox_id FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id JOIN accounts AS a ON a.id = b.account_id
WHERE a.user_id = @user_id AND a.enabled AND m.message_id = CAST(@message_id AS TEXT) ORDER BY COALESCE(b.role, '') IN ('trash', 'junk'), COALESCE(b.role, '') = 'archive', m.id LIMIT 1;

-- name: Exchanged :many
-- Messages from or to one of some addresses, newest first, with all their copies. The index only finds
-- candidates, because it also has those whose address is a part of a longer one. As in Store.Search, the
-- plus sign makes SQLite walk through the messages by date until there are enough, and what the index has
-- found comes first, so that no other message is read. lower() only knows ASCII, see Store.Exchanged.
SELECT m.id, m.mailbox_id, b.account_id, COALESCE(m.subject, '') AS subject, m.received_at, COALESCE(m.message_id, '') AS message_id, COALESCE(b.role, '') AS role,
    CAST(COALESCE(b.role, '') = 'sent' OR EXISTS (SELECT 1 FROM senders AS s JOIN accounts AS o ON o.id = s.account_id
        WHERE o.user_id = @user_id AND s.address = m.from_addr COLLATE NOCASE) AS BOOLEAN) AS sent
FROM messages AS m INDEXED BY messages_by_received CROSS JOIN mailboxes AS b ON b.id = m.mailbox_id CROSS JOIN accounts AS a ON a.id = b.account_id
WHERE +m.id IN (SELECT rowid FROM message_search WHERE message_search MATCH CAST(@candidates AS TEXT))
    AND a.user_id = @user_id AND a.enabled AND COALESCE(b.role, '') NOT IN ('junk', 'trash', 'drafts')
    AND (lower(m.from_addr) IN (SELECT value FROM json_each(CAST(@addresses AS TEXT)))
        OR EXISTS (SELECT 1 FROM json_each(m.to_json) AS t WHERE lower(json_extract(t.value, '$.addr')) IN (SELECT value FROM json_each(CAST(@addresses AS TEXT))))
        OR EXISTS (SELECT 1 FROM json_each(m.cc_json) AS t WHERE lower(json_extract(t.value, '$.addr')) IN (SELECT value FROM json_each(CAST(@addresses AS TEXT)))))
    AND (' ' || m.flags || ' ') NOT LIKE '% \Draft %'
ORDER BY m.received_at DESC, m.id DESC LIMIT @max;

-- name: UnreadTagged :many
-- What is tagged and unread in the enabled accounts, but not in junk or trash. A copy has the same message id.
SELECT m.id, COALESCE(m.message_id, '') AS message_id, m.keywords
FROM messages AS m INDEXED BY messages_tagged CROSS JOIN mailboxes AS b ON b.id = m.mailbox_id JOIN accounts AS a ON a.id = b.account_id
WHERE m.keywords <> '' AND m.seen = 0 AND a.user_id = @user_id AND a.enabled AND COALESCE(b.role, '') NOT IN ('junk', 'trash')
    AND NOT EXISTS (SELECT 1 FROM seen_here AS h WHERE h.message_id = m.id AND h.user_id = a.user_id);

-- name: KeywordsInUse :many
SELECT DISTINCT m.keywords FROM messages AS m INDEXED BY messages_tagged CROSS JOIN mailboxes AS b ON b.id = m.mailbox_id JOIN accounts AS a ON a.id = b.account_id
WHERE m.keywords <> '' AND a.user_id = @user_id;

-- name: TaggedWith :many
-- All of the user, wherever they are.
SELECT m.id FROM messages AS m INDEXED BY messages_tagged CROSS JOIN mailboxes AS b ON b.id = m.mailbox_id JOIN accounts AS a ON a.id = b.account_id
WHERE m.keywords <> '' AND a.user_id = @user_id AND instr(' ' || m.keywords || ' ', ' ' || CAST(@keyword AS TEXT) || ' ') > 0 ORDER BY m.id;

-- name: TagNames :many
SELECT name, keyword FROM tags WHERE user_id = ? AND NOT hidden;
