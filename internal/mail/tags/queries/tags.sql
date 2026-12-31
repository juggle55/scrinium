-- name: Tags :many
SELECT id, keyword, name, color, CAST(hidden AS BOOLEAN) AS hidden FROM tags WHERE user_id = ? ORDER BY position, id;

-- name: AddTag :one
-- Nothing is added beyond the limit. One that was deleted comes back.
INSERT INTO tags (user_id, keyword, name, color, position)
SELECT @user_id, @keyword, @name, @color, (SELECT COALESCE(MAX(p.position), 0) + 1 FROM tags AS p WHERE p.user_id = @user_id)
WHERE (SELECT COUNT(*) FROM tags AS t WHERE t.user_id = @user_id AND NOT t.hidden) < CAST(@max AS INTEGER)
ON CONFLICT (user_id, keyword) DO UPDATE SET name = excluded.name, color = excluded.color, position = excluded.position, hidden = 0 WHERE hidden
RETURNING id;

-- name: ChangeTag :execrows
UPDATE tags SET name = ?, color = ? WHERE id = ? AND user_id = ? AND NOT hidden;

-- name: DeleteTag :execrows
DELETE FROM tags WHERE id = ? AND user_id = ?;

-- name: HideTag :execrows
UPDATE tags SET hidden = 1 WHERE id = ? AND user_id = ?;

-- name: PlaceTag :execrows
UPDATE tags SET position = ? WHERE id = ? AND user_id = ? AND NOT hidden;
