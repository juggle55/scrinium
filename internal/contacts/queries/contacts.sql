-- name: AddContact :exec
INSERT INTO contacts (object_id, collection_id, name, first_name, last_name, nickname, organization, phones, has_photo, birthday, uid)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: AddContactEmail :exec
INSERT INTO contact_emails (object_id, position, addr, domain) VALUES (?, ?, ?, ?);

-- name: IndexContactWords :exec
INSERT INTO contact_words (rowid, words) VALUES (CAST(@object_id AS INTEGER), CAST(@words AS TEXT));

-- name: IndexContact :exec
INSERT INTO contact_search (rowid, name, other, numbers)
VALUES (CAST(@object_id AS INTEGER), CAST(@name AS TEXT), CAST(@other AS TEXT), CAST(@numbers AS TEXT));

-- name: AddressBooks :many
SELECT id, COALESCE(account_id, 0) AS account_id, name, writable, read_only, hidden,
    (SELECT COUNT(*) FROM contacts AS k WHERE k.collection_id = c.id) AS contacts,
    (SELECT COUNT(*) FROM dav_objects AS o WHERE o.collection_id = c.id AND o.unreadable) AS unreadable
FROM collections AS c WHERE user_id = ? AND kind = 'addressbook' ORDER BY name COLLATE NOCASE, id;

-- name: SharedAddressBooks :many
-- What others share with a user, also what they hide.
SELECT c.id, c.name, CAST(w.permission = 'write' AND c.writable AS BOOLEAN) AS writable, CAST(w.hidden AS BOOLEAN) AS hidden, w.id AS share_id, w.owner_id, o.name AS owner, COALESCE(c.account_id, 0) AS account_id,
    (SELECT COUNT(*) FROM contacts AS k WHERE k.collection_id = c.id) AS contacts
FROM working_shares AS w JOIN collections AS c ON c.id = w.collection_id JOIN users AS o ON o.id = w.owner_id
WHERE w.grantee_id = @user_id AND w.kind = 'addressbook' ORDER BY o.name, c.name COLLATE NOCASE, c.id;

-- name: ContactAddresses :many
-- The addresses that someone can write to, the preferred one first.
SELECT e.addr FROM contact_emails AS e JOIN contacts AS k ON k.object_id = e.object_id JOIN dav_collections AS c ON c.id = k.collection_id
WHERE c.user_id = @user_id AND e.object_id = @object_id ORDER BY e.position;
