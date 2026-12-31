-- name: InsertOrgUser :one
INSERT INTO "user" (
    email, name, password_hash, is_admin, department_id, job_title, phone, global_role, must_change_password, username, email_notify
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $1 <> '')
RETURNING id;

-- name: SearchUsers :many
SELECT
    u.id, u.email, u.username, u.name, u.is_admin, u.status, u.created_at, u.updated_at,
    u.department_id, u.job_title, u.phone, u.global_role, u.failed_logins,
    u.locked_until, u.last_login_at, u.must_change_password, u.email_notify,
    coalesce(d.name, '')::text AS department_name
FROM "user" u
LEFT JOIN department d ON d.id = u.department_id
WHERE (
        sqlc.arg('query')::text = ''
        OR strpos(lower(u.name), lower(sqlc.arg('query'))) > 0
        OR strpos(u.username, lower(sqlc.arg('query'))) > 0
        OR strpos(lower(u.email), lower(sqlc.arg('query'))) > 0
    )
    AND (sqlc.narg('department_id')::uuid IS NULL OR u.department_id = sqlc.narg('department_id'))
    AND (sqlc.arg('role')::text = '' OR u.global_role = sqlc.arg('role'))
    AND (
        sqlc.arg('status')::text = ''
        OR (sqlc.arg('status') = 'disabled' AND u.status = 'disabled')
        OR (
            sqlc.arg('status') = 'locked'
            AND u.locked_until IS NOT NULL
            AND u.locked_until > sqlc.arg('as_of')::timestamptz
        )
        OR (
            sqlc.arg('status') = 'active'
            AND u.status = 'active'
            AND (u.locked_until IS NULL OR u.locked_until <= sqlc.arg('as_of')::timestamptz)
        )
    )
ORDER BY u.created_at, u.id
LIMIT sqlc.arg('row_limit') OFFSET sqlc.arg('row_offset');

-- name: CountSearchUsers :one
SELECT count(*)::bigint
FROM "user" u
WHERE (
        sqlc.arg('query')::text = ''
        OR strpos(lower(u.name), lower(sqlc.arg('query'))) > 0
        OR strpos(u.username, lower(sqlc.arg('query'))) > 0
        OR strpos(lower(u.email), lower(sqlc.arg('query'))) > 0
    )
    AND (sqlc.narg('department_id')::uuid IS NULL OR u.department_id = sqlc.narg('department_id'))
    AND (sqlc.arg('role')::text = '' OR u.global_role = sqlc.arg('role'))
    AND (
        sqlc.arg('status')::text = ''
        OR (sqlc.arg('status') = 'disabled' AND u.status = 'disabled')
        OR (
            sqlc.arg('status') = 'locked'
            AND u.locked_until IS NOT NULL
            AND u.locked_until > sqlc.arg('as_of')::timestamptz
        )
        OR (
            sqlc.arg('status') = 'active'
            AND u.status = 'active'
            AND (u.locked_until IS NULL OR u.locked_until <= sqlc.arg('as_of')::timestamptz)
        )
    );

-- name: ListDepartmentsByName :many
SELECT * FROM department WHERE name = $1 ORDER BY created_at, id;

-- name: ListDepartments :many
SELECT
    d.id, d.name, d.parent_id, d.leader_id, d.sort_order,
    coalesce(u.name, '')::text AS leader_name,
    (SELECT count(*)::bigint FROM "user" x WHERE x.department_id = d.id) AS user_count
FROM department d
LEFT JOIN "user" u ON u.id = d.leader_id
ORDER BY d.sort_order, d.name, d.id;

-- name: LockDepartment :one
SELECT * FROM department WHERE id = $1 FOR UPDATE;

-- name: GetDepartment :one
SELECT * FROM department WHERE id = $1;

-- name: InsertDepartment :one
INSERT INTO department (name, parent_id, leader_id, sort_order)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: UpdateDepartment :one
UPDATE department
SET name = $2, parent_id = $3, leader_id = $4, sort_order = $5
WHERE id = $1
RETURNING *;

-- name: DeleteDepartment :exec
DELETE FROM department WHERE id = $1;

-- name: DepartmentReferences :one
SELECT EXISTS (SELECT 1 FROM "user" u WHERE u.department_id = $1) AS has_users,
       EXISTS (SELECT 1 FROM department d WHERE d.parent_id = $1) AS has_children,
       EXISTS (SELECT 1 FROM project p WHERE p.department_id = $1) AS has_projects;

-- name: ListDepartmentMembers :many
SELECT id, name, username, email, job_title, global_role, status
FROM "user"
WHERE department_id = $1
ORDER BY name, id;

-- name: ListUserMemberships :many
SELECT m.id, p.code, p.name, m.role, m.status
FROM member m
JOIN project p ON p.id = m.project_id
WHERE m.kind = 'human' AND m.user_id = $1
ORDER BY p.name, p.code;

-- name: ListCompanyActivity :many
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
    coalesce(u.name, '')::text AS actor_name,
    coalesce(ag.name, '')::text AS agent_name,
    coalesce(owner.name, '')::text AS owner_name,
    coalesce(p.code, '')::text AS project_code
FROM activity a
LEFT JOIN "user" u ON u.id = a.actor_user_id
LEFT JOIN agent ag ON ag.id = a.actor_agent_id
LEFT JOIN "user" owner ON owner.id = ag.owner_id
LEFT JOIN project p ON p.id = a.project_id
WHERE (sqlc.narg('project_id')::uuid IS NULL OR a.project_id = sqlc.narg('project_id'))
    AND (
        sqlc.narg('actor_user_id')::uuid IS NULL
        OR a.actor_user_id = sqlc.narg('actor_user_id')
        OR a.actor_agent_id IN (SELECT id FROM agent WHERE owner_id = sqlc.narg('actor_user_id'))
    )
    AND (sqlc.narg('created_from')::timestamptz IS NULL OR a.created_at >= sqlc.narg('created_from')::timestamptz)
    AND (sqlc.narg('created_to')::timestamptz IS NULL OR a.created_at < sqlc.narg('created_to')::timestamptz)
ORDER BY a.created_at DESC, a.id DESC
LIMIT sqlc.arg('row_limit') OFFSET sqlc.arg('row_offset');

-- name: CountCompanyActivity :one
SELECT count(*)::bigint
FROM activity a
WHERE (sqlc.narg('project_id')::uuid IS NULL OR a.project_id = sqlc.narg('project_id'))
    AND (
        sqlc.narg('actor_user_id')::uuid IS NULL
        OR a.actor_user_id = sqlc.narg('actor_user_id')
        OR a.actor_agent_id IN (SELECT id FROM agent WHERE owner_id = sqlc.narg('actor_user_id'))
    )
    AND (sqlc.narg('created_from')::timestamptz IS NULL OR a.created_at >= sqlc.narg('created_from')::timestamptz)
    AND (sqlc.narg('created_to')::timestamptz IS NULL OR a.created_at < sqlc.narg('created_to')::timestamptz);
