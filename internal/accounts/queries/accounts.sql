-- The columns of Account and Accounts are the same, so that Go can use one for the
-- other.

-- name: Account :one
SELECT id, display_name, email, COALESCE(color, '') AS color, imap_host, imap_port, imap_security,
    smtp_host, smtp_port, smtp_security, username, enabled, save_sent, save_drafts, read_only, auth_method,
    COALESCE(oauth_provider, '') AS oauth_provider, auth_server, secret_enc,
    sieve_host, sieve_port, sieve_security, has_rules, reply_on, reply_from, reply_until
FROM accounts WHERE id = ? AND user_id = ?;

-- name: Accounts :many
SELECT id, display_name, email, COALESCE(color, '') AS color, imap_host, imap_port, imap_security,
    smtp_host, smtp_port, smtp_security, username, enabled, save_sent, save_drafts, read_only, auth_method,
    COALESCE(oauth_provider, '') AS oauth_provider, auth_server, secret_enc,
    sieve_host, sieve_port, sieve_security, has_rules, reply_on, reply_from, reply_until
FROM accounts WHERE user_id = ? ORDER BY id;

-- name: AccountIDs :many
SELECT id FROM accounts ORDER BY id;

-- name: CountAccounts :one
SELECT COUNT(*) FROM accounts WHERE user_id = ?;

-- name: AccountUser :one
SELECT user_id FROM accounts WHERE id = ?;

-- name: AddAccount :execlastid
INSERT INTO accounts (user_id, display_name, email, color, imap_host, imap_port, imap_security,
    smtp_host, smtp_port, smtp_security, username, enabled, save_sent, save_drafts, read_only,
    sieve_host, sieve_port, sieve_security)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: UpdateAccount :exec
UPDATE accounts SET display_name = ?, email = ?, color = ?, imap_host = ?, imap_port = ?, imap_security = ?,
    smtp_host = ?, smtp_port = ?, smtp_security = ?, username = ?, enabled = ?, save_sent = ?, save_drafts = ?, read_only = ?,
    sieve_host = ?, sieve_port = ?, sieve_security = ?, updated_at = ?
WHERE id = ?;

-- name: DeleteAccount :execrows
-- sqlc does not know "accounts.id", and then no type at all.
DELETE FROM accounts WHERE id = CAST(@id AS INTEGER) AND user_id = CAST(@user_id AS INTEGER)
    AND NOT EXISTS (SELECT 1 FROM outbox WHERE account_id = accounts.id);

-- name: SetSecret :exec
UPDATE accounts SET auth_method = ?, oauth_provider = ?, secret_enc = ? WHERE id = ?;

-- name: RefreshToken :one
SELECT secret_enc FROM accounts WHERE id = ? AND auth_method = 'xoauth2' AND oauth_provider = ?;

-- name: ReplaceSecret :execrows
UPDATE accounts SET secret_enc = @next WHERE id = @id AND secret_enc = @old;

-- name: SetAuthServer :execrows
UPDATE accounts SET auth_server = ? WHERE id = ? AND user_id = ?;

-- name: SetRules :execrows
-- What was seen in the script on the server.
UPDATE accounts SET has_rules = @has_rules, reply_on = @reply_on, reply_from = @reply_from, reply_until = @reply_until
WHERE id = @id AND (has_rules, reply_on, reply_from, reply_until) <> (@has_rules, @reply_on, @reply_from, @reply_until);

-- What belongs to the mailbox that an account had before:

-- name: ForgetMailboxes :exec
DELETE FROM mailboxes WHERE account_id = ?;

-- name: ForgetAddresses :exec
DELETE FROM addresses WHERE account_id = ?;

-- name: ForgetDraftCopies :exec
DELETE FROM draft_copies WHERE account_id = ?;

-- name: ForgetPlaces :exec
UPDATE accounts SET archive_folder = NULL, auth_server = '', has_rules = 0, reply_on = 0 WHERE id = ?;

-- name: ForgetCopied :exec
UPDATE drafts SET copied = -1, message_id = '' WHERE account_id = ?;
