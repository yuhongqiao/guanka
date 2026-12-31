-- name: SaveClosurePreview :one
INSERT INTO agent_closure_preview (project_id, agent_id, operation, plan, expires_at)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (project_id, agent_id, operation) DO UPDATE SET
    id = excluded.id, plan = excluded.plan, expires_at = excluded.expires_at
RETURNING id;

-- name: TakeClosurePreview :one
DELETE FROM agent_closure_preview
WHERE id = $1 AND project_id = $2 AND agent_id = $3 AND operation = $4
    AND expires_at > sqlc.arg(as_of)::timestamptz
RETURNING plan;

-- name: ClearClosurePreview :exec
DELETE FROM agent_closure_preview WHERE agent_id = $1 AND operation = $2;

-- name: GetClosureTargets :many
-- Fetch only the fields needed for the preview, not bug bodies or task evidence.
SELECT t.id, (coalesce(r.code, v.code) || '/' || t.code)::text AS ref,
       t.name AS title, t.status, t.version
FROM task t JOIN version v ON v.id = t.version_id
LEFT JOIN requirement r ON r.id = t.requirement_id
WHERE sqlc.arg(operation)::text = 'cancel_task' AND v.project_id = sqlc.arg(project_id)
    AND (t.id::text = ANY(sqlc.arg(refs)::text[])
         OR (coalesce(r.code, v.code) || '/' || t.code) = ANY(sqlc.arg(refs)::text[]))
UNION ALL
SELECT b.id, b.code, b.title, b.status, b.version FROM bug b
WHERE sqlc.arg(operation)::text = 'close_bug' AND b.project_id = sqlc.arg(project_id)
    AND b.deleted_at IS NULL AND b.code = ANY(sqlc.arg(refs)::text[]);
