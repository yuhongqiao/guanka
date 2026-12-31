-- +goose Up
ALTER TABLE bug
    ADD COLUMN confirmed_at timestamptz,
    ADD COLUMN confirmed_by uuid REFERENCES "user"(id),
    ADD COLUMN confirmer_agent_id uuid,
    ADD COLUMN fixed_version_id uuid,
    ADD COLUMN converted_requirement_id uuid,
    ADD FOREIGN KEY (confirmer_agent_id, project_id) REFERENCES agent(id, project_id),
    ADD FOREIGN KEY (fixed_version_id, project_id) REFERENCES version(id, project_id),
    ADD FOREIGN KEY (converted_requirement_id, project_id) REFERENCES requirement(id, project_id),
    ADD CHECK (num_nonnulls(confirmed_by, confirmer_agent_id) = (confirmed_at IS NOT NULL)::int),
    ADD CHECK (fixed_version_id IS NULL OR (resolution = 'fixed' AND status <> 'active'));

-- +goose Down
ALTER TABLE bug DROP COLUMN converted_requirement_id, DROP COLUMN fixed_version_id,
    DROP COLUMN confirmer_agent_id, DROP COLUMN confirmed_by, DROP COLUMN confirmed_at;
