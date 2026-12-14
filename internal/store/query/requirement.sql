-- name: InsertRequirement :one
INSERT INTO requirement (
    project_id, version_id, number, code, name, priority, owner_id, doc_path,
    body, acceptance, sort_order, story_points, source, raised_by, confirmed_by, confirm_via,
    confirmed_at, related_requirement_id, relation, affected_docs
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8,
    $9, $10, $11, $12, $13, $14, $15, $16,
    $17, $18, $19, $20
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
SELECT * FROM requirement WHERE project_id = $1 AND version_id = $2 ORDER BY sort_order, number;

-- name: ListRequirementOverview :many
SELECT id, code, name, priority, owner_id, sort_order, created_at, updated_at
FROM requirement
WHERE project_id = $1
  AND (NOT sqlc.arg(pool)::boolean OR version_id IS NULL)
  AND (sqlc.narg(version_id)::uuid IS NULL OR version_id = sqlc.narg(version_id))
ORDER BY sort_order, number;

-- name: CountRequirementBugs :many
SELECT r.id, count(*) AS total, count(*) FILTER (WHERE b.status <> 'closed') AS unclosed
FROM requirement r
JOIN bug b ON b.deleted_at IS NULL AND b.project_id = r.project_id AND b.requirement_id = r.id
WHERE r.project_id = $1 AND r.id = ANY(sqlc.arg('ids')::uuid[])
GROUP BY r.id;

-- name: ListRequirementsByProject :many
SELECT * FROM requirement WHERE project_id = $1 ORDER BY sort_order, number;

-- name: UpdateRequirement :one
UPDATE requirement
SET name = $2, priority = $3, owner_id = $4, doc_path = $5,
    body = $6, acceptance = $7, sort_order = $8, story_points = $9,
    source = $10, raised_by = $11, confirmed_by = $12, confirm_via = $13,
    confirmed_at = $14, related_requirement_id = $15, relation = $16, version_id = $17,
    affected_docs = $18
WHERE id = $1
RETURNING *;

-- name: ListBacklog :many
SELECT * FROM requirement WHERE project_id = $1 AND version_id IS NULL ORDER BY sort_order, number;

-- name: NextRequirementSort :one
SELECT coalesce(max(sort_order), -1)::int + 1 FROM requirement WHERE project_id = $1;

-- name: CountRequirementTasks :one
SELECT count(*)::bigint FROM task WHERE requirement_id = $1;

-- name: ClearRequirementTaskSprints :exec
UPDATE task SET sprint_id = NULL WHERE requirement_id = $1 AND sprint_id IS NOT NULL;

-- name: InsertRequirementRevision :exec
INSERT INTO requirement_revision (requirement_id, body, acceptance, editor_kind, editor_user_id, editor_agent_id)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: ListRequirementRevisions :many
SELECT id, body, acceptance, created_at FROM requirement_revision
WHERE requirement_id = $1 ORDER BY created_at, id;

-- name: ListChildRequirements :many
SELECT code, name, relation FROM requirement
WHERE project_id = $1 AND related_requirement_id = $2
ORDER BY number;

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
SELECT rp.*, r.code AS requirement_code, r.number AS requirement_number, r.name AS requirement_name,
    r.appended AS requirement_appended, r.append_reason AS requirement_append_reason,
    r.exempt_phases AS requirement_exempt_phases
FROM requirement_phase rp
JOIN requirement r ON r.id = rp.requirement_id
WHERE r.version_id = $1;

-- name: SetRequirementAppend :one
UPDATE requirement
SET appended = true, append_reason = $2, appended_at = $3, exempt_phases = $4
WHERE id = $1
RETURNING *;

-- name: ClearRequirementAppend :exec
UPDATE requirement
SET appended = false, append_reason = '', appended_at = NULL, exempt_phases = '{}'
WHERE id = $1;

-- name: ListRequirementPhaseDetails :many
SELECT sqlc.embed(rp), coalesce(v.code, '')::text AS version_code,
    coalesce(v.status, '')::text AS version_status,
    coalesce(parent.code, '')::text AS related_code,
    coalesce(b.summary, '')::text AS blocker_summary,
    count(t.id)::bigint AS task_count,
    (count(t.id) FILTER (WHERE t.status <> 'cancelled'))::bigint AS open_tasks
FROM requirement_phase rp
JOIN requirement r ON r.id = rp.requirement_id
LEFT JOIN version v ON v.id = r.version_id AND v.project_id = r.project_id
LEFT JOIN requirement parent ON parent.id = r.related_requirement_id AND parent.project_id = r.project_id
LEFT JOIN blocker b ON b.id = rp.blocker_id AND b.project_id = r.project_id
LEFT JOIN task t ON t.requirement_id = r.id AND t.phase = rp.phase
WHERE r.project_id = $1 AND r.id = ANY(sqlc.arg('ids')::uuid[])
GROUP BY rp.id, v.code, v.status, parent.code, b.summary;

-- name: ListRequirementRefs :many
SELECT id, code FROM requirement WHERE project_id = $1;
