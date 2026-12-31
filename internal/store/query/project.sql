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

-- name: ListActiveAgentMembers :many
WITH managers AS (
    SELECT pm.user_id FROM member pm JOIN "user" pu ON pu.id = pm.user_id
    WHERE pm.project_id = sqlc.arg(project_id) AND pm.status = 'active' AND pm.role = 'manager' AND pu.status = 'active'
), admins AS NOT MATERIALIZED (
    SELECT id FROM "user" WHERE status = 'active' AND global_role = 'admin'
)
SELECT sqlc.embed(m), a.owner_id,
    EXISTS (SELECT 1 FROM admins WHERE id = a.account_grantor_id) AS create_users,
    EXISTS (SELECT 1 FROM managers WHERE user_id = a.add_grantor_id) AS can_add_members,
    EXISTS (SELECT 1 FROM managers WHERE user_id = a.role_grantor_id) AS can_edit_roles,
    EXISTS (SELECT 1 FROM managers WHERE user_id = a.remove_grantor_id) AS can_remove_members,
    EXISTS (SELECT 1 FROM managers WHERE user_id = a.cancel_grantor_id) AS can_cancel_tasks,
    EXISTS (SELECT 1 FROM managers WHERE user_id = a.close_grantor_id) AS can_close_bugs,
    EXISTS (SELECT 1 FROM managers WHERE user_id = a.import_bug_grantor_id) AS can_import_bugs,
    EXISTS (SELECT 1 FROM managers WHERE user_id = a.edit_project_grantor_id) AS can_edit_project,
    EXISTS (SELECT 1 FROM managers WHERE user_id = a.manage_versions_grantor_id) AS can_manage_versions,
    EXISTS (SELECT 1 FROM managers WHERE user_id = a.manage_sprints_grantor_id) AS can_manage_sprints,
    EXISTS (SELECT 1 FROM managers WHERE user_id = a.edit_environments_grantor_id) AS can_edit_environments,
    EXISTS (SELECT 1 FROM managers WHERE user_id = a.add_decisions_grantor_id) AS can_add_decisions,
    EXISTS (SELECT 1 FROM managers WHERE user_id = a.create_baselines_grantor_id) AS can_create_baselines,
    EXISTS (SELECT 1 FROM managers WHERE user_id = a.manage_milestones_grantor_id) AS can_manage_milestones,
    EXISTS (SELECT 1 FROM managers WHERE user_id = a.withdraw_reviews_grantor_id) AS can_withdraw_reviews,
    EXISTS (SELECT 1 FROM managers WHERE user_id = a.delete_bugs_grantor_id) AS can_delete_bugs,
    EXISTS (SELECT 1 FROM managers WHERE user_id = a.close_requirements_grantor_id) AS can_close_requirements,
    EXISTS (SELECT 1 FROM managers WHERE user_id = a.delete_requirements_grantor_id) AS can_delete_requirements,
    EXISTS (SELECT 1 FROM managers WHERE user_id = a.delete_bug_modules_grantor_id) AS can_delete_bug_modules,
    EXISTS (SELECT 1 FROM managers WHERE user_id = a.delete_attachments_grantor_id) AS can_delete_attachments,
    EXISTS (SELECT 1 FROM managers WHERE user_id = a.delete_plan_lines_grantor_id) AS can_delete_plan_lines,
    EXISTS (SELECT 1 FROM managers WHERE user_id = a.delete_milestones_grantor_id) AS can_delete_milestones,
    EXISTS (SELECT 1 FROM admins WHERE id = a.edit_departments_grantor_id) AS can_edit_departments,
    EXISTS (SELECT 1 FROM admins WHERE id = a.delete_departments_grantor_id) AS can_delete_departments,
    EXISTS (SELECT 1 FROM admins WHERE id = a.disable_users_grantor_id) AS can_disable_users,
    EXISTS (SELECT 1 FROM admins WHERE id = a.edit_users_grantor_id) AS can_edit_users
FROM member m
JOIN agent a ON a.id = m.agent_id AND a.project_id = m.project_id
JOIN "user" u ON u.id = a.owner_id
JOIN member owner_m ON owner_m.project_id = m.project_id
  AND owner_m.user_id = a.owner_id AND owner_m.kind = 'human' AND owner_m.status = 'active'
WHERE m.project_id = sqlc.arg(project_id) AND m.kind = 'agent'
  AND (sqlc.narg(agent_id)::uuid IS NULL OR m.agent_id = sqlc.narg(agent_id))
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
    coalesce(u.email, '')::text AS email, coalesce(u.username, '')::text AS username,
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
SELECT a.phase_config_id, a.user_id, u.name, u.email, u.username, p.phase,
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
