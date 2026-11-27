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
    u.email,
    u.name,
    u.password_hash,
    u.is_admin,
    u.status AS user_status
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

-- name: GetUser :one
SELECT * FROM "user" WHERE id = $1;

-- name: ListUsers :many
SELECT * FROM "user" ORDER BY created_at, id LIMIT $1 OFFSET $2;

-- name: CountUserRows :one
SELECT count(*)::bigint FROM "user";

-- name: SetUserStatus :exec
UPDATE "user" SET status = $2 WHERE id = $1;

-- name: SetUserPassword :exec
UPDATE "user" SET password_hash = $2 WHERE id = $1;

-- name: SetUserAdmin :exec
UPDATE "user" SET is_admin = $2 WHERE id = $1;
