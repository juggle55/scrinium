-- 0035: whether the calendar shows what is due.
ALTER TABLE users ADD COLUMN tasks_in_calendar INTEGER NOT NULL DEFAULT 1;
