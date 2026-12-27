-- name: AddGroup :exec
INSERT INTO contact_groups (object_id, collection_id, name) VALUES (?, ?, ?);

-- name: AddGroupMember :exec
INSERT INTO contact_group_members (group_id, position, uid, addr) VALUES (?, ?, ?, ?);

-- name: AddCategory :exec
INSERT INTO contact_categories (object_id, name) VALUES (?, ?) ON CONFLICT DO NOTHING;

-- name: Groups :many
-- One's own, and what others share.
SELECT g.object_id, g.collection_id, g.name FROM contact_groups AS g JOIN dav_collections AS c ON c.id = g.collection_id
WHERE c.user_id = CAST(@user_id AS INTEGER) OR EXISTS (SELECT 1 FROM working_shares AS w WHERE w.grantee_id = @user_id AND w.collection_id = c.id AND NOT w.hidden)
ORDER BY g.object_id;

-- name: GroupMembers :many
-- The contact is one of the same owner that the user may see, in the same address book if
-- possible, or 0.
SELECT m.group_id, m.addr, CAST(COALESCE((
    SELECT k.object_id FROM contacts AS k JOIN dav_collections AS kc ON kc.id = k.collection_id
    WHERE k.uid = m.uid AND m.uid <> '' AND kc.user_id = c.user_id
        AND (kc.user_id = @user_id OR EXISTS (SELECT 1 FROM working_shares AS w WHERE w.grantee_id = @user_id AND w.collection_id = kc.id AND NOT w.hidden))
    ORDER BY k.collection_id <> g.collection_id, k.object_id LIMIT 1), 0) AS INTEGER) AS contact_id
FROM contact_group_members AS m JOIN contact_groups AS g ON g.object_id = m.group_id JOIN dav_collections AS c ON c.id = g.collection_id
WHERE c.user_id = CAST(@user_id AS INTEGER) OR EXISTS (SELECT 1 FROM working_shares AS w WHERE w.grantee_id = @user_id AND w.collection_id = c.id AND NOT w.hidden)
ORDER BY m.group_id, m.position;

-- name: Categories :many
SELECT x.name, x.object_id FROM contact_categories AS x JOIN contacts AS k ON k.object_id = x.object_id JOIN dav_collections AS c ON c.id = k.collection_id
WHERE c.user_id = CAST(@user_id AS INTEGER) OR EXISTS (SELECT 1 FROM working_shares AS w WHERE w.grantee_id = @user_id AND w.collection_id = c.id AND NOT w.hidden)
ORDER BY x.name, x.object_id;

-- name: KnownUIDs :many
-- Those that a user has a contact for.
SELECT DISTINCT CAST(k.uid AS TEXT) AS uid FROM contacts AS k JOIN dav_collections AS c ON c.id = k.collection_id
WHERE c.user_id = @user_id AND k.uid IN (SELECT value FROM json_each(CAST(@uids AS TEXT)));
