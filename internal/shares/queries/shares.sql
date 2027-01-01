-- name: Others :many
-- Everyone else who can use Scrinium, for choosing whom to share with.
SELECT id, name FROM users WHERE id <> @user_id AND NOT locked ORDER BY name;

-- name: CanBeGiven :one
SELECT EXISTS (SELECT 1 FROM users WHERE id = @grantee_id AND id <> @owner_id AND NOT locked);

-- Sharing an account is sharing its mail. The next three find a target of its owner: its name, and whether the connection to it is
-- only for reading.

-- name: AccountTarget :one
SELECT a.name, a.read_only FROM accounts AS a JOIN mail_settings AS s ON s.account_id = a.id WHERE a.id = @id AND a.user_id = @owner_id;

-- name: MailboxTarget :one
SELECT b.name, a.read_only FROM mailboxes AS b JOIN accounts AS a ON a.id = b.account_id WHERE b.id = @id AND a.user_id = @owner_id;

-- name: CollectionTarget :one
SELECT name, CAST(NOT writable AS BOOLEAN) AS read_only FROM collections WHERE id = @id AND user_id = @owner_id AND kind = @kind;

-- name: SharesOf :many
-- Of one target, which is that of its kind.
SELECT s.id, s.grantee_id, u.name, u.locked, s.permission, s.created_at FROM shares AS s JOIN users AS u ON u.id = s.grantee_id
WHERE s.owner_id = @owner_id AND s.kind = @kind AND CASE s.kind WHEN 'account' THEN s.account_id WHEN 'mailbox' THEN s.mailbox_id ELSE s.collection_id END = CAST(@target_id AS INTEGER)
ORDER BY u.name;

-- name: ChangeShare :execrows
UPDATE shares SET permission = @permission
WHERE owner_id = @owner_id AND grantee_id = @grantee_id AND kind = @kind AND CASE kind WHEN 'account' THEN account_id WHEN 'mailbox' THEN mailbox_id ELSE collection_id END = CAST(@target_id AS INTEGER);

