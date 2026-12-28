-- What was put away is in the folder with the role 'later'. A row of the table later finds its message
-- there by the id in the cache, or by the Message-ID if the cache had to load it again.

-- name: Accounts :many
-- Those with something to look after. Nothing happens in one that is paused or only read.
SELECT a.id, a.user_id FROM accounts AS a WHERE a.enabled AND NOT a.read_only
    AND (EXISTS (SELECT 1 FROM later AS l WHERE l.account_id = a.id) OR EXISTS (SELECT 1 FROM awaited AS w WHERE w.account_id = a.id)) ORDER BY a.id;

-- name: NextDue :one
-- When something is due next in an account, or an empty text.
SELECT CAST(COALESCE(MIN(due_at), '') AS TEXT) AS due_at FROM (
    SELECT l.due_at FROM later AS l WHERE l.account_id = @account_id AND l.state <> 'back'
    UNION ALL SELECT w.due_at FROM awaited AS w WHERE w.account_id = @account_id AND NOT w.reminded);

-- name: Forget :exec
-- What is known about a message from before.
DELETE FROM later WHERE account_id = @account_id AND (cached_id = @cached_id OR message_id = CAST(@message_id AS TEXT) AND message_id <> '');

-- name: ForgetRow :exec
DELETE FROM later WHERE id = ?;

-- name: ForgetOld :exec
-- By then, no cache has to be told any more that a message came back.
DELETE FROM later WHERE state = 'back' AND due_at < @before;

-- name: PutAway :one
INSERT INTO later (account_id, cached_id, message_id, home_id, since, due_at) VALUES (@account_id, @cached_id, @message_id, @home_id, @since, @due_at) RETURNING id;

-- name: Postpone :execrows
UPDATE later SET due_at = @due_at, cached_id = @cached_id, state = 'away', since = @since
WHERE account_id = @account_id AND state <> 'back' AND (cached_id = @cached_id OR message_id = CAST(@message_id AS TEXT) AND message_id <> '');

-- name: SetReturning :exec
UPDATE later SET state = 'returning' WHERE id = ?;

-- name: SetBack :exec
UPDATE later SET state = 'back', due_at = @at WHERE id = @id;

-- name: SetTold :exec
UPDATE later SET told = 1 WHERE id = ?;

-- name: Due :many
-- cached is where the message is in the cache now, or 0.
SELECT l.id, l.message_id, COALESCE(l.home_id, 0) AS home_id, l.due_at, l.state, COALESCE(m.id, 0) AS cached, COALESCE(m.conversation, 0) AS conversation, COALESCE(m.received_at, '') AS received_at
FROM later AS l LEFT JOIN messages AS m ON m.id = (SELECT x.id FROM messages AS x JOIN mailboxes AS b ON b.id = x.mailbox_id
    WHERE b.account_id = l.account_id AND b.role = 'later' AND (x.id = l.cached_id OR x.message_id = l.message_id AND l.message_id <> '') ORDER BY x.id = l.cached_id DESC LIMIT 1)
WHERE l.account_id = @account_id AND l.state <> 'back' AND l.due_at <= @now ORDER BY l.due_at, l.id LIMIT @max;

-- name: Returned :many
-- What is back and in the cache, but nobody was told.
SELECT l.id, m.id AS cached, COALESCE(m.conversation, 0) AS conversation, m.received_at
FROM later AS l JOIN messages AS m ON m.id = (SELECT x.id FROM messages AS x JOIN mailboxes AS b ON b.id = x.mailbox_id
    WHERE b.account_id = l.account_id AND (b.id = l.home_id OR b.role = 'inbox') AND (x.id = l.cached_id OR x.message_id = l.message_id AND l.message_id <> '') LIMIT 1)
WHERE l.account_id = @account_id AND l.state = 'back' AND NOT l.told ORDER BY m.received_at DESC, m.id DESC;

-- name: MarkReturned :execrows
-- The place in the list of messages that are back, if the cache had to load them again. Times of messages
-- have no fractions of a second. The plus sign makes SQLite look for the few ids instead of
-- reading the folders.
UPDATE messages SET returned_at = (SELECT substr(l.due_at, 1, 19) || 'Z' FROM later AS l WHERE l.account_id = @account_id AND l.state = 'back' AND l.message_id = messages.message_id ORDER BY l.due_at DESC LIMIT 1)
WHERE messages.returned_at IS NULL AND messages.message_id IN (SELECT l.message_id FROM later AS l WHERE l.account_id = @account_id AND l.state = 'back' AND l.message_id <> '')
    AND +messages.mailbox_id IN (SELECT b.id FROM mailboxes AS b WHERE b.account_id = @account_id
        AND (b.role = 'inbox' OR b.id IN (SELECT l.home_id FROM later AS l WHERE l.account_id = @account_id AND l.state = 'back')));

-- name: BringBackAnswered :execrows
-- Someone has written in the conversation since. The user's own messages and those of programs do not count.
UPDATE later SET due_at = @now WHERE later.account_id = @account_id AND later.state = 'away' AND later.due_at > @now AND EXISTS (
    SELECT 1 FROM messages AS mine JOIN mailboxes AS b ON b.id = mine.mailbox_id
        JOIN messages AS n ON n.conversation = mine.conversation JOIN mailboxes AS nb ON nb.id = n.mailbox_id
    WHERE b.account_id = later.account_id AND b.role = 'later' AND (mine.id = later.cached_id OR mine.message_id = later.message_id AND later.message_id <> '')
        AND n.received_at > later.since AND NOT n.automatic AND COALESCE(nb.role, '') NOT IN ('sent', 'drafts', 'junk', 'trash', 'later')
        AND NOT EXISTS (SELECT 1 FROM senders AS s JOIN accounts AS o ON o.id = s.account_id JOIN accounts AS a ON a.user_id = o.user_id
            WHERE a.id = later.account_id AND s.address = n.from_addr COLLATE NOCASE));

