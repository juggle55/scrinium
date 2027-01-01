-- Each of these finds the ids in a JSON array, and the user that each belongs to.
-- An array has no limit, unlike a list of parameters. writable is false if the
-- connection to the server is only for reading, even for this user.

-- name: AccountOwners :many
SELECT id, user_id FROM accounts WHERE id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: MailOwners :many
-- By the id of the account, if it has mail.
SELECT id, user_id, CAST(NOT read_only AS BOOLEAN) AS writable FROM accounts JOIN mail_settings ON account_id = id WHERE id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: CalendarServerOwners :many
-- The same for calendars and contacts. Nothing is changed while the account is paused.
SELECT id, user_id, CAST(enabled AND NOT read_only AS BOOLEAN) AS writable FROM accounts JOIN dav_settings ON account_id = id WHERE id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: MailboxOwners :many
SELECT b.id, a.user_id, CAST(NOT a.read_only AS BOOLEAN) AS writable FROM mailboxes AS b JOIN accounts AS a ON a.id = b.account_id
WHERE b.id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: MessageOwners :many
SELECT m.id, a.user_id, CAST(NOT a.read_only AS BOOLEAN) AS writable FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id JOIN accounts AS a ON a.id = b.account_id
WHERE m.id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: SenderOwners :many
SELECT s.id, a.user_id, CAST(NOT a.read_only AS BOOLEAN) AS writable FROM senders AS s JOIN accounts AS a ON a.id = s.account_id
WHERE s.id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: DraftOwners :many
SELECT id, user_id FROM drafts WHERE id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: TemplateOwners :many
SELECT id, user_id FROM templates WHERE id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: OwnKeyOwners :many
SELECT id, user_id FROM pgp_keys WHERE id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: OtherKeyOwners :many
SELECT id, user_id FROM pgp_others WHERE id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: TagOwners :many
SELECT id, user_id FROM tags WHERE NOT hidden AND id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: UploadOwners :many
SELECT u.id, d.user_id FROM uploads AS u JOIN drafts AS d ON d.id = u.draft_id
WHERE u.id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: OutgoingOwners :many
SELECT id, user_id FROM outbox WHERE id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: CalendarOwners :many
SELECT id, user_id, writable FROM collections WHERE kind = 'calendar' AND id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: EventOwners :many
SELECT e.object_id AS id, c.user_id, c.writable FROM events AS e JOIN collections AS c ON c.id = e.collection_id
WHERE e.object_id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: TaskOwners :many
SELECT t.object_id AS id, c.user_id, c.writable FROM tasks AS t JOIN collections AS c ON c.id = t.collection_id
WHERE t.object_id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: CollectionOwners :many
SELECT id, user_id, writable FROM collections WHERE id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: CollectionSettingsOwners :many
SELECT id, user_id FROM dav_collections WHERE id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: AddressBookOwners :many
SELECT id, user_id, writable FROM collections WHERE kind = 'addressbook' AND id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: ContactOwners :many
SELECT k.object_id AS id, c.user_id, c.writable FROM contacts AS k JOIN collections AS c ON c.id = k.collection_id
WHERE k.object_id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: ContactGroupOwners :many
SELECT g.object_id AS id, c.user_id, c.writable FROM contact_groups AS g JOIN collections AS c ON c.id = g.collection_id
WHERE g.object_id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: DeviceOwners :many
SELECT id, user_id FROM push_devices WHERE id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: SessionOwners :many
SELECT id, user_id FROM sessions WHERE id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: PasskeyOwners :many
SELECT id, user_id FROM passkeys WHERE id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: EndedShareOwners :many
SELECT id, owner_id AS user_id FROM ended_shares WHERE id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));

-- name: ShareGrantees :many
-- What the grantee has chosen for a share belongs to them, and not to its owner.
SELECT id, grantee_id AS user_id FROM working_shares WHERE id IN (SELECT value FROM json_each(CAST(@ids AS TEXT)));
