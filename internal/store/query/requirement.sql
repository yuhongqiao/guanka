-- name: InsertRequirement :one
INSERT INTO requirement (
    project_id, version_id, number, code, name, priority, owner_id, doc_path
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
)
RETURNING *;

-- name: InsertRequirementPhase :one
INSERT INTO requirement_phase (
    requirement_id, phase, status, editor_kind, editor_user_id, editor_agent_id
) VALUES (
    $1, $2, $3, $4, $5, $6
)
RETURNING *;

-- name: RequirementCode :one
SELECT code FROM requirement WHERE id = $1;

-- name: GetRequirementByCode :one
SELECT * FROM requirement WHERE project_id = $1 AND code = $2;

-- name: LockRequirement :one
SELECT * FROM requirement WHERE id = $1 AND project_id = $2 FOR UPDATE;

-- name: ListRequirementsByVersion :many
SELECT * FROM requirement WHERE project_id = $1 AND version_id = $2 ORDER BY number;

-- name: ListRequirementsByProject :many
SELECT * FROM requirement WHERE project_id = $1 ORDER BY number;

-- name: UpdateRequirement :one
UPDATE requirement
SET name = $2, priority = $3, owner_id = $4, doc_path = $5
WHERE id = $1
RETURNING *;

-- name: ListRequirementPhases :many
SELECT * FROM requirement_phase WHERE requirement_id = $1;

-- name: LockRequirementPhase :one
SELECT * FROM requirement_phase WHERE requirement_id = $1 AND phase = $2 FOR UPDATE;

-- name: NextRequirementTaskNumber :one
UPDATE requirement SET task_seq = task_seq + 1 WHERE id = $1 RETURNING task_seq;

-- name: StartRequirementPhase :one
UPDATE requirement_phase
SET status = 'in_progress',
    forced_open = $3,
    editor_kind = $4,
    editor_user_id = $5,
    editor_agent_id = $6,
    note = $7,
    version = version + 1
WHERE id = $1 AND version = $2 AND status = 'not_started'
RETURNING *;

-- name: SkipRequirementPhase :one
UPDATE requirement_phase
SET status = 'skipped',
    editor_kind = $3,
    editor_user_id = $4,
    editor_agent_id = $5,
    note = $6,
    version = version + 1
WHERE id = $1 AND version = $2 AND status IN ('not_started', 'in_progress')
RETURNING *;

-- name: CountOpenPhaseTasks :one
SELECT count(*)::bigint FROM task
WHERE requirement_id = $1 AND phase = $2 AND status <> 'cancelled';

-- name: SetPhaseBlocked :one
UPDATE requirement_phase
SET status = 'blocked',
    blocked_from = status,
    blocker_id = $2,
    version = version + 1
WHERE id = $1 AND status IN ('not_started', 'in_progress') AND blocker_id IS NULL
RETURNING *;

-- name: ClearPhaseBlock :one
UPDATE requirement_phase
SET status = blocked_from,
    blocked_from = NULL,
    blocker_id = NULL,
    version = version + 1
WHERE id = $1 AND status = 'blocked' AND blocker_id = $2
RETURNING *;

-- name: SetPhasePendingReview :one
UPDATE requirement_phase
SET status = 'pending_review',
    pending_review_id = $2,
    version = version + 1
WHERE id = $1 AND status = 'in_progress' AND pending_review_id IS NULL
RETURNING *;

-- name: SetPhaseAfterReview :one
UPDATE requirement_phase
SET status = $2,
    pending_review_id = NULL,
    version = version + 1
WHERE id = $1 AND status = 'pending_review' AND pending_review_id = $3
RETURNING *;

-- name: ListPhasesForVersion :many
SELECT rp.*
FROM requirement_phase rp
JOIN requirement r ON r.id = rp.requirement_id
WHERE r.version_id = $1 AND rp.phase = $2;

-- name: ListRequirementPhasesForVersion :many
SELECT rp.*, r.code AS requirement_code, r.number AS requirement_number, r.name AS requirement_name
FROM requirement_phase rp
JOIN requirement r ON r.id = rp.requirement_id
WHERE r.version_id = $1;
