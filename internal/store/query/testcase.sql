-- name: NextCaseNumber :one
UPDATE project
SET case_seq = case_seq + 1
WHERE id = sqlc.arg('id')
RETURNING case_seq;

-- name: InsertTestCase :one
INSERT INTO test_case (
    project_id, number, code, title, requirement_id, kind, priority, precondition, steps, status
) VALUES (
    sqlc.arg('project_id'), sqlc.arg('number'), sqlc.arg('code'), sqlc.arg('title'),
    sqlc.narg('requirement_id'), sqlc.arg('kind'), sqlc.arg('priority'),
    sqlc.arg('precondition'), sqlc.arg('steps'), sqlc.arg('status')
)
RETURNING *;

-- name: GetTestCaseByCode :one
SELECT * FROM test_case
WHERE project_id = sqlc.arg('project_id') AND upper(code) = upper(sqlc.arg('code'));

-- name: GetTestCaseInProject :one
SELECT * FROM test_case
WHERE id = sqlc.arg('id') AND project_id = sqlc.arg('project_id');

-- name: ListProjectCases :many
SELECT * FROM test_case
WHERE project_id = sqlc.arg('project_id')
ORDER BY number DESC;

-- name: UpdateTestCase :one
UPDATE test_case SET
    title = sqlc.arg('title'),
    requirement_id = sqlc.narg('requirement_id'),
    kind = sqlc.arg('kind'),
    priority = sqlc.arg('priority'),
    precondition = sqlc.arg('precondition'),
    steps = sqlc.arg('steps'),
    status = sqlc.arg('status'),
    version = version + 1
WHERE id = sqlc.arg('id')
  AND project_id = sqlc.arg('project_id')
  AND version = sqlc.arg('version')
RETURNING *;

-- name: NextRunNumber :one
UPDATE project
SET run_seq = run_seq + 1
WHERE id = sqlc.arg('id')
RETURNING run_seq;

-- name: InsertTestRun :one
INSERT INTO test_run (
    project_id, number, code, name, version_id, owner_id, starts_on, ends_on, status
) VALUES (
    sqlc.arg('project_id'), sqlc.arg('number'), sqlc.arg('code'), sqlc.arg('name'),
    sqlc.arg('version_id'), sqlc.arg('owner_id'),
    sqlc.narg('starts_on'), sqlc.narg('ends_on'), sqlc.arg('status')
)
RETURNING *;

-- name: GetTestRunByCode :one
SELECT * FROM test_run
WHERE project_id = sqlc.arg('project_id') AND upper(code) = upper(sqlc.arg('code'));

-- name: LockTestRun :one
SELECT * FROM test_run
WHERE id = sqlc.arg('id') AND project_id = sqlc.arg('project_id')
FOR UPDATE;

-- name: ListProjectRuns :many
SELECT * FROM test_run
WHERE project_id = sqlc.arg('project_id')
ORDER BY number DESC;

-- name: UpdateTestRun :one
UPDATE test_run SET
    name = sqlc.arg('name'),
    owner_id = sqlc.arg('owner_id'),
    starts_on = sqlc.narg('starts_on'),
    ends_on = sqlc.narg('ends_on'),
    status = sqlc.arg('status')
WHERE id = sqlc.arg('id') AND project_id = sqlc.arg('project_id')
RETURNING *;

-- name: InsertRunCase :one
INSERT INTO test_run_case (run_id, case_id)
VALUES (sqlc.arg('run_id'), sqlc.arg('case_id'))
RETURNING *;

-- name: ListRunCases :many
SELECT * FROM test_run_case
WHERE run_id = sqlc.arg('run_id')
ORDER BY created_at, id;

-- name: ListRunCasesByProject :many
SELECT test_run_case.*
FROM test_run_case
JOIN test_run ON test_run.id = test_run_case.run_id
WHERE test_run.project_id = sqlc.arg('project_id');

-- name: RecordRunCase :one
UPDATE test_run_case SET
    executor_kind = sqlc.narg('executor_kind'),
    executor_user_id = sqlc.narg('executor_user_id'),
    executor_agent_id = sqlc.narg('executor_agent_id'),
    result = sqlc.arg('result'),
    actual = sqlc.arg('actual'),
    executed_at = sqlc.arg('executed_at'),
    steps_snapshot = sqlc.arg('steps_snapshot')
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: SetRunCaseBug :one
UPDATE test_run_case SET bug_id = sqlc.arg('bug_id')
WHERE id = sqlc.arg('id') AND bug_id IS NULL
RETURNING *;

-- name: AttachBugSource :exec
UPDATE bug
SET source_case_id = sqlc.arg('source_case_id')
WHERE id = sqlc.arg('id') AND project_id = sqlc.arg('project_id');
