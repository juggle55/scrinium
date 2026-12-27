-- 0041: "In 10 minutes" in the notification of a reminder.

-- When it was due, to find the event again. 0 for those from before.
ALTER TABLE shown_reminders ADD COLUMN at INTEGER NOT NULL DEFAULT 0; -- Unix seconds
-- When to show it once more, or 0.
ALTER TABLE shown_reminders ADD COLUMN again_at INTEGER NOT NULL DEFAULT 0;
