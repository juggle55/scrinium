-- name: AccountToJoin :one
-- One that has messages from before Scrinium knew conversations.
SELECT b.account_id FROM mailboxes AS b
WHERE EXISTS (SELECT 1 FROM messages WHERE mailbox_id = b.id AND conversation IS NULL) ORDER BY b.account_id LIMIT 1;

-- The next two find messages without a conversation.

-- name: AccountMessagesToJoin :many
SELECT id, COALESCE(message_id, '') AS message_id, COALESCE(in_reply_to, '') AS in_reply_to, COALESCE(thread_key, '') AS thread_key
FROM messages WHERE conversation IS NULL AND mailbox_id IN (SELECT b.id FROM mailboxes AS b WHERE b.account_id = @account_id) LIMIT @max;

-- name: MailboxMessagesToJoin :many
SELECT id, COALESCE(message_id, '') AS message_id, COALESCE(in_reply_to, '') AS in_reply_to, COALESCE(thread_key, '') AS thread_key
FROM messages WHERE conversation IS NULL AND mailbox_id = ?;

-- name: ConversationOf :one
SELECT conversation FROM conversation_ids WHERE account_id = ? AND message_id = ?;

-- name: LastConversation :one
SELECT CAST(COALESCE(MAX(conversation), 0) AS INTEGER) AS last FROM conversation_ids;

-- name: AddConversationID :exec
INSERT OR IGNORE INTO conversation_ids (account_id, message_id, conversation) VALUES (?, ?, ?);

-- name: SetConversation :exec
UPDATE messages SET conversation = ? WHERE id = ?;

-- name: MergeMessages :exec
UPDATE messages SET conversation = @into WHERE conversation = @other;

-- name: MergeConversationIDs :exec
UPDATE conversation_ids SET conversation = @into WHERE conversation = @other;

-- name: ForgetConversations :execrows
-- The ids of conversations of which no message is left, some at a time. Should an answer come after
-- all, it names them again.
DELETE FROM conversation_ids WHERE conversation_ids.conversation IN (
    SELECT c.conversation FROM conversation_ids AS c WHERE NOT EXISTS (SELECT 1 FROM messages AS m WHERE m.conversation = c.conversation) LIMIT 2000);

-- The next two have only what the user may read: other folders of someone else's account
-- would show who writes to them. The user has written what is in the Sent folder or comes from one of
-- the account's own addresses. Drafts are also outside of their folder: Gmail's "All
-- Mail" has them, too.

-- name: Members :many
SELECT m.id, m.conversation, m.mailbox_id, COALESCE(b.role, '') AS role, COALESCE(m.message_id, '') AS message_id, m.seen, m.flagged, m.keywords,
    EXISTS (SELECT 1 FROM seen_here AS h WHERE h.message_id = m.id AND h.user_id = @user_id) AS seen_here,
    COALESCE(NULLIF(m.from_name, ''), m.from_addr, '') AS sender,
    CAST(a.user_id = @user_id AND (COALESCE(b.role, '') = 'sent' OR EXISTS (SELECT 1 FROM senders AS s WHERE s.account_id = b.account_id AND s.address = m.from_addr COLLATE NOCASE)) AS BOOLEAN) AS me,
    (' ' || m.flags || ' ') LIKE '% \Draft %' AS draft
FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id JOIN accounts AS a ON a.id = b.account_id
WHERE m.conversation IN (SELECT value FROM json_each(CAST(@conversations AS TEXT)))
    AND (a.user_id = @user_id OR EXISTS (SELECT 1 FROM working_shares AS w WHERE w.grantee_id = @user_id AND (w.mailbox_id = b.id OR w.account_id = b.account_id)))
ORDER BY m.received_at, m.id;

-- name: Conversation :many
SELECT m.id, m.mailbox_id, COALESCE(m.subject, '') AS subject, COALESCE(m.from_name, '') AS from_name, COALESCE(m.from_addr, '') AS from_addr,
    m.received_at, m.seen, EXISTS (SELECT 1 FROM seen_here AS h WHERE h.message_id = m.id AND h.user_id = @user_id) AS seen_here, m.flagged, m.keywords, m.has_attachments, CAST(COALESCE(m.conversation, -m.id) AS INTEGER) AS conversation,
    b.account_id, COALESCE(m.snippet, '') AS snippet, m.snippet IS NULL AS no_preview, COALESCE(m.message_id, '') AS message_id, COALESCE(b.role, '') AS role,
    CAST(a.user_id = @user_id AND (COALESCE(b.role, '') = 'sent' OR EXISTS (SELECT 1 FROM senders AS s WHERE s.account_id = b.account_id AND s.address = m.from_addr COLLATE NOCASE)) AS BOOLEAN) AS me,
    (' ' || m.flags || ' ') LIKE '% \Draft %' AS draft
FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id JOIN accounts AS a ON a.id = b.account_id
WHERE (m.conversation = (SELECT x.conversation FROM messages AS x WHERE x.id = @id) OR m.id = @id)
    AND (a.user_id = @user_id OR EXISTS (SELECT 1 FROM working_shares AS w WHERE w.grantee_id = @user_id AND (w.mailbox_id = b.id OR w.account_id = b.account_id)))
ORDER BY m.received_at DESC, m.id DESC;
