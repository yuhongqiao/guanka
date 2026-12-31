-- +goose Up
ALTER TABLE requirement
    ADD COLUMN module_id uuid,
    ADD COLUMN due_on date,
    ADD COLUMN business_confirmed_by uuid REFERENCES "user"(id),
    ADD COLUMN business_confirmed_at timestamptz,
    ADD CONSTRAINT requirement_confirmation_pair CHECK ((business_confirmed_by IS NULL) = (business_confirmed_at IS NULL)),
    ADD CONSTRAINT requirement_module_fk FOREIGN KEY (project_id, module_id) REFERENCES bug_module (project_id, id),
    DROP CONSTRAINT requirement_source_check;
ALTER TABLE requirement ADD CONSTRAINT requirement_source_check CHECK (source IN (
    '', 'contract', 'meeting', 'chat', 'email', 'verbal', 'other', 'import', 'internal', 'customer', 'testing', 'wechat'
));
CREATE INDEX requirement_module_idx ON requirement (project_id, module_id);
CREATE INDEX requirement_registration_idx ON activity (project_id, object_id, created_at, id)
    WHERE object_type = 'requirement' AND action = 'requirement.registered';

-- +goose Down
DROP INDEX requirement_registration_idx;
ALTER TABLE requirement
    DROP COLUMN module_id,
    DROP COLUMN due_on,
    DROP COLUMN business_confirmed_by,
    DROP COLUMN business_confirmed_at,
    DROP CONSTRAINT requirement_source_check;
UPDATE requirement SET source = 'other' WHERE source IN ('internal', 'customer', 'testing', 'wechat');
ALTER TABLE requirement ADD CONSTRAINT requirement_source_check CHECK (source IN (
    '', 'contract', 'meeting', 'chat', 'email', 'verbal', 'other', 'import'
));
