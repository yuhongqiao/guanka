-- name: InsertDependency :one
INSERT INTO dependency (
    project_id, name, party, contact, kind, status, owner_id, needed, progress, verify_note, skip_reason, agreed_on
) VALUES (
    sqlc.arg('project_id'), sqlc.arg('name'), sqlc.arg('party'), sqlc.arg('contact'), sqlc.arg('kind'),
    sqlc.arg('status'), sqlc.narg('owner_id'), sqlc.arg('needed'), sqlc.arg('progress'),
    sqlc.arg('verify_note'), sqlc.arg('skip_reason'), sqlc.narg('agreed_on')
)
RETURNING *;

-- name: GetDependency :one
SELECT d.id, d.project_id, d.name, d.party, d.contact, d.kind, d.status,
    d.owner_id, d.needed, d.progress, d.verify_note, d.skip_reason, d.agreed_on,
    d.version, d.created_at, d.updated_at,
    coalesce(u.name, '')::text AS owner_name
FROM dependency d
LEFT JOIN "user" u ON u.id = d.owner_id
WHERE d.id = sqlc.arg('id') AND d.project_id = sqlc.arg('project_id');

-- name: LockDependency :one
SELECT * FROM dependency
WHERE id = sqlc.arg('id') AND project_id = sqlc.arg('project_id')
FOR UPDATE;

-- name: UpdateDependency :one
UPDATE dependency SET
    name = sqlc.arg('name'),
    party = sqlc.arg('party'),
    contact = sqlc.arg('contact'),
    kind = sqlc.arg('kind'),
    status = sqlc.arg('status'),
    owner_id = sqlc.narg('owner_id'),
    needed = sqlc.arg('needed'),
    progress = sqlc.arg('progress'),
    verify_note = sqlc.arg('verify_note'),
    skip_reason = sqlc.arg('skip_reason'),
    agreed_on = sqlc.narg('agreed_on'),
    version = version + 1
WHERE id = sqlc.arg('id')
  AND project_id = sqlc.arg('project_id')
  AND version = sqlc.arg('version')
RETURNING *;

-- name: ListDependencies :many
SELECT d.id, d.project_id, d.name, d.party, d.contact, d.kind, d.status,
    d.owner_id, d.needed, d.progress, d.verify_note, d.skip_reason, d.agreed_on,
    d.version, d.created_at, d.updated_at,
    coalesce(u.name, '')::text AS owner_name
FROM dependency d
LEFT JOIN "user" u ON u.id = d.owner_id
WHERE d.project_id = sqlc.arg('project_id')
  AND (sqlc.narg('kind')::text IS NULL OR d.kind = sqlc.narg('kind'))
  AND (sqlc.narg('status')::text IS NULL OR d.status = sqlc.narg('status'))
  AND (sqlc.narg('owner_id')::uuid IS NULL OR d.owner_id = sqlc.narg('owner_id'))
  AND (sqlc.arg('open_only')::boolean = false OR d.status NOT IN ('done', 'wont'))
ORDER BY d.updated_at DESC, d.id DESC;

-- name: ListDependencyRequirements :many
SELECT dr.dependency_id, r.code, r.name
FROM dependency_requirement dr
JOIN requirement r ON r.id = dr.requirement_id
WHERE dr.dependency_id = ANY(sqlc.arg('ids')::uuid[])
ORDER BY r.code;

-- name: DeleteDependencyRequirements :exec
DELETE FROM dependency_requirement WHERE dependency_id = sqlc.arg('dependency_id');

-- name: InsertDependencyRequirement :exec
INSERT INTO dependency_requirement (dependency_id, requirement_id, project_id)
VALUES (sqlc.arg('dependency_id'), sqlc.arg('requirement_id'), sqlc.arg('project_id'));

-- name: ListRequirementDependencies :many
SELECT d.id, d.name, d.party, d.kind, d.status, d.needed, d.agreed_on
FROM dependency d
JOIN dependency_requirement dr ON dr.dependency_id = d.id
WHERE dr.requirement_id = sqlc.arg('requirement_id')
ORDER BY d.name, d.id;

-- name: ListBoardDependencies :many
SELECT d.id, d.name, d.party, d.kind, d.status, d.needed, d.agreed_on
FROM dependency d
WHERE d.project_id = sqlc.arg('project_id')
  AND d.status NOT IN ('done', 'wont')
  AND (
    NOT EXISTS (
      SELECT 1 FROM dependency_requirement dr WHERE dr.dependency_id = d.id
    )
    OR EXISTS (
      SELECT 1
      FROM dependency_requirement dr
      JOIN requirement r ON r.id = dr.requirement_id
      WHERE dr.dependency_id = d.id AND r.version_id = sqlc.arg('version_id')
    )
  )
ORDER BY d.updated_at DESC, d.id;

-- name: ListDependencyCredentials :many
SELECT c.id, c.name, c.kind, c.purpose, c.allow_ai,
    EXISTS (
        SELECT 1 FROM credential_grant g
        WHERE g.credential_id = c.id AND g.user_id = sqlc.narg('user_id')
    ) AS granted
FROM credential c
WHERE c.project_id = sqlc.arg('project_id') AND c.dependency_id = sqlc.arg('dependency_id')
ORDER BY c.name, c.id;

-- name: DependencyIDInProject :one
SELECT id FROM dependency WHERE id = sqlc.arg('id') AND project_id = sqlc.arg('project_id');
