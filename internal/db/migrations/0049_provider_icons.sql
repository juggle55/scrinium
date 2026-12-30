-- 0049: icons for the mail providers that Scrinium knows. They are drawings of our own and not the logos. SQLite cannot
-- change a check, so the column is made anew. What it has stays.

ALTER TABLE accounts ADD COLUMN new_icon TEXT NOT NULL DEFAULT '' CONSTRAINT accounts_icon CHECK (new_icon IN (
    '', 'home', 'work', 'people', 'family', 'school', 'shop', 'travel', 'money', 'health', 'sport', 'music', 'star', 'globe', 'letter', 'tool', 'leaf',
    'gmail', 'outlook', 'posteo', 'mailboxorg', 'fastmail', 'gmx', 'webde'));
UPDATE accounts SET new_icon = icon;
ALTER TABLE accounts DROP COLUMN icon;
ALTER TABLE accounts RENAME COLUMN new_icon TO icon;
