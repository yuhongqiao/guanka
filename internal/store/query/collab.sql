-- name: InsertBlocker :one
INSERT INTO blocker (project_id, summary, waiting_on, started_on, status, dependency_id)
VALUES ($1, $2, $3, $4, 'open', $5)
RETURNING *;

-- name: InsertBlockerRequirement :exec
INSERT INTO blocker_requirement (blocker_id, requirement_id)
VALUES ($1, $2);

-- name: GetBlocker :one
SELECT * FROM blocker WHERE id = $1 AND project_id = $2;

-- name: LockBlocker :one
SELECT * FROM blocker WHERE id = $1 AND project_id = $2 FOR UPDATE;

-- name: ClearBlocker :one
UPDATE blocker SET status = 'cleared' WHERE id = $1 AND status = 'open' RETURNING *;

-- name: ListOpenBlockers :many
SELECT b.*
FROM blocker b
WHERE b.project_id = $1 AND b.status = 'open'
ORDER BY b.started_on, b.created_at;

-- name: ListBlockerRequirements :many
SELECT br.blocker_id, br.requirement_id, r.code, r.name, r.version_id
FROM blocker_requirement br
JOIN requirement r ON r.id = br.requirement_id
WHERE br.blocker_id = ANY($1::uuid[]);

-- name: ListDependencyBlockers :many
SELECT id, dependency_id, summary, status
FROM blocker
WHERE dependency_id = ANY(sqlc.arg('ids')::uuid[])
ORDER BY started_on, created_at, id;

-- name: ListBlockerDependencies :many
SELECT id, name, status, agreed_on
FROM dependency
WHERE id = ANY(sqlc.arg('ids')::uuid[]);

-- name: OpenBlockersForVersion :many
SELECT DISTINCT b.id, b.summary, b.waiting_on, b.started_on, b.dependency_id
FROM blocker b
JOIN blocker_requirement br ON br.blocker_id = b.id
JOIN requirement r ON r.id = br.requirement_id
WHERE r.version_id = $1 AND b.status = 'open'
ORDER BY b.started_on, b.id;

-- name: InsertDecision :one
INSERT INTO decision (project_id, summary, reason, impact, decided_by, decided_on)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: ListDecisions :many
SELECT d.*, u.name AS decided_by_name
FROM decision d
JOIN "user" u ON u.id = d.decided_by
WHERE d.project_id = sqlc.arg('project_id')
  AND (
    sqlc.arg('query') = ''
    OR d.summary ILIKE '%' || sqlc.arg('query') || '%'
    OR d.reason ILIKE '%' || sqlc.arg('query') || '%'
    OR d.impact ILIKE '%' || sqlc.arg('query') || '%'
  )
ORDER BY d.decided_on DESC, d.created_at DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountDecisions :one
SELECT count(*)::bigint
FROM decision d
WHERE d.project_id = sqlc.arg('project_id')
  AND (
    sqlc.arg('query') = ''
    OR d.summary ILIKE '%' || sqlc.arg('query') || '%'
    OR d.reason ILIKE '%' || sqlc.arg('query') || '%'
    OR d.impact ILIKE '%' || sqlc.arg('query') || '%'
  );

-- name: InsertComment :one
INSERT INTO comment (
    project_id, requirement_id, task_id, review_id, bug_id, dependency_id,
    author_kind, author_user_id, author_agent_id, body
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10
)
RETURNING *;

-- name: ListComments :many
SELECT c.*,
    coalesce(u.name, ag.name, '')::text AS author_name,
    coalesce(owner.name, '')::text AS owner_name
FROM comment c
LEFT JOIN "user" u ON u.id = c.author_user_id
LEFT JOIN agent ag ON ag.id = c.author_agent_id
LEFT JOIN "user" owner ON owner.id = ag.owner_id
WHERE c.project_id = $1
  AND (sqlc.narg('requirement_id')::uuid IS NULL OR c.requirement_id = sqlc.narg('requirement_id'))
  AND (sqlc.narg('task_id')::uuid IS NULL OR c.task_id = sqlc.narg('task_id'))
  AND (sqlc.narg('review_id')::uuid IS NULL OR c.review_id = sqlc.narg('review_id'))
  AND (sqlc.narg('bug_id')::uuid IS NULL OR c.bug_id = sqlc.narg('bug_id'))
  AND (sqlc.narg('dependency_id')::uuid IS NULL OR c.dependency_id = sqlc.narg('dependency_id'))
