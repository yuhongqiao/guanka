-- Requirement body history (REQ-014, 模块设计 §20.4).
-- Append-only. 00001–00006 stay as they were.

-- +goose Up

CREATE TABLE requirement_revision (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    requirement_id uuid NOT NULL REFERENCES requirement (id),
    body text NOT NULL,
    acceptance text NOT NULL,
    editor_kind text NOT NULL,
    editor_user_id uuid REFERENCES "user" (id),
    editor_agent_id uuid REFERENCES agent (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT requirement_revision_editor_check CHECK (
        (editor_kind = 'human' AND editor_user_id IS NOT NULL AND editor_agent_id IS NULL)
        OR (editor_kind = 'agent' AND editor_agent_id IS NOT NULL AND editor_user_id IS NULL)
    )
);

CREATE INDEX requirement_revision_req_idx ON requirement_revision (requirement_id, created_at);

-- +goose Down

DROP TABLE IF EXISTS requirement_revision;
