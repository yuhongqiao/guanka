-- +goose Up
ALTER TABLE agent
    ADD COLUMN account_grantor_id uuid REFERENCES "user"(id),
    ADD COLUMN add_grantor_id uuid REFERENCES "user"(id),
    ADD COLUMN role_grantor_id uuid REFERENCES "user"(id),
    ADD COLUMN remove_grantor_id uuid REFERENCES "user"(id);

-- Only new accounts without a delivered password can appear in the handoff list.
ALTER TABLE "user" ADD COLUMN initial_project_id uuid REFERENCES project(id);
CREATE INDEX initial_project_idx ON "user"(initial_project_id) WHERE initial_project_id IS NOT NULL;

CREATE TABLE member_import_preview (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL REFERENCES project(id),
    caller_id uuid NOT NULL,
    caller_kind text NOT NULL,
    mode text NOT NULL,
    plan jsonb NOT NULL,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE(project_id, caller_kind, caller_id)
);
CREATE TRIGGER set_updated_at BEFORE UPDATE ON member_import_preview
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE member_change_request (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL REFERENCES project(id),
    agent_id uuid NOT NULL,
    member_id uuid NOT NULL REFERENCES member(id),
    member_version timestamptz NOT NULL,
    role text NOT NULL,
    disable boolean NOT NULL,
    status text NOT NULL DEFAULT 'pending',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (agent_id, project_id) REFERENCES agent(id, project_id)
);
CREATE UNIQUE INDEX member_change_pending ON member_change_request(project_id, member_id) WHERE status = 'pending';
CREATE TRIGGER set_updated_at BEFORE UPDATE ON member_change_request
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE member_change_request;
DROP TABLE member_import_preview;
ALTER TABLE "user" DROP COLUMN initial_project_id;
ALTER TABLE agent DROP COLUMN account_grantor_id, DROP COLUMN add_grantor_id,
    DROP COLUMN role_grantor_id, DROP COLUMN remove_grantor_id;
