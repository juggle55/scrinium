-- An account is put together in Go: what the user sees, its logins, and the settings for mail and for
-- calendars and contacts, of which it can have both. The first four are of one account, or of all of a
-- user if account_id is 0.

-- name: Accounts :many
SELECT a.id, a.name, a.color, a.icon, a.enabled, a.read_only, a.sync_folders_minutes, a.sync_dav_minutes, COALESCE(p.version, '') AS picture
FROM accounts AS a LEFT JOIN account_pictures AS p ON p.account_id = a.id
WHERE a.user_id = @user_id AND (CAST(@account_id AS INTEGER) = 0 OR a.id = @account_id) ORDER BY a.position, a.id;

-- name: Logins :many
SELECT l.id, l.account_id, l.method, l.username, l.secret_enc, COALESCE(l.oauth_provider, '') AS oauth_provider, l.hosts
FROM logins AS l JOIN accounts AS a ON a.id = l.account_id
WHERE a.user_id = @user_id AND (CAST(@account_id AS INTEGER) = 0 OR a.id = @account_id) ORDER BY l.id;

-- name: MailSettings :many
SELECT s.account_id, s.login_id, s.email, s.imap_host, s.imap_port, s.imap_security, s.smtp_host, s.smtp_port, s.smtp_security, s.sieve_host, s.sieve_port, s.sieve_security,
    s.save_sent, s.save_drafts, s.auth_server, s.has_rules, s.reply_on, s.reply_from, s.reply_until
FROM mail_settings AS s JOIN accounts AS a ON a.id = s.account_id
WHERE a.user_id = @user_id AND (CAST(@account_id AS INTEGER) = 0 OR a.id = @account_id) ORDER BY a.id;

-- name: DAVSettings :many
SELECT s.account_id, s.login_id, s.builtin, s.address, s.contacts_address FROM dav_settings AS s JOIN accounts AS a ON a.id = s.account_id
WHERE a.user_id = @user_id AND (CAST(@account_id AS INTEGER) = 0 OR a.id = @account_id) ORDER BY a.id;

-- name: WithMail :many
SELECT account_id FROM mail_settings ORDER BY account_id;

-- name: WithDAV :many
SELECT account_id FROM dav_settings ORDER BY account_id;

-- name: CountAccounts :one
SELECT COUNT(*) FROM accounts WHERE user_id = ?;

-- name: AccountUser :one
SELECT user_id FROM accounts WHERE id = ?;

-- name: AddAccount :execlastid
-- A new one is the last.
INSERT INTO accounts (user_id, name, color, icon, enabled, read_only, position)
VALUES (@user_id, @name, @color, @icon, @enabled, @read_only, (SELECT COALESCE(MAX(position), 0) + 1 FROM accounts WHERE user_id = @user_id));

-- name: UpdateAccount :exec
UPDATE accounts SET name = ?, color = ?, icon = ?, enabled = ?, read_only = ?, updated_at = ? WHERE id = ?;

-- name: AccountOrder :many
SELECT id FROM accounts WHERE user_id = ? ORDER BY position, id;

-- name: SetPosition :exec
UPDATE accounts SET position = ? WHERE id = ? AND user_id = ?;

-- name: Picture :one
SELECT p.png FROM account_pictures AS p JOIN accounts AS a ON a.id = p.account_id WHERE a.id = ? AND a.user_id = ?;

-- name: PutPicture :exec
INSERT INTO account_pictures (account_id, version, png) SELECT a.id, @version, @png FROM accounts AS a WHERE a.id = @account_id AND a.user_id = @user_id
ON CONFLICT (account_id) DO UPDATE SET version = excluded.version, png = excluded.png;

-- name: DeletePicture :exec
DELETE FROM account_pictures WHERE account_id = (SELECT a.id FROM accounts AS a WHERE a.id = @account_id AND a.user_id = @user_id);

-- name: Pace :one
SELECT sync_folders_minutes, sync_dav_minutes FROM accounts WHERE id = ? AND user_id = ?;

-- name: SetPace :exec
UPDATE accounts SET sync_folders_minutes = ?, sync_dav_minutes = ? WHERE id = ? AND user_id = ?;

-- name: RoundsOf :one
SELECT CAST(iif(a.sync_folders_minutes = 0, u.sync_folders_minutes, a.sync_folders_minutes) AS INTEGER) AS folders,
    CAST(iif(a.sync_dav_minutes = 0, u.sync_dav_minutes, a.sync_dav_minutes) AS INTEGER) AS dav
FROM accounts AS a JOIN user_settings AS u ON u.user_id = a.user_id WHERE a.id = ?;

-- name: DeleteAccount :execrows
-- sqlc does not know "accounts.id", and then no type at all.
DELETE FROM accounts WHERE id = CAST(@id AS INTEGER) AND user_id = CAST(@user_id AS INTEGER)
    AND NOT EXISTS (SELECT 1 FROM outbox WHERE account_id = accounts.id);

