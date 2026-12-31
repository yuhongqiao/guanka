-- name: GetUserByLogin :one
SELECT * FROM "user"
WHERE (username <> '' AND username = sqlc.arg(login)::text)
   OR (email <> '' AND lower(email) = sqlc.arg(login)::text);

-- name: InsertSession :one
INSERT INTO session (token_hash, user_id, expires_at, last_seen_at)
VALUES ($1, $2, $3, $4)
RETURNING id;

-- name: GetSessionByToken :one
SELECT
    s.id AS session_id,
    s.expires_at,
    s.last_seen_at,
    u.id AS user_id,
    u.email, u.username,
    u.name,
    u.password_hash,
    u.is_admin,
    u.status AS user_status,
    u.global_role,
    u.job_title,
    u.phone,
    u.department_id,
    u.email_notify,
    u.must_change_password,
    u.locked_until,
    u.last_login_at
FROM session s
JOIN "user" u ON u.id = s.user_id
WHERE s.token_hash = $1;

-- name: TouchSession :execrows
UPDATE session
SET last_seen_at = $2, expires_at = $3
WHERE id = $1 AND last_seen_at <= $4;

-- name: DeleteSessionByToken :exec
DELETE FROM session WHERE token_hash = $1;

-- name: DeleteUserSessions :exec
DELETE FROM session WHERE user_id = $1;

-- name: ListUserProjectIDs :many
SELECT project_id FROM member WHERE user_id = $1 AND kind = 'human';

-- name: ProtectedAccount :one
SELECT EXISTS (
    SELECT 1 FROM phase_approver WHERE user_id = $1
    UNION ALL SELECT 1 FROM agent WHERE owner_id = $1 AND enabled
    UNION ALL SELECT 1 FROM project WHERE owner_id = $1
    UNION ALL SELECT 1 FROM department WHERE leader_id = $1
) AS protected;

-- name: LockUser :one
SELECT * FROM "user" WHERE id = $1 FOR UPDATE;

-- name: GetUser :one
SELECT * FROM "user" WHERE id = $1;

-- name: ListUsers :many
SELECT * FROM "user" ORDER BY created_at, id LIMIT $1 OFFSET $2;

-- name: CountUserRows :one
SELECT count(*)::bigint FROM "user";

-- name: SetUserStatus :exec
UPDATE "user" SET status = $2 WHERE id = $1;

-- name: SetUserPassword :exec
UPDATE "user" SET password_hash = $2, must_change_password = $3, initial_project_id = NULL WHERE id = $1;

-- name: DeleteOtherSessions :exec
DELETE FROM session WHERE user_id = $1 AND token_hash <> $2;

-- name: SetLoginFailure :exec
UPDATE "user"
SET failed_logins = $2, failed_window_at = $3, locked_until = $4
WHERE id = $1;

-- name: SetLastLogin :exec
UPDATE "user"
SET last_login_at = $2, failed_logins = 0, failed_window_at = NULL, locked_until = NULL
WHERE id = $1;

-- name: CountActiveAdmins :one
SELECT count(*)::bigint FROM "user" WHERE global_role = 'admin' AND status = 'active';

-- name: SetUserGlobalRole :exec
UPDATE "user" SET global_role = $2 WHERE id = $1;

-- name: UpdateUserProfile :exec
UPDATE "user"
SET name = $2, job_title = $3, phone = $4, department_id = $5, email_notify = $6
WHERE id = $1;

-- name: SetUserAdmin :exec
UPDATE "user" SET is_admin = $2 WHERE id = $1;