-- name: HasFolder :one
SELECT EXISTS (SELECT 1 FROM mailboxes WHERE account_id = ? AND role = 'later');

-- name: RenamedFolder :one
-- The folder for later after another program has renamed it: it has the same UIDVALIDITY and what was put away.
SELECT b.id, b.name FROM mailboxes AS b JOIN mail_settings AS s ON s.account_id = b.account_id
WHERE s.account_id = @account_id AND b.role IS NULL AND b.uidvalidity = s.later_validity AND EXISTS (
    SELECT 1 FROM messages AS m JOIN later AS l ON l.message_id = m.message_id WHERE m.mailbox_id = b.id AND l.account_id = s.account_id AND l.state <> 'back' AND l.message_id <> '') LIMIT 1;

-- name: SetRole :exec
UPDATE mailboxes SET role = 'later' WHERE id = ?;

-- name: SetValidity :exec
UPDATE mail_settings SET later_validity = (SELECT b.uidvalidity FROM mailboxes AS b WHERE b.account_id = mail_settings.account_id AND b.role = 'later') WHERE mail_settings.account_id = ?;

-- name: Away :many
-- Everything in the folder, what comes back first at the top, and at the end what has no time.
SELECT m.id, COALESCE(l.due_at, '') AS due_at, COALESCE(l.home_id, 0) AS home_id, COALESCE(m.conversation, 0) AS conversation
FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id JOIN accounts AS a ON a.id = b.account_id
    LEFT JOIN later AS l ON l.id = (SELECT x.id FROM later AS x WHERE x.account_id = a.id AND x.state <> 'back'
        AND (x.cached_id = m.id OR x.message_id = m.message_id AND x.message_id <> '') ORDER BY x.cached_id = m.id DESC LIMIT 1)
WHERE a.user_id = @user_id AND a.enabled AND b.role = 'later' ORDER BY l.due_at IS NULL, l.due_at, m.received_at DESC, m.id DESC LIMIT @max;

-- name: PutAwaited :exec
INSERT INTO awaited (account_id, message_id, due_at) VALUES (?, ?, ?)
ON CONFLICT (account_id, message_id) DO UPDATE SET due_at = excluded.due_at, reminded = 0;

-- name: EndAwaited :execrows
DELETE FROM awaited WHERE account_id = ? AND message_id = ?;

-- name: Awaited :many
SELECT id, message_id, due_at, reminded FROM awaited WHERE account_id = ? ORDER BY due_at, id;

-- name: SetReminded :exec
UPDATE awaited SET reminded = 1 WHERE id = ?;

-- name: SentCopy :one
-- A message that was sent, in the cache. thrown_away means that there is only one in the trash.
SELECT m.id, CAST(COALESCE(b.role, '') = 'trash' AS BOOLEAN) AS thrown_away FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id
WHERE b.account_id = @account_id AND m.message_id = CAST(@message_id AS TEXT) ORDER BY COALESCE(b.role, '') = 'trash', COALESCE(b.role, '') <> 'sent', m.id LIMIT 1;

-- name: AllAwaited :many
SELECT w.message_id, w.account_id, w.due_at, w.reminded FROM awaited AS w JOIN accounts AS a ON a.id = w.account_id
WHERE a.user_id = ? AND a.enabled ORDER BY w.due_at, w.id;

-- name: IsAnswered :one
-- Someone else has answered a message, or one that the user has written after it. What a program has written
-- does not count, but an answer that the user has thrown away does.
WITH RECURSIVE named (id) AS (
    SELECT CAST(@message_id AS TEXT)
    UNION
    SELECT m.message_id FROM named JOIN messages AS m ON m.in_reply_to = named.id
    WHERE m.message_id IS NOT NULL AND m.conversation = (SELECT c.conversation FROM conversation_ids AS c WHERE c.account_id = @account_id AND c.message_id = @message_id))
SELECT CAST(EXISTS (SELECT 1 FROM messages AS n JOIN mailboxes AS b ON b.id = n.mailbox_id
    WHERE n.conversation = (SELECT c.conversation FROM conversation_ids AS c WHERE c.account_id = @account_id AND c.message_id = @message_id)
        AND n.in_reply_to IN (SELECT id FROM named) AND NOT n.automatic AND COALESCE(b.role, '') NOT IN ('sent', 'drafts', 'junk')
        AND NOT EXISTS (SELECT 1 FROM senders AS s JOIN accounts AS o ON o.id = s.account_id JOIN accounts AS a ON a.user_id = o.user_id
            WHERE a.id = @account_id AND s.address = n.from_addr COLLATE NOCASE)) AS BOOLEAN) AS answered;

-- name: IsOwn :one
-- The user has written a message, wherever it is.
SELECT EXISTS (SELECT 1 FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id JOIN accounts AS a ON a.id = b.account_id
    JOIN accounts AS o ON o.user_id = a.user_id JOIN senders AS s ON s.account_id = o.id WHERE m.id = ? AND s.address = m.from_addr COLLATE NOCASE);
