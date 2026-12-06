-- name: InsertReviewTestFact :exec
INSERT INTO review_test_fact (
    review_id, requirement_id, run_code, case_count, executed, passed, failed,
    blocked, skipped, pending, pass_rate, open_bugs
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12
);

-- name: ListReviewTestFacts :many
SELECT f.review_id, f.requirement_id, f.run_code, f.case_count, f.executed, f.passed,
       f.failed, f.blocked, f.skipped, f.pending, f.pass_rate, f.open_bugs,
       r.code AS requirement_code, r.name AS requirement_name
FROM review_test_fact f
JOIN requirement r ON r.id = f.requirement_id
WHERE f.review_id = $1
ORDER BY r.number;
