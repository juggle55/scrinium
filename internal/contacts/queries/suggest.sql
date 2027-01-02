-- name: SuggestContacts :many
-- What begins with a text is between it and last: a range uses the index, which LIKE
-- does not. Contacts that others share are there, too, unless the user hides them.
WITH hits (object_id, addr, position) AS (
    SELECT object_id, addr, position FROM contact_emails WHERE addr >= CAST(@first AS TEXT) AND addr < CAST(@last AS TEXT)
    UNION SELECT object_id, addr, position FROM contact_emails WHERE domain >= @first AND domain < @last
    UNION SELECT e.object_id, e.addr, e.position FROM contact_words AS w JOIN contact_emails AS e ON e.object_id = w.rowid
        WHERE contact_words MATCH CAST(@words AS TEXT)
), mine AS (
    SELECT k.name, h.addr, h.object_id, h.position FROM hits AS h JOIN contacts AS k ON k.object_id = h.object_id
    JOIN dav_collections AS c ON c.id = k.collection_id AND (c.user_id = CAST(@user_id AS INTEGER)
        OR EXISTS (SELECT 1 FROM working_shares AS w WHERE w.grantee_id = @user_id AND w.collection_id = c.id AND NOT w.hidden)) LIMIT CAST(@max_hits AS INTEGER)
)
SELECT m.name, m.addr,
    CAST(COALESCE((SELECT MAX(x.written) FROM addresses AS x JOIN accounts AS a ON a.id = x.account_id AND a.user_id = @user_id
        WHERE x.addr = m.addr), 0) AS BOOLEAN) AS written,
    CAST(COALESCE((SELECT MAX(x.last_at) FROM addresses AS x JOIN accounts AS a ON a.id = x.account_id AND a.user_id = @user_id
        WHERE x.addr = m.addr), 0) AS INTEGER) AS last
FROM mine AS m ORDER BY written DESC, CASE WHEN written THEN last END DESC, m.name COLLATE NOCASE, m.object_id, m.position
LIMIT CAST(@max AS INTEGER);

-- name: SuggestMail :many
-- The escape character is a backslash. sqlc takes '\' for the start of a longer text,
-- and then does not see the parameters behind it.
SELECT x.name, x.addr, CAST(MAX(x.written) AS BOOLEAN) AS written, CAST(MAX(x.last_at) AS INTEGER) AS last
FROM addresses AS x JOIN accounts AS a ON a.id = x.account_id AND a.user_id = @user_id
WHERE x.addr LIKE CAST(@start AS TEXT) ESCAPE char(92) OR x.addr LIKE '%@' || @start ESCAPE char(92)
    OR x.name LIKE @start ESCAPE char(92) OR x.name LIKE '% ' || @start ESCAPE char(92)
GROUP BY x.addr ORDER BY written DESC, last DESC, x.addr LIMIT @max;

-- name: ContactName :one
SELECT k.name FROM contact_emails AS e JOIN contacts AS k ON k.object_id = e.object_id
JOIN dav_collections AS c ON c.id = k.collection_id WHERE (c.user_id = @user_id OR EXISTS (SELECT 1 FROM working_shares AS w WHERE w.grantee_id = @user_id AND w.collection_id = c.id AND NOT w.hidden)) AND e.addr = @addr
ORDER BY c.user_id <> @user_id, k.name COLLATE NOCASE, k.object_id LIMIT 1;
