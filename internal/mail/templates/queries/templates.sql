-- name: Templates :many
SELECT id, name, subject, body, rich FROM templates WHERE user_id = ? ORDER BY name COLLATE NOCASE, id;

-- name: AddTemplate :one
-- Nothing is added beyond the limit.
INSERT INTO templates (user_id, name, subject, body, rich, updated_at)
SELECT @user_id, @name, @subject, @body, @rich, @now WHERE (SELECT COUNT(*) FROM templates AS t WHERE t.user_id = @user_id) < CAST(@max AS INTEGER) RETURNING id;

-- name: ChangeTemplate :execrows
UPDATE templates SET name = ?, subject = ?, body = ?, rich = ?, updated_at = ? WHERE id = ? AND user_id = ?;

-- name: DeleteTemplate :execrows
DELETE FROM templates WHERE id = ? AND user_id = ?;
