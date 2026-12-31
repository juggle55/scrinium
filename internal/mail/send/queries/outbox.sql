-- name: InterruptSending :exec
UPDATE outbox SET state = 'unclear', error_text = ? WHERE state = 'sending';

-- name: KeepThisVersion :exec
UPDATE drafts SET superseded_by = 0 WHERE id = ?;

-- name: SendFrom :exec
UPDATE outbox SET next_attempt_at = ? WHERE id = ?;

-- name: Schedule :exec
UPDATE outbox SET next_attempt_at = @at, send_at = @at, message = x'' WHERE id = @id;

-- name: ScheduleBuilt :exec
-- The same for a message that is signed or encrypted: later, nobody might be there with the passphrase.
UPDATE outbox SET next_attempt_at = @at, send_at = @at WHERE id = @id;

-- name: RescheduleBuilt :execrows
UPDATE outbox SET state = 'queued', next_attempt_at = @at, send_at = @at, attempts = 0, error_text = '' WHERE id = @id AND state <> 'sent';

-- name: Waiting :one
-- What decides whether a message has to be built again, for another date.
SELECT o.draft_id, o.message_id, o.send_at, o.state, CAST(d.encrypt OR d.sign AS BOOLEAN) AS sealed
FROM outbox AS o JOIN drafts AS d ON d.id = o.draft_id WHERE o.id = ? AND o.user_id = ?;

-- name: Reschedule :execrows
UPDATE outbox SET state = 'queued', next_attempt_at = @at, send_at = @at, message = x'', attempts = 0, error_text = ''
WHERE id = @id AND user_id = @user_id AND state <> 'sent' AND draft_id IS NOT NULL;

-- name: Retry :execrows
UPDATE outbox SET state = iif(state = 'sent', 'sent', 'queued'), send_at = '', next_attempt_at = ? WHERE id = ? AND user_id = ?;

-- name: References :one
SELECT in_reply_to, refs FROM drafts WHERE id = ?;

-- name: Enqueue :one
INSERT INTO outbox (user_id, account_id, draft_id, message_id, sender, recipients, subject, bcc_header, message, next_attempt_at, created_at)
VALUES (@user_id, @account_id, @draft_id, @message_id, @sender, @recipients, @subject, @bcc_header, @message, @now, @now) RETURNING id;

-- name: SaveNoCopy :exec
UPDATE outbox SET save_copy = 0 WHERE id = ?;

-- name: SetMessage :exec
UPDATE outbox SET sender = ?, recipients = ?, bcc_header = ?, message = ? WHERE id = ?;

-- name: Outbox :many
SELECT o.id, o.account_id, o.recipients, o.subject, o.state, o.error_text, o.next_attempt_at, o.created_at,
    CAST(o.draft_id IS NOT NULL AND o.state <> 'sent' AS BOOLEAN) AS editable, o.send_at, COALESCE(d.sender_id, 0) AS sender_id, a.enabled, a.read_only
FROM outbox AS o JOIN accounts AS a ON a.id = o.account_id LEFT JOIN drafts AS d ON d.id = o.draft_id
WHERE o.user_id = ? ORDER BY o.id;

-- name: IsInOutbox :one
SELECT EXISTS (SELECT 1 FROM outbox WHERE id = ? AND user_id = ?);

-- name: MaySend :one
-- Whether the account of a message can send.
SELECT CAST(NOT a.read_only AS BOOLEAN) AS writable FROM outbox AS o JOIN accounts AS a ON a.id = o.account_id WHERE o.id = ? AND o.user_id = ?;

-- name: TakeOut :one
DELETE FROM outbox WHERE id = ? AND user_id = ? AND state <> 'sent' AND draft_id IS NOT NULL RETURNING draft_id;

-- name: DeleteDraftOf :exec
DELETE FROM drafts WHERE drafts.id = (SELECT o.draft_id FROM outbox AS o WHERE o.id = ? AND o.user_id = ?);

-- name: DeleteFromOutbox :execrows
DELETE FROM outbox WHERE id = ? AND user_id = ?;

-- name: ToSend :many
SELECT o.id, o.account_id, o.next_attempt_at, CAST(o.send_at <> '' AND o.state = 'queued' AS BOOLEAN) AS scheduled FROM outbox AS o JOIN accounts AS a ON a.id = o.account_id
WHERE o.state IN ('queued', 'sent') AND (a.enabled OR o.send_at = '') ORDER BY o.next_attempt_at, o.id;

-- name: SetSending :execrows
UPDATE outbox SET state = 'sending' WHERE id = ?;

-- name: TooLate :one
UPDATE outbox SET state = 'failed', error_text = ? WHERE id = ? RETURNING user_id;

-- name: Outgoing :one
SELECT id, user_id, account_id, COALESCE(draft_id, 0) AS draft_id, state, message_id, sender, recipients, bcc_header, message, attempts, save_copy
FROM outbox WHERE id = ?;

-- name: DeleteDraftOfSent :exec
DELETE FROM drafts WHERE drafts.id = (SELECT o.draft_id FROM outbox AS o WHERE o.id = ?);

-- name: SetSent :exec
UPDATE outbox SET state = 'sent', error_text = '', attempts = 0 WHERE id = ?;

-- name: SetFailed :exec
UPDATE outbox SET state = ?, error_text = ?, attempts = attempts + 1 WHERE id = ?;

-- name: Postpone :exec
UPDATE outbox SET state = ?, error_text = ?, attempts = attempts + 1, next_attempt_at = ? WHERE id = ?;

-- name: NoteUnsubscribed :exec
-- The draft of a message that was sent may have been for ending a newsletter.
INSERT INTO unsubscribed (user_id, list, way, at)
SELECT d.user_id, d.unsubscribes, 'mail', @at FROM outbox AS o JOIN drafts AS d ON d.id = o.draft_id WHERE o.id = @id AND d.unsubscribes <> ''
ON CONFLICT (user_id, list) DO UPDATE SET way = excluded.way, at = excluded.at;

-- name: AwaitAnswer :execrows
-- The user wants to be reminded if nobody answers the message that was sent.
INSERT INTO awaited (account_id, message_id, due_at)
SELECT o.account_id, o.message_id, iif(d.remind_at <> '', d.remind_at, strftime('%Y-%m-%dT%H:%M:%fZ', CAST(@now AS TEXT), '+' || d.remind_after || ' seconds'))
FROM outbox AS o JOIN drafts AS d ON d.id = o.draft_id WHERE o.id = @id AND (d.remind_at <> '' OR d.remind_after > 0)
ON CONFLICT (account_id, message_id) DO NOTHING;
