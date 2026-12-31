-- name: InsertPlanChange :one
INSERT INTO plan_change (project_id, version_id, phase, old_planned, new_planned, reason, changed_by)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: InsertMilestonePlanChange :one
INSERT INTO plan_change (
    project_id, version_id, phase, old_planned, new_planned, reason, changed_by,
    kind, milestone_id, milestone_code, milestone_name
) VALUES (
    $1, $2, '', $3, $4, $5, $6, 'milestone', $7, $8, $9
)
RETURNING *;

-- name: InsertScopePlanChange :one
INSERT INTO plan_change (
    project_id, version_id, phase, reason, changed_by, kind, scope_action, from_version_id, to_version_id, from_kind, archive_change
) VALUES (
    $1, $2, '', $3, $4, 'scope', $5, $6, $7, $8, $9
)
RETURNING *;

-- name: InsertPlanChangeRequirement :exec
INSERT INTO plan_change_requirement (plan_change_id, requirement_id) VALUES ($1, $2);

-- name: ListPlanChangeRequirements :many
SELECT pcr.plan_change_id, r.code
FROM plan_change_requirement pcr
JOIN requirement r ON r.id = pcr.requirement_id
WHERE pcr.plan_change_id = ANY(sqlc.arg('ids')::uuid[])
ORDER BY r.number;

-- name: ListPlanChanges :many
SELECT pc.id, pc.project_id, pc.version_id, pc.phase, pc.old_planned, pc.new_planned, pc.reason,
    pc.changed_by, pc.created_at, pc.kind, pc.scope_action, pc.from_version_id, pc.to_version_id, pc.from_kind, pc.archive_change,
    pc.milestone_id, pc.milestone_code, pc.milestone_name,
    u.name AS changed_by_name,
    coalesce(fv.code, '')::text AS from_version_code,
    coalesce(tv.code, '')::text AS to_version_code
FROM plan_change pc
JOIN "user" u ON u.id = pc.changed_by
LEFT JOIN version fv ON fv.id = pc.from_version_id
LEFT JOIN version tv ON tv.id = pc.to_version_id
WHERE pc.version_id = $1 AND pc.project_id = $2
ORDER BY pc.created_at DESC, pc.id DESC;

-- name: ListScopeRemovals :many
SELECT r.code, r.name, pc.reason, pc.created_at, pc.archive_change, coalesce(tv.code, '')::text AS to_version
FROM plan_change pc
JOIN plan_change_requirement pcr ON pcr.plan_change_id = pc.id
JOIN requirement r ON r.id = pcr.requirement_id
LEFT JOIN version tv ON tv.id = pc.to_version_id
WHERE pc.version_id = $1 AND pc.kind = 'scope' AND pc.scope_action = 'remove'
ORDER BY pc.created_at, r.number;

-- name: ListOpenBugsForVersion :many
SELECT DISTINCT b.code, b.title, b.number
FROM bug b
LEFT JOIN requirement r ON r.id = b.requirement_id
WHERE b.deleted_at IS NULL AND b.status <> 'closed'
  AND (b.found_version_id = $1 OR r.version_id = $1)
ORDER BY b.number;

-- name: ListOpenDependenciesForVersion :many
SELECT DISTINCT d.id, d.name, d.status, d.needed
FROM dependency d
JOIN dependency_requirement dr ON dr.dependency_id = d.id
JOIN requirement r ON r.id = dr.requirement_id
WHERE r.deleted_at IS NULL AND r.closed_at IS NULL AND r.version_id = $1 AND d.status NOT IN ('done', 'wont')
ORDER BY d.name, d.id;

-- name: CountPlanChangesForVersion :one
SELECT count(*)::bigint FROM plan_change WHERE version_id = $1;

-- name: CountRequirementsForVersion :one
SELECT count(*)::bigint FROM requirement WHERE closed_at IS NULL AND deleted_at IS NULL AND version_id = $1;

-- name: CountReleasedForVersion :one
SELECT count(*)::bigint
FROM requirement r
JOIN requirement_phase rp ON rp.requirement_id = r.id AND rp.phase = 'release' AND rp.status = 'passed'
WHERE r.deleted_at IS NULL AND r.closed_at IS NULL AND r.version_id = $1;

-- name: ListTaskEvidenceForVersion :many
SELECT requirement_id, phase, status, evidence
FROM task
WHERE version_id = $1 AND requirement_id IS NOT NULL
ORDER BY number;

-- name: ListOpenBlockersByRequirement :many
SELECT r.id AS requirement_id, b.summary, b.waiting_on
FROM blocker b
JOIN blocker_requirement br ON br.blocker_id = b.id
JOIN requirement r ON r.id = br.requirement_id
WHERE r.deleted_at IS NULL AND r.closed_at IS NULL AND r.version_id = $1 AND b.status = 'open'
ORDER BY r.code, b.started_on, b.id;

-- name: ListVersionDependencies :many
SELECT r.id AS requirement_id, d.name, d.party, d.status, d.needed
FROM dependency d
JOIN dependency_requirement dr ON dr.dependency_id = d.id
JOIN requirement r ON r.id = dr.requirement_id
WHERE r.deleted_at IS NULL AND r.closed_at IS NULL AND r.version_id = $1
ORDER BY r.code, d.name, d.id;

-- name: ListVersionConditionalReviews :many
SELECT ri.requirement_id, rev.issues, rev.deadline
FROM review rev
JOIN review_item ri ON ri.review_id = rev.id
JOIN requirement r ON r.id = ri.requirement_id
WHERE r.deleted_at IS NULL AND r.closed_at IS NULL AND r.version_id = $1 AND rev.status = 'conditional'
ORDER BY rev.created_at, r.code;

-- name: ListVersionArtifactLinks :many
SELECT ri.requirement_id, ri.artifact_links
FROM review_item ri
JOIN review rev ON rev.id = ri.review_id
JOIN requirement r ON r.id = ri.requirement_id
WHERE r.deleted_at IS NULL AND r.closed_at IS NULL AND r.version_id = $1
ORDER BY rev.created_at, r.code;

-- name: ListVersionLiveDeployments :many
SELECT DISTINCT ON (dr.requirement_id, e.id)
    dr.requirement_id,
    e.name AS environment_name,
    e.purpose,
    d.deployed_at
FROM deployment d
JOIN environment e ON e.id = d.environment_id AND e.project_id = d.project_id
JOIN deployment_requirement dr ON dr.deployment_id = d.id
JOIN requirement r ON r.id = dr.requirement_id
WHERE r.deleted_at IS NULL AND r.closed_at IS NULL AND r.version_id = $1
  AND d.result = 'success'
  AND e.deployed_commit <> ''
  AND d.commit_ref = e.deployed_commit
ORDER BY dr.requirement_id, e.id, d.deployed_at DESC, d.id DESC;
