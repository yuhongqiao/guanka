-- Scope changes after the requirement gate (模块设计 §5, §20.1).
-- 00001–00013 stay as they were.

-- +goose Up

ALTER TABLE requirement
    ADD COLUMN appended boolean NOT NULL DEFAULT false,
    ADD COLUMN append_reason text NOT NULL DEFAULT '',
    ADD COLUMN appended_at timestamptz,
    ADD COLUMN exempt_phases text[] NOT NULL DEFAULT '{}';

ALTER TABLE requirement
    ADD CONSTRAINT requirement_append_check CHECK (
        (NOT appended AND append_reason = '' AND appended_at IS NULL AND exempt_phases = '{}')
        OR (appended AND btrim(append_reason) <> '' AND appended_at IS NOT NULL)
    ),
    ADD CONSTRAINT requirement_exempt_phases_check CHECK (
        exempt_phases <@ ARRAY['requirement', 'prototype', 'design', 'development', 'testing', 'release']::text[]
    );

-- A plan change is a date change or a scope change. Date rows keep the old shape.
ALTER TABLE plan_change
    ADD COLUMN kind text NOT NULL DEFAULT 'date',
    ADD COLUMN scope_action text NOT NULL DEFAULT '',
    ADD COLUMN from_version_id uuid,
    ADD COLUMN to_version_id uuid;

ALTER TABLE plan_change DROP CONSTRAINT plan_change_phase_check;
ALTER TABLE plan_change ADD CONSTRAINT plan_change_phase_check CHECK (
    phase = '' OR phase IN (
        'requirement', 'prototype', 'design', 'development', 'testing', 'release'
    )
);

ALTER TABLE plan_change DROP CONSTRAINT plan_change_dates_check;
ALTER TABLE plan_change
    ADD CONSTRAINT plan_change_kind_check CHECK (kind IN ('date', 'scope')),
    ADD CONSTRAINT plan_change_shape_check CHECK (
        (
            kind = 'date'
            AND phase <> ''
            AND old_planned IS DISTINCT FROM new_planned
            AND scope_action = ''
            AND from_version_id IS NULL
            AND to_version_id IS NULL
        )
        OR (
            kind = 'scope'
            AND phase = ''
            AND old_planned IS NULL
            AND new_planned IS NULL
            AND scope_action IN ('add', 'remove')
        )
    ),
    ADD CONSTRAINT plan_change_from_version_fkey
        FOREIGN KEY (from_version_id, project_id) REFERENCES version (id, project_id),
    ADD CONSTRAINT plan_change_to_version_fkey
        FOREIGN KEY (to_version_id, project_id) REFERENCES version (id, project_id);

CREATE TABLE plan_change_requirement (
    plan_change_id uuid NOT NULL REFERENCES plan_change (id),
    requirement_id uuid NOT NULL REFERENCES requirement (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (plan_change_id, requirement_id)
);

CREATE INDEX plan_change_requirement_req_idx ON plan_change_requirement (requirement_id);

CREATE TRIGGER set_updated_at BEFORE UPDATE ON plan_change_requirement
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down

DROP TABLE IF EXISTS plan_change_requirement;

ALTER TABLE plan_change DROP CONSTRAINT IF EXISTS plan_change_to_version_fkey;
ALTER TABLE plan_change DROP CONSTRAINT IF EXISTS plan_change_from_version_fkey;
ALTER TABLE plan_change DROP CONSTRAINT IF EXISTS plan_change_shape_check;
ALTER TABLE plan_change DROP CONSTRAINT IF EXISTS plan_change_kind_check;
ALTER TABLE plan_change DROP CONSTRAINT IF EXISTS plan_change_phase_check;

ALTER TABLE plan_change
    ADD CONSTRAINT plan_change_phase_check CHECK (phase IN (
        'requirement', 'prototype', 'design', 'development', 'testing', 'release'
    )),
    ADD CONSTRAINT plan_change_dates_check CHECK (old_planned IS DISTINCT FROM new_planned);

ALTER TABLE plan_change
    DROP COLUMN IF EXISTS to_version_id,
    DROP COLUMN IF EXISTS from_version_id,
    DROP COLUMN IF EXISTS scope_action,
    DROP COLUMN IF EXISTS kind;

ALTER TABLE requirement DROP CONSTRAINT IF EXISTS requirement_exempt_phases_check;
ALTER TABLE requirement DROP CONSTRAINT IF EXISTS requirement_append_check;
ALTER TABLE requirement
    DROP COLUMN IF EXISTS exempt_phases,
    DROP COLUMN IF EXISTS appended_at,
    DROP COLUMN IF EXISTS append_reason,
    DROP COLUMN IF EXISTS appended;
