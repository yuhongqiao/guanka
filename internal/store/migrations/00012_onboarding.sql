-- Onboarding window and the project template (REQ-027).
-- 00001–00011 stay as they were.

-- +goose Up

ALTER TABLE project
    ADD COLUMN template text NOT NULL DEFAULT 'zh-CN',
    ADD COLUMN onboarding boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT project_template_not_blank CHECK (btrim(template) <> '');

ALTER TABLE requirement_phase
    ADD COLUMN backfilled boolean NOT NULL DEFAULT false;

ALTER TABLE requirement DROP CONSTRAINT requirement_source_check;
ALTER TABLE requirement
    ADD CONSTRAINT requirement_source_check CHECK (source IN (
        '', 'contract', 'meeting', 'chat', 'email', 'verbal', 'other', 'import'
    ));

-- +goose Down

ALTER TABLE requirement DROP CONSTRAINT requirement_source_check;
UPDATE requirement SET source = '' WHERE source = 'import';
ALTER TABLE requirement
    ADD CONSTRAINT requirement_source_check CHECK (source IN (
        '', 'contract', 'meeting', 'chat', 'email', 'verbal', 'other'
    ));

ALTER TABLE requirement_phase DROP COLUMN backfilled;

ALTER TABLE project DROP CONSTRAINT project_template_not_blank;
ALTER TABLE project DROP COLUMN template, DROP COLUMN onboarding;
