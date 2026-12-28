-- 0044: an account is cut from its servers. It can have mail, calendars and contacts, or both, and
-- the login to the calendar server that every user had becomes an account of its own.
--
-- Secrets are sealed with their row, so internal/db/accounts.go seals them anew after this.

-- What the user sees and owns. user_id is also in dav_collections, and the pair keeps both equal.
CREATE TABLE accounts_new (
    id         INTEGER PRIMARY KEY AUTOINCREMENT, -- never used again, because browsers remember them
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name       TEXT    NOT NULL CONSTRAINT accounts_name CHECK (name <> ''),
    color      TEXT    NOT NULL, -- #rrggbb
    enabled    INTEGER NOT NULL DEFAULT 1, -- otherwise nothing is synced
    read_only  INTEGER NOT NULL DEFAULT 0, -- Scrinium changes nothing on its servers
    created_at TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    UNIQUE (id, user_id)
);
INSERT INTO accounts_new (id, user_id, name, color, enabled, read_only, created_at, updated_at)
SELECT id, user_id, COALESCE(NULLIF(display_name, ''), NULLIF(email, ''), 'Mail'), COALESCE(NULLIF(color, ''), '#1f4e79'), enabled, read_only, created_at, updated_at FROM accounts ORDER BY id;

-- The colour is the first of web/src/themes/data.ts that the user does not have yet, as for any new account.
INSERT INTO accounts_new (user_id, name, color)
SELECT d.user_id, 'Scrinium', COALESCE((
        SELECT p.value FROM json_each('["#b5473a","#3f6e9e","#8a5f0e","#7a4e86","#4e7a4a","#2e7470"]') AS p
        WHERE NOT EXISTS (SELECT 1 FROM accounts AS a WHERE a.user_id = d.user_id AND lower(a.color) = p.value) ORDER BY p.key LIMIT 1), '#b5473a')
FROM dav_accounts AS d WHERE d.username <> '' OR EXISTS (SELECT 1 FROM dav_collections AS c WHERE c.user_id = d.user_id AND NOT c.subscribed) ORDER BY d.user_id;

-- How Scrinium signs in. An account has one or two of them: mail and calendars can share one.
CREATE TABLE logins (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    account_id     INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    method         TEXT    NOT NULL DEFAULT 'password' CONSTRAINT logins_method CHECK (method IN ('password', 'xoauth2')),
    username       TEXT    NOT NULL,
    secret_enc     BLOB, -- the password or refresh token, see internal/secrets. NULL: it has to be entered again
    oauth_provider TEXT, -- whose token it is
    -- The places that the password was entered for, as a JSON array such as ["tls://imap.example.org:993",
    -- "https://dav.example.org:443"]. It goes nowhere else. Empty for the built-in server.
    hosts          TEXT    NOT NULL DEFAULT '[]' CONSTRAINT logins_hosts CHECK (json_valid(hosts)),
    UNIQUE (id, account_id),
    CONSTRAINT logins_provider CHECK ((method = 'xoauth2') = (oauth_provider IS NOT NULL))
);
CREATE INDEX logins_by_account ON logins (account_id);
-- With the id of the account, for now: accounts have had one login so far.
INSERT INTO logins (id, account_id, method, username, secret_enc, oauth_provider, hosts)
SELECT id, id, iif(oauth_provider IS NULL, 'password', auth_method), username, iif(auth_method = 'xoauth2' AND oauth_provider IS NULL, NULL, secret_enc), iif(auth_method = 'xoauth2', oauth_provider, NULL),
    (SELECT json_group_array(place) FROM (
        SELECT imap_security || '://' || imap_host || ':' || imap_port AS place
        UNION SELECT smtp_security || '://' || smtp_host || ':' || smtp_port WHERE smtp_host <> ''
        UNION SELECT COALESCE(NULLIF(sieve_security, ''), iif(imap_security = 'none', 'none', 'starttls')) || '://' || COALESCE(NULLIF(sieve_host, ''), imap_host) || ':' || iif(sieve_port = 0, 4190, sieve_port)
            WHERE auth_method = 'password'))
FROM accounts ORDER BY id;
INSERT INTO logins (account_id, username, secret_enc)
SELECT a.id, d.username, iif(length(d.password_enc) = 0, NULL, d.password_enc) FROM dav_accounts AS d JOIN accounts_new AS a ON a.user_id = d.user_id AND a.id NOT IN (SELECT id FROM accounts) ORDER BY a.id;

