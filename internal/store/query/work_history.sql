-- name: MyWorkHistory :many
-- Aggregate only intentional handoffs and outcomes. Edits, mentions and views are not work receipts.
WITH events AS (
    SELECT a.project_id, a.object_type, a.object_id, a.created_at, a.id,
        CASE WHEN a.action = 'requirement.handoff' THEN a.detail->>'action' ELSE a.action END AS outcome
    FROM activity a
    JOIN member m ON m.project_id = a.project_id AND m.user_id = sqlc.arg(person)::uuid AND m.status = 'active'
    WHERE a.actor_kind = 'human' AND a.actor_user_id = sqlc.arg(person)
      AND (sqlc.arg(project_code)::text = '' OR a.project_id = (SELECT id FROM project WHERE code = sqlc.arg(project_code)))
      AND a.object_id IS NOT NULL
      AND CASE WHEN sqlc.arg(initiated)::boolean
        THEN a.action IN ('requirement.registered', 'bug.reported', 'task.created')
        ELSE a.action IN ('bug.resolved','bug.reactivated','bug.closed','task.completed','task.cancelled','requirement.closed')
          OR (a.action = 'requirement.handoff' AND a.detail->>'action' IN ('submit','return','pass','accept'))
      END
), last_action AS (
    SELECT e.project_id, e.object_type, e.object_id, max(e.created_at)::timestamptz AS acted_at,
        count(*)::int AS times,
        (array_agg(e.outcome ORDER BY e.created_at DESC, e.id DESC))[1]::text AS outcome
    FROM events e
    GROUP BY e.project_id, e.object_type, e.object_id
), work AS (
    SELECT p.id AS project_id, p.code AS project_code, p.name AS project_name, p.status AS project_status,
        h.acted_at, h.times, h.outcome,
        CASE WHEN h.object_type = 'requirement' THEN 'handoff' ELSE h.object_type END::text AS kind,
        coalesce(b.id, r.id, t.id)::uuid AS item_id,
        coalesce(b.code, r.code, t.code)::text AS code,
        coalesce(b.title, r.name, t.name)::text AS title,
        b.resolution, b.resolved_by, b.resolver_agent_id,
        coalesce(b.assignee_user_id, t.assignee_user_id) AS assignee_user_id,
        coalesce(b.assignee_agent_id, t.assignee_agent_id) AS assignee_agent_id,
        r.product_id, r.tester_id, r.developer_id, r.test_environment,
        coalesce(r.version_id, t.version_id) AS version_id,
        CASE WHEN r.closed_at IS NOT NULL THEN 'closed'
             WHEN r.id IS NOT NULL AND r.version_id IS NULL THEN 'backlog'
             ELSE coalesce(b.status, t.status, nullif(r.handoff,''), 'open') END::text AS status
    FROM last_action h
    JOIN project p ON p.id = h.project_id
    LEFT JOIN bug b ON h.object_type = 'bug' AND b.id = h.object_id AND b.project_id = p.id AND b.deleted_at IS NULL
    LEFT JOIN requirement r ON h.object_type = 'requirement' AND r.id = h.object_id AND r.project_id = p.id AND r.deleted_at IS NULL
    LEFT JOIN task t ON h.object_type = 'task' AND t.id = h.object_id
        AND EXISTS (SELECT 1 FROM version v WHERE v.id = t.version_id AND v.project_id = p.id)
    WHERE b.id IS NOT NULL OR r.id IS NOT NULL OR t.id IS NOT NULL
), page AS (
    SELECT w.*, count(*) OVER () AS total
    FROM work w
    WHERE (sqlc.arg(category)::text = '' OR w.kind = sqlc.arg(category))
      AND (sqlc.arg(search)::text = '' OR strpos(lower(w.code || ' ' || w.title),lower(sqlc.arg(search))) > 0)
    ORDER BY w.acted_at DESC, w.item_id
    LIMIT sqlc.arg(row_limit) OFFSET sqlc.arg(row_offset)
), step AS (
    -- The last action belongs to the reader. The current handler belongs to the original record.
    SELECT w.*, live.environments, v.status AS version_status, qa.status AS qa_status,
        CASE WHEN w.kind = 'bug' AND w.status = 'resolved' THEN
               CASE WHEN w.resolution <> 'fixed' THEN 'confirm'
                    WHEN live.environments IS NULL THEN 'release' ELSE 'verify' END
             WHEN w.kind = 'handoff' AND w.status = 'open' AND qa.status = 'in_progress' THEN 'ready'
             WHEN w.kind = 'handoff' AND w.status = 'open' AND qa.status = 'not_started' THEN 'development'
             ELSE w.status END::text AS current_step
    FROM page w
    LEFT JOIN version v ON v.project_id = w.project_id AND v.id = w.version_id
    LEFT JOIN requirement_phase qa ON w.kind = 'handoff' AND qa.requirement_id = w.item_id AND qa.phase = 'testing'
    LEFT JOIN LATERAL (
        SELECT string_agg(e.name, '、' ORDER BY e.name) AS environments
        FROM live_bug_release l JOIN environment e ON e.id = l.environment_id
        WHERE w.kind = 'bug' AND w.status = 'resolved' AND l.bug_id = w.item_id AND e.purpose <> 'development'
    ) live ON true
)
SELECT s.project_code, s.project_name, s.acted_at, s.times, s.outcome, s.kind,
    s.item_id, s.code, s.title, s.current_step AS status, s.total,
    coalesce(u.name, a.name, '')::text AS handler,
    (a.id IS NOT NULL)::boolean AS handler_agent,
    coalesce(s.environments, s.test_environment, '')::text AS environment
FROM step s
LEFT JOIN member m ON m.project_id = s.project_id AND m.status = 'active'
  AND s.project_status = 'active' AND coalesce(s.version_status, '') <> 'closed'
  AND (m.user_id = CASE
        WHEN s.current_step = 'release' THEN s.resolved_by
        WHEN s.current_step IN ('active','verify','confirm','not_started','in_progress') THEN s.assignee_user_id
        WHEN s.current_step = 'development' THEN s.developer_id
        WHEN s.qa_status = 'in_progress' THEN CASE
            WHEN s.current_step IN ('ready','returned') THEN s.developer_id
            WHEN s.current_step IN ('pending','testing','retest') THEN s.tester_id
            WHEN s.current_step = 'verified' THEN s.product_id END END
    OR m.agent_id = CASE
        WHEN s.current_step = 'release' THEN s.resolver_agent_id
        WHEN s.current_step IN ('active','verify','confirm','in_progress') THEN s.assignee_agent_id END)
LEFT JOIN "user" u ON u.id = m.user_id AND u.status = 'active'
LEFT JOIN agent a ON a.id = m.agent_id AND a.project_id = s.project_id AND a.enabled
ORDER BY s.acted_at DESC, s.item_id;
