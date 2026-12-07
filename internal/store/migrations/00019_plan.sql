-- Progress plan: lines, task dates and predecessors, milestones (REQ-032/T1, 模块设计 §22.7).
-- 00001–00018 stay as they were.

-- +goose Up

ALTER TABLE version
    ADD COLUMN milestone_seq integer NOT NULL DEFAULT 0,
    ADD CONSTRAINT version_milestone_seq_check CHECK (milestone_seq >= 0);

CREATE TABLE plan_line (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL,
    version_id uuid NOT NULL,
    position integer NOT NULL,
    name text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT plan_line_version_project_fkey FOREIGN KEY (version_id, project_id) REFERENCES version (id, project_id),
    CONSTRAINT plan_line_id_version_unique UNIQUE (id, version_id),
    CONSTRAINT plan_line_position_unique UNIQUE (version_id, position),
    CONSTRAINT plan_line_position_check CHECK (position >= 1),
    CONSTRAINT plan_line_name_not_blank CHECK (btrim(name) <> '')
);

CREATE UNIQUE INDEX plan_line_name_key ON plan_line (version_id, lower(btrim(name)));
CREATE INDEX plan_line_project_idx ON plan_line (project_id);

CREATE TRIGGER set_updated_at BEFORE UPDATE ON plan_line
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Clearing both columns in a trigger keeps version_id. ON DELETE SET NULL on the
-- composite key would null version_id, which is NOT NULL.
-- +goose StatementBegin
CREATE FUNCTION clear_plan_line_tasks() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    UPDATE task SET line_id = NULL, line_position = NULL WHERE line_id = OLD.id;
    RETURN OLD;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER plan_line_clear_tasks BEFORE DELETE ON plan_line
    FOR EACH ROW EXECUTE FUNCTION clear_plan_line_tasks();

ALTER TABLE task
    ADD COLUMN line_id uuid,
    ADD COLUMN line_position integer,
    ADD COLUMN starts_on date,
    ADD CONSTRAINT task_id_version_unique UNIQUE (id, version_id),
    ADD CONSTRAINT task_line_pair_check CHECK (
        (line_id IS NULL AND line_position IS NULL)
        OR (line_id IS NOT NULL AND line_position IS NOT NULL)
    ),
    ADD CONSTRAINT task_line_position_check CHECK (line_position IS NULL OR line_position >= 1),
    ADD CONSTRAINT task_starts_check CHECK (
        starts_on IS NULL OR (due_on IS NOT NULL AND starts_on <= due_on)
    ),
    ADD CONSTRAINT task_line_version_fkey FOREIGN KEY (line_id, version_id) REFERENCES plan_line (id, version_id);

CREATE UNIQUE INDEX task_line_position_key ON task (line_id, line_position) WHERE line_id IS NOT NULL;
CREATE INDEX task_line_idx ON task (line_id);

CREATE TABLE task_dependency (
    task_id uuid NOT NULL REFERENCES task (id),
    predecessor_id uuid NOT NULL REFERENCES task (id),
    kind text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (task_id, predecessor_id),
    CONSTRAINT task_dependency_kind_check CHECK (kind IN ('fs', 'ss')),
    CONSTRAINT task_dependency_not_self CHECK (task_id <> predecessor_id)
);

CREATE INDEX task_dependency_pred_idx ON task_dependency (predecessor_id);

CREATE TRIGGER set_updated_at BEFORE UPDATE ON task_dependency
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE milestone (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL,
    version_id uuid NOT NULL,
    number integer NOT NULL,
    code text NOT NULL,
    name text NOT NULL,
    planned_on date NOT NULL,
    original_on date NOT NULL,
    owner_id uuid REFERENCES "user" (id),
    criteria text NOT NULL DEFAULT '',
    reached_on date,
    reached_by uuid REFERENCES "user" (id),
    reached_note text NOT NULL DEFAULT '',
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT milestone_version_project_fkey FOREIGN KEY (version_id, project_id) REFERENCES version (id, project_id),
    CONSTRAINT milestone_id_version_unique UNIQUE (id, version_id),
    CONSTRAINT milestone_number_unique UNIQUE (version_id, number),
    CONSTRAINT milestone_code_unique UNIQUE (version_id, code),
    CONSTRAINT milestone_number_check CHECK (number > 0),
    CONSTRAINT milestone_code_check CHECK (code ~ '^M[1-9][0-9]*$'),
    CONSTRAINT milestone_name_not_blank CHECK (btrim(name) <> ''),
    CONSTRAINT milestone_reached_check CHECK (
        (reached_on IS NULL AND reached_by IS NULL AND reached_note = '')
        OR (reached_on IS NOT NULL AND reached_by IS NOT NULL)
    ),
    CONSTRAINT milestone_version_check CHECK (version >= 1)
);

