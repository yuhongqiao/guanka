-- name: InsertPlanLine :one
INSERT INTO plan_line (project_id, version_id, position, name)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: ListPlanLines :many
SELECT * FROM plan_line WHERE version_id = $1 ORDER BY position, id;

-- name: GetPlanLine :one
SELECT * FROM plan_line WHERE id = $1 AND project_id = $2;

-- name: RenamePlanLine :one
UPDATE plan_line SET name = $3 WHERE id = $1 AND project_id = $2 RETURNING *;

-- name: OffsetPlanLinePositions :exec
UPDATE plan_line SET position = position + 100000 WHERE version_id = $1;

-- name: SetPlanLinePosition :exec
UPDATE plan_line SET position = $2 WHERE id = $1;

-- name: ClearTasksOnLine :exec
UPDATE task SET line_id = NULL, line_position = NULL WHERE line_id = $1;

-- name: DeletePlanLine :exec
DELETE FROM plan_line WHERE id = $1 AND project_id = $2;

-- name: CountTasksOnLine :one
SELECT count(*)::bigint FROM task WHERE line_id = $1;

-- name: ListTasksForVersion :many
SELECT * FROM task WHERE version_id = $1 ORDER BY number, id;

-- name: OffsetTaskLinePositions :exec
UPDATE task SET line_position = line_position + 100000 WHERE line_id = $1;

-- name: SetTaskLine :exec
UPDATE task
SET line_id = $2, line_position = $3, version = version + 1
WHERE id = $1;

-- name: ClearTaskLine :exec
UPDATE task
SET line_id = NULL, line_position = NULL, version = version + 1
WHERE id = $1;

-- name: ListTaskDepsForVersion :many
SELECT d.task_id, d.predecessor_id, d.kind
FROM task_dependency d
JOIN task t ON t.id = d.task_id
WHERE t.version_id = $1;

-- name: DeleteTaskPredecessors :exec
DELETE FROM task_dependency WHERE task_id = $1;

-- name: InsertTaskDependency :exec
INSERT INTO task_dependency (task_id, predecessor_id, kind) VALUES ($1, $2, $3);

-- name: InsertMilestone :one
INSERT INTO milestone (
    project_id, version_id, number, code, name, planned_on, original_on, owner_id, criteria
) VALUES (
    $1, $2, $3, $4, $5, $6, $6, $7, $8
)
RETURNING *;

-- name: ListMilestonesForVersion :many
SELECT * FROM milestone WHERE version_id = $1 ORDER BY planned_on, number, id;

-- name: GetMilestoneForUpdate :one
SELECT * FROM milestone WHERE id = $1 AND project_id = $2 FOR UPDATE;

-- name: UpdateMilestone :one
UPDATE milestone
SET name = $3, planned_on = $4, owner_id = $5, criteria = $6, version = version + 1
WHERE id = $1 AND project_id = $2 AND version = $7
RETURNING *;

-- name: UpdateMilestoneCurrent :one
UPDATE milestone
SET name = $3, planned_on = $4, owner_id = $5, criteria = $6, version = version + 1
WHERE id = $1 AND project_id = $2
RETURNING *;

-- name: ReachMilestone :one
UPDATE milestone
SET reached_on = $3, reached_by = $4, reached_note = $5, version = version + 1
WHERE id = $1 AND project_id = $2 AND version = $6 AND reached_on IS NULL
RETURNING *;

-- name: ReachMilestoneCurrent :one
UPDATE milestone
SET reached_on = $3, reached_by = $4, reached_note = $5, version = version + 1
WHERE id = $1 AND project_id = $2 AND reached_on IS NULL
RETURNING *;

-- name: UnreachMilestone :one
UPDATE milestone
SET reached_on = NULL, reached_by = NULL, reached_note = '', version = version + 1
WHERE id = $1 AND project_id = $2 AND version = $3 AND reached_on IS NOT NULL
RETURNING *;

-- name: UnreachMilestoneCurrent :one
UPDATE milestone
SET reached_on = NULL, reached_by = NULL, reached_note = '', version = version + 1
WHERE id = $1 AND project_id = $2 AND reached_on IS NOT NULL
RETURNING *;

-- name: DeleteMilestoneTasks :exec
DELETE FROM milestone_task WHERE milestone_id = $1;

-- name: DeleteMilestone :exec
DELETE FROM milestone WHERE id = $1 AND project_id = $2;

-- name: InsertMilestoneTask :exec
INSERT INTO milestone_task (milestone_id, task_id, version_id) VALUES ($1, $2, $3);

-- name: ListMilestoneTasks :many
SELECT milestone_id, task_id, version_id
FROM milestone_task
WHERE milestone_id = ANY(sqlc.arg('ids')::uuid[]);

-- name: ListTasksByRequirement :many
SELECT * FROM task WHERE requirement_id = $1 ORDER BY number, id;

-- name: ListTasksOnLine :many
SELECT * FROM task WHERE line_id = $1 ORDER BY line_position, number, id;

-- name: ListDepsTouchingTasks :many
SELECT d.task_id, d.predecessor_id
FROM task_dependency d
JOIN (SELECT unnest(sqlc.arg('ids')::uuid[]) AS id) touched
  ON d.task_id = touched.id OR d.predecessor_id = touched.id;

-- name: DeleteDepsTouchingTasks :exec
DELETE FROM task_dependency d
USING (SELECT unnest(sqlc.arg('ids')::uuid[]) AS id) touched
WHERE d.task_id = touched.id OR d.predecessor_id = touched.id;

-- name: ListMilestoneTasksByTask :many
SELECT task_id FROM milestone_task
WHERE task_id = ANY(sqlc.arg('ids')::uuid[]);

-- name: DeleteMilestoneTasksByTask :exec
DELETE FROM milestone_task
WHERE task_id = ANY(sqlc.arg('ids')::uuid[]);
