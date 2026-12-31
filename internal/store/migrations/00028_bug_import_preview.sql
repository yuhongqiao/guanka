-- +goose Up
-- Unlike closures, one agent can review several disjoint import batches at once.
CREATE TABLE bug_import_preview (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL,
    agent_id uuid NOT NULL,
    source text NOT NULL,
    external_ids text[] NOT NULL,
    bug_codes text[] NOT NULL,
    plan jsonb NOT NULL,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (agent_id, project_id) REFERENCES agent(id, project_id)
);
CREATE INDEX bug_import_preview_agent_idx ON bug_import_preview (agent_id, project_id);
CREATE TRIGGER set_updated_at BEFORE UPDATE ON bug_import_preview
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Move outstanding imports without extending their lifetime or leaving a replayable copy.
INSERT INTO bug_import_preview (id, project_id, agent_id, source, external_ids, bug_codes, plan, expires_at)
SELECT id, project_id, agent_id, plan->'Input'->>'source',
       ARRAY(SELECT item->>'externalId' FROM jsonb_array_elements(plan->'Rows') item),
       ARRAY(SELECT item->>'code' FROM jsonb_array_elements(plan->'Rows') item WHERE item ? 'code'),
       plan, expires_at
FROM agent_closure_preview WHERE operation = 'import_bugs' AND expires_at > now();
DELETE FROM agent_closure_preview WHERE operation = 'import_bugs';

-- +goose Down
DROP TABLE bug_import_preview;