-- An account that has mail.
CREATE TABLE mail_settings (
    account_id     INTEGER PRIMARY KEY REFERENCES accounts (id) ON DELETE CASCADE,
    login_id       INTEGER NOT NULL,
    email          TEXT    NOT NULL,
    imap_host      TEXT    NOT NULL,
    imap_port      INTEGER NOT NULL DEFAULT 993,
    imap_security  TEXT    NOT NULL DEFAULT 'tls' CONSTRAINT mail_settings_imap CHECK (imap_security IN ('tls', 'starttls', 'none')),
    smtp_host      TEXT    NOT NULL, -- can be empty in an account that is only read
    smtp_port      INTEGER NOT NULL DEFAULT 465,
    smtp_security  TEXT    NOT NULL DEFAULT 'tls' CONSTRAINT mail_settings_smtp CHECK (smtp_security IN ('tls', 'starttls', 'none')),
    -- For rules (ManageSieve). Empty means the server for reading mail, with what is usual.
    sieve_host     TEXT    NOT NULL DEFAULT '',
    sieve_port     INTEGER NOT NULL DEFAULT 0,
    sieve_security TEXT    NOT NULL DEFAULT '' CONSTRAINT mail_settings_sieve CHECK (sieve_security IN ('', 'tls', 'starttls', 'none')),
    save_sent      INTEGER NOT NULL DEFAULT 1,
    save_drafts    INTEGER NOT NULL DEFAULT 1,
    notify         INTEGER NOT NULL DEFAULT 1,
    auth_server    TEXT    NOT NULL DEFAULT '', -- the confirmed name of the mail server, see Security
    -- Folders by their names on the server, and what the UIDs in the second one belong to.
    archive_folder TEXT,
    later_folder   TEXT,
    later_validity INTEGER,
    -- What Scrinium has seen last in its script on the server.
    has_rules      INTEGER NOT NULL DEFAULT 0,
    reply_on       INTEGER NOT NULL DEFAULT 0,
    reply_from     TEXT    NOT NULL DEFAULT '',
    reply_until    TEXT    NOT NULL DEFAULT '',
    FOREIGN KEY (login_id, account_id) REFERENCES logins (id, account_id),
    CONSTRAINT mail_settings_reply CHECK (reply_on OR reply_from = '' AND reply_until = '')
);
CREATE INDEX mail_settings_by_login ON mail_settings (login_id, account_id);
INSERT INTO mail_settings (account_id, login_id, email, imap_host, imap_port, imap_security, smtp_host, smtp_port, smtp_security, sieve_host, sieve_port, sieve_security,
    save_sent, save_drafts, notify, auth_server, archive_folder, later_folder, later_validity, has_rules, reply_on, reply_from, reply_until)
SELECT id, id, email, imap_host, imap_port, imap_security, smtp_host, smtp_port, smtp_security, sieve_host, sieve_port, iif(sieve_security IN ('tls', 'starttls', 'none'), sieve_security, ''),
    save_sent, save_drafts, notify, auth_server, archive_folder, later_folder, later_validity, has_rules, reply_on, iif(reply_on, reply_from, ''), iif(reply_on, reply_until, '')
FROM accounts;

-- An account that has calendars, contacts and tasks. What is known of each collection, such as the
-- sync token, is in dav_collections.
CREATE TABLE dav_settings (
    account_id       INTEGER PRIMARY KEY REFERENCES accounts (id) ON DELETE CASCADE,
    login_id         INTEGER NOT NULL,
    builtin          INTEGER NOT NULL DEFAULT 0, -- the server of SCRINIUM_DAV_URL, whose address is never here
    address          TEXT    NOT NULL DEFAULT '',
    contacts_address TEXT    NOT NULL DEFAULT '', -- empty if it is the same
    FOREIGN KEY (login_id, account_id) REFERENCES logins (id, account_id),
    CONSTRAINT dav_settings_address CHECK (builtin = (address = '') AND (NOT builtin OR contacts_address = ''))
);
CREATE INDEX dav_settings_by_login ON dav_settings (login_id, account_id);
INSERT INTO dav_settings (account_id, login_id, builtin)
SELECT account_id, id, 1 FROM logins WHERE account_id NOT IN (SELECT id FROM accounts);

