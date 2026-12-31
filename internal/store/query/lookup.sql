-- name: LookupRequirement :one
SELECT code
FROM requirement
WHERE deleted_at IS NULL AND project_id = $1 AND upper(code) = upper($2);

-- name: LookupTask :one
SELECT requirement.code AS requirement_code, task.code AS task_code
FROM task
JOIN requirement ON requirement.id = task.requirement_id
WHERE requirement.project_id = $1
  AND upper(requirement.code) = upper($2)
  AND upper(task.code) = upper($3);

-- name: LookupBug :one
SELECT code
FROM bug
WHERE deleted_at IS NULL AND project_id = $1 AND upper(code) = upper($2);

-- name: LookupCase :one
SELECT code
FROM test_case
WHERE project_id = $1 AND upper(code) = upper($2);

-- name: LookupRun :one
SELECT code
FROM test_run
WHERE project_id = $1 AND upper(code) = upper($2);
