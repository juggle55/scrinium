-- 0014: whether the first or the last name counts when contacts are sorted. Go
-- checks the value.
ALTER TABLE users ADD COLUMN contact_order TEXT NOT NULL DEFAULT 'last';
