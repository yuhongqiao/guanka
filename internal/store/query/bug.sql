-- name: NextBugNumber :one
UPDATE project
SET bug_seq = bug_seq + 1
WHERE id = sqlc.arg('id')
RETURNING bug_seq;

-- name: InsertBug :one
INSERT INTO bug (
    project_id, number, code, title, steps, severity, priority, kind,
    found_version_id, requirement_id, task_id, module_id,
    assignee_kind, assignee_user_id, assignee_agent_id,
    reporter_kind, reporter_user_id, reporter_agent_id, due_on
) VALUES (
    sqlc.arg('project_id'), sqlc.arg('number'), sqlc.arg('code'), sqlc.arg('title'), sqlc.arg('steps'),
    sqlc.arg('severity'), sqlc.arg('priority'), sqlc.arg('kind'),
    sqlc.narg('found_version_id'), sqlc.narg('requirement_id'), sqlc.narg('task_id'), sqlc.narg('module_id'),
    sqlc.narg('assignee_kind'), sqlc.narg('assignee_user_id'), sqlc.narg('assignee_agent_id'),
    sqlc.arg('reporter_kind'), sqlc.narg('reporter_user_id'), sqlc.narg('reporter_agent_id'), sqlc.narg('due_on')
)
RETURNING *;

-- name: GetBugByCode :one
SELECT * FROM bug
WHERE deleted_at IS NULL AND project_id = sqlc.arg('project_id') AND upper(code) = upper(sqlc.arg('code'));

-- name: GetBugInProject :one
SELECT * FROM bug
WHERE deleted_at IS NULL AND id = sqlc.arg('id') AND project_id = sqlc.arg('project_id');

-- name: LockBugBatch :many
SELECT * FROM bug
WHERE project_id = sqlc.arg(project_id) AND deleted_at IS NULL AND code = ANY(sqlc.arg(codes)::text[])
ORDER BY code FOR UPDATE;

-- name: LockBugForTrash :one
SELECT * FROM bug
WHERE project_id = sqlc.arg(project_id) AND upper(code) = upper(sqlc.arg(code)::text)
FOR UPDATE;

-- name: SetBugDeletedAt :exec
UPDATE bug SET deleted_at = sqlc.narg(deleted_at), version = version + 1
WHERE project_id = sqlc.arg(project_id) AND id = sqlc.arg(id);

-- name: ListProjectBugs :many
SELECT * FROM bug
WHERE project_id = sqlc.arg('project_id') AND deleted_at IS NULL
ORDER BY number DESC;

