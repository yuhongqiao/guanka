-- name: InsertTask :one
INSERT INTO task (
    version_id, phase, requirement_id, number, code, name, done_when
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
)
RETURNING *;

-- name: GetTaskInProject :one
SELECT t.*
FROM task t
JOIN version v ON v.id = t.version_id
WHERE t.id = $1 AND v.project_id = $2;

-- name: GetRequirementTaskByNumber :one
SELECT t.*
FROM task t
JOIN requirement r ON r.id = t.requirement_id
WHERE r.project_id = $1 AND r.code = $2 AND t.number = $3;

-- name: GetVersionTaskByNumber :one
SELECT t.*
FROM task t
JOIN version v ON v.id = t.version_id
WHERE v.project_id = $1 AND v.code = $2 AND t.requirement_id IS NULL AND t.number = $3;

-- name: ListTasksInProject :many
-- Same created_at (one batch) follows the requirement number, then the task
-- number. A version-level task comes after the requirement tasks of that moment.
SELECT t.*
FROM task t
JOIN version v ON v.id = t.version_id
LEFT JOIN requirement r ON r.id = t.requirement_id
WHERE v.project_id = $1
ORDER BY t.created_at,
    CASE WHEN t.requirement_id IS NULL THEN 1 ELSE 0 END,
    r.number NULLS LAST,
    t.number,
    t.id;

-- name: ClaimTask :one
UPDATE task
SET status = 'in_progress',
    assignee_kind = $2,
    assignee_user_id = $3,
    assignee_agent_id = $4,
    version = version + 1
WHERE id = $1 AND status = 'not_started'
RETURNING *;

-- name: ReleaseTask :one
UPDATE task
SET status = 'not_started',
    assignee_kind = NULL,
    assignee_user_id = NULL,
    assignee_agent_id = NULL,
    version = version + 1
WHERE id = $1
  AND status = 'in_progress'
  AND assignee_kind IS NOT DISTINCT FROM $2
  AND assignee_user_id IS NOT DISTINCT FROM $3
  AND assignee_agent_id IS NOT DISTINCT FROM $4
RETURNING *;

-- name: CompleteTask :one
UPDATE task
SET status = 'pending_review',
    evidence = $5,
    version = version + 1
WHERE id = $1
  AND status = 'in_progress'
  AND assignee_kind IS NOT DISTINCT FROM $2
  AND assignee_user_id IS NOT DISTINCT FROM $3
  AND assignee_agent_id IS NOT DISTINCT FROM $4
RETURNING *;

-- name: CancelTask :one
UPDATE task
SET status = 'cancelled',
    cancel_reason = $3,
    version = version + 1
WHERE id = $1
  AND version = $2
  AND status IN ('not_started', 'in_progress', 'pending_review')
RETURNING *;

-- name: ListRequirementTaskStatuses :many
SELECT status FROM task WHERE requirement_id = $1 AND phase = $2;

-- name: ListVersionTaskStatuses :many
SELECT status FROM task WHERE version_id = $1 AND phase = $2 AND requirement_id IS NULL;

-- name: ListRequirementReviewTasks :many
SELECT code, status FROM task WHERE requirement_id = $1 AND phase = $2 ORDER BY number;

-- name: ListVersionReviewTasks :many
SELECT code, status FROM task WHERE version_id = $1 AND phase = $2 AND requirement_id IS NULL ORDER BY number;

-- name: PassReviewTasks :exec
UPDATE task
SET status = 'passed', version = version + 1
WHERE phase = $1
  AND status = 'pending_review'
  AND (
    requirement_id = ANY(sqlc.arg('requirement_ids')::uuid[])
    OR (requirement_id IS NULL AND version_id = sqlc.arg('version_id'))
  );

-- name: CountOpenVersionTasks :one
SELECT count(*)::bigint FROM task
WHERE version_id = $1 AND phase = $2 AND requirement_id IS NULL AND status <> 'cancelled'
  AND status <> 'pending_review' AND status <> 'passed';

-- name: UpdateTaskPlan :one
UPDATE task
SET priority = $2,
    due_on = $3,
    estimate_hours = $4,
    starts_on = $5,
    version = version + 1
WHERE id = $1
RETURNING *;

-- name: AssignTask :one
UPDATE task
SET status = 'in_progress',
    assignee_kind = $2,
    assignee_user_id = $3,
    assignee_agent_id = $4,
    version = version + 1
WHERE id = $1 AND status IN ('not_started', 'in_progress')
RETURNING *;

-- name: AddTaskHours :one
UPDATE task
SET spent_hours = coalesce(spent_hours, 0) + sqlc.arg('hours'),
    remaining_hours = sqlc.arg('remaining_hours'),
    version = version + 1
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: InsertEffort :one
INSERT INTO effort (
    task_id, actor_kind, user_id, agent_id, spent_on, hours, remaining_hours, note
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
)
RETURNING *;

-- name: ListEffortsByTask :many
SELECT * FROM effort WHERE task_id = $1 ORDER BY spent_on, created_at, id;
