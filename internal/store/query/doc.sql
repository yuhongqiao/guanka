-- name: InsertDoc :one
INSERT INTO doc (project_id, path, title, body)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: UpdateDoc :one
UPDATE doc
SET path = $3, title = $4, body = $5, version = version + 1
WHERE id = $1 AND project_id = $2 AND version = $6
RETURNING *;

-- name: GetDoc :one
SELECT * FROM doc WHERE id = $1 AND project_id = $2;

-- name: GetDocByPath :one
SELECT * FROM doc WHERE project_id = $1 AND path = $2;

-- name: ListDocs :many
SELECT * FROM doc WHERE project_id = $1 ORDER BY path, id;

-- name: InsertDocVersion :one
INSERT INTO doc_version (
    doc_id, number, title, body, editor_kind, editor_user_id, editor_agent_id
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
)
RETURNING *;

-- name: ListDocVersions :many
SELECT v.number, v.title, v.created_at, coalesce(u.name, ag.name, '') AS editor_name
FROM doc_version v
LEFT JOIN "user" u ON u.id = v.editor_user_id
LEFT JOIN agent ag ON ag.id = v.editor_agent_id
WHERE v.doc_id = $1
ORDER BY v.number;

-- name: GetDocVersion :one
SELECT v.number, v.title, v.body, v.created_at, coalesce(u.name, ag.name, '') AS editor_name
FROM doc_version v
LEFT JOIN "user" u ON u.id = v.editor_user_id
LEFT JOIN agent ag ON ag.id = v.editor_agent_id
WHERE v.doc_id = $1 AND v.number = $2;

-- name: ClearDocRequirements :exec
DELETE FROM doc_requirement WHERE doc_id = $1;

-- name: InsertDocRequirement :exec
INSERT INTO doc_requirement (doc_id, requirement_id) VALUES ($1, $2);

-- name: ListDocRequirements :many
SELECT r.id, r.code, r.name
FROM doc_requirement dr
JOIN requirement r ON r.id = dr.requirement_id
WHERE r.deleted_at IS NULL AND dr.doc_id = $1
ORDER BY r.number, r.code;

-- name: RequirementsByCodes :many
SELECT id, code, name
FROM requirement
WHERE project_id = $1 AND deleted_at IS NULL AND closed_at IS NULL AND code = ANY(sqlc.slice('codes'))
ORDER BY number, code;
