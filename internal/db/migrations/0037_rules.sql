-- 0037: rules and holiday replies on the mail server.

-- Where scripts are stored (ManageSieve). Empty means the server for reading mail, with the usual port.
ALTER TABLE accounts ADD COLUMN sieve_host TEXT NOT NULL DEFAULT '';
ALTER TABLE accounts ADD COLUMN sieve_port INTEGER NOT NULL DEFAULT 0;
ALTER TABLE accounts ADD COLUMN sieve_security TEXT NOT NULL DEFAULT '';

-- What Scrinium has seen last in its script there. The rules themselves are only on the server, but
-- nobody should have to wait for it to see that a reply is on, or to rename a folder.
ALTER TABLE accounts ADD COLUMN has_rules INTEGER NOT NULL DEFAULT 0;
ALTER TABLE accounts ADD COLUMN reply_on INTEGER NOT NULL DEFAULT 0;
ALTER TABLE accounts ADD COLUMN reply_from TEXT NOT NULL DEFAULT '';
ALTER TABLE accounts ADD COLUMN reply_until TEXT NOT NULL DEFAULT '';