-- Everything that names a table has to go before it. References to the old names find the new tables.
DROP TRIGGER shares_only_ones_own;
DROP TABLE accounts; -- with senders_add and senders_follow
ALTER TABLE accounts_new RENAME TO accounts;
CREATE INDEX accounts_by_user ON accounts (user_id);

-- Calendars and address books of an account. Calendars from an address (subscribed) have none, and
-- belong to their user alone.
CREATE TABLE dav_collections_new (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id        INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    account_id     INTEGER,
    kind           TEXT    NOT NULL CONSTRAINT dav_collections_kind CHECK (kind IN ('calendar', 'addressbook')),
    path           TEXT    NOT NULL, -- on the server, escaped. With the host if that is another one than in the address
    name           TEXT    NOT NULL,
    color          TEXT    NOT NULL, -- #rrggbb, #rrggbbaa or empty
    read_only      INTEGER NOT NULL, -- because the server wants it so
    user_read_only INTEGER NOT NULL DEFAULT 0, -- because the user wants it so. See also accounts.read_only
    hidden         INTEGER NOT NULL DEFAULT 0,
    events         INTEGER NOT NULL DEFAULT 1, -- what a calendar can hold
    tasks          INTEGER NOT NULL DEFAULT 0,
    repeats_lost   INTEGER NOT NULL DEFAULT 0, -- the server does not keep that tasks repeat
    sync_token     TEXT    NOT NULL DEFAULT '', -- up to where the objects are known
    seen_token     TEXT    NOT NULL DEFAULT '', -- the same in the list of collections
    subscribed     INTEGER NOT NULL DEFAULT 0,
    UNIQUE (account_id, kind, path),
    FOREIGN KEY (account_id, user_id) REFERENCES accounts (id, user_id) ON DELETE CASCADE,
    CONSTRAINT dav_collections_account CHECK (subscribed = (account_id IS NULL))
);
INSERT INTO dav_collections_new (id, user_id, account_id, kind, path, name, color, read_only, user_read_only, hidden, events, tasks, repeats_lost, sync_token, seen_token, subscribed)
SELECT id, user_id, iif(subscribed, NULL, (SELECT s.account_id FROM dav_settings AS s JOIN accounts AS a ON a.id = s.account_id WHERE a.user_id = c.user_id)),
    kind, path, name, color, read_only, user_read_only, hidden, events, tasks, repeats_lost, sync_token, seen_token, subscribed FROM dav_collections AS c ORDER BY id;

DROP TABLE dav_collections;
DROP TABLE dav_accounts;
ALTER TABLE dav_collections_new RENAME TO dav_collections;
CREATE INDEX dav_collections_by_user ON dav_collections (user_id);
CREATE INDEX dav_collections_by_account ON dav_collections (account_id, user_id);

-- What can be changed in a collection takes three to agree: the server, the user, and the account.
CREATE VIEW collections AS
SELECT c.id, c.user_id, c.account_id, c.kind, c.path, c.name, c.color, c.read_only, c.user_read_only, c.hidden, c.events, c.tasks, c.repeats_lost, c.subscribed,
    NOT c.read_only AND NOT c.user_read_only AND COALESCE(a.enabled AND NOT a.read_only, 1) AS writable
FROM dav_collections AS c LEFT JOIN accounts AS a ON a.id = c.account_id;

-- The first address to send from is that of the account.
CREATE TRIGGER senders_add AFTER INSERT ON mail_settings BEGIN
    INSERT INTO senders (account_id, address, main, is_default) VALUES (new.account_id, new.email, 1, 1);
END;
CREATE TRIGGER senders_follow AFTER UPDATE OF email ON mail_settings WHEN new.email <> old.email BEGIN
    UPDATE senders SET address = new.email WHERE account_id = new.account_id AND main = 1;
END;

-- As before. Sharing an account is sharing its mail.
CREATE TRIGGER shares_only_ones_own BEFORE INSERT ON shares BEGIN
    SELECT RAISE(ABORT, 'only owners can share') WHERE new.owner_id IS NOT (
        SELECT CASE new.kind
            WHEN 'account' THEN (SELECT a.user_id FROM accounts AS a JOIN mail_settings AS s ON s.account_id = a.id WHERE a.id = new.account_id)
            WHEN 'mailbox' THEN (SELECT a.user_id FROM mailboxes AS b JOIN accounts AS a ON a.id = b.account_id WHERE b.id = new.mailbox_id)
            ELSE (SELECT user_id FROM dav_collections WHERE id = new.collection_id AND kind = new.kind) END);
END;
