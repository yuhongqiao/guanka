-- name: InsertPlanChange :one
INSERT INTO plan_change (project_id, version_id, phase, old_planned, new_planned, reason, changed_by)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: ListPlanChanges :many
SELECT pc.id, pc.project_id, pc.version_id, pc.phase, pc.old_planned, pc.new_planned, pc.reason,
    pc.changed_by, pc.created_at, u.name AS changed_by_name
FROM plan_change pc
JOIN "user" u ON u.id = pc.changed_by
WHERE pc.version_id = $1 AND pc.project_id = $2
ORDER BY pc.created_at DESC, pc.id DESC;

-- name: CountPlanChangesForVersion :one
SELECT count(*)::bigint FROM plan_change WHERE version_id = $1;

-- name: CountRequirementsForVersion :one
SELECT count(*)::bigint FROM requirement WHERE version_id = $1;

-- name: CountReleasedForVersion :one
SELECT count(*)::bigint
FROM requirement r
JOIN requirement_phase rp ON rp.requirement_id = r.id AND rp.phase = 'release' AND rp.status = 'passed'
WHERE r.version_id = $1;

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
WHERE r.version_id = $1 AND b.status = 'open'
ORDER BY r.code, b.started_on, b.id;

-- name: ListVersionDependencies :many
SELECT r.id AS requirement_id, d.name, d.party, d.status, d.needed
FROM dependency d
JOIN dependency_requirement dr ON dr.dependency_id = d.id
JOIN requirement r ON r.id = dr.requirement_id
WHERE r.version_id = $1
ORDER BY r.code, d.name, d.id;

-- name: ListVersionConditionalReviews :many
SELECT ri.requirement_id, rev.issues, rev.deadline
FROM review rev
JOIN review_item ri ON ri.review_id = rev.id
JOIN requirement r ON r.id = ri.requirement_id
WHERE r.version_id = $1 AND rev.status = 'conditional'
ORDER BY rev.created_at, r.code;

-- name: ListVersionArtifactLinks :many
SELECT ri.requirement_id, ri.artifact_links
FROM review_item ri
JOIN review rev ON rev.id = ri.review_id
JOIN requirement r ON r.id = ri.requirement_id
WHERE r.version_id = $1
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
WHERE r.version_id = $1
  AND d.result = 'success'
  AND e.deployed_commit <> ''
  AND d.commit_ref = e.deployed_commit
ORDER BY dr.requirement_id, e.id, d.deployed_at DESC, d.id DESC;
