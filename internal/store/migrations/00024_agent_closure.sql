-- +goose Up
ALTER TABLE agent
    ADD COLUMN cancel_grantor_id uuid REFERENCES "user"(id),
    ADD COLUMN close_grantor_id uuid REFERENCES "user"(id);

ALTER TABLE bug
    ADD COLUMN closer_agent_id uuid,
    ADD FOREIGN KEY (closer_agent_id, project_id) REFERENCES agent(id, project_id),
    ADD CONSTRAINT bug_closer_check CHECK (
        closer_agent_id IS NULL OR (closed_by IS NULL AND status = 'closed')
    );

-- At most one outstanding preview per agent and operation.
CREATE TABLE agent_closure_preview (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL,
    agent_id uuid NOT NULL,
    operation text NOT NULL,
    plan jsonb NOT NULL,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (agent_id, project_id) REFERENCES agent(id, project_id),
    UNIQUE (project_id, agent_id, operation)
);
CREATE TRIGGER set_updated_at BEFORE UPDATE ON agent_closure_preview
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE agent_closure_preview;
ALTER TABLE bug DROP COLUMN closer_agent_id;
ALTER TABLE agent DROP COLUMN cancel_grantor_id, DROP COLUMN close_grantor_id;
