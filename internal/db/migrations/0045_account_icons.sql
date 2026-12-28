-- 0045: an icon on the round button of an account, in place of the letter. Empty is the letter. The
-- drawings are in web/src/ui/icons.ts, and the names also in internal/accounts/icon.go.

ALTER TABLE accounts ADD COLUMN icon TEXT NOT NULL DEFAULT '' CONSTRAINT accounts_icon CHECK (icon IN (
    '', 'home', 'work', 'people', 'family', 'school', 'shop', 'travel', 'money', 'health', 'sport', 'music', 'star', 'globe', 'letter', 'tool', 'leaf'));