-- name: AddShare :exec
INSERT INTO shares (owner_id, grantee_id, kind, account_id, mailbox_id, collection_id, permission, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: EndShare :execrows
DELETE FROM shares
WHERE owner_id = @owner_id AND grantee_id = @grantee_id AND kind = @kind AND CASE kind WHEN 'account' THEN account_id WHEN 'mailbox' THEN mailbox_id ELSE collection_id END = CAST(@target_id AS INTEGER);

-- name: Ended :many
-- Shares that have ended without their owner, who has not read that yet.
SELECT e.id, e.account_id, e.folder, u.name, e.since, e.at FROM ended_shares AS e JOIN users AS u ON u.id = e.grantee_id WHERE e.owner_id = ? ORDER BY e.at, e.folder, u.name;

-- name: ForgetEnded :execrows
DELETE FROM ended_shares WHERE id = ? AND owner_id = ?;

-- name: SharedWith :many
-- What others share with a user. writable is also about the connection of the owner.
SELECT s.id, s.kind, o.name AS owner, CAST(s.hidden AS BOOLEAN) AS hidden,
    CAST(COALESCE(a.name, b.name, c.name, '') AS TEXT) AS title,
    CAST(COALESCE(ba.name, '') AS TEXT) AS account,
    CAST(s.permission = 'write' AND NOT COALESCE(a.read_only, ba.read_only, NOT c.writable) AS BOOLEAN) AS writable,
    CAST(COALESCE(a.id, ba.id, 0) AS INTEGER) AS account_id, CAST(COALESCE(b.id, 0) AS INTEGER) AS mailbox_id,
    CAST(COALESCE(a.color, ba.color, c.color, '') AS TEXT) AS color, CAST(COALESCE(a.icon, '') AS TEXT) AS icon, CAST(COALESCE(p.version, '') AS TEXT) AS picture, CAST(COALESCE(a.enabled, ba.enabled, ca.enabled, 1) AS BOOLEAN) AS enabled,
    CAST(s.kind = 'account' OR COALESCE(b.role, '') = 'inbox' AS BOOLEAN) AS has_inbox, CAST(s.in_inbox AS BOOLEAN) AS in_inbox, CAST(s.notify AS BOOLEAN) AS notify,
    CAST(s.remind AS BOOLEAN) AS remind, s.owner_id, CAST(COALESCE(c.id, 0) AS INTEGER) AS collection_id, CAST(COALESCE(c.account_id, 0) AS INTEGER) AS collection_account_id
FROM working_shares AS s JOIN users AS o ON o.id = s.owner_id
    LEFT JOIN accounts AS a ON a.id = s.account_id LEFT JOIN account_pictures AS p ON p.account_id = a.id
    LEFT JOIN mailboxes AS b ON b.id = s.mailbox_id LEFT JOIN accounts AS ba ON ba.id = b.account_id
    LEFT JOIN collections AS c ON c.id = s.collection_id LEFT JOIN accounts AS ca ON ca.id = c.account_id
WHERE s.grantee_id = @user_id ORDER BY o.name, s.kind, title, s.id;

-- name: Choice :one
SELECT CAST(hidden AS BOOLEAN) AS hidden, CAST(in_inbox AS BOOLEAN) AS in_inbox, CAST(notify AS BOOLEAN) AS notify, CAST(remind AS BOOLEAN) AS remind FROM shares WHERE id = @id AND grantee_id = @user_id;

-- name: SetChoice :execrows
UPDATE shares SET hidden = @hidden, in_inbox = @in_inbox, notify = @notify, remind = @remind WHERE id = @id AND grantee_id = @user_id;

-- name: GranteesOf :many
-- Everyone who has something of a user, to tell them that it is gone.
SELECT DISTINCT grantee_id FROM shares WHERE owner_id = @owner_id;

-- --- the log -------------------------------------------------------------------------

-- name: AccountShareFor :one
-- The account of a folder that someone gets only because the whole account is shared.
SELECT b.account_id FROM mailboxes AS b JOIN shares AS s ON s.account_id = b.account_id
WHERE b.id = @mailbox_id AND s.grantee_id = @grantee_id AND NOT EXISTS (SELECT 1 FROM shares AS o WHERE o.mailbox_id = b.id AND o.grantee_id = @grantee_id);

-- name: AddToLog :exec
INSERT INTO share_log (at, owner_id, actor_id, actor_name, kind, target_id, target_name, action, count)
SELECT @at, @owner_id, u.id, u.name, @kind, @target_id, @target_name, @action, @count FROM users AS u WHERE u.id = @actor_id;

-- name: LogOf :many
SELECT at, actor_name, action, count, target_name FROM share_log
WHERE owner_id = @owner_id AND kind = @kind AND target_id = @target_id AND at >= @since ORDER BY id DESC LIMIT @max;

-- name: ShortenLog :exec
DELETE FROM share_log WHERE at < @before;

-- name: AsReceived :many
-- Everything that somebody sees of the shares they have got, for noticing changes.
SELECT s.id, s.owner_id, s.grantee_id, CAST(o.name || char(10) || COALESCE(a.name, b.name, c.name, '') || char(10) || s.permission || char(10)
    || COALESCE(a.read_only, ba.read_only, NOT c.writable) || COALESCE(a.enabled, ba.enabled, ca.enabled, 1) || COALESCE(a.color, ba.color, c.color, '') || char(10) || COALESCE(a.icon, '') || char(10) || COALESCE(p.version, '') AS TEXT) AS looks,
    CAST(COALESCE(a.id, ba.id, 0) AS INTEGER) AS account_id, CAST(COALESCE(b.id, 0) AS INTEGER) AS mailbox_id, s.kind
FROM working_shares AS s JOIN users AS o ON o.id = s.owner_id
    LEFT JOIN accounts AS a ON a.id = s.account_id LEFT JOIN account_pictures AS p ON p.account_id = a.id
    LEFT JOIN mailboxes AS b ON b.id = s.mailbox_id LEFT JOIN accounts AS ba ON ba.id = b.account_id
    LEFT JOIN collections AS c ON c.id = s.collection_id LEFT JOIN accounts AS ca ON ca.id = c.account_id;

-- name: MailboxGrantees :many
-- With whom any of some folders is shared by itself, not with its whole account.
SELECT DISTINCT u.name FROM shares AS s JOIN users AS u ON u.id = s.grantee_id
WHERE s.owner_id = @owner_id AND s.mailbox_id IN (SELECT value FROM json_each(CAST(@ids AS TEXT))) ORDER BY u.name;
