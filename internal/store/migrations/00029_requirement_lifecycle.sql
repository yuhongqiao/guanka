-- +goose Up
ALTER TABLE requirement
    ADD COLUMN closed_at timestamptz,
    ADD COLUMN deleted_at timestamptz,
    ADD COLUMN archived_after_gate boolean NOT NULL DEFAULT false,
    ADD COLUMN row_version integer NOT NULL DEFAULT 1;

ALTER TABLE agent
    ADD COLUMN close_requirements_grantor_id uuid REFERENCES "user"(id),
    ADD COLUMN delete_requirements_grantor_id uuid REFERENCES "user"(id);

ALTER TABLE plan_change ADD COLUMN archive_change boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE plan_change DROP COLUMN archive_change;
ALTER TABLE agent
    DROP COLUMN delete_requirements_grantor_id,
    DROP COLUMN close_requirements_grantor_id;
ALTER TABLE requirement
    DROP COLUMN row_version,
    DROP COLUMN archived_after_gate,
    DROP COLUMN deleted_at,
    DROP COLUMN closed_at;
