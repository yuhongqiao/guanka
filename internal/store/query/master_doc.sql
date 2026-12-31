-- name: GetMasterDocByKind :one
SELECT * FROM master_doc WHERE project_id = $1 AND kind = $2;

-- name: InsertMasterDoc :one
INSERT INTO master_doc (project_id, kind) VALUES ($1, $2) RETURNING *;

-- name: LockMasterDoc :one
SELECT * FROM master_doc WHERE id = $1 FOR UPDATE;

-- name: ListMasterDocsByProject :many
SELECT * FROM master_doc WHERE project_id = $1 ORDER BY kind;

-- name: LatestMasterVersion :one
SELECT * FROM master_doc_version WHERE doc_id = $1 ORDER BY number DESC LIMIT 1;

-- name: GetMasterVersionByNumber :one
SELECT * FROM master_doc_version WHERE doc_id = $1 AND number = $2;

-- name: ListMasterVersions :many
SELECT * FROM master_doc_version WHERE doc_id = $1 ORDER BY number;

-- name: InsertMasterVersion :one
INSERT INTO master_doc_version (
    doc_id, project_id, number, format, body, file_name, file_size, file_hash, media_type,
    note, requirements, submitter_kind, submitter_user_id, submitter_agent_id
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9,
    $10, $11, $12, $13, $14
) RETURNING *;

-- name: InsertBaseline :one
INSERT INTO baseline (
    project_id, version_id, name, trigger, actor_kind, actor_user_id, actor_agent_id,
    requirements_snapshot, testing_snapshot
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9
) RETURNING *;

-- name: InsertBaselineDoc :exec
INSERT INTO baseline_doc (baseline_id, kind, version_number) VALUES ($1, $2, $3);

-- name: ListBaselinesByProject :many
SELECT * FROM baseline WHERE project_id = $1 ORDER BY created_at, id;

-- name: GetBaselineInProject :one
SELECT * FROM baseline WHERE id = $1 AND project_id = $2;

-- name: GetBaselineByName :one
SELECT * FROM baseline WHERE project_id = $1 AND name = $2;

-- name: FindBaselineByTrigger :one
SELECT * FROM baseline WHERE version_id = $1 AND trigger = $2;

-- name: LatestBaselineForVersion :one
SELECT * FROM baseline WHERE version_id = $1 ORDER BY created_at DESC, id DESC LIMIT 1;

-- name: ListBaselineDocs :many
SELECT * FROM baseline_doc WHERE baseline_id = $1;

-- name: BaselineNameTaken :one
SELECT EXISTS (SELECT 1 FROM baseline WHERE project_id = $1 AND name = $2) AS taken;

-- name: InsertReviewMaster :exec
INSERT INTO review_master_version (review_id, kind, version_number) VALUES ($1, $2, $3);

-- name: ListReviewMaster :many
SELECT * FROM review_master_version WHERE review_id = $1;

-- name: ListRequirementNodes :many
SELECT r.id, r.code, r.name, r.number, r.version_id, r.related_requirement_id, r.relation,
       rp.phase, rp.status
FROM requirement r
JOIN requirement_phase rp ON rp.requirement_id = r.id
WHERE r.deleted_at IS NULL AND r.closed_at IS NULL AND r.project_id = $1
ORDER BY r.number, rp.phase;

-- name: ListReleasedRequirements :many
-- Requirements whose release gate has passed, in every version of the project.
SELECT r.code, r.name, v.code AS version_code
FROM requirement r
JOIN version v ON v.id = r.version_id
JOIN requirement_phase rp ON rp.requirement_id = r.id AND rp.phase = 'release' AND rp.status = 'passed'
WHERE r.project_id = $1
ORDER BY v.code, r.number, r.code;