-- name: FilterBugs :many
WITH images AS NOT MATERIALIZED (
    SELECT a.object_id, a.id, a.created_at
    FROM attachment a
    WHERE a.project_id = sqlc.arg(project_id) AND a.object_type = 'bug' AND a.deleted_at IS NULL
      AND a.content_type IN ('image/png', 'image/jpeg', 'image/gif', 'image/webp', 'image/avif')
), ranked AS (
    SELECT b.id, count(*) OVER () AS total, row_number() OVER (
        ORDER BY
            CASE WHEN sqlc.arg(sort_key)::text = 'severity' THEN b.severity * sqlc.arg(direction)::int END,
            CASE WHEN sqlc.arg(sort_key) = 'priority' THEN b.priority * sqlc.arg(direction) END,
            CASE WHEN sqlc.arg(sort_key) = 'status' THEN
                (CASE b.status WHEN 'active' THEN 1 WHEN 'resolved' THEN 2 WHEN 'closed' THEN 3 END) * sqlc.arg(direction)
            END,
            CASE WHEN sqlc.arg(sort_key) = 'created' AND sqlc.arg(direction) = 1 THEN b.created_at END ASC,
            CASE WHEN sqlc.arg(sort_key) = 'status' OR (sqlc.arg(sort_key) = 'created' AND sqlc.arg(direction) = -1)
                THEN b.created_at END DESC,
            CASE WHEN sqlc.arg(sort_key) = 'updated' AND sqlc.arg(direction) = 1 THEN b.updated_at END ASC,
            CASE WHEN sqlc.arg(sort_key) = 'updated' AND sqlc.arg(direction) = -1 THEN b.updated_at END DESC,
            b.number * CASE WHEN sqlc.arg(sort_key) = 'status' THEN -1 ELSE sqlc.arg(direction) END
    ) AS position
    FROM bug b
    WHERE b.project_id = sqlc.arg(project_id)
      AND CASE sqlc.arg(release_filter)::text
          WHEN '' THEN true
          WHEN 'unpublished' THEN b.resolution IN ('', 'fixed')
          WHEN 'published' THEN b.resolution = 'fixed'
          WHEN 'unnecessary' THEN b.resolution NOT IN ('', 'fixed')
          WHEN 'waiting' THEN b.resolution = 'fixed'
          WHEN 'verifiable' THEN b.status = 'resolved' AND b.resolution = 'fixed'
          WHEN 'preproduction' THEN b.status = 'closed' AND b.resolution = 'fixed' AND NOT EXISTS (
              SELECT 1 FROM live_bug_release l JOIN environment e ON e.id = l.environment_id
              WHERE l.bug_id = b.id AND e.purpose = 'production')
          ELSE false END
      AND ((sqlc.arg(release_filter) IN ('', 'unnecessary', 'preproduction') AND sqlc.narg(release_environment)::uuid IS NULL)
          OR (sqlc.arg(release_filter) NOT IN ('unpublished','waiting')) = EXISTS (
              SELECT 1 FROM live_bug_release l WHERE l.bug_id = b.id
              AND (sqlc.narg(release_environment)::uuid IS NULL OR l.environment_id = sqlc.narg(release_environment))))
      AND (b.deleted_at IS NOT NULL) = sqlc.arg(trash)::boolean
      AND (sqlc.narg(trash_owner)::uuid IS NULL OR b.reporter_user_id = sqlc.narg(trash_owner))
      AND (sqlc.narg(module_id)::uuid IS NULL OR b.module_id = sqlc.narg(module_id))
      AND (NOT sqlc.arg(unclassified)::boolean OR b.module_id IS NULL)
      AND (sqlc.arg(confirmation)::text = '' OR (b.status = 'active' AND
           (b.confirmed_at IS NOT NULL) = (sqlc.arg(confirmation) = 'confirmed')))
      AND (sqlc.arg(fixed_version)::text = '' OR b.fixed_version_id IN (
           SELECT v.id FROM version v WHERE v.project_id = sqlc.arg(project_id) AND v.code = sqlc.arg(fixed_version)))
      AND (sqlc.arg(status)::text = '' OR b.status = sqlc.arg(status))
      AND (NOT sqlc.arg(has_image)::boolean OR EXISTS (SELECT 1 FROM images i WHERE i.object_id = b.id))
      AND (NOT sqlc.arg(open_only)::boolean OR b.status <> 'closed')
      AND (sqlc.arg(severity)::int = 0 OR b.severity = sqlc.arg(severity))
      AND (sqlc.arg(priority)::int = 0 OR b.priority = sqlc.arg(priority))
      AND (sqlc.arg(kind)::text = '' OR b.kind = sqlc.arg(kind))
      AND (sqlc.arg(version_code)::text = '' OR b.found_version_id IN (
           SELECT v.id FROM version v WHERE v.project_id = sqlc.arg(project_id) AND v.code = sqlc.arg(version_code)))
      AND (sqlc.arg(req_code)::text = '' OR b.requirement_id IN (
           SELECT r.id FROM requirement r WHERE r.project_id = sqlc.arg(project_id) AND upper(r.code) = upper(sqlc.arg(req_code))))
      AND (sqlc.narg(assignee)::uuid IS NULL OR coalesce(b.assignee_user_id, b.assignee_agent_id) = sqlc.narg(assignee))
      AND (sqlc.narg(reporter)::uuid IS NULL OR coalesce(b.reporter_user_id, b.reporter_agent_id) = sqlc.narg(reporter))
      AND (sqlc.narg(resolver)::uuid IS NULL OR coalesce(b.resolved_by, b.resolver_agent_id) = sqlc.narg(resolver))
      AND (sqlc.arg(assignee_kind)::text = '' OR b.assignee_kind = sqlc.arg(assignee_kind))
      AND (sqlc.arg(reporter_kind)::text = '' OR b.reporter_kind = sqlc.arg(reporter_kind))
      AND (sqlc.arg(search)::text = '' OR strpos(lower(b.code || ' ' || b.title), lower(sqlc.arg(search))) > 0
           OR strpos(lower(b.steps), lower(sqlc.arg(search))) > 0)
)
SELECT sqlc.embed(b), p.total::bigint AS total,
       CASE WHEN sqlc.arg(ledger)::boolean THEN coalesce((
           SELECT left(c.body, 160) FROM comment c
           WHERE c.project_id = b.project_id AND c.bug_id = b.id
           ORDER BY c.created_at DESC, c.id DESC LIMIT 1
       ), '') ELSE '' END::text AS latest_comment,
       CASE WHEN sqlc.arg(ledger)::boolean THEN (
           SELECT count(*) FROM attachment a
           WHERE a.project_id = b.project_id AND a.object_type = 'bug' AND a.object_id = b.id AND a.deleted_at IS NULL
       ) ELSE 0 END::bigint AS attachment_count,
       CASE WHEN sqlc.arg(ledger)::boolean THEN ARRAY(
           SELECT i.id::text FROM images i WHERE i.object_id = b.id
           ORDER BY i.created_at DESC, i.id DESC LIMIT 3
       ) ELSE '{}' END::text[] AS image_ids
