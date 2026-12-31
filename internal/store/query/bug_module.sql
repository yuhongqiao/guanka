-- name: ListBugModules :many
SELECT * FROM bug_module WHERE project_id = $1 ORDER BY created_at, id;

-- name: CreateBugModule :one
INSERT INTO bug_module (project_id, name) VALUES ($1, $2) RETURNING *;

-- name: RenameBugModule :one
UPDATE bug_module SET name = sqlc.arg(name), version = version + 1
WHERE project_id = sqlc.arg(project_id) AND id = sqlc.arg(id) AND version = sqlc.arg(version)
RETURNING *;

-- name: DeleteBugModule :one
DELETE FROM bug_module WHERE project_id = $1 AND id = $2 AND version = $3 RETURNING *;
