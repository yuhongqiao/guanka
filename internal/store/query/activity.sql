-- name: InsertActivity :one
INSERT INTO activity (
    project_id,
    actor_kind,
    actor_user_id,
    actor_agent_id,
    source,
    action,
    object_type,
    object_id,
    detail,
    created_at,
    updated_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, clock_timestamp(), clock_timestamp()
)
RETURNING id, created_at;

-- name: ListProjectActivity :many
SELECT
    a.id,
    a.project_id,
    a.actor_kind,
    a.actor_user_id,
    a.actor_agent_id,
    a.source,
    a.action,
    a.object_type,
    a.object_id,
    a.detail,
    a.created_at,
    a.updated_at,
    coalesce(u.name, '')::text AS actor_name,
    coalesce(ag.name, '')::text AS agent_name,
    coalesce(owner.name, '')::text AS owner_name
FROM activity a
LEFT JOIN "user" u ON u.id = a.actor_user_id
LEFT JOIN agent ag ON ag.id = a.actor_agent_id
LEFT JOIN "user" owner ON owner.id = ag.owner_id
WHERE a.project_id = $1
ORDER BY a.created_at DESC, a.id DESC
LIMIT $2 OFFSET $3;

-- name: CountProjectActivity :one
SELECT count(*)::bigint FROM activity WHERE project_id = $1;
