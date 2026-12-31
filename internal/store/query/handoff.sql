-- name: UpdateHandoff :one
UPDATE requirement SET product_id = $2, developer_id = $3, tester_id = $4,
    handoff = $5, handoff_note = $6, test_environment = $7, row_version = row_version + 1
WHERE id = $1 AND row_version = $8 AND deleted_at IS NULL AND closed_at IS NULL
RETURNING *;

-- name: MyHandoffs :many
SELECT r.id, r.code, r.name, p.code AS project_code, p.name AS project_name, r.due_on,
    CASE WHEN r.handoff <> '' THEN r.handoff
         WHEN qa.status = 'in_progress' THEN 'ready'
         ELSE 'development' END::text AS status
FROM requirement r
JOIN project p ON p.id = r.project_id AND p.status = 'active'
JOIN version v ON v.id = r.version_id AND v.status <> 'closed'
JOIN member m ON m.project_id = p.id AND m.user_id = $1 AND m.status = 'active'
JOIN requirement_phase qa ON qa.requirement_id = r.id AND qa.phase = 'testing'
WHERE r.closed_at IS NULL AND r.deleted_at IS NULL
  AND (r.product_id = $1 OR r.tester_id = $1 OR r.developer_id = $1)
  AND ((r.handoff = '' AND r.developer_id = $1 AND m.role IN ('manager','developer','tester') AND qa.status IN ('not_started','in_progress'))
    OR (qa.status = 'in_progress' AND (
      (r.handoff = 'returned' AND r.developer_id = $1 AND m.role IN ('manager','developer','tester'))
      OR (r.handoff IN ('pending','retest','testing') AND r.tester_id = $1 AND m.role IN ('manager','developer','tester'))
      OR (r.handoff = 'verified' AND r.product_id = $1 AND m.role IN ('manager','product'))
    )))
ORDER BY r.updated_at DESC, r.id;
