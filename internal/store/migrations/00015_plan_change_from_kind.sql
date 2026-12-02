-- A scope plan change says where an added requirement came from.
-- from_kind is empty when from_version_id names a version, pool when the
-- requirement moved out of the backlog, and new when it was registered
-- straight into the version. 00001–00014 stay as they were.

-- +goose Up

ALTER TABLE plan_change
    ADD COLUMN from_kind text NOT NULL DEFAULT '';

ALTER TABLE plan_change
    ADD CONSTRAINT plan_change_from_kind_check CHECK (from_kind IN ('', 'pool', 'new'));

-- +goose Down

ALTER TABLE plan_change DROP CONSTRAINT IF EXISTS plan_change_from_kind_check;
ALTER TABLE plan_change DROP COLUMN IF EXISTS from_kind;
