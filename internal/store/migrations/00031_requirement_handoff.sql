-- +goose Up
ALTER TABLE member DROP CONSTRAINT member_role_check,
    ADD CONSTRAINT member_role_check CHECK (role IN ('manager','product','developer','tester','business','guest'));

ALTER TABLE requirement
    ADD COLUMN product_id uuid REFERENCES "user"(id),
    ADD COLUMN developer_id uuid REFERENCES "user"(id),
    ADD COLUMN tester_id uuid REFERENCES "user"(id),
    ADD COLUMN handoff text NOT NULL DEFAULT '' CHECK (handoff IN ('','pending','testing','returned','retest','verified','accepted')),
    ADD COLUMN handoff_note text NOT NULL DEFAULT '',
    ADD COLUMN test_environment text NOT NULL DEFAULT '';
CREATE INDEX requirement_product_idx ON requirement (product_id, project_id) WHERE product_id IS NOT NULL;
CREATE INDEX requirement_developer_idx ON requirement (developer_id, project_id) WHERE developer_id IS NOT NULL;
CREATE INDEX requirement_tester_idx ON requirement (tester_id, project_id) WHERE tester_id IS NOT NULL;

-- +goose Down
ALTER TABLE requirement DROP COLUMN product_id, DROP COLUMN developer_id, DROP COLUMN tester_id,
    DROP COLUMN handoff, DROP COLUMN handoff_note, DROP COLUMN test_environment;
UPDATE member SET role = 'business' WHERE role = 'product';
ALTER TABLE member DROP CONSTRAINT member_role_check,
    ADD CONSTRAINT member_role_check CHECK (role IN ('manager','developer','tester','business','guest'));
