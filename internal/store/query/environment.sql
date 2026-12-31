-- name: ListEnvironments :many
SELECT e.id, e.project_id, e.name, e.purpose, e.url, e.note,
    e.deployed_version_id, e.deployed_commit, e.owner_id, e.version, e.created_at, e.updated_at,
    coalesce(u.name, '')::text AS owner_name,
    coalesce(v.code, '')::text AS deployed_version_code
FROM environment e
LEFT JOIN "user" u ON u.id = e.owner_id
LEFT JOIN version v ON v.id = e.deployed_version_id
WHERE e.project_id = sqlc.arg('project_id')
ORDER BY e.name, e.id;

-- name: ListLatestDeployments :many
SELECT DISTINCT ON (environment_id)
    environment_id, deployed_at, result
FROM deployment
WHERE project_id = sqlc.arg('project_id') AND NOT bug_only
ORDER BY environment_id, deployed_at DESC, id DESC;

-- name: GetEnvironment :one
SELECT e.id, e.project_id, e.name, e.purpose, e.url, e.note,
    e.deployed_version_id, e.deployed_commit, e.owner_id, e.version, e.created_at, e.updated_at,
    coalesce(u.name, '')::text AS owner_name,
    coalesce(v.code, '')::text AS deployed_version_code
FROM environment e
LEFT JOIN "user" u ON u.id = e.owner_id
LEFT JOIN version v ON v.id = e.deployed_version_id
WHERE e.id = sqlc.arg('id') AND e.project_id = sqlc.arg('project_id');

-- name: LockEnvironment :one
SELECT * FROM environment
WHERE id = sqlc.arg('id') AND project_id = sqlc.arg('project_id')
FOR UPDATE;

-- name: InsertEnvironment :one
INSERT INTO environment (project_id, name, purpose, url, note, owner_id)
VALUES (
    sqlc.arg('project_id'), sqlc.arg('name'), sqlc.arg('purpose'), sqlc.arg('url'), sqlc.arg('note'), sqlc.narg('owner_id')
)
RETURNING *;

-- name: UpdateEnvironment :one
UPDATE environment SET
    name = sqlc.arg('name'),
    purpose = sqlc.arg('purpose'),
    url = sqlc.arg('url'),
    note = sqlc.arg('note'),
    owner_id = sqlc.narg('owner_id'),
    version = version + 1
WHERE id = sqlc.arg('id')
  AND project_id = sqlc.arg('project_id')
  AND version = sqlc.arg('version')
RETURNING *;

-- name: SetEnvironmentDeployment :exec
UPDATE environment SET
    deployed_version_id = sqlc.narg('deployed_version_id'),
    deployed_commit = sqlc.arg('deployed_commit')
WHERE id = sqlc.arg('id') AND project_id = sqlc.arg('project_id');

-- name: InsertDeployment :one
INSERT INTO deployment (
    project_id, environment_id, version_id, commit_ref, deployed_at, bug_only,
    actor_kind, actor_user_id, actor_agent_id, result, note
) VALUES (
    sqlc.arg('project_id'), sqlc.arg('environment_id'), sqlc.narg('version_id'), sqlc.arg('commit_ref'), sqlc.arg('deployed_at'), sqlc.arg(bug_only),
    sqlc.arg('actor_kind'), sqlc.narg('actor_user_id'), sqlc.narg('actor_agent_id'), sqlc.arg('result'), sqlc.arg('note')
)
RETURNING *;

-- name: InsertDeploymentRequirement :exec
INSERT INTO deployment_requirement (deployment_id, requirement_id, project_id)
VALUES (sqlc.arg('deployment_id'), sqlc.arg('requirement_id'), sqlc.arg('project_id'));

-- name: ListDeployments :many
SELECT d.id, d.project_id, d.environment_id, d.version_id, d.commit_ref, d.deployed_at,
    d.actor_kind, d.result, d.note,
    e.name AS environment_name,
    e.purpose AS environment_purpose,
    coalesce(v.code, '')::text AS version_code,
    coalesce(u.name, ag.name, '')::text AS actor_name,
    coalesce(owner.name, '')::text AS actor_owner
FROM deployment d
JOIN environment e ON e.id = d.environment_id
LEFT JOIN version v ON v.id = d.version_id
LEFT JOIN "user" u ON u.id = d.actor_user_id
LEFT JOIN agent ag ON ag.id = d.actor_agent_id
LEFT JOIN "user" owner ON owner.id = ag.owner_id
WHERE d.project_id = sqlc.arg('project_id')
  AND (NOT d.bug_only OR sqlc.arg(include_bug_only)::boolean)
  AND (sqlc.narg(bug_id)::uuid IS NULL OR EXISTS (
      SELECT 1 FROM deployment_bug db WHERE db.deployment_id = d.id AND db.bug_id = sqlc.narg(bug_id)))
  AND (sqlc.narg('environment_id')::uuid IS NULL OR d.environment_id = sqlc.narg('environment_id'))
  AND (sqlc.narg('version_id')::uuid IS NULL OR d.version_id = sqlc.narg('version_id'))
  AND (sqlc.narg('purpose')::text IS NULL OR e.purpose = sqlc.narg('purpose'))
ORDER BY d.deployed_at DESC, d.created_at DESC, d.id DESC;

