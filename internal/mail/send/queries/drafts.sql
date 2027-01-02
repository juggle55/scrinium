-- A draft whose message is in the outbox is not open: nothing may change it, and no
-- list shows it.

-- name: DeleteUntouchedDrafts :exec
DELETE FROM drafts WHERE user_id = @user_id AND edited = 0 AND created_at < @before;

-- name: DeleteSupersededDrafts :exec
DELETE FROM drafts WHERE user_id = @user_id AND id IN (SELECT y.draft_id FROM draft_sync AS y WHERE y.superseded_by <> 0 AND y.superseded_at < @before);

-- name: AddDraft :one
INSERT INTO drafts (user_id, account_id, sender_id, to_text, cc_text, subject, body, in_reply_to, refs, created_at, updated_at, rich, unsubscribes, encrypt, sign, quotes_secret)
VALUES (@user_id, @account_id, @sender_id, @to_text, @cc_text, @subject, @body, @in_reply_to, @refs, @now, @now, @rich, @unsubscribes, @encrypt, @sign, @quotes_secret) RETURNING id;

-- name: Sender :one
SELECT s.id, s.account_id, s.address, COALESCE(s.name, '') AS name, s.signature, a.read_only
FROM senders AS s JOIN accounts AS a ON a.id = s.account_id WHERE s.id = ? AND a.user_id = ?;

-- name: SupersededBy :one
SELECT y.superseded_by FROM drafts JOIN draft_sync AS y ON y.draft_id = drafts.id WHERE drafts.id = ? AND drafts.user_id = ?;

-- name: OpenDraft :one
SELECT COALESCE(account_id, 0) AS account_id, COALESCE(sender_id, 0) AS sender_id, to_text, cc_text, bcc_text, subject, body, updated_at, rich, notice, remind_after, remind_at,
    encrypt, sign, quotes_secret
FROM drafts JOIN draft_sync AS y ON y.draft_id = drafts.id WHERE drafts.id = ? AND drafts.user_id = ? AND NOT EXISTS (SELECT 1 FROM outbox AS o WHERE o.draft_id = drafts.id);

-- name: AnyDraft :one
-- The same, also if it is in the outbox.
SELECT COALESCE(account_id, 0) AS account_id, COALESCE(sender_id, 0) AS sender_id, to_text, cc_text, bcc_text, subject, body, updated_at, rich, notice, remind_after, remind_at,
    encrypt, sign, quotes_secret
FROM drafts JOIN draft_sync AS y ON y.draft_id = drafts.id WHERE drafts.id = ? AND drafts.user_id = ?;

-- name: DraftUser :one
SELECT user_id FROM drafts WHERE id = ?;

-- name: Drafts :many
SELECT id, COALESCE(account_id, 0) AS account_id, to_text, subject, updated_at AS at, 0 AS message_id, notice,
    CAST(COALESCE((SELECT MAX(o.draft_id) FROM draft_sync AS o WHERE o.superseded_by = drafts.id), 0) AS INTEGER) AS replaces, '' AS to_json
FROM drafts JOIN draft_sync AS y ON y.draft_id = drafts.id WHERE drafts.user_id = @user_id AND edited = 1 AND superseded_by = 0
    AND NOT EXISTS (SELECT 1 FROM outbox AS o WHERE o.draft_id = drafts.id)
UNION ALL
SELECT 0, a.id, '', COALESCE(m.subject, ''), m.received_at, m.id, '', 0, COALESCE(m.to_json, '')
FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id JOIN accounts AS a ON a.id = b.account_id
WHERE a.user_id = @user_id AND a.enabled AND NOT a.read_only AND b.role = 'drafts' AND (' ' || m.flags || ' ') NOT LIKE '% \Deleted %'
    AND NOT EXISTS (SELECT 1 FROM draft_copies AS c WHERE c.account_id = a.id AND (
        c.mailbox = b.name AND c.uidvalidity = b.uidvalidity AND c.uid = m.uid
        OR c.uid = 0 AND c.message_id = m.message_id)) -- it is being stored right now
ORDER BY at DESC, id DESC;

-- name: UpdateDraft :exec
UPDATE drafts SET account_id = (SELECT a.id FROM accounts AS a WHERE a.id = @account_id AND a.user_id = drafts.user_id), sender_id = @sender_id,
    to_text = @to_text, cc_text = @cc_text, bcc_text = @bcc_text, subject = @subject, body = @body, rich = @rich, remind_after = @remind_after, remind_at = @remind_at, encrypt = @encrypt, sign = @sign,
    edited = CASE WHEN CAST(@blank AS BOOLEAN) AND in_reply_to = '' THEN 0 WHEN CAST(@same AS BOOLEAN) THEN edited ELSE 1 END, updated_at = @now
WHERE drafts.id = @id;

-- name: NoteOnSuperseded :exec
UPDATE draft_sync SET notice = ? WHERE superseded_by <> 0 AND draft_id = ?;

-- name: NoteOnNewer :exec
UPDATE draft_sync SET notice = ? WHERE draft_sync.draft_id = (SELECT y.superseded_by FROM draft_sync AS y WHERE y.draft_id = ?);

-- name: TouchDraft :exec
UPDATE draft_sync SET version = version + 1, copy_at = ?, superseded_by = 0 WHERE draft_id = ?;

-- name: CloseDraft :execrows
UPDATE draft_sync SET copy_at = NULL, notice = iif(notice IN ('changedElsewhere', 'changedTwice'), '', notice)
WHERE draft_sync.draft_id = (SELECT d.id FROM drafts AS d WHERE d.id = ? AND d.user_id = ? AND NOT EXISTS (SELECT 1 FROM outbox AS o WHERE o.draft_id = d.id));

-- name: DeleteDraft :execrows
DELETE FROM drafts WHERE drafts.id = ? AND drafts.user_id = ? AND NOT EXISTS (SELECT 1 FROM outbox AS o WHERE o.draft_id = drafts.id);

-- name: MarkEdited :execrows
UPDATE drafts SET edited = 1, updated_at = ?
WHERE drafts.id = ? AND drafts.user_id = ? AND NOT EXISTS (SELECT 1 FROM outbox AS o WHERE o.draft_id = drafts.id);

-- name: Uploads :many
SELECT id, name, type, size, CAST(in_text AS BOOLEAN) AS in_text FROM uploads WHERE draft_id = ? ORDER BY id;

-- name: UploadedFiles :many
SELECT id, name, type, data, CAST(in_text AS BOOLEAN) AS in_text, width FROM uploads WHERE draft_id = ? ORDER BY id;

-- name: UploadedFile :one
SELECT u.name, u.type, u.data, CAST(u.in_text AS BOOLEAN) AS in_text FROM uploads AS u JOIN drafts AS d ON d.id = u.draft_id WHERE u.id = ? AND d.user_id = ?;

-- name: AddUpload :one
INSERT INTO uploads (draft_id, name, type, size, data, in_text, width) VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING id;

-- name: AttachImages :exec
-- Without formatting, a text has no images. Those it had are files from now on.
UPDATE uploads SET in_text = 0 WHERE draft_id = @draft_id AND id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: SetText :exec
UPDATE drafts SET body = ?, rich = ? WHERE id = ?;

-- name: DeleteUpload :one
DELETE FROM uploads WHERE uploads.id = ? AND uploads.draft_id IN (SELECT drafts.id FROM drafts WHERE drafts.user_id = ?
    AND NOT EXISTS (SELECT 1 FROM outbox AS o WHERE o.draft_id = drafts.id)) RETURNING draft_id;