FROM ranked p
JOIN bug b ON b.id = p.id AND b.project_id = sqlc.arg(project_id)
WHERE p.position > sqlc.arg(page_offset)::int
  AND (sqlc.arg(page_size)::int = 0 OR p.position <= sqlc.arg(page_offset)::bigint + sqlc.arg(page_size))
ORDER BY p.position;

-- name: BugReferences :many
SELECT b.id, coalesce(r.code, '')::text AS requirement_code, coalesce(v.code, '')::text AS version_code,
       coalesce(fv.code, '')::text AS fixed_version, coalesce(cr.code, '')::text AS converted_requirement,
       coalesce(c.code, '')::text AS case_code, coalesce(s.code, '')::text AS sprint_code,
       coalesce(d.code, '')::text AS duplicate_code, coalesce(bm.name, '')::text AS module_name,
       (coalesce(tr.code || '/', '') || coalesce(t.code, ''))::text AS task_code
FROM bug b
LEFT JOIN version fv ON fv.project_id = b.project_id AND fv.id = b.fixed_version_id
LEFT JOIN requirement cr ON cr.project_id = b.project_id AND cr.id = b.converted_requirement_id AND cr.deleted_at IS NULL
LEFT JOIN bug_module bm ON bm.project_id = b.project_id AND bm.id = b.module_id
LEFT JOIN requirement r ON r.project_id = b.project_id AND r.id = b.requirement_id AND r.deleted_at IS NULL
LEFT JOIN version v ON v.project_id = b.project_id AND v.id = b.found_version_id
LEFT JOIN test_case c ON c.project_id = b.project_id AND c.id = b.source_case_id
LEFT JOIN sprint s ON s.project_id = b.project_id AND s.id = b.sprint_id
LEFT JOIN bug d ON d.project_id = b.project_id AND d.id = b.duplicate_of AND d.deleted_at IS NULL
LEFT JOIN task t ON t.id = b.task_id AND EXISTS (
    SELECT 1 FROM version tv WHERE tv.id = t.version_id AND tv.project_id = b.project_id)
LEFT JOIN requirement tr ON tr.project_id = b.project_id AND tr.id = t.requirement_id
WHERE b.project_id = sqlc.arg(project_id) AND b.id = ANY(sqlc.arg(ids)::uuid[]);

-- name: UpdateBug :one
UPDATE bug SET
    title = sqlc.arg('title'),
    steps = sqlc.arg('steps'),
    severity = sqlc.arg('severity'),
    priority = sqlc.arg('priority'),
    kind = sqlc.arg('kind'),
    found_version_id = sqlc.narg('found_version_id'),
    requirement_id = sqlc.narg('requirement_id'),
    task_id = sqlc.narg('task_id'),
    module_id = sqlc.narg('module_id'),
    due_on = sqlc.narg('due_on'),
    version = version + 1
WHERE id = sqlc.arg('id')
  AND project_id = sqlc.arg('project_id')
  AND deleted_at IS NULL AND version = sqlc.arg('version')
RETURNING *;

-- name: AssignBug :one
UPDATE bug SET
    external_assignee = '',
    assignee_kind = sqlc.narg('assignee_kind'),
    assignee_user_id = sqlc.narg('assignee_user_id'),
    assignee_agent_id = sqlc.narg('assignee_agent_id'),
    version = version + 1
WHERE id = sqlc.arg('id')
  AND project_id = sqlc.arg('project_id')
  AND status = 'active'
  AND deleted_at IS NULL AND version = sqlc.arg('version')
RETURNING *;

