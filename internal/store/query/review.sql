-- name: InsertReview :one
INSERT INTO review (
    version_id, phase, applicant_kind, applicant_user_id, applicant_agent_id, self_check, status
) VALUES (
    $1, $2, $3, $4, $5, $6, 'pending'
)
RETURNING *;

-- name: InsertReviewItem :exec
INSERT INTO review_item (review_id, requirement_id, artifact_links, snapshot)
VALUES ($1, $2, $3, $4);

-- name: LockReview :one
SELECT r.*
FROM review r
JOIN version v ON v.id = r.version_id
WHERE r.id = $1 AND v.project_id = $2
FOR UPDATE;

-- name: GetReviewInProject :one
SELECT r.*
FROM review r
JOIN version v ON v.id = r.version_id
WHERE r.id = $1 AND v.project_id = $2;

-- name: ListReviewItems :many
SELECT ri.review_id, ri.requirement_id, ri.artifact_links, ri.snapshot, req.code, req.name, req.acceptance,
       req.created_at, req.affected_docs
FROM review_item ri
JOIN requirement req ON req.id = ri.requirement_id
WHERE ri.review_id = $1
ORDER BY req.number;

-- name: InsertReviewVote :one
INSERT INTO review_vote (
    review_id, user_id, conclusion, comment, checks, issues, deadline, voted_at, voter_ip
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9
)
RETURNING *;

-- name: ListReviewVotes :many
SELECT * FROM review_vote WHERE review_id = $1;

-- name: ListReviewsInProject :many
SELECT r.*
FROM review r
JOIN version v ON v.id = r.version_id
WHERE v.project_id = $1
ORDER BY r.created_at DESC, r.id DESC;

-- name: SetReviewResult :one
UPDATE review
SET status = $2, issues = $3, deadline = $4
WHERE id = $1
RETURNING *;

-- name: ListPendingReviewsInProject :many
SELECT r.*
FROM review r
JOIN version v ON v.id = r.version_id
WHERE v.project_id = $1 AND r.status = 'pending'
ORDER BY r.created_at, r.id
FOR UPDATE;

-- name: ListCurrentApproverIDs :many
SELECT pa.user_id
FROM phase_approver pa
JOIN phase_config pc ON pc.id = pa.phase_config_id
JOIN member m ON m.project_id = pc.project_id AND m.user_id = pa.user_id AND m.kind = 'human'
JOIN "user" u ON u.id = pa.user_id
WHERE pc.project_id = $1
  AND pc.phase = $2
  AND m.status = 'active'
  AND m.role <> 'guest'
  AND u.status = 'active';

-- name: GetPassRule :one
SELECT pass_rule FROM phase_config WHERE project_id = $1 AND phase = $2;

-- name: ListCriteriaTexts :many
SELECT text FROM phase_criterion c
JOIN phase_config p ON p.id = c.phase_config_id
WHERE p.project_id = $1 AND p.phase = $2
ORDER BY c.position;

-- name: PhasesForReview :many
SELECT * FROM requirement_phase WHERE pending_review_id = $1 FOR UPDATE;

-- name: ListReviewCoverage :many
SELECT r.id AS review_id, r.version_id, r.phase, r.status, r.created_at, r.updated_at,
       ri.requirement_id
FROM review r
JOIN version v ON v.id = r.version_id
JOIN review_item ri ON ri.review_id = r.id
WHERE v.project_id = $1
ORDER BY r.created_at, r.id, ri.requirement_id;

-- name: ListRejectVotes :many
SELECT rv.review_id, u.name AS voter_name, rv.comment, rv.voted_at
FROM review_vote rv
JOIN review r ON r.id = rv.review_id
JOIN version v ON v.id = r.version_id
JOIN "user" u ON u.id = rv.user_id
WHERE v.project_id = $1 AND rv.conclusion = 'reject'
ORDER BY rv.voted_at, rv.id;

-- name: CountOpenReviewForPhase :one
SELECT count(*)::bigint
FROM requirement_phase
WHERE requirement_id = $1 AND phase = $2 AND status = 'pending_review';
