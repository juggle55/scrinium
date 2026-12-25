-- name: AddContact :exec
INSERT INTO contacts (object_id, collection_id, name, first_name, last_name, nickname, organization, phones, has_photo)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: AddContactEmail :exec
INSERT INTO contact_emails (object_id, position, addr, domain) VALUES (?, ?, ?, ?);

-- name: IndexContactWords :exec
INSERT INTO contact_words (rowid, words) VALUES (CAST(@object_id AS INTEGER), CAST(@words AS TEXT));

-- name: IndexContact :exec
INSERT INTO contact_search (rowid, name, other, numbers)
VALUES (CAST(@object_id AS INTEGER), CAST(@name AS TEXT), CAST(@other AS TEXT), CAST(@numbers AS TEXT));

-- name: AddressBooks :many
SELECT id, name, writable, read_only, hidden,
    (SELECT COUNT(*) FROM contacts AS k WHERE k.collection_id = c.id) AS contacts,
    (SELECT COUNT(*) FROM dav_objects AS o WHERE o.collection_id = c.id AND o.unreadable) AS unreadable
FROM dav_collections AS c WHERE user_id = ? AND kind = 'addressbook' ORDER BY name COLLATE NOCASE, id;
