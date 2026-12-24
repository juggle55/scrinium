-- 0023: formatted drafts.

-- The structure of a formatted text as JSON, see internal/mail/rich. The column
-- body then has the plain version. NULL is a draft in plain text.
ALTER TABLE drafts ADD COLUMN rich TEXT;

-- Whether new messages can be formatted from the start.
ALTER TABLE users ADD COLUMN formatting INTEGER NOT NULL DEFAULT 0;
