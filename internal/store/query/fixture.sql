-- Fixture inserts used by store and app tests. Production writes go through
-- the queries each feature adds; these stay small on purpose.

-- name: InsertUser :one
INSERT INTO "user" (email, name, password_hash, is_admin)
VALUES ($1, $2, $3, $4)
RETURNING id;

-- name: CountUsers :one
SELECT count(*)::bigint FROM "user";

-- name: GetUserByEmail :one
SELECT * FROM "user" WHERE email <> '' AND lower(email) = lower($1);

-- name: InsertProject :one
INSERT INTO project (code, name, owner_id)
VALUES ($1, $2, $3)
RETURNING id;

-- name: InsertAgent :one
INSERT INTO agent (project_id, name, kind, owner_id, token_hash)
VALUES ($1, $2, $3, $4, $5)
RETURNING id;
