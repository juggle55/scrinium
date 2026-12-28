-- 0043: the database refuses what Go never writes. Everything here exists nowhere else, so what
-- does not fit is repaired, and internal/db/repairs.go counts it for the log.

UPDATE users SET contact_order = 'last' WHERE contact_order NOT IN ('last', 'first');
ALTER TABLE users ADD CONSTRAINT users_contact_order CHECK (contact_order IN ('last', 'first'));
UPDATE users SET notify_detail = 'none' WHERE notify_detail NOT IN ('subject', 'sender', 'none');
ALTER TABLE users ADD CONSTRAINT users_notify_detail CHECK (notify_detail IN ('subject', 'sender', 'none'));
UPDATE users SET color_mode = 'system' WHERE color_mode NOT IN ('system', 'light', 'dark');
ALTER TABLE users ADD CONSTRAINT users_color_mode CHECK (color_mode IN ('system', 'light', 'dark'));

UPDATE drafts SET notice = '' WHERE notice NOT IN ('', 'changedElsewhere', 'changedTwice', 'notOnServer', 'copyRefused', 'copyUnknown');
ALTER TABLE drafts ADD CONSTRAINT drafts_notice CHECK (notice IN ('', 'changedElsewhere', 'changedTwice', 'notOnServer', 'copyRefused', 'copyUnknown'));
-- Either some time after sending, or a certain moment. Sending has preferred the moment so far.
UPDATE drafts SET remind_after = 0 WHERE remind_after <> 0 AND remind_at <> '';
ALTER TABLE drafts ADD CONSTRAINT drafts_one_reminder CHECK (remind_after = 0 OR remind_at = '');

-- Whatever it was, the message comes back when it is due.
UPDATE later SET state = 'away' WHERE state NOT IN ('away', 'returning', 'back');
ALTER TABLE later ADD CONSTRAINT later_state CHECK (state IN ('away', 'returning', 'back'));

-- The texts from before 0012, as phrase.Untranslated would write them.
UPDATE outbox SET error_text = json_array(json_object('text', error)) WHERE error <> '' AND error_text = '';
ALTER TABLE outbox DROP COLUMN error;

-- Written with each notification, but never shown.
ALTER TABLE push_devices DROP COLUMN last_sent_at;