-- name: PutMailSettings :exec
INSERT INTO mail_settings (account_id, login_id, email, imap_host, imap_port, imap_security, smtp_host, smtp_port, smtp_security, sieve_host, sieve_port, sieve_security, save_sent, save_drafts)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (account_id) DO UPDATE SET login_id = excluded.login_id, email = excluded.email, imap_host = excluded.imap_host, imap_port = excluded.imap_port, imap_security = excluded.imap_security,
    smtp_host = excluded.smtp_host, smtp_port = excluded.smtp_port, smtp_security = excluded.smtp_security, sieve_host = excluded.sieve_host, sieve_port = excluded.sieve_port,
    sieve_security = excluded.sieve_security, save_sent = excluded.save_sent, save_drafts = excluded.save_drafts;

-- name: PutDAVSettings :exec
INSERT INTO dav_settings (account_id, login_id, builtin, address, contacts_address) VALUES (?, ?, ?, ?, ?)
ON CONFLICT (account_id) DO UPDATE SET login_id = excluded.login_id, builtin = excluded.builtin, address = excluded.address, contacts_address = excluded.contacts_address;

-- name: HasBuiltin :one
-- Whether a user has an account on the built-in server, besides the one with an id.
SELECT EXISTS (SELECT 1 FROM dav_settings AS s JOIN accounts AS a ON a.id = s.account_id WHERE a.user_id = @user_id AND s.builtin AND a.id <> @account_id);

-- name: AddLogin :execlastid
INSERT INTO logins (account_id, username) VALUES (?, ?);

-- name: SetLogin :exec
-- The encryption is bound to the id, so the row has to exist first.
UPDATE logins SET method = ?, username = ?, oauth_provider = ?, secret_enc = ?, hosts = ? WHERE id = ?;

-- name: DeleteOtherLogins :exec
DELETE FROM logins WHERE account_id = @account_id AND id <> @mail_login AND id <> @dav_login;

-- name: RefreshToken :one
SELECT l.id, l.secret_enc FROM logins AS l JOIN mail_settings AS s ON s.login_id = l.id WHERE s.account_id = ? AND l.oauth_provider = ?;

-- name: ReplaceSecret :execrows
UPDATE logins SET secret_enc = @next WHERE id = @id AND secret_enc = @old;

-- name: SetAuthServer :execrows
UPDATE mail_settings SET auth_server = @auth_server WHERE account_id = (SELECT a.id FROM accounts AS a WHERE a.id = @account_id AND a.user_id = @user_id);

-- name: SetRules :execrows
-- What was seen in the script on the server.
UPDATE mail_settings SET has_rules = @has_rules, reply_on = @reply_on, reply_from = @reply_from, reply_until = @reply_until
WHERE account_id = @account_id AND (has_rules, reply_on, reply_from, reply_until) <> (@has_rules, @reply_on, @reply_from, @reply_until);

-- What belongs to the mailbox that an account had before:

-- name: ForgetMailboxes :exec
DELETE FROM mailboxes WHERE account_id = ?;

-- name: ForgetAddresses :exec
DELETE FROM addresses WHERE account_id = ?;

-- name: ForgetDraftCopies :exec
DELETE FROM draft_copies WHERE account_id = ?;

-- name: ForgetPlaces :exec
UPDATE mail_settings SET archive_folder = NULL, auth_server = '', has_rules = 0, reply_on = 0, reply_from = '', reply_until = '' WHERE account_id = ?;

-- name: ForgetCopied :exec
UPDATE draft_sync SET copied = -1, message_id = '' WHERE draft_id IN (SELECT d.id FROM drafts AS d WHERE d.account_id = ?);

-- And what goes, too, if an account has no mail any more. Drafts stay, without a sender:

-- name: HasUnsent :one
SELECT EXISTS (SELECT 1 FROM outbox WHERE account_id = ?);

-- name: DetachDrafts :exec
UPDATE drafts SET account_id = NULL, sender_id = NULL WHERE account_id = ?;

-- name: ForgetSenders :exec
DELETE FROM senders WHERE account_id = ?;

-- name: ForgetConversationIDs :exec
DELETE FROM conversation_ids WHERE account_id = ?;

-- name: ForgetLater :exec
DELETE FROM later WHERE account_id = ?;

-- name: ForgetAwaited :exec
DELETE FROM awaited WHERE account_id = ?;

-- name: EndMailShares :exec
DELETE FROM shares WHERE account_id = ?;

-- name: ForgetEndedShares :exec
DELETE FROM ended_shares WHERE account_id = ?;

-- name: DeleteMailSettings :exec
DELETE FROM mail_settings WHERE account_id = ?;

-- What belongs to the calendar server that an account had before:

-- name: ForgetCollections :exec
DELETE FROM dav_collections WHERE account_id = ?;

-- name: DeleteDAVSettings :exec
DELETE FROM dav_settings WHERE account_id = ?;
