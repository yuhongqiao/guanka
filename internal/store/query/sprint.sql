-- name: InsertSprint :one
INSERT INTO sprint (
    project_id, version_id, number, code, name, goal, starts_on, ends_on
) VALUES (
    sqlc.arg('project_id'), sqlc.arg('version_id'), sqlc.arg('number'), sqlc.arg('code'),
    sqlc.arg('name'), sqlc.arg('goal'), sqlc.arg('starts_on'), sqlc.arg('ends_on')
)
RETURNING *;

-- name: GetSprint :one
SELECT * FROM sprint WHERE id = sqlc.arg('id') AND project_id = sqlc.arg('project_id');

-- name: LockSprint :one
SELECT * FROM sprint WHERE id = sqlc.arg('id') AND project_id = sqlc.arg('project_id') FOR UPDATE;

-- name: ListProjectSprints :many
SELECT * FROM sprint WHERE project_id = sqlc.arg('project_id') ORDER BY starts_on, number, id;

-- name: NextSprintNumber :one
SELECT coalesce(max(number), 0)::int + 1 FROM sprint WHERE version_id = sqlc.arg('version_id');

-- name: ActiveSprintInVersion :one
SELECT * FROM sprint WHERE version_id = sqlc.arg('version_id') AND status = 'active';

-- name: UpdateSprint :one
UPDATE sprint
SET name = sqlc.arg('name'),
    goal = sqlc.arg('goal'),
    starts_on = sqlc.arg('starts_on'),
    ends_on = sqlc.arg('ends_on'),
    review_notes = sqlc.arg('review_notes'),
    went_well = sqlc.arg('went_well'),
    improve = sqlc.arg('improve'),
    actions = sqlc.arg('actions'),
    version = version + 1
WHERE id = sqlc.arg('id') AND version = sqlc.arg('version')
RETURNING *;

-- name: StartSprint :one
UPDATE sprint
SET status = 'active', version = version + 1
WHERE id = sqlc.arg('id') AND version = sqlc.arg('version') AND status = 'planning'
RETURNING *;

-- name: ActiveSprintsForVersion :many
SELECT s.id, s.code,
    (
        SELECT count(*)::bigint FROM task t
        WHERE t.sprint_id = s.id AND t.status IN ('not_started', 'in_progress')
    ) AS open_tasks,
    (
        SELECT count(*)::bigint FROM bug b
        WHERE b.deleted_at IS NULL AND b.sprint_id = s.id AND b.status = 'active'
    ) AS open_bugs
FROM sprint s
WHERE s.version_id = $1 AND s.status = 'active'
ORDER BY s.code, s.id;

-- name: EndSprint :exec
UPDATE sprint SET status = 'closed' WHERE id = $1 AND status = 'active';

-- name: CloseSprint :one
UPDATE sprint
SET status = 'closed', version = version + 1
WHERE id = sqlc.arg('id') AND version = sqlc.arg('version') AND status = 'active'
RETURNING *;

-- name: SetTaskSprint :one
UPDATE task
SET sprint_id = sqlc.narg('sprint_id')
WHERE id = sqlc.arg('id') AND version_id = sqlc.arg('version_id')
RETURNING *;

-- name: SetBugSprint :one
UPDATE bug
SET sprint_id = sqlc.narg('sprint_id')
WHERE deleted_at IS NULL AND id = sqlc.arg('id')
  AND project_id = sqlc.arg('project_id')
  AND found_version_id = sqlc.arg('version_id')
RETURNING *;

-- name: MoveOpenSprintTasks :exec
UPDATE task
SET sprint_id = sqlc.narg('next_id')
WHERE sprint_id = sqlc.arg('sprint_id')
  AND status IN ('not_started', 'in_progress');

-- name: MoveOpenSprintBugs :exec
UPDATE bug
SET sprint_id = sqlc.narg('next_id')
WHERE sprint_id = sqlc.arg('sprint_id')
  AND deleted_at IS NULL AND status = 'active';

-- name: ListOpenVersions :many
SELECT * FROM version WHERE status = 'open';

-- name: ListActiveSprints :many
SELECT * FROM sprint WHERE status = 'active';

-- name: VersionTaskLoad :one
SELECT count(*)::bigint AS remaining_tasks,
       coalesce(sum(coalesce(remaining_hours, estimate_hours, 0)), 0)::double precision AS remaining_hours
FROM task
WHERE version_id = sqlc.arg('version_id') AND status NOT IN ('passed', 'cancelled');

-- name: SprintTaskLoad :one
SELECT count(*)::bigint AS remaining_tasks,
       coalesce(sum(coalesce(remaining_hours, estimate_hours, 0)), 0)::double precision AS remaining_hours
FROM task
WHERE sprint_id = sqlc.arg('sprint_id') AND status NOT IN ('passed', 'cancelled');

-- name: UpsertVersionBurndown :exec
INSERT INTO burndown_snapshot (version_id, day, remaining_tasks, remaining_hours)
VALUES (sqlc.arg('version_id'), sqlc.arg('day'), sqlc.arg('remaining_tasks'), sqlc.arg('remaining_hours'))
ON CONFLICT (version_id, day) WHERE version_id IS NOT NULL
DO UPDATE SET remaining_tasks = EXCLUDED.remaining_tasks,
              remaining_hours = EXCLUDED.remaining_hours,
              updated_at = now();

-- name: UpsertSprintBurndown :exec
INSERT INTO burndown_snapshot (sprint_id, day, remaining_tasks, remaining_hours)
VALUES (sqlc.arg('sprint_id'), sqlc.arg('day'), sqlc.arg('remaining_tasks'), sqlc.arg('remaining_hours'))
ON CONFLICT (sprint_id, day) WHERE sprint_id IS NOT NULL
DO UPDATE SET remaining_tasks = EXCLUDED.remaining_tasks,
              remaining_hours = EXCLUDED.remaining_hours,
              updated_at = now();

-- name: ListSprintBurndown :many
SELECT day, remaining_tasks, remaining_hours
FROM burndown_snapshot
WHERE sprint_id = sqlc.arg('sprint_id')
ORDER BY day;

-- name: UpdateMethodology :one
UPDATE project
SET skipped_phases = sqlc.arg('skipped_phases'),
    sprint_days = sqlc.arg('sprint_days'),
    digest_enabled = sqlc.arg('digest_enabled'),
    digest_at = sqlc.arg('digest_at'),
    review_remind_days = sqlc.arg('review_remind_days')
WHERE id = sqlc.arg('id')
RETURNING *;
