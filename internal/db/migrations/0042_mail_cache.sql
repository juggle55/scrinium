-- 0042: what the copy of the mail does not need, and one rule more.

-- Nothing has asked these since the views of 0022 and 0029, and messages_by_conversation also
-- finds the messages without one.
DROP VIEW unified_inbox;
DROP INDEX messages_by_thread;
DROP INDEX messages_without_conversation;

-- Written, but never read. What a folder has as highestmodseq is enough for the sync.
ALTER TABLE messages DROP COLUMN sent_at;
ALTER TABLE messages DROP COLUMN modseq;
ALTER TABLE mailboxes DROP COLUMN subscribed;

-- The next sync finds out again what a folder is for.
UPDATE mailboxes SET role = NULL WHERE role NOT IN ('inbox', 'sent', 'drafts', 'trash', 'junk', 'archive', 'later');
ALTER TABLE mailboxes ADD CONSTRAINT mailboxes_role CHECK (role IN ('inbox', 'sent', 'drafts', 'trash', 'junk', 'archive', 'later')); -- or NULL

-- In the same form as received_at, with which it is compared.
UPDATE messages SET returned_at = substr(returned_at, 1, 19) || 'Z' WHERE length(returned_at) > 20;