CREATE INDEX milestone_project_idx ON milestone (project_id);
CREATE INDEX milestone_version_idx ON milestone (version_id, planned_on);

CREATE TRIGGER set_updated_at BEFORE UPDATE ON milestone
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE milestone_task (
    milestone_id uuid NOT NULL,
    task_id uuid NOT NULL,
    version_id uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (milestone_id, task_id),
    CONSTRAINT milestone_task_milestone_fkey FOREIGN KEY (milestone_id, version_id) REFERENCES milestone (id, version_id) ON DELETE CASCADE,
    CONSTRAINT milestone_task_task_fkey FOREIGN KEY (task_id, version_id) REFERENCES task (id, version_id)
);

CREATE INDEX milestone_task_task_idx ON milestone_task (task_id);

CREATE TRIGGER set_updated_at BEFORE UPDATE ON milestone_task
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- A milestone date change keeps the code and name, so the row still reads after the milestone is deleted.
ALTER TABLE plan_change
    ADD COLUMN milestone_id uuid,
    ADD COLUMN milestone_code text NOT NULL DEFAULT '',
    ADD COLUMN milestone_name text NOT NULL DEFAULT '';

ALTER TABLE plan_change DROP CONSTRAINT plan_change_kind_check;
ALTER TABLE plan_change DROP CONSTRAINT plan_change_shape_check;

ALTER TABLE plan_change
    ADD CONSTRAINT plan_change_kind_check CHECK (kind IN ('date', 'scope', 'milestone')),
    ADD CONSTRAINT plan_change_shape_check CHECK (
        (
            kind = 'date'
            AND phase <> ''
            AND old_planned IS DISTINCT FROM new_planned
            AND scope_action = ''
            AND from_version_id IS NULL
            AND to_version_id IS NULL
            AND milestone_id IS NULL
            AND milestone_code = ''
            AND milestone_name = ''
        )
        OR (
            kind = 'scope'
            AND phase = ''
            AND old_planned IS NULL
            AND new_planned IS NULL
            AND scope_action IN ('add', 'remove')
            AND milestone_id IS NULL
            AND milestone_code = ''
            AND milestone_name = ''
        )
        OR (
            kind = 'milestone'
            AND phase = ''
            AND old_planned IS DISTINCT FROM new_planned
            AND scope_action = ''
            AND from_version_id IS NULL
            AND to_version_id IS NULL
            AND btrim(milestone_code) <> ''
        )
    ),
    ADD CONSTRAINT plan_change_milestone_fkey FOREIGN KEY (milestone_id) REFERENCES milestone (id) ON DELETE SET NULL;

-- +goose Down

ALTER TABLE plan_change DROP CONSTRAINT IF EXISTS plan_change_milestone_fkey;
ALTER TABLE plan_change DROP CONSTRAINT IF EXISTS plan_change_shape_check;
ALTER TABLE plan_change DROP CONSTRAINT IF EXISTS plan_change_kind_check;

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
    );

ALTER TABLE plan_change
    DROP COLUMN IF EXISTS milestone_name,
    DROP COLUMN IF EXISTS milestone_code,
    DROP COLUMN IF EXISTS milestone_id;

DROP TABLE IF EXISTS milestone_task;
DROP TRIGGER IF EXISTS set_updated_at ON milestone;
DROP TABLE IF EXISTS milestone;

DROP TRIGGER IF EXISTS set_updated_at ON task_dependency;
DROP TABLE IF EXISTS task_dependency;

DROP INDEX IF EXISTS task_line_idx;
DROP INDEX IF EXISTS task_line_position_key;
ALTER TABLE task DROP CONSTRAINT IF EXISTS task_line_version_fkey;
ALTER TABLE task DROP CONSTRAINT IF EXISTS task_starts_check;
ALTER TABLE task DROP CONSTRAINT IF EXISTS task_line_position_check;
ALTER TABLE task DROP CONSTRAINT IF EXISTS task_line_pair_check;
ALTER TABLE task DROP CONSTRAINT IF EXISTS task_id_version_unique;
ALTER TABLE task
    DROP COLUMN IF EXISTS starts_on,
    DROP COLUMN IF EXISTS line_position,
    DROP COLUMN IF EXISTS line_id;

DROP TRIGGER IF EXISTS plan_line_clear_tasks ON plan_line;
DROP FUNCTION IF EXISTS clear_plan_line_tasks();
DROP TRIGGER IF EXISTS set_updated_at ON plan_line;
DROP TABLE IF EXISTS plan_line;

ALTER TABLE version DROP CONSTRAINT IF EXISTS version_milestone_seq_check;
ALTER TABLE version DROP COLUMN IF EXISTS milestone_seq;