-- name: LinkDeploymentBugs :exec
WITH changed AS (
    UPDATE bug SET version = version + 1
    WHERE bug.project_id = sqlc.arg(project_id) AND bug.id = ANY(sqlc.arg(ids)::uuid[])
    RETURNING bug.id, bug.project_id, bug.activations
)
INSERT INTO deployment_bug (deployment_id, bug_id, project_id, activations)
SELECT sqlc.arg(deployment_id)::uuid, changed.id, changed.project_id, changed.activations FROM changed;

-- name: ListDeploymentBugs :many
SELECT db.deployment_id, b.code
FROM deployment_bug db JOIN bug b ON b.id = db.bug_id
WHERE db.deployment_id = ANY(sqlc.arg(ids)::uuid[]) AND b.deleted_at IS NULL
ORDER BY b.number;

-- name: BugReleaseEnvironments :many
SELECT r.bug_id, e.id, e.name, e.purpose, r.deployed_at
FROM live_bug_release r JOIN environment e ON e.id = r.environment_id
WHERE r.bug_id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY r.deployed_at DESC, e.name;

-- name: ListDeploymentRequirements :many
SELECT dr.deployment_id, r.code, r.name
FROM deployment_requirement dr
JOIN requirement r ON r.id = dr.requirement_id
WHERE dr.deployment_id = ANY(sqlc.arg('ids')::uuid[])
ORDER BY r.code;

-- name: ListVersionPhaseStatuses :many
SELECT r.id, r.code, r.name, rp.status
FROM requirement r
JOIN requirement_phase rp ON rp.requirement_id = r.id AND rp.phase = sqlc.arg('phase')
WHERE r.project_id = sqlc.arg('project_id')
  AND r.deleted_at IS NULL AND r.closed_at IS NULL AND r.version_id = sqlc.arg('version_id');

-- name: ListLiveRequirementDeployments :many
SELECT DISTINCT ON (e.id)
    e.name AS environment_name,
    d.deployed_at,
    d.commit_ref
FROM deployment d
JOIN environment e ON e.id = d.environment_id AND e.project_id = d.project_id
JOIN deployment_requirement dr ON dr.deployment_id = d.id
WHERE dr.requirement_id = sqlc.arg('requirement_id')
  AND d.result = 'success'
  AND e.deployed_commit <> ''
  AND d.commit_ref = e.deployed_commit
ORDER BY e.id, d.deployed_at DESC, d.id DESC;

-- name: ListCredentials :many
SELECT c.id, c.project_id, c.environment_id, c.dependency_id, c.name, c.kind, c.purpose, c.allow_ai,
    c.file_name, c.version, c.updated_at,
    (octet_length(c.secret) > 0) AS has_secret
FROM credential c
WHERE c.project_id = sqlc.arg('project_id')
  AND (sqlc.narg('environment_id')::uuid IS NULL OR c.environment_id = sqlc.narg('environment_id'))
  AND (sqlc.narg('dependency_id')::uuid IS NULL OR c.dependency_id = sqlc.narg('dependency_id'))
ORDER BY c.name, c.id;

-- name: GetCredential :one
SELECT * FROM credential
WHERE id = sqlc.arg('id') AND project_id = sqlc.arg('project_id');

-- name: LockCredential :one
SELECT * FROM credential
WHERE id = sqlc.arg('id') AND project_id = sqlc.arg('project_id')
FOR UPDATE;

-- name: InsertCredential :one
INSERT INTO credential (
    project_id, environment_id, dependency_id, name, kind, purpose, allow_ai, secret, file_name, file_hash
) VALUES (
    sqlc.arg('project_id'), sqlc.narg('environment_id'), sqlc.narg('dependency_id'),
    sqlc.arg('name'), sqlc.arg('kind'), sqlc.arg('purpose'), sqlc.arg('allow_ai'),
    sqlc.arg('secret'), sqlc.arg('file_name'), sqlc.arg('file_hash')
)
RETURNING id, project_id, environment_id, dependency_id, name, kind, purpose, allow_ai, file_name, version, updated_at,
    (octet_length(secret) > 0) AS has_secret;

-- name: UpdateCredential :one
UPDATE credential SET
    name = sqlc.arg('name'),
    kind = sqlc.arg('kind'),
    purpose = sqlc.arg('purpose'),
    allow_ai = sqlc.arg('allow_ai'),
    secret = sqlc.arg('secret'),
    file_name = sqlc.arg('file_name'),
    file_hash = sqlc.arg('file_hash'),
    version = version + 1
WHERE id = sqlc.arg('id')
  AND project_id = sqlc.arg('project_id')
  AND version = sqlc.arg('version')
RETURNING id, project_id, environment_id, dependency_id, name, kind, purpose, allow_ai, file_name, version, updated_at,
    (octet_length(secret) > 0) AS has_secret;

-- name: ListCredentialGrants :many
SELECT g.credential_id, g.user_id, u.name
FROM credential_grant g
JOIN "user" u ON u.id = g.user_id
WHERE g.credential_id = ANY(sqlc.arg('ids')::uuid[])
ORDER BY u.name, g.user_id;

-- name: DeleteCredentialGrants :exec
DELETE FROM credential_grant WHERE credential_id = sqlc.arg('credential_id');

-- name: InsertCredentialGrant :exec
INSERT INTO credential_grant (credential_id, user_id)
VALUES (sqlc.arg('credential_id'), sqlc.arg('user_id'));

-- name: CredentialGranted :one
SELECT EXISTS (
    SELECT 1 FROM credential_grant
    WHERE credential_id = sqlc.arg('credential_id') AND user_id = sqlc.arg('user_id')
) AS granted;
