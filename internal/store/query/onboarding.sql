-- name: SetProjectOnboarding :exec
UPDATE project SET onboarding = $2 WHERE id = $1;

-- name: LockRequirementPhases :many
SELECT * FROM requirement_phase WHERE requirement_id = $1 FOR UPDATE;

-- name: BackfillRequirementPhase :one
UPDATE requirement_phase
SET status = 'passed',
    note = $3,
    passed_at = $4,
    backfilled = true,
    editor_kind = 'human',
    editor_user_id = $5,
    editor_agent_id = NULL,
    version = version + 1
WHERE id = $1 AND version = $2 AND status IN ('not_started', 'in_progress')
RETURNING *;

-- name: ListOnboardingPhases :many
SELECT
    r.id AS requirement_id,
    r.code,
    r.name,
    r.number,
    r.source,
    coalesce(v.code, '')::text AS version_code,
    rp.phase,
    rp.status,
    rp.version,
    rp.passed_at,
    rp.updated_at,
    rp.backfilled
FROM requirement r
JOIN requirement_phase rp ON rp.requirement_id = r.id
LEFT JOIN version v ON v.id = r.version_id
WHERE r.deleted_at IS NULL AND r.closed_at IS NULL AND r.project_id = $1
ORDER BY r.number, r.code, rp.phase;

-- name: CountImportedRequirements :one
SELECT count(*)::bigint FROM requirement WHERE deleted_at IS NULL AND closed_at IS NULL AND project_id = $1 AND source = 'import';

-- name: CountBackfilledPhases :one
SELECT count(*)::bigint
FROM requirement_phase rp
JOIN requirement r ON r.id = rp.requirement_id
WHERE r.deleted_at IS NULL AND r.closed_at IS NULL AND r.project_id = $1 AND rp.backfilled;

-- name: CountProjectDependencies :one
SELECT count(*)::bigint FROM dependency WHERE project_id = $1;