-- name: ResolveBug :one
UPDATE bug SET
    status = 'resolved',
    external_assignee = '',
    fixed_version_id = sqlc.narg(fixed_version_id),
    resolution = sqlc.arg('resolution'),
    duplicate_of = sqlc.narg('duplicate_of'),
    resolved_by = sqlc.narg('resolved_by'),
    resolver_kind = sqlc.narg('resolver_kind'),
    resolver_agent_id = sqlc.narg('resolver_agent_id'),
    resolved_at = sqlc.arg('resolved_at'),
    assignee_kind = sqlc.narg('assignee_kind'),
    assignee_user_id = sqlc.narg('assignee_user_id'),
    assignee_agent_id = sqlc.narg('assignee_agent_id'),
    version = version + 1
WHERE id = sqlc.arg('id')
  AND project_id = sqlc.arg('project_id')
  AND status = 'active'
  AND deleted_at IS NULL AND version = sqlc.arg('version')
RETURNING *;

-- name: CloseBug :one
UPDATE bug SET
    status = 'closed',
    closed_by = sqlc.narg('closed_by'),
    closer_agent_id = sqlc.narg('closer_agent_id'),
    closed_at = sqlc.arg('closed_at'),
    version = version + 1
WHERE id = sqlc.arg('id')
  AND project_id = sqlc.arg('project_id')
  AND status = 'resolved'
  AND deleted_at IS NULL AND version = sqlc.arg('version')
RETURNING *;

-- name: ReactivateBug :one
UPDATE bug SET
    status = 'active',
    external_assignee = '', external_resolver = '', external_closer = '',
    assignee_kind = sqlc.narg(assignee_kind),
    assignee_user_id = sqlc.narg(assignee_user_id),
    assignee_agent_id = sqlc.narg(assignee_agent_id),
    confirmed_at = NULL, confirmed_by = NULL, confirmer_agent_id = NULL,
    fixed_version_id = NULL,
    resolution = '',
    duplicate_of = NULL,
    resolved_by = NULL,
    resolver_kind = NULL,
    resolver_agent_id = NULL,
    resolved_at = NULL,
    closed_by = NULL,
    closer_agent_id = NULL,
    closed_at = NULL,
    activations = activations + 1,
    version = version + 1
WHERE id = sqlc.arg('id')
  AND project_id = sqlc.arg('project_id')
  AND status IN ('resolved', 'closed')
  AND deleted_at IS NULL AND version = sqlc.arg('version')
RETURNING *;

-- name: ListOpenSevereBugs :many
SELECT id, code, requirement_id
FROM bug
WHERE project_id = sqlc.arg('project_id')
  AND deleted_at IS NULL AND severity <= 2
  AND status <> 'closed'
ORDER BY number;

-- name: ListResolvedBugs :many
-- Resolved bugs that are not closed yet, for the requirements a review covers.
SELECT b.code, r.code AS requirement_code
FROM bug b
JOIN requirement r ON r.id = b.requirement_id
WHERE b.project_id = sqlc.arg('project_id')
  AND b.deleted_at IS NULL AND b.status = 'resolved'
  AND b.requirement_id = ANY(sqlc.arg('requirement_ids')::uuid[])
ORDER BY r.number, b.number;

-- name: ConfirmBug :one
UPDATE bug SET confirmed_at = now(), confirmed_by = sqlc.narg(confirmed_by),
    confirmer_agent_id = sqlc.narg(confirmer_agent_id), version = version + 1
WHERE project_id = sqlc.arg(project_id) AND id = sqlc.arg(id) AND version = sqlc.arg(version)
  AND deleted_at IS NULL AND status = 'active' AND confirmed_at IS NULL
RETURNING *;

-- name: LinkConvertedRequirement :execrows
UPDATE bug SET converted_requirement_id = sqlc.arg(requirement_id)::uuid, version = version + 1
WHERE project_id = sqlc.arg(project_id) AND id = sqlc.arg(id) AND version = sqlc.arg(version)
  AND deleted_at IS NULL AND converted_requirement_id IS NULL;

-- name: CopyBugAttachments :exec
INSERT INTO attachment (project_id, object_type, object_id, filename, content_type, size_bytes, sha256, uploader_id)
SELECT a.project_id, sqlc.arg(target_type)::text, sqlc.arg(target_id)::uuid, a.filename, a.content_type,
       a.size_bytes, a.sha256, sqlc.arg(uploader_id)::uuid
FROM attachment a
WHERE a.project_id = sqlc.arg(project_id) AND a.object_type = 'bug' AND a.object_id = sqlc.arg(bug_id) AND a.deleted_at IS NULL;
