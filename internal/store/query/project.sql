-- name: GetProjectByCode :one
SELECT * FROM project WHERE code = $1;

-- name: LockProject :one
SELECT * FROM project WHERE id = $1 FOR UPDATE;

-- name: UpdateProjectName :one
UPDATE project SET name = $2 WHERE id = $1 RETURNING *;

-- name: InsertProjectFull :one
INSERT INTO project (
    code, name, owner_id, summary, department_id, starts_on, ends_on, template, onboarding
)
VALUES (
    sqlc.arg('code'), sqlc.arg('name'), sqlc.arg('owner_id'), sqlc.arg('summary'),
    sqlc.narg('department_id'), sqlc.narg('starts_on'), sqlc.narg('ends_on'),
    sqlc.arg('template'), sqlc.arg('onboarding')
)
RETURNING id;

-- name: UpdateProjectProfile :one
UPDATE project SET
    name = sqlc.arg('name'),
    summary = sqlc.arg('summary'),
    status = sqlc.arg('status'),
    department_id = sqlc.narg('department_id'),
    starts_on = sqlc.narg('starts_on'),
    ends_on = sqlc.narg('ends_on'),
    owner_id = sqlc.arg('owner_id')
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: ListProjectsByIDs :many
SELECT
    p.id,
    p.code,
    p.name,
    p.owner_id,
    p.status,
    p.department_id,
    p.summary,
    p.starts_on,
    p.ends_on,
    p.template,
    p.onboarding,
    u.name AS owner_name,
    coalesce(d.name, '')::text AS department_name
FROM project p
JOIN "user" u ON u.id = p.owner_id
LEFT JOIN department d ON d.id = p.department_id
WHERE p.id = ANY(sqlc.arg('ids')::uuid[]);

-- name: ListProjectsForUser :many
SELECT p.id, p.code, p.name, p.owner_id, p.requirement_seq, p.created_at, p.updated_at, m.role
FROM project p
JOIN member m ON m.project_id = p.id
WHERE m.kind = 'human' AND m.user_id = $1 AND m.status = 'active'
ORDER BY p.created_at DESC, p.id DESC;

-- name: ListAllProjects :many
SELECT p.id, p.code, p.name, p.owner_id, p.requirement_seq, p.created_at, p.updated_at,
       coalesce(m.role, '')::text AS role
FROM project p
LEFT JOIN member m ON m.project_id = p.id
    AND m.kind = 'human' AND m.user_id = $1 AND m.status = 'active'
ORDER BY p.created_at DESC, p.id DESC;

-- name: NextRequirementNumber :one
UPDATE project
SET requirement_seq = requirement_seq + 1
WHERE id = $1
RETURNING requirement_seq;

-- name: InsertMember :one
INSERT INTO member (project_id, kind, user_id, agent_id, role, status)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: GetActiveHumanMember :one
SELECT m.id, m.project_id, m.kind, m.user_id, m.agent_id, m.role, m.status, m.created_at, m.updated_at
FROM member m
JOIN "user" u ON u.id = m.user_id
WHERE m.project_id = $1 AND m.user_id = $2 AND m.kind = 'human'
  AND m.status = 'active' AND u.status = 'active';

-- name: GetActiveAgentMember :one
SELECT m.id, m.project_id, m.kind, m.user_id, m.agent_id, m.role, m.status, m.created_at, m.updated_at
FROM member m
JOIN agent a ON a.id = m.agent_id AND a.project_id = m.project_id
JOIN "user" u ON u.id = a.owner_id
JOIN member owner_m ON owner_m.project_id = m.project_id
  AND owner_m.user_id = a.owner_id AND owner_m.kind = 'human' AND owner_m.status = 'active'
WHERE m.project_id = $1 AND m.agent_id = $2 AND m.kind = 'agent'
  AND m.status = 'active' AND a.enabled AND u.status = 'active';

-- name: ListProjectMembers :many
SELECT
    m.id,
    m.project_id,
    m.kind,
    m.user_id,
    m.agent_id,
    m.role,
    m.status,
    m.created_at,
    m.updated_at,
    coalesce(u.name, ag.name, '')::text AS display_name,
    coalesce(u.email, '')::text AS email,
    coalesce(owner.name, '')::text AS owner_name,
    coalesce(u.status, '')::text AS user_status,
    coalesce(ag.enabled, false) AS agent_enabled,
    coalesce(ag.kind, '')::text AS agent_kind,
    ag.last_used_at
FROM member m
LEFT JOIN "user" u ON u.id = m.user_id
LEFT JOIN agent ag ON ag.id = m.agent_id
LEFT JOIN "user" owner ON owner.id = ag.owner_id
WHERE m.project_id = $1
ORDER BY m.created_at, m.id;

-- name: LockMember :one
SELECT * FROM member WHERE id = $1 AND project_id = $2 FOR UPDATE;

-- name: UpdateMember :one
UPDATE member SET role = $3, status = $4 WHERE id = $1 AND project_id = $2 RETURNING *;

-- name: CountActiveHumanManagers :one
SELECT count(*)::bigint
FROM member m
JOIN "user" u ON u.id = m.user_id
WHERE m.project_id = $1
  AND m.kind = 'human'
  AND m.role = 'manager'
  AND m.status = 'active'
  AND u.status = 'active';

-- name: InsertPhaseConfig :one
INSERT INTO phase_config (project_id, phase, pass_rule)
VALUES ($1, $2, $3)
RETURNING *;

-- name: InsertPhaseCriterion :exec
INSERT INTO phase_criterion (phase_config_id, position, text)
VALUES ($1, $2, $3);

-- name: InsertPhaseApprover :exec
INSERT INTO phase_approver (phase_config_id, user_id)
VALUES ($1, $2);

-- name: ListPhaseConfigs :many
SELECT * FROM phase_config WHERE project_id = $1;

-- name: ListPhaseCriteria :many
SELECT c.id, c.phase_config_id, c.position, c.text, p.phase
FROM phase_criterion c
JOIN phase_config p ON p.id = c.phase_config_id
WHERE p.project_id = $1
ORDER BY c.position;

-- name: ListPhaseApproverRows :many
SELECT a.phase_config_id, a.user_id, u.name, u.email, p.phase,
    m.id AS member_id, m.role
FROM phase_approver a
JOIN phase_config p ON p.id = a.phase_config_id
JOIN "user" u ON u.id = a.user_id
JOIN member m ON m.project_id = p.project_id AND m.user_id = a.user_id AND m.kind = 'human'
WHERE p.project_id = $1
ORDER BY u.name, a.user_id;

-- name: LockPhaseConfig :one
SELECT * FROM phase_config WHERE project_id = $1 AND phase = $2 FOR UPDATE;

-- name: SetPassRule :exec
UPDATE phase_config SET pass_rule = $2 WHERE id = $1;

-- name: DeletePhaseApprovers :exec
DELETE FROM phase_approver WHERE phase_config_id = $1;

-- name: DeletePhaseCriteria :exec
DELETE FROM phase_criterion WHERE phase_config_id = $1;

-- name: GetHumanMemberAnyStatus :one
SELECT m.*
FROM member m
WHERE m.project_id = $1 AND m.user_id = $2 AND m.kind = 'human';
