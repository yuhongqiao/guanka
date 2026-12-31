-- name: GetRepoByProject :one
SELECT * FROM repo WHERE project_id = $1;

-- name: GetRepoByID :one
SELECT
    r.id,
    r.project_id,
    r.url,
    r.credential,
    r.branch,
    r.doc_dir,
    r.convention,
    r.last_commit,
    r.webhook_secret,
    r.created_at,
    r.updated_at,
    p.code AS project_code,
    p.status AS project_status
FROM repo r
JOIN project p ON p.id = r.project_id
WHERE r.id = $1;

-- name: InsertRepo :one
INSERT INTO repo (project_id, url, credential, branch, doc_dir, convention, webhook_secret)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: UpdateRepo :one
UPDATE repo
SET url = $2, credential = $3, branch = $4, doc_dir = $5, convention = $6, webhook_secret = $7
WHERE id = $1
RETURNING *;

-- name: UpdateRepoCommit :exec
UPDATE repo SET last_commit = $2 WHERE id = $1;

-- name: ListRepoJobs :many
SELECT r.id, p.status AS project_status
FROM repo r
JOIN project p ON p.id = r.project_id
ORDER BY r.id;

-- name: ListRequirementCodes :many
SELECT code FROM requirement WHERE deleted_at IS NULL AND project_id = $1 ORDER BY code;

-- name: LatestRepoSync :one
SELECT created_at, detail
FROM activity
WHERE project_id = $1 AND action = 'repo.synced'
ORDER BY created_at DESC, id DESC
LIMIT 1;

-- name: LatestSuccessfulRepoSync :one
-- Latest repo.synced whose detail says the fetch worked. A failed sync writes
-- the same action with ok false, and must not move a review's comparison time.
SELECT created_at, detail
FROM activity
WHERE project_id = $1 AND action = 'repo.synced' AND detail->>'ok' = 'true'
ORDER BY created_at DESC, id DESC
LIMIT 1;

-- name: CountOpenLintByProject :one
SELECT count(*)::int AS count
FROM lint_issue i
JOIN repo r ON r.id = i.repo_id
WHERE r.project_id = $1 AND i.resolved_at IS NULL;

-- name: UpsertArtifact :exec
-- A non-empty blob that did not change keeps the commit, author, and time.
-- Those columns mean the first sync that saw this content. An empty blob
-- (a directory entry, or a fetch that did not report objects) still overwrites.
INSERT INTO artifact (
    repo_id, path, kind, title, requirement_code, blob_id, commit_id, author, committed_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9
)
ON CONFLICT (repo_id, path) DO UPDATE SET
    kind = EXCLUDED.kind,
    title = EXCLUDED.title,
    requirement_code = EXCLUDED.requirement_code,
    blob_id = EXCLUDED.blob_id,
    commit_id = CASE
        WHEN artifact.blob_id <> '' AND artifact.blob_id = EXCLUDED.blob_id THEN artifact.commit_id
        ELSE EXCLUDED.commit_id
    END,
    author = CASE
        WHEN artifact.blob_id <> '' AND artifact.blob_id = EXCLUDED.blob_id THEN artifact.author
        ELSE EXCLUDED.author
    END,
    committed_at = CASE
        WHEN artifact.blob_id <> '' AND artifact.blob_id = EXCLUDED.blob_id THEN artifact.committed_at
        ELSE EXCLUDED.committed_at
    END;

-- name: DeleteArtifact :exec
DELETE FROM artifact WHERE repo_id = $1 AND path = $2;

-- name: ListArtifacts :many
SELECT path, kind, title, requirement_code, blob_id, commit_id
FROM artifact
WHERE repo_id = $1
ORDER BY path;

-- name: GetArtifact :one
SELECT path, kind, title, requirement_code
FROM artifact
WHERE repo_id = $1 AND path = $2;

-- name: ListOpenLint :many
SELECT path, rule, message
FROM lint_issue
WHERE repo_id = $1 AND resolved_at IS NULL
ORDER BY path, rule;

-- name: InsertLint :exec
INSERT INTO lint_issue (repo_id, path, rule, message, found_at)
VALUES ($1, $2, $3, $4, $5);

-- name: ResolveLint :exec
UPDATE lint_issue
SET resolved_at = $4
WHERE repo_id = $1 AND path = $2 AND rule = $3 AND resolved_at IS NULL;
