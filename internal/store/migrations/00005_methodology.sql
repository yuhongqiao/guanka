-- Research-mode tables (REQ-010/T3, 模块设计 §15、§19).
-- One new migration. 00001–00004 stay as they were.

-- +goose Up

CREATE TABLE sprint (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL,
    version_id uuid NOT NULL,
    number integer NOT NULL,
    code text NOT NULL,
    name text NOT NULL,
    goal text NOT NULL DEFAULT '',
    starts_on date NOT NULL,
    ends_on date NOT NULL,
    status text NOT NULL DEFAULT 'planning',
    review_notes text NOT NULL DEFAULT '',
    went_well text NOT NULL DEFAULT '',
    improve text NOT NULL DEFAULT '',
    actions text NOT NULL DEFAULT '',
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT sprint_number_unique UNIQUE (version_id, number),
    CONSTRAINT sprint_code_unique UNIQUE (version_id, code),
    CONSTRAINT sprint_id_version_unique UNIQUE (id, version_id),
    CONSTRAINT sprint_version_project_fkey FOREIGN KEY (version_id, project_id) REFERENCES version (id, project_id),
    CONSTRAINT sprint_number_check CHECK (number > 0),
    CONSTRAINT sprint_code_check CHECK (code ~ '^S[1-9][0-9]*$'),
    CONSTRAINT sprint_name_not_blank CHECK (btrim(name) <> ''),
    CONSTRAINT sprint_status_check CHECK (status IN ('planning', 'active', 'closed')),
    CONSTRAINT sprint_dates_check CHECK (ends_on >= starts_on),
    CONSTRAINT sprint_version_check CHECK (version >= 1)
);

-- A version has at most one sprint in progress.
CREATE UNIQUE INDEX sprint_one_active_key ON sprint (version_id) WHERE status = 'active';
CREATE INDEX sprint_project_idx ON sprint (project_id);

CREATE TRIGGER set_updated_at BEFORE UPDATE ON sprint
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

ALTER TABLE task
    ADD COLUMN sprint_id uuid,
    ADD CONSTRAINT task_sprint_version_fkey FOREIGN KEY (sprint_id, version_id) REFERENCES sprint (id, version_id);

CREATE INDEX task_sprint_idx ON task (sprint_id);

-- Moving a requirement to another version carries its tasks along.
ALTER TABLE task DROP CONSTRAINT task_requirement_version_fkey;
ALTER TABLE task ADD CONSTRAINT task_requirement_version_fkey
    FOREIGN KEY (requirement_id, version_id) REFERENCES requirement (id, version_id)
    ON UPDATE CASCADE;

ALTER TABLE bug
    ADD COLUMN sprint_id uuid,
    ADD CONSTRAINT bug_sprint_needs_version_check CHECK (sprint_id IS NULL OR found_version_id IS NOT NULL),
    ADD CONSTRAINT bug_sprint_version_fkey FOREIGN KEY (sprint_id, found_version_id) REFERENCES sprint (id, version_id);

CREATE INDEX bug_sprint_idx ON bug (sprint_id);

ALTER TABLE requirement
    ALTER COLUMN version_id DROP NOT NULL,
    ADD COLUMN sort_order integer NOT NULL DEFAULT 0,
    ADD COLUMN story_points double precision,
    ADD CONSTRAINT requirement_story_points_check CHECK (story_points IS NULL OR story_points >= 0);

ALTER TABLE burndown_snapshot
    ALTER COLUMN version_id DROP NOT NULL,
    ADD COLUMN sprint_id uuid REFERENCES sprint (id),
    DROP CONSTRAINT burndown_day_unique,
    ADD CONSTRAINT burndown_target_check CHECK (
        (version_id IS NOT NULL AND sprint_id IS NULL)
        OR (version_id IS NULL AND sprint_id IS NOT NULL)
    );

CREATE UNIQUE INDEX burndown_version_day_key ON burndown_snapshot (version_id, day) WHERE version_id IS NOT NULL;
CREATE UNIQUE INDEX burndown_sprint_day_key ON burndown_snapshot (sprint_id, day) WHERE sprint_id IS NOT NULL;

ALTER TABLE project
    ADD COLUMN skipped_phases text[] NOT NULL DEFAULT '{}',
    ADD COLUMN sprint_days integer NOT NULL DEFAULT 14,
    ADD COLUMN digest_enabled boolean NOT NULL DEFAULT false,
    ADD COLUMN digest_at text NOT NULL DEFAULT '09:00',
    ADD COLUMN review_remind_days integer NOT NULL DEFAULT 2,
    ADD CONSTRAINT project_skipped_phases_check CHECK (skipped_phases <@ ARRAY['prototype', 'design']::text[]),
    ADD CONSTRAINT project_sprint_days_check CHECK (sprint_days >= 1),
    ADD CONSTRAINT project_digest_at_check CHECK (digest_at ~ '^([01][0-9]|2[0-3]):[0-5][0-9]$'),
    ADD CONSTRAINT project_review_remind_check CHECK (review_remind_days >= 0);

-- +goose Down

ALTER TABLE project DROP CONSTRAINT IF EXISTS project_skipped_phases_check,
    DROP CONSTRAINT IF EXISTS project_sprint_days_check,
    DROP CONSTRAINT IF EXISTS project_digest_at_check,
    DROP CONSTRAINT IF EXISTS project_review_remind_check;
ALTER TABLE project DROP COLUMN IF EXISTS skipped_phases, DROP COLUMN IF EXISTS sprint_days,
    DROP COLUMN IF EXISTS digest_enabled, DROP COLUMN IF EXISTS digest_at,
    DROP COLUMN IF EXISTS review_remind_days;

DROP INDEX IF EXISTS burndown_sprint_day_key, burndown_version_day_key;
ALTER TABLE burndown_snapshot DROP CONSTRAINT IF EXISTS burndown_target_check;
ALTER TABLE burndown_snapshot DROP COLUMN IF EXISTS sprint_id;
ALTER TABLE burndown_snapshot ALTER COLUMN version_id SET NOT NULL;
ALTER TABLE burndown_snapshot ADD CONSTRAINT burndown_day_unique UNIQUE (version_id, day);

ALTER TABLE requirement DROP CONSTRAINT IF EXISTS requirement_story_points_check;
ALTER TABLE requirement DROP COLUMN IF EXISTS story_points, DROP COLUMN IF EXISTS sort_order;
ALTER TABLE requirement ALTER COLUMN version_id SET NOT NULL;

ALTER TABLE task DROP CONSTRAINT IF EXISTS task_requirement_version_fkey;
ALTER TABLE task ADD CONSTRAINT task_requirement_version_fkey
    FOREIGN KEY (requirement_id, version_id) REFERENCES requirement (id, version_id);

ALTER TABLE bug DROP CONSTRAINT IF EXISTS bug_sprint_version_fkey, DROP CONSTRAINT IF EXISTS bug_sprint_needs_version_check;
DROP INDEX IF EXISTS bug_sprint_idx;
ALTER TABLE bug DROP COLUMN IF EXISTS sprint_id;

DROP INDEX IF EXISTS task_sprint_idx;
ALTER TABLE task DROP CONSTRAINT IF EXISTS task_sprint_version_fkey;
ALTER TABLE task DROP COLUMN IF EXISTS sprint_id;

DROP TRIGGER IF EXISTS set_updated_at ON sprint;
DROP TABLE IF EXISTS sprint;
