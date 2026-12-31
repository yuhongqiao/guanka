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
    SELECT p.code AS project_code, p.name AS project_name, h.acted_at, h.times, h.outcome,
        CASE WHEN h.object_type = 'requirement' THEN 'handoff' ELSE h.object_type END::text AS kind,
        coalesce(b.id, r.id, t.id)::uuid AS item_id,
        coalesce(b.code, r.code, t.code)::text AS code,
        coalesce(b.title, r.name, t.name)::text AS title,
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
)
SELECT w.*, count(*) OVER () AS total
FROM work w
WHERE (sqlc.arg(category)::text = '' OR w.kind = sqlc.arg(category))
  AND (sqlc.arg(search)::text = '' OR strpos(lower(w.code || ' ' || w.title),lower(sqlc.arg(search))) > 0)
ORDER BY w.acted_at DESC, w.item_id
LIMIT sqlc.arg(row_limit) OFFSET sqlc.arg(row_offset);
