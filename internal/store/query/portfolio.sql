-- Facts for the workbench and the project overview. Health itself is computed in domain.

-- name: OpenBlockerStarts :many
SELECT b.project_id, b.started_on, b.dependency_id,
    d.agreed_on, coalesce(d.status, '')::text AS dependency_status
FROM blocker b
LEFT JOIN dependency d ON d.id = b.dependency_id
WHERE b.status = 'open' AND b.project_id = ANY(sqlc.arg('project_ids')::uuid[]);

-- name: DependencyDates :many
SELECT project_id, agreed_on, status
FROM dependency
WHERE project_id = ANY(sqlc.arg('project_ids')::uuid[]);

-- name: UnclosedBugCounts :many
SELECT project_id, severity, count(*)::bigint AS total
FROM bug
WHERE deleted_at IS NULL AND status <> 'closed' AND severity IN (1, 2)
  AND project_id = ANY(sqlc.arg('project_ids')::uuid[])
GROUP BY project_id, severity;

-- name: OpenVersions :many
SELECT id, project_id, code, created_at
FROM version
WHERE status = 'open' AND project_id = ANY(sqlc.arg('project_ids')::uuid[])
ORDER BY created_at DESC, id DESC;

-- name: VersionPhasePlans :many
SELECT version_id, phase, planned_on
FROM version_phase
WHERE version_id = ANY(sqlc.arg('version_ids')::uuid[]);

-- name: RequirementPhaseFacts :many
SELECT r.version_id, r.id AS requirement_id, rp.phase, rp.status,
    r.appended, r.exempt_phases
FROM requirement_phase rp
JOIN requirement r ON r.id = rp.requirement_id
WHERE r.deleted_at IS NULL AND r.closed_at IS NULL AND r.version_id = ANY(sqlc.arg('version_ids')::uuid[]);

-- name: OverdueTaskCounts :many
SELECT v.project_id, count(*)::bigint AS total
FROM task t
JOIN version v ON v.id = t.version_id
WHERE v.id = ANY(sqlc.arg('version_ids')::uuid[])
  AND t.due_on IS NOT NULL
  AND t.due_on < sqlc.arg('today')::date
  AND t.status IN ('not_started', 'in_progress')
GROUP BY v.project_id;

-- name: PendingReviewCounts :many
SELECT v.project_id, count(*)::bigint AS total
FROM review r
JOIN version v ON v.id = r.version_id
WHERE v.id = ANY(sqlc.arg('version_ids')::uuid[]) AND r.status = 'pending'
GROUP BY v.project_id;

-- name: LastProjectActivity :many
-- DISTINCT ON keeps created_at as a timestamp instead of an untyped max().
SELECT DISTINCT ON (project_id) project_id, created_at AS last_at
FROM activity
WHERE project_id = ANY(sqlc.arg('project_ids')::uuid[])
ORDER BY project_id, created_at DESC, id DESC;

-- name: MyTasks :many
SELECT
    t.id,
    t.updated_at,
    t.version AS row_version,
    t.code,
    t.name,
    t.status,
    t.due_on,
    p.code AS project_code,
    p.name AS project_name
FROM task t
JOIN version v ON v.id = t.version_id
JOIN project p ON p.id = v.project_id
JOIN member m ON m.project_id = p.id AND m.kind = 'human' AND m.user_id = sqlc.arg('user_id') AND m.status = 'active'
WHERE t.assignee_kind = 'human'
  AND p.status = 'active' AND v.status <> 'closed'
  AND t.assignee_user_id = sqlc.arg('user_id')
  AND t.status IN ('not_started', 'in_progress')
  AND (
    sqlc.arg('current_only')::bool = false
    OR EXISTS (SELECT 1 FROM sprint s WHERE s.id = t.sprint_id AND s.status = 'active')
  )
ORDER BY t.due_on NULLS LAST, t.created_at, t.id;

-- name: ClaimableTasks :many
-- Tasks in an active sprint with nobody assigned, in a project this person can work.
SELECT
    t.id,
    t.code,
    t.name,
    t.status,
    t.due_on,
    p.code AS project_code,
    p.name AS project_name,
    CASE WHEN rp.status = 'blocked' THEN true ELSE false END AS blocked,
    COALESCE(b.summary, '') AS block_reason
FROM task t
JOIN version v ON v.id = t.version_id
JOIN project p ON p.id = v.project_id AND p.status = 'active'
JOIN sprint s ON s.id = t.sprint_id AND s.status = 'active'
JOIN member m ON m.project_id = p.id
    AND m.kind = 'human'
    AND m.user_id = sqlc.arg('user_id')
    AND m.status = 'active'
    AND (
        m.role IN ('manager', 'developer', 'tester')
        OR (m.role = 'business' AND t.phase = 'testing')
    )
