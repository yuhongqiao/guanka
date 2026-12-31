-- name: InsertAttachment :one
INSERT INTO attachment (
    project_id, object_type, object_id, filename, content_type, size_bytes, sha256, uploader_id
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
)
RETURNING *;

-- name: ListAttachments :many
SELECT a.id, a.object_type, a.object_id, a.filename, a.content_type, a.size_bytes, a.created_at,
       u.name AS uploader_name
FROM attachment a
JOIN "user" u ON u.id = a.uploader_id
WHERE a.project_id = $1 AND a.object_type = $2 AND a.object_id = $3 AND a.deleted_at IS NULL
ORDER BY a.created_at, a.id;

-- name: GetAttachment :one
SELECT * FROM attachment
WHERE attachment.id = $1 AND attachment.project_id = $2 AND attachment.deleted_at IS NULL
  AND (object_type <> 'requirement' OR EXISTS (
      SELECT 1 FROM requirement r WHERE r.id = attachment.object_id AND r.project_id = attachment.project_id AND r.deleted_at IS NULL))
  AND (object_type <> 'bug' OR EXISTS (
      SELECT 1 FROM bug b WHERE b.id = attachment.object_id AND b.project_id = attachment.project_id AND b.deleted_at IS NULL));

-- name: MarkAttachmentDeleted :one
UPDATE attachment
SET deleted_at = now()
WHERE attachment.id = $1 AND attachment.project_id = $2 AND attachment.deleted_at IS NULL
  AND (object_type <> 'requirement' OR EXISTS (
      SELECT 1 FROM requirement r WHERE r.id = attachment.object_id AND r.project_id = attachment.project_id AND r.deleted_at IS NULL AND r.closed_at IS NULL))
  AND (object_type <> 'bug' OR EXISTS (
      SELECT 1 FROM bug b WHERE b.id = attachment.object_id AND b.project_id = attachment.project_id AND b.deleted_at IS NULL))
RETURNING *;

-- name: RequirementIDInProject :one
SELECT id FROM requirement WHERE id = $1 AND project_id = $2 AND deleted_at IS NULL;

-- name: LockActiveRequirementAttachmentTarget :one
SELECT id FROM requirement WHERE id = $1 AND project_id = $2 AND deleted_at IS NULL AND closed_at IS NULL FOR SHARE;

-- name: BugIDInProject :one
SELECT id FROM bug WHERE deleted_at IS NULL AND id = $1 AND project_id = $2;

-- name: TestCaseIDInProject :one
SELECT id FROM test_case WHERE id = $1 AND project_id = $2;

-- name: CommentIDInProject :one
SELECT id FROM comment WHERE id = $1 AND project_id = $2;
