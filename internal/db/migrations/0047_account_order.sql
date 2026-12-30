-- 0047: the order of the accounts, which the user chooses. Those with the same number are in the order
-- of their ids, as all of them were before.

ALTER TABLE accounts ADD COLUMN position INTEGER NOT NULL DEFAULT 0;
