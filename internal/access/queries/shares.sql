-- Each of these finds those of the ids in a JSON array that others share with a user. An
-- id can come twice: with a folder, and with the whole account that it is in.

-- name: MailShares :many
-- By the id of the account, and only for whole accounts.
SELECT CAST(account_id AS INTEGER) AS id, CAST(permission = 'write' AS BOOLEAN) AS writable FROM working_shares
WHERE grantee_id = @user_id AND account_id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: MailboxShares :many
SELECT b.id, CAST(s.permission = 'write' AS BOOLEAN) AS writable
FROM mailboxes AS b JOIN working_shares AS s ON s.mailbox_id = b.id OR s.account_id = b.account_id
WHERE s.grantee_id = @user_id AND b.id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: MessageShares :many
SELECT m.id, CAST(s.permission = 'write' AS BOOLEAN) AS writable
FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id JOIN working_shares AS s ON s.mailbox_id = b.id OR s.account_id = b.account_id
WHERE s.grantee_id = @user_id AND m.id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: CollectionShares :many
-- Whether it is a calendar or an address book was asked before.
SELECT CAST(collection_id AS INTEGER) AS id, CAST(permission = 'write' AS BOOLEAN) AS writable FROM working_shares
WHERE grantee_id = @user_id AND collection_id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: ObjectShares :many
-- Events, tasks and contacts.
SELECT o.id, CAST(s.permission = 'write' AS BOOLEAN) AS writable
FROM dav_objects AS o JOIN working_shares AS s ON s.collection_id = o.collection_id
WHERE s.grantee_id = @user_id AND o.id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));