ORDER BY c.created_at DESC, c.id DESC
LIMIT sqlc.arg('row_limit') OFFSET sqlc.arg('row_offset');

-- name: CountComments :one
SELECT count(*)::bigint FROM comment c
WHERE c.project_id = $1
  AND (sqlc.narg('requirement_id')::uuid IS NULL OR c.requirement_id = sqlc.narg('requirement_id'))
  AND (sqlc.narg('task_id')::uuid IS NULL OR c.task_id = sqlc.narg('task_id'))
  AND (sqlc.narg('review_id')::uuid IS NULL OR c.review_id = sqlc.narg('review_id'))
  AND (sqlc.narg('bug_id')::uuid IS NULL OR c.bug_id = sqlc.narg('bug_id'))
  AND (sqlc.narg('dependency_id')::uuid IS NULL OR c.dependency_id = sqlc.narg('dependency_id'));

-- name: ListActivityFiltered :many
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
    coalesce(owner.name, '')::text AS owner_name
FROM activity a
LEFT JOIN "user" u ON u.id = a.actor_user_id
LEFT JOIN agent ag ON ag.id = a.actor_agent_id
LEFT JOIN "user" owner ON owner.id = ag.owner_id
WHERE a.project_id = sqlc.arg('project_id')
  AND (NOT sqlc.arg('hide_credentials')::boolean OR a.object_type <> 'credential')
  AND (
    sqlc.narg('actor_user_id')::uuid IS NULL
    OR a.actor_user_id = sqlc.narg('actor_user_id')
    OR a.actor_agent_id IN (SELECT id FROM agent WHERE owner_id = sqlc.narg('actor_user_id'))
  )
  AND (sqlc.narg('actor_agent_id')::uuid IS NULL OR a.actor_agent_id = sqlc.narg('actor_agent_id'))
  AND (sqlc.narg('object_type')::text IS NULL OR a.object_type = sqlc.narg('object_type'))
  AND (sqlc.narg('object_id')::uuid IS NULL OR a.object_id = sqlc.narg('object_id'))
  AND (sqlc.narg('created_from')::timestamptz IS NULL OR a.created_at >= sqlc.narg('created_from')::timestamptz)
  AND (sqlc.narg('created_to')::timestamptz IS NULL OR a.created_at < sqlc.narg('created_to')::timestamptz)
ORDER BY a.created_at DESC, a.id DESC
LIMIT sqlc.arg('row_limit') OFFSET sqlc.arg('row_offset');

-- name: CountActivityFiltered :one
SELECT count(*)::bigint
FROM activity a
WHERE a.project_id = sqlc.arg('project_id')
  AND (NOT sqlc.arg('hide_credentials')::boolean OR a.object_type <> 'credential')
  AND (
    sqlc.narg('actor_user_id')::uuid IS NULL
    OR a.actor_user_id = sqlc.narg('actor_user_id')
    OR a.actor_agent_id IN (SELECT id FROM agent WHERE owner_id = sqlc.narg('actor_user_id'))
  )
  AND (sqlc.narg('actor_agent_id')::uuid IS NULL OR a.actor_agent_id = sqlc.narg('actor_agent_id'))
  AND (sqlc.narg('object_type')::text IS NULL OR a.object_type = sqlc.narg('object_type'))
  AND (sqlc.narg('object_id')::uuid IS NULL OR a.object_id = sqlc.narg('object_id'))
  AND (sqlc.narg('created_from')::timestamptz IS NULL OR a.created_at >= sqlc.narg('created_from')::timestamptz)
  AND (sqlc.narg('created_to')::timestamptz IS NULL OR a.created_at < sqlc.narg('created_to')::timestamptz);

-- name: InsertAgentRow :one
INSERT INTO agent (project_id, name, kind, owner_id, token_hash, enabled)
VALUES ($1, $2, $3, $4, $5, true)
RETURNING *;

