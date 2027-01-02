-- name: DraftsToCopy :many
-- Drafts whose copy is missing or old.
SELECT drafts.id, a.id AS account_id, copy_at FROM drafts JOIN draft_sync AS y ON y.draft_id = drafts.id JOIN accounts AS a ON a.id = drafts.account_id JOIN mail_settings AS s ON s.account_id = a.id
WHERE a.enabled AND NOT a.read_only AND s.save_drafts AND edited = 1 AND superseded_by = 0 AND version <> copied AND notice <> 'copyUnknown'
    AND NOT EXISTS (SELECT 1 FROM outbox WHERE draft_id = drafts.id);

-- name: CopiesToDelete :many
-- Copies that are not needed any more: the draft was sent, discarded or emptied, there
-- is a newer copy, or the user does not want any. What another program has written only
-- goes after something has changed here. at is when.
SELECT c.id, c.account_id, c.draft_id, c.message_id, c.digest, c.mailbox, c.uidvalidity, c.uid,
    CAST(MAX(COALESCE(c.later, 0), iif(d.edited = 0, COALESCE(y.copy_at, 0), 0)) AS INTEGER) AS at, CAST(NOT s.save_drafts AS BOOLEAN) AS unwanted
FROM draft_copies AS c JOIN accounts AS a ON a.id = c.account_id JOIN mail_settings AS s ON s.account_id = a.id
LEFT JOIN drafts AS d ON d.id = c.draft_id LEFT JOIN draft_sync AS y ON y.draft_id = d.id LEFT JOIN mail_settings AS n ON n.account_id = d.account_id
WHERE a.enabled AND NOT a.read_only AND (d.id IS NULL OR d.edited = 0
    OR NOT s.save_drafts AND (NOT c.adopted OR y.version <> y.copied)
    OR n.account_id <> a.id AND NOT n.save_drafts
    OR c.uid <> 0 AND EXISTS (SELECT 1 FROM draft_copies AS x WHERE x.draft_id = d.id AND x.account_id = n.account_id AND x.uid <> 0
        AND (x.id > c.id OR n.account_id <> a.id)));

-- name: DraftsToCompare :many
-- Drafts of an account whose copy the cache does not have any more, or which exist in a
-- version that Scrinium has not written.
SELECT drafts.id FROM drafts JOIN draft_sync AS y ON y.draft_id = drafts.id JOIN accounts AS a ON a.id = drafts.account_id JOIN mail_settings AS s ON s.account_id = a.id
WHERE a.id = @account_id AND a.enabled AND NOT a.read_only AND s.save_drafts AND superseded_by = 0 AND y.message_id <> '' AND notice <> 'copyUnknown'
    AND NOT EXISTS (SELECT 1 FROM outbox WHERE draft_id = drafts.id)
    AND NOT EXISTS (SELECT 1 FROM draft_copies AS c JOIN mailboxes AS b ON b.account_id = c.account_id AND b.name = c.mailbox AND b.uidvalidity = c.uidvalidity
        LEFT JOIN messages AS m ON m.mailbox_id = b.id AND m.uid = c.uid
        WHERE c.draft_id = drafts.id AND c.uid <> 0 AND iif(m.id IS NULL, COALESCE(b.uidnext, 0) <= c.uid, (' ' || m.flags || ' ') NOT LIKE '% \Deleted %'))
    AND (EXISTS (SELECT 1 FROM draft_copies AS c WHERE c.draft_id = drafts.id AND c.uid <> 0)
        OR EXISTS (SELECT 1 FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id
            WHERE m.message_id = y.message_id AND b.account_id = a.id AND b.role = 'drafts' AND (' ' || m.flags || ' ') NOT LIKE '% \Deleted %'));

-- name: DraftSource :one
SELECT user_id, version, copied, message_id, copy_digest, in_reply_to, refs FROM drafts JOIN draft_sync AS y ON y.draft_id = drafts.id WHERE drafts.id = ? AND superseded_by = 0;

-- name: CopiesOfDraft :many
SELECT id, digest, mailbox, uidvalidity, uid FROM draft_copies WHERE draft_id = ? AND account_id = ? ORDER BY id DESC;