LEFT JOIN requirement_phase rp ON rp.requirement_id = t.requirement_id AND rp.phase = t.phase
LEFT JOIN blocker b ON b.id = rp.blocker_id
WHERE t.assignee_kind IS NULL
  AND t.assignee_user_id IS NULL
  AND t.assignee_agent_id IS NULL
  AND t.status = 'not_started'
ORDER BY CASE WHEN rp.status = 'blocked' THEN 1 ELSE 0 END, p.code, t.due_on NULLS LAST, t.created_at, t.id;

-- name: MyBugs :many
-- Only the current repair cycle can move a fix from the resolver to the verifier.
WITH work AS (
    SELECT b.id, b.code, b.project_id, b.title, b.status, b.due_on, b.updated_at, b.version,
        b.assignee_user_id, b.assignee_agent_id, b.resolved_by, b.resolver_agent_id, b.resolution,
        p.code AS project_code, p.name AS project_name, live.environments,
        (b.status = 'resolved' AND b.resolution = 'fixed' AND live.environments IS NULL) AS waiting
    FROM bug b
    JOIN project p ON p.id = b.project_id AND p.status = 'active'
    JOIN member m ON m.project_id = p.id AND m.user_id = sqlc.arg(owner_id)::uuid AND m.status = 'active'
    LEFT JOIN LATERAL (
        SELECT string_agg(e.name, '、' ORDER BY e.name) AS environments
        FROM live_bug_release l JOIN environment e ON e.id = l.environment_id
        WHERE l.bug_id = b.id AND e.purpose <> 'development' AND b.resolution = 'fixed'
    ) live ON true
    WHERE b.deleted_at IS NULL AND b.status IN ('active', 'resolved')
      AND (sqlc.narg(project_scope)::uuid IS NULL OR p.id = sqlc.narg(project_scope))
      AND (b.assignee_user_id = sqlc.arg(owner_id) OR b.resolved_by = sqlc.arg(owner_id)
           OR b.assignee_agent_id IS NOT NULL OR b.resolver_agent_id IS NOT NULL)
)
SELECT w.id, w.code, w.title, w.due_on, w.updated_at, w.version AS row_version,
    w.project_code, w.project_name, coalesce(ag.name,'')::text AS agent_name,
    coalesce(w.environments,'')::text AS environments,
    CASE WHEN w.status = 'active' THEN 'active' WHEN w.waiting THEN 'release'
         WHEN w.resolution = 'fixed' THEN 'verify' ELSE 'confirm' END::text AS status
FROM work w
LEFT JOIN agent ag ON ag.id = CASE WHEN w.waiting THEN w.resolver_agent_id ELSE w.assignee_agent_id END
    AND ag.project_id = w.project_id AND ag.enabled
WHERE (sqlc.narg(agent_scope)::uuid IS NULL AND
       CASE WHEN w.waiting THEN w.resolved_by ELSE w.assignee_user_id END = sqlc.arg(owner_id)::uuid)
   OR (ag.owner_id = sqlc.arg(owner_id)::uuid
       AND (sqlc.narg(agent_scope) IS NULL OR ag.id = sqlc.narg(agent_scope))
       AND EXISTS (SELECT 1 FROM member am WHERE am.project_id = w.project_id AND am.agent_id = ag.id AND am.status = 'active'))
ORDER BY w.due_on NULLS LAST, w.updated_at DESC, w.id;

-- name: MyReviews :many
SELECT
    r.id,
    r.phase,
    r.status,
    v.code AS version_code,
    p.code AS project_code,
    p.name AS project_name,
    coalesce((
        SELECT req.code
        FROM review_item ri
        JOIN requirement req ON req.id = ri.requirement_id
        WHERE ri.review_id = r.id
        ORDER BY req.code
        LIMIT 1
    ), '')::text AS requirement_code,
    (
        SELECT count(*)::bigint
        FROM review_item ri
        WHERE ri.review_id = r.id
    ) AS requirement_count,
    r.created_at,
    CASE
        WHEN r.applicant_kind = 'human' THEN coalesce(applicant.name, '')
        ELSE coalesce(applicant_agent.name, '')
    END::text AS applicant_name
FROM review r
JOIN version v ON v.id = r.version_id
JOIN project p ON p.id = v.project_id
JOIN phase_config pc ON pc.project_id = p.id AND pc.phase = r.phase
JOIN phase_approver pa ON pa.phase_config_id = pc.id AND pa.user_id = sqlc.arg('user_id')
JOIN member m ON m.project_id = p.id AND m.kind = 'human' AND m.user_id = sqlc.arg('user_id')
    AND m.status = 'active' AND m.role <> 'guest'
