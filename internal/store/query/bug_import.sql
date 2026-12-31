-- name: GetBugImportTargets :many
SELECT id, code, title, version, status, reporter_agent_id, import_source, external_id, deleted_at, module_id, fixed_version_id
FROM bug WHERE project_id = sqlc.arg(project_id) AND (
    code = ANY(sqlc.arg(codes)::text[]) OR
    (external_id <> '' AND import_source = sqlc.arg(import_source) AND external_id = ANY(sqlc.arg(external_ids)::text[]))
);

-- name: ReserveBugNumbers :one
UPDATE project SET bug_seq = bug_seq + sqlc.arg(amount)::int
WHERE id = sqlc.arg(project_id)
RETURNING bug_seq;

-- name: InsertHistoricalBug :one
INSERT INTO bug (
    project_id, number, code, title, steps, severity, priority, kind, due_on,
    found_version_id, requirement_id, task_id, module_id,
    import_source, external_id, import_agent_id, created_at,
    reporter_kind, reporter_user_id, external_reporter,
    assignee_kind, assignee_user_id, external_assignee,
    status, resolution, duplicate_of, fixed_version_id,
    resolved_at, resolver_kind, resolved_by, external_resolver, closed_at, closed_by, external_closer
) VALUES (
    sqlc.arg(project_id), sqlc.arg(number), sqlc.arg(code), sqlc.arg(title), sqlc.arg(steps),
    sqlc.arg(severity), sqlc.arg(priority), sqlc.arg(kind), sqlc.narg(due_on),
    sqlc.narg(found_version_id), sqlc.narg(requirement_id), sqlc.narg(task_id), sqlc.narg(module_id),
    sqlc.arg(import_source), sqlc.arg(external_id), sqlc.arg(import_agent_id), sqlc.arg(created_at),
    sqlc.arg(reporter_kind), sqlc.narg(reporter_user_id), sqlc.arg(external_reporter),
    sqlc.narg(assignee_kind), sqlc.narg(assignee_user_id), sqlc.arg(external_assignee),
    sqlc.arg(status), sqlc.arg(resolution), sqlc.narg(duplicate_of), sqlc.narg(fixed_version_id),
    sqlc.narg(resolved_at), sqlc.narg(resolver_kind), sqlc.narg(resolved_by), sqlc.arg(external_resolver),
    sqlc.narg(closed_at), sqlc.narg(closed_by), sqlc.arg(external_closer)
) RETURNING id, code, version;

-- name: SetBugHistory :one
UPDATE bug SET
    import_source = sqlc.arg(import_source), external_id = sqlc.arg(external_id), import_agent_id = sqlc.arg(import_agent_id),
    reporter_kind = sqlc.arg(reporter_kind), reporter_user_id = sqlc.narg(reporter_user_id), reporter_agent_id = NULL,
    external_reporter = sqlc.arg(external_reporter), created_at = sqlc.arg(created_at),
    assignee_kind = sqlc.narg(assignee_kind), assignee_user_id = sqlc.narg(assignee_user_id), assignee_agent_id = NULL,
    external_assignee = sqlc.arg(external_assignee), module_id = sqlc.narg(module_id),
    status = sqlc.arg(status), resolution = sqlc.arg(resolution), duplicate_of = sqlc.narg(duplicate_of),
    fixed_version_id = sqlc.narg(fixed_version_id), resolved_at = sqlc.narg(resolved_at),
    resolver_kind = sqlc.narg(resolver_kind), resolved_by = sqlc.narg(resolved_by), resolver_agent_id = NULL,
    external_resolver = sqlc.arg(external_resolver),
    closed_by = sqlc.narg(closed_by), closer_agent_id = NULL, closed_at = sqlc.narg(closed_at),
    external_closer = sqlc.arg(external_closer), version = version + 1
WHERE project_id = sqlc.arg(project_id) AND id = sqlc.arg(id) AND deleted_at IS NULL
    AND version = sqlc.arg(version)
RETURNING code, version;

-- name: PruneBugImportPreviews :exec
-- The project lock serializes replacement, capacity checks and confirmation.
DELETE FROM bug_import_preview
WHERE project_id = sqlc.arg(project_id) AND agent_id = sqlc.arg(agent_id)
  AND (expires_at <= sqlc.arg(as_of)::timestamptz
       OR (source = sqlc.arg(source) AND external_ids && sqlc.arg(external_ids)::text[])
       OR bug_codes && sqlc.arg(bug_codes)::text[]);

-- name: SaveBugImportPreview :one
INSERT INTO bug_import_preview (project_id, agent_id, source, external_ids, bug_codes, plan, expires_at)
SELECT sqlc.arg(project_id)::uuid, sqlc.arg(agent_id)::uuid, sqlc.arg(source)::text,
       sqlc.arg(external_ids)::text[], sqlc.arg(bug_codes)::text[], sqlc.arg(plan)::jsonb, sqlc.arg(expires_at)::timestamptz
WHERE (SELECT count(*) FROM bug_import_preview
       WHERE project_id = sqlc.arg(project_id) AND agent_id = sqlc.arg(agent_id)) < sqlc.arg(max_pending)::int
RETURNING id;

-- name: TakeBugImportPreview :one
DELETE FROM bug_import_preview
WHERE id = $1 AND project_id = $2 AND agent_id = $3 AND expires_at > sqlc.arg(as_of)::timestamptz
RETURNING plan;

-- name: ClearBugImportPreviews :exec
DELETE FROM bug_import_preview WHERE agent_id = $1;