-- name: IsCopy :one
SELECT EXISTS (SELECT 1 FROM draft_copies WHERE account_id = ? AND mailbox = ? AND uidvalidity = ? AND uid = ?);

-- name: DraftAt :one
-- The draft of a copy, and whether it waits in the outbox.
SELECT draft_id, EXISTS (SELECT 1 FROM outbox AS o WHERE o.draft_id = c.draft_id) AS waiting FROM draft_copies AS c
WHERE c.account_id = ? AND c.mailbox = ? AND c.uidvalidity = ? AND c.uid = ?;

-- name: AddCopy :one
INSERT INTO draft_copies (account_id, draft_id, message_id, digest) VALUES (?, ?, ?, ?) RETURNING id;

-- name: AddCopyElsewhere :exec
-- The last copy, which is now in another place.
INSERT INTO draft_copies (account_id, draft_id, message_id, digest, mailbox, uidvalidity, uid)
SELECT account_id, id, y.message_id, y.copy_digest, @mailbox, @uidvalidity, @uid FROM drafts JOIN draft_sync AS y ON y.draft_id = drafts.id WHERE drafts.id = @draft_id;

-- name: AddAdoptedCopy :exec
INSERT INTO draft_copies (account_id, draft_id, message_id, digest, mailbox, uidvalidity, uid, adopted) VALUES (?, ?, ?, ?, ?, ?, ?, 1);

-- name: PlaceCopy :exec
UPDATE draft_copies SET mailbox = ?, uidvalidity = ?, uid = ? WHERE id = ?;

-- name: DeleteCopyLater :exec
UPDATE draft_copies SET later = ? WHERE id = ?;

-- name: ForgetCopy :exec
DELETE FROM draft_copies WHERE id = ?;

-- name: ForgetCopyAt :execrows
-- Only if it is still where someone has looked: the sync changes the place when a folder gets another name.
DELETE FROM draft_copies WHERE id = ? AND mailbox = ? AND uidvalidity = ? AND uid = ?;

-- name: SetNotice :exec
UPDATE draft_sync SET notice = ? WHERE draft_id = ?;

-- name: ClearNotice :exec
-- Unless there is another one by now.
UPDATE draft_sync SET notice = '' WHERE draft_id = ? AND notice = ?;

-- name: SetMessageID :exec
UPDATE draft_sync SET message_id = ? WHERE draft_id = ?;

-- name: CopyFailed :exec
UPDATE draft_sync SET copied = ?, notice = ? WHERE draft_id = ?;

-- name: Copied :exec
UPDATE draft_sync SET copied = ?, copy_digest = ?, notice = iif(notice IN ('notOnServer', 'copyRefused'), '', notice) WHERE draft_id = ?;

-- name: ForgetCopied :exec
UPDATE draft_sync SET copied = -1 WHERE draft_id = ?;

-- name: Supersede :exec
UPDATE draft_sync SET superseded_by = ?, superseded_at = ?, message_id = '', copied = -1, copy_digest = '', notice = '' WHERE draft_id = ?;

-- name: Separate :exec
-- The draft gets a copy of its own again.
UPDATE draft_sync SET message_id = '', copied = -1, copy_digest = '', notice = ? WHERE draft_id = ?;

-- name: AdoptDraft :one
INSERT INTO drafts (user_id, account_id, sender_id, to_text, cc_text, bcc_text, subject, body, rich, in_reply_to, refs, edited, created_at, updated_at, encrypt)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?) RETURNING id;

-- name: AdoptedFrom :exec
-- What was adopted is its own copy, so there is nothing to upload. In the same transaction as AdoptDraft.
UPDATE draft_sync SET message_id = ?, version = 1, copied = 1, copy_digest = ?, notice = ? WHERE draft_id = ?;

-- name: HasDraft :one
SELECT EXISTS (SELECT 1 FROM drafts JOIN draft_sync AS y ON y.draft_id = drafts.id WHERE y.message_id = ? AND drafts.account_id = ?);

-- name: MainSender :one
SELECT id, account_id, address, COALESCE(name, '') AS name FROM senders WHERE account_id = ? AND main = 1;

-- name: SenderAddresses :many
SELECT id, address FROM senders WHERE account_id = ? ORDER BY is_default DESC, id;