JOIN "user" u ON u.id = sqlc.arg('user_id') AND u.status = 'active'
LEFT JOIN review_vote vote ON vote.review_id = r.id AND vote.user_id = sqlc.arg('user_id')
LEFT JOIN "user" applicant ON applicant.id = r.applicant_user_id
LEFT JOIN agent applicant_agent ON applicant_agent.id = r.applicant_agent_id
WHERE r.status = 'pending' AND vote.id IS NULL AND p.status = 'active'
ORDER BY r.created_at, r.id;

-- name: MyPendingCases :many
SELECT
    c.id,
    c.code,
    c.title,
    tr.code AS run_code,
    tr.ends_on,
    p.code AS project_code,
    p.name AS project_name
FROM test_run_case rc
JOIN test_run tr ON tr.id = rc.run_id
JOIN test_case c ON c.id = rc.case_id
JOIN project p ON p.id = tr.project_id
JOIN member m ON m.project_id = p.id AND m.kind = 'human' AND m.user_id = sqlc.arg('user_id') AND m.status = 'active'
WHERE rc.result = 'pending' AND p.status = 'active'
  AND (tr.owner_id = sqlc.arg('user_id') OR rc.executor_user_id = sqlc.arg('user_id'))
ORDER BY tr.ends_on NULLS LAST, c.code;

-- name: MyOpenBlockers :many
SELECT b.id, b.summary, b.started_on, p.code AS project_code, p.name AS project_name
FROM blocker b
JOIN project p ON p.id = b.project_id
JOIN member m ON m.project_id = p.id AND m.kind = 'human' AND m.user_id = sqlc.arg('user_id') AND m.status = 'active'
WHERE b.status = 'open' AND p.status = 'active'
  AND EXISTS (
    SELECT 1 FROM activity a
    WHERE a.object_type = 'blocker' AND a.object_id = b.id
      AND a.action = 'blocker.reported'
      AND a.actor_kind = 'human' AND a.actor_user_id = sqlc.arg('user_id')
  )
ORDER BY b.started_on, b.id;

-- name: MyAgentTasks :many
SELECT
    t.id,
    t.updated_at,
    t.version AS row_version,
    (coalesce(req.code, v.code) || '/' || t.code)::text AS task_ref,
    t.code,
    t.name,
    t.status,
    t.due_on,
    p.code AS project_code,
    p.name AS project_name,
    ag.name AS agent_name
FROM task t
JOIN version v ON v.id = t.version_id
JOIN project p ON p.id = v.project_id
JOIN agent ag ON ag.id = t.assignee_agent_id
LEFT JOIN requirement req ON req.id = t.requirement_id
JOIN member am ON am.project_id = p.id AND am.agent_id = ag.id AND am.status = 'active'
JOIN member m ON m.project_id = p.id AND m.kind = 'human' AND m.user_id = sqlc.arg('user_id') AND m.status = 'active'
WHERE t.assignee_kind = 'agent'
  AND p.status = 'active' AND v.status <> 'closed' AND ag.enabled
  AND (sqlc.narg(project_scope)::uuid IS NULL OR p.id = sqlc.narg(project_scope))
  AND (sqlc.narg(agent_scope)::uuid IS NULL OR ag.id = sqlc.narg(agent_scope))
  AND ag.owner_id = sqlc.arg('user_id')
  AND t.status = 'in_progress'
ORDER BY t.due_on NULLS LAST, t.created_at, t.id;

-- name: ListMyActivity :many
SELECT
    a.id,
    a.actor_kind,
    a.action,
    a.object_type,
    a.object_id,
    a.detail,
    a.created_at,
    coalesce(u.name, '')::text AS actor_name,
    coalesce(ag.name, '')::text AS agent_name,
    coalesce(owner.name, '')::text AS owner_name,
    p.code AS project_code
FROM activity a
JOIN project p ON p.id = a.project_id
JOIN member m ON m.project_id = p.id AND m.user_id = sqlc.arg('user_id') AND m.status = 'active'
LEFT JOIN "user" u ON u.id = a.actor_user_id
LEFT JOIN agent ag ON ag.id = a.actor_agent_id
LEFT JOIN "user" owner ON owner.id = ag.owner_id
WHERE a.actor_user_id = sqlc.arg('user_id') OR ag.owner_id = sqlc.arg('user_id')
ORDER BY a.created_at DESC, a.id DESC
LIMIT sqlc.arg('row_limit');
