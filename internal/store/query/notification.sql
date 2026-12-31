-- name: DeliverNotifications :many
INSERT INTO notification (user_id, project_id, event, title, link)
SELECT m.user_id, m.project_id, sqlc.arg(event), sqlc.arg(title), sqlc.arg(link)
FROM member m
JOIN "user" u ON u.id = m.user_id AND u.status = 'active'
WHERE m.project_id = sqlc.arg(project_id) AND m.status = 'active'
  AND m.user_id <> sqlc.arg(sender)::uuid
  AND (m.user_id = ANY(sqlc.arg(recipients)::uuid[])
       OR (sqlc.arg(managers)::boolean AND m.role = 'manager')
       OR m.user_id = (SELECT a.owner_id FROM agent a WHERE a.id = sqlc.narg(agent_id) AND a.project_id = m.project_id))
RETURNING user_id;

-- name: ListNotifications :many
SELECT n.id, n.event, n.title, n.link, n.created_at, n.read_at, p.code, p.name
FROM notification n
JOIN member m ON m.project_id = n.project_id AND m.user_id = n.user_id AND m.status = 'active'
JOIN project p ON p.id = n.project_id
WHERE n.user_id = sqlc.arg(user_id) AND (NOT sqlc.arg(unread)::boolean OR n.read_at IS NULL)
ORDER BY n.created_at DESC, n.id DESC
LIMIT sqlc.arg(row_limit) OFFSET sqlc.arg(row_offset);

-- name: CountUnreadNotifications :one
SELECT count(*) FROM notification n
JOIN member m ON m.project_id = n.project_id AND m.user_id = n.user_id AND m.status = 'active'
WHERE n.user_id = $1 AND n.read_at IS NULL;

-- name: ReadNotifications :execrows
UPDATE notification n SET read_at = now()
FROM member m
WHERE n.user_id = sqlc.arg(user_id) AND n.read_at IS NULL
  AND m.project_id = n.project_id AND m.user_id = n.user_id AND m.status = 'active'
  AND (sqlc.narg(id)::uuid IS NULL OR n.id = sqlc.narg(id));
