-- name: SaveAgentGrants :exec
UPDATE agent SET account_grantor_id = $3, add_grantor_id = $4,
    role_grantor_id = $5, remove_grantor_id = $6,
    cancel_grantor_id = $7, close_grantor_id = $8, import_bug_grantor_id = $9,
    edit_project_grantor_id = $10,
    manage_versions_grantor_id = $11,
    manage_sprints_grantor_id = $12,
    edit_environments_grantor_id = $13,
    add_decisions_grantor_id = $14,
    create_baselines_grantor_id = $15,
    manage_milestones_grantor_id = $16,
    withdraw_reviews_grantor_id = $17,
    delete_bugs_grantor_id = $18,
    delete_bug_modules_grantor_id = $19,
    delete_attachments_grantor_id = $20,
    delete_plan_lines_grantor_id = $21,
    delete_milestones_grantor_id = $22,
    edit_departments_grantor_id = $23,
    delete_departments_grantor_id = $24,
    disable_users_grantor_id = $25, edit_users_grantor_id = $26,
    close_requirements_grantor_id = $27, delete_requirements_grantor_id = $28
WHERE id = $1 AND project_id = $2;

-- name: SaveMemberPreview :one
INSERT INTO member_import_preview (project_id, caller_id, caller_kind, mode, plan, expires_at)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (project_id, caller_kind, caller_id) DO UPDATE SET
    id = excluded.id, mode = excluded.mode, plan = excluded.plan, expires_at = excluded.expires_at
RETURNING id;

-- name: ClearMemberPreview :exec
UPDATE member_import_preview SET plan = '[]' WHERE id = $1 AND project_id = $2;

-- name: ReadMemberPreview :one
SELECT plan FROM member_import_preview
WHERE id = $1 AND project_id = $2 AND caller_id = $3 AND caller_kind = $4
    AND mode = $5 AND expires_at > sqlc.arg(as_of)::timestamptz AND plan <> '[]'
FOR UPDATE;

-- name: LookupIntakeUsers :many
SELECT u.id, u.name, u.username, u.email, u.status, coalesce(m.role, '')::text AS role,
       coalesce(m.status, '')::text AS member_status
FROM "user" u LEFT JOIN member m ON m.project_id = $1 AND m.user_id = u.id
WHERE (u.email <> '' AND lower(u.email) = ANY(sqlc.arg(logins)::text[]))
   OR (u.username <> '' AND u.username = ANY(sqlc.arg(logins)::text[]))
ORDER BY u.id FOR SHARE OF u;

-- name: InsertIntakeUser :one
INSERT INTO "user" (email, name, password_hash, is_admin, global_role, department_id, must_change_password, initial_project_id, username, email_notify)
VALUES ($1, $2, $3, false, 'user', $4, true, $5, $6, $1 <> '') RETURNING id;

-- name: ListInitialUsers :many
SELECT id, name, username, email FROM "user"
WHERE initial_project_id = $1 AND status = 'active' AND global_role = 'user' AND must_change_password
ORDER BY created_at, id LIMIT 50;

-- name: IssueInitialPassword :one
UPDATE "user" SET password_hash = $3, initial_project_id = NULL
WHERE id = $1 AND initial_project_id = $2 AND status = 'active' AND global_role = 'user' AND must_change_password
RETURNING username, email;

-- name: RequestMemberChange :one
INSERT INTO member_change_request (project_id, agent_id, member_id, member_version, role, disable)
VALUES ($1, $2, $3, $4, $5, $6) RETURNING id;

-- name: ListMemberRequests :many
SELECT r.id, a.name AS agent, u.name, u.username, u.email, m.role AS current_role, r.role, r.disable,
       (r.member_version <> m.updated_at)::boolean AS stale
FROM member_change_request r JOIN agent a ON a.id = r.agent_id AND a.project_id = r.project_id
JOIN member m ON m.id = r.member_id AND m.project_id = r.project_id
JOIN "user" u ON u.id = m.user_id
WHERE r.project_id = $1 AND r.status = 'pending' ORDER BY r.created_at;

-- name: DecideMemberRequest :one
UPDATE member_change_request SET status = $3
WHERE id = $1 AND project_id = $2 AND status = 'pending' RETURNING *;