-- name: GetAgentByToken :one
SELECT a.id, a.owner_id, p.code AS project_code
FROM agent a
JOIN project p ON p.id = a.project_id
JOIN member m ON m.project_id = a.project_id AND m.agent_id = a.id AND m.kind = 'agent' AND m.status = 'active'
JOIN "user" u ON u.id = a.owner_id AND u.status = 'active'
JOIN member pm ON pm.project_id = a.project_id AND pm.user_id = a.owner_id AND pm.kind = 'human' AND pm.status = 'active'
WHERE a.token_hash = $1 AND a.enabled;

-- name: TouchAgentUsed :exec
UPDATE agent SET last_used_at = $2
WHERE id = $1 AND (last_used_at IS NULL OR last_used_at <= $3);

-- name: DisableAgent :exec
UPDATE agent SET enabled = false WHERE id = $1 AND project_id = $2;

-- name: DisableAgentMember :exec
UPDATE member SET status = 'disabled'
WHERE project_id = $1 AND agent_id = $2 AND kind = 'agent';

-- name: ListAgents :many
SELECT a.id, a.name, a.kind, a.owner_id, a.enabled, a.last_used_at, a.created_at,
       u.name AS owner_name, m.role, m.id AS member_id, m.status AS member_status,
       (a.account_grantor_id IS NOT NULL)::boolean AS create_users, (a.add_grantor_id IS NOT NULL)::boolean AS can_add_members,
       (a.role_grantor_id IS NOT NULL)::boolean AS can_edit_roles, (a.remove_grantor_id IS NOT NULL)::boolean AS can_remove_members,
       (a.cancel_grantor_id IS NOT NULL)::boolean AS can_cancel_tasks,
       (a.close_grantor_id IS NOT NULL)::boolean AS can_close_bugs,
       (a.import_bug_grantor_id IS NOT NULL)::boolean AS can_import_bugs,
       (a.edit_project_grantor_id IS NOT NULL)::boolean AS can_edit_project,
       (a.manage_versions_grantor_id IS NOT NULL)::boolean AS can_manage_versions,
       (a.manage_sprints_grantor_id IS NOT NULL)::boolean AS can_manage_sprints,
       (a.edit_environments_grantor_id IS NOT NULL)::boolean AS can_edit_environments,
       (a.add_decisions_grantor_id IS NOT NULL)::boolean AS can_add_decisions,
       (a.create_baselines_grantor_id IS NOT NULL)::boolean AS can_create_baselines,
       (a.manage_milestones_grantor_id IS NOT NULL)::boolean AS can_manage_milestones,
       (a.withdraw_reviews_grantor_id IS NOT NULL)::boolean AS can_withdraw_reviews,
       (a.delete_bugs_grantor_id IS NOT NULL)::boolean AS can_delete_bugs,
       (a.close_requirements_grantor_id IS NOT NULL)::boolean AS can_close_requirements,
       (a.delete_requirements_grantor_id IS NOT NULL)::boolean AS can_delete_requirements,
       (a.delete_bug_modules_grantor_id IS NOT NULL)::boolean AS can_delete_bug_modules,
       (a.delete_attachments_grantor_id IS NOT NULL)::boolean AS can_delete_attachments,
       (a.delete_plan_lines_grantor_id IS NOT NULL)::boolean AS can_delete_plan_lines,
       (a.delete_milestones_grantor_id IS NOT NULL)::boolean AS can_delete_milestones,
       (a.edit_departments_grantor_id IS NOT NULL)::boolean AS can_edit_departments,
       (a.delete_departments_grantor_id IS NOT NULL)::boolean AS can_delete_departments,
       (a.disable_users_grantor_id IS NOT NULL)::boolean AS can_disable_users,
       (a.edit_users_grantor_id IS NOT NULL)::boolean AS can_edit_users
FROM agent a
JOIN "user" u ON u.id = a.owner_id
LEFT JOIN member m ON m.agent_id = a.id AND m.project_id = a.project_id
WHERE a.project_id = $1
ORDER BY a.created_at, a.id;

-- name: GetAgentInProject :one
SELECT * FROM agent WHERE id = $1 AND project_id = $2;
