-- name: InsertVersion :one
INSERT INTO version (project_id, code, scope, status)
VALUES ($1, $2, $3, 'open')
RETURNING *;

-- name: InsertVersionPhase :exec
INSERT INTO version_phase (version_id, phase, planned_on)
VALUES ($1, $2, $3);

-- name: VersionCode :one
SELECT code FROM version WHERE id = $1;

-- name: GetVersionByCode :one
SELECT * FROM version WHERE project_id = $1 AND code = $2;

-- name: LockVersion :one
SELECT * FROM version WHERE id = $1 AND project_id = $2 FOR UPDATE;

-- name: ListVersions :many
SELECT * FROM version WHERE project_id = $1 ORDER BY created_at DESC, id DESC;

-- name: LatestOpenVersion :one
SELECT * FROM version
WHERE project_id = $1 AND status = 'open'
ORDER BY created_at DESC, id DESC
LIMIT 1;

-- name: LatestClosedVersion :one
SELECT * FROM version
WHERE project_id = $1 AND status = 'closed'
ORDER BY updated_at DESC, created_at DESC, id DESC
LIMIT 1;

-- name: UpdateVersionScope :one
UPDATE version SET scope = $2 WHERE id = $1 RETURNING *;

-- name: SetVersionStatus :one
UPDATE version SET status = $2 WHERE id = $1 RETURNING *;

-- name: ListVersionPhases :many
SELECT * FROM version_phase WHERE version_id = $1;

-- name: SetVersionPhasePlan :exec
UPDATE version_phase
SET planned_on = $3, baseline_on = $4
WHERE version_id = $1 AND phase = $2;

-- name: CountPendingReviewsForVersion :one
SELECT count(*)::bigint FROM review WHERE version_id = $1 AND status = 'pending';

-- name: NextVersionTaskNumber :one
UPDATE version SET task_seq = task_seq + 1 WHERE id = $1 RETURNING task_seq;

-- name: NextVersionMilestoneNumber :one
UPDATE version SET milestone_seq = milestone_seq + 1 WHERE id = $1 RETURNING milestone_seq;
