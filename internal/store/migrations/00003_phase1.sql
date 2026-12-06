-- Phase 1 tables and columns (REQ-010/T1, 模块设计 §15).
-- River's own tables are created by River at startup, not here.
-- New tables get the same updated_at trigger as 00002. 00002 already ran, so it
-- does not see tables created in this file.

-- +goose Up

CREATE TABLE department (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name text NOT NULL,
    parent_id uuid REFERENCES department (id),
    leader_id uuid REFERENCES "user" (id),
    sort_order integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT department_name_not_blank CHECK (btrim(name) <> ''),
    CONSTRAINT department_not_self CHECK (parent_id IS NULL OR parent_id <> id)
);

CREATE UNIQUE INDEX department_sibling_name_key ON department (parent_id, name) WHERE parent_id IS NOT NULL;
CREATE UNIQUE INDEX department_root_name_key ON department (name) WHERE parent_id IS NULL;
CREATE INDEX department_leader_idx ON department (leader_id);

-- +goose StatementBegin
CREATE FUNCTION department_depth_ok() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    depth integer := 1;
    parent uuid := NEW.parent_id;
BEGIN
    WHILE parent IS NOT NULL LOOP
        depth := depth + 1;
        IF depth > 5 THEN
            RAISE EXCEPTION 'department tree is deeper than 5' USING ERRCODE = '23514';
        END IF;
        SELECT d.parent_id INTO parent FROM department AS d WHERE d.id = parent;
    END LOOP;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER department_depth BEFORE INSERT OR UPDATE ON department
    FOR EACH ROW EXECUTE FUNCTION department_depth_ok();

ALTER TABLE "user"
    ADD COLUMN department_id uuid REFERENCES department (id),
    ADD COLUMN job_title text NOT NULL DEFAULT '',
    ADD COLUMN phone text NOT NULL DEFAULT '',
    ADD COLUMN global_role text NOT NULL DEFAULT 'user',
    ADD COLUMN failed_logins integer NOT NULL DEFAULT 0,
    ADD COLUMN locked_until timestamptz,
    ADD COLUMN last_login_at timestamptz,
    ADD COLUMN must_change_password boolean NOT NULL DEFAULT false,
    ADD COLUMN email_notify boolean NOT NULL DEFAULT true;

UPDATE "user" SET global_role = 'admin' WHERE is_admin;

ALTER TABLE "user"
    ADD CONSTRAINT user_global_role_check CHECK (global_role IN ('admin', 'manager', 'user')),
    ADD CONSTRAINT user_failed_logins_check CHECK (failed_logins >= 0);

-- Existing inserts still set is_admin. Keep that column as a mirror of global_role
-- so the first-batch queries keep working until REQ-012 switches them over.
-- +goose StatementBegin
CREATE FUNCTION sync_user_admin() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'INSERT' AND NEW.is_admin AND NEW.global_role = 'user' THEN
        NEW.global_role := 'admin';
    ELSIF TG_OP = 'UPDATE' AND NEW.global_role IS NOT DISTINCT FROM OLD.global_role
        AND NEW.is_admin IS DISTINCT FROM OLD.is_admin THEN
        NEW.global_role := CASE WHEN NEW.is_admin THEN 'admin' ELSE 'user' END;
    END IF;
    NEW.is_admin := NEW.global_role = 'admin';
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER sync_user_admin BEFORE INSERT OR UPDATE ON "user"
    FOR EACH ROW EXECUTE FUNCTION sync_user_admin();

CREATE INDEX user_department_idx ON "user" (department_id);

ALTER TABLE project
    ADD COLUMN status text NOT NULL DEFAULT 'active',
    ADD COLUMN department_id uuid REFERENCES department (id),
    ADD COLUMN summary text NOT NULL DEFAULT '',
    ADD COLUMN starts_on date,
    ADD COLUMN ends_on date,
    ADD COLUMN bug_seq integer NOT NULL DEFAULT 0,
    ADD COLUMN case_seq integer NOT NULL DEFAULT 0,
    ADD COLUMN run_seq integer NOT NULL DEFAULT 0,
    ADD CONSTRAINT project_status_check CHECK (status IN ('active', 'paused', 'closed')),
    ADD CONSTRAINT project_dates_check CHECK (starts_on IS NULL OR ends_on IS NULL OR ends_on >= starts_on),
    ADD CONSTRAINT project_bug_seq_check CHECK (bug_seq >= 0),
    ADD CONSTRAINT project_case_seq_check CHECK (case_seq >= 0),
    ADD CONSTRAINT project_run_seq_check CHECK (run_seq >= 0);

CREATE INDEX project_department_idx ON project (department_id);

ALTER TABLE requirement
    ADD COLUMN body text NOT NULL DEFAULT '',
    ADD COLUMN acceptance text NOT NULL DEFAULT '';

ALTER TABLE requirement_phase
    ADD COLUMN started_at timestamptz,
    ADD COLUMN passed_at timestamptz;

UPDATE requirement_phase
SET started_at = CASE
        WHEN status IN ('in_progress', 'pending_review', 'passed', 'blocked') THEN created_at
        ELSE NULL
    END,
    passed_at = CASE WHEN status = 'passed' THEN updated_at ELSE NULL END;

ALTER TABLE task
    ADD COLUMN priority integer NOT NULL DEFAULT 3,
    ADD COLUMN due_on date,
    ADD COLUMN estimate_hours double precision,
    ADD COLUMN spent_hours double precision,
    ADD COLUMN remaining_hours double precision,
    ADD CONSTRAINT task_priority_check CHECK (priority BETWEEN 1 AND 4),
    ADD CONSTRAINT task_hours_check CHECK (
        (estimate_hours IS NULL OR estimate_hours >= 0)
        AND (spent_hours IS NULL OR spent_hours >= 0)
        AND (remaining_hours IS NULL OR remaining_hours >= 0)
    );

CREATE TABLE effort (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    task_id uuid NOT NULL REFERENCES task (id),
    actor_kind text NOT NULL,
    user_id uuid REFERENCES "user" (id),
    agent_id uuid REFERENCES agent (id),
    spent_on date NOT NULL,
    hours double precision NOT NULL,
    remaining_hours double precision,
    note text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT effort_actor_check CHECK (
        (actor_kind = 'human' AND user_id IS NOT NULL AND agent_id IS NULL)
        OR (actor_kind = 'agent' AND agent_id IS NOT NULL AND user_id IS NULL)
    ),
    CONSTRAINT effort_hours_check CHECK (hours > 0 AND (remaining_hours IS NULL OR remaining_hours >= 0))
);

CREATE INDEX effort_task_idx ON effort (task_id, spent_on);

CREATE TABLE test_case (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL REFERENCES project (id),
    number integer NOT NULL,
    code text NOT NULL,
    title text NOT NULL,
    requirement_id uuid REFERENCES requirement (id),
    kind text NOT NULL DEFAULT 'functional',
    priority integer NOT NULL DEFAULT 3,
    precondition text NOT NULL DEFAULT '',
    steps jsonb NOT NULL DEFAULT '[]',
    status text NOT NULL DEFAULT 'active',
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT test_case_number_unique UNIQUE (project_id, number),
    CONSTRAINT test_case_code_unique UNIQUE (project_id, code),
    CONSTRAINT test_case_number_check CHECK (number > 0),
    CONSTRAINT test_case_title_not_blank CHECK (btrim(title) <> ''),
    CONSTRAINT test_case_kind_check CHECK (kind IN ('functional', 'api', 'performance', 'security', 'other')),
    CONSTRAINT test_case_priority_check CHECK (priority BETWEEN 1 AND 4),
    CONSTRAINT test_case_status_check CHECK (status IN ('active', 'obsolete')),
    CONSTRAINT test_case_version_check CHECK (version >= 1)
);

CREATE INDEX test_case_requirement_idx ON test_case (requirement_id);

CREATE TABLE bug (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL REFERENCES project (id),
    number integer NOT NULL,
    code text NOT NULL,
    title text NOT NULL,
    steps text NOT NULL DEFAULT '',
    severity integer NOT NULL,
    priority integer NOT NULL DEFAULT 3,
    kind text NOT NULL DEFAULT 'code',
    status text NOT NULL DEFAULT 'active',
    found_version_id uuid REFERENCES version (id),
    requirement_id uuid REFERENCES requirement (id),
    task_id uuid REFERENCES task (id),
    source_case_id uuid REFERENCES test_case (id),
    assignee_kind text,
    assignee_user_id uuid REFERENCES "user" (id),
    assignee_agent_id uuid REFERENCES agent (id),
    reporter_kind text NOT NULL,
    reporter_user_id uuid REFERENCES "user" (id),
    reporter_agent_id uuid REFERENCES agent (id),
    resolution text NOT NULL DEFAULT '',
    duplicate_of uuid REFERENCES bug (id),
    resolved_by uuid REFERENCES "user" (id),
    resolved_at timestamptz,
    closed_by uuid REFERENCES "user" (id),
    closed_at timestamptz,
    activations integer NOT NULL DEFAULT 0,
    due_on date,
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT bug_number_unique UNIQUE (project_id, number),
    CONSTRAINT bug_code_unique UNIQUE (project_id, code),
    CONSTRAINT bug_number_check CHECK (number > 0),
    CONSTRAINT bug_title_not_blank CHECK (btrim(title) <> ''),
    CONSTRAINT bug_severity_check CHECK (severity BETWEEN 1 AND 4),
    CONSTRAINT bug_priority_check CHECK (priority BETWEEN 1 AND 4),
    CONSTRAINT bug_kind_check CHECK (kind IN ('code', 'design', 'config', 'performance', 'security', 'other')),
    CONSTRAINT bug_status_check CHECK (status IN ('active', 'resolved', 'closed')),
    CONSTRAINT bug_resolution_value_check CHECK (resolution IN (
        '', 'fixed', 'wontfix', 'duplicate', 'by_design', 'not_repro', 'deferred', 'external'
    )),
    CONSTRAINT bug_lifecycle_check CHECK (
        (status = 'active' AND resolution = '' AND resolved_at IS NULL AND closed_at IS NULL)
        OR (status = 'resolved' AND btrim(resolution) <> '' AND resolved_at IS NOT NULL AND closed_at IS NULL)
        OR (status = 'closed' AND btrim(resolution) <> '' AND resolved_at IS NOT NULL AND closed_at IS NOT NULL)
    ),
    CONSTRAINT bug_duplicate_check CHECK (
        (resolution = 'duplicate' AND duplicate_of IS NOT NULL)
        OR (resolution <> 'duplicate' AND duplicate_of IS NULL)
    ),
    CONSTRAINT bug_assignee_check CHECK (
        (assignee_kind IS NULL AND assignee_user_id IS NULL AND assignee_agent_id IS NULL)
        OR (assignee_kind = 'human' AND assignee_user_id IS NOT NULL AND assignee_agent_id IS NULL)
        OR (assignee_kind = 'agent' AND assignee_agent_id IS NOT NULL AND assignee_user_id IS NULL)
    ),
    CONSTRAINT bug_reporter_check CHECK (
        (reporter_kind = 'human' AND reporter_user_id IS NOT NULL AND reporter_agent_id IS NULL)
        OR (reporter_kind = 'agent' AND reporter_agent_id IS NOT NULL AND reporter_user_id IS NULL)
    ),
    CONSTRAINT bug_activations_check CHECK (activations >= 0),
    CONSTRAINT bug_version_check CHECK (version >= 1)
);

CREATE INDEX bug_project_status_idx ON bug (project_id, status);
CREATE INDEX bug_requirement_idx ON bug (requirement_id);

CREATE TABLE test_run (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL REFERENCES project (id),
    number integer NOT NULL,
    code text NOT NULL,
    name text NOT NULL,
    version_id uuid NOT NULL REFERENCES version (id),
    owner_id uuid NOT NULL REFERENCES "user" (id),
    starts_on date,
    ends_on date,
    status text NOT NULL DEFAULT 'not_started',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT test_run_number_unique UNIQUE (project_id, number),
    CONSTRAINT test_run_code_unique UNIQUE (project_id, code),
    CONSTRAINT test_run_number_check CHECK (number > 0),
    CONSTRAINT test_run_name_not_blank CHECK (btrim(name) <> ''),
    CONSTRAINT test_run_status_check CHECK (status IN ('not_started', 'in_progress', 'completed')),
    CONSTRAINT test_run_dates_check CHECK (starts_on IS NULL OR ends_on IS NULL OR ends_on >= starts_on)
);

CREATE INDEX test_run_version_idx ON test_run (version_id);

CREATE TABLE test_run_case (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id uuid NOT NULL REFERENCES test_run (id),
    case_id uuid NOT NULL REFERENCES test_case (id),
    executor_kind text,
    executor_user_id uuid REFERENCES "user" (id),
    executor_agent_id uuid REFERENCES agent (id),
    result text NOT NULL DEFAULT 'pending',
    actual text NOT NULL DEFAULT '',
    executed_at timestamptz,
    steps_snapshot jsonb NOT NULL DEFAULT '[]',
    bug_id uuid REFERENCES bug (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT test_run_case_unique UNIQUE (run_id, case_id),
    CONSTRAINT test_run_case_result_check CHECK (result IN ('pending', 'pass', 'fail', 'blocked', 'skipped')),
    CONSTRAINT test_run_case_executor_check CHECK (
        (executor_kind IS NULL AND executor_user_id IS NULL AND executor_agent_id IS NULL)
        OR (executor_kind = 'human' AND executor_user_id IS NOT NULL AND executor_agent_id IS NULL)
        OR (executor_kind = 'agent' AND executor_agent_id IS NOT NULL AND executor_user_id IS NULL)
    )
);

CREATE INDEX test_run_case_case_idx ON test_run_case (case_id);

CREATE TABLE doc (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL REFERENCES project (id),
    path text NOT NULL,
    title text NOT NULL,
    body text NOT NULL DEFAULT '',
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT doc_path_unique UNIQUE (project_id, path),
    CONSTRAINT doc_path_not_blank CHECK (btrim(path) <> ''),
    CONSTRAINT doc_title_not_blank CHECK (btrim(title) <> ''),
    CONSTRAINT doc_version_check CHECK (version >= 1)
);

CREATE TABLE doc_version (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    doc_id uuid NOT NULL REFERENCES doc (id),
    number integer NOT NULL,
    title text NOT NULL,
    body text NOT NULL DEFAULT '',
    editor_kind text NOT NULL,
    editor_user_id uuid REFERENCES "user" (id),
    editor_agent_id uuid REFERENCES agent (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT doc_version_unique UNIQUE (doc_id, number),
    CONSTRAINT doc_version_number_check CHECK (number > 0),
    CONSTRAINT doc_version_editor_check CHECK (
        (editor_kind = 'human' AND editor_user_id IS NOT NULL AND editor_agent_id IS NULL)
        OR (editor_kind = 'agent' AND editor_agent_id IS NOT NULL AND editor_user_id IS NULL)
    )
);

CREATE TABLE doc_requirement (
    doc_id uuid NOT NULL REFERENCES doc (id),
    requirement_id uuid NOT NULL REFERENCES requirement (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (doc_id, requirement_id)
);

CREATE TABLE attachment (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL REFERENCES project (id),
    object_type text NOT NULL,
    object_id uuid NOT NULL,
    filename text NOT NULL,
    content_type text NOT NULL DEFAULT 'application/octet-stream',
    size_bytes bigint NOT NULL,
    sha256 bytea NOT NULL,
    uploader_id uuid NOT NULL REFERENCES "user" (id),
    deleted_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT attachment_object_check CHECK (object_type IN (
        'requirement', 'task', 'bug', 'test_case', 'comment', 'doc'
    )),
    CONSTRAINT attachment_filename_not_blank CHECK (btrim(filename) <> ''),
    CONSTRAINT attachment_size_check CHECK (size_bytes >= 0),
    CONSTRAINT attachment_hash_check CHECK (octet_length(sha256) = 32)
);

CREATE INDEX attachment_object_idx ON attachment (project_id, object_type, object_id);

CREATE TABLE notification (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES "user" (id),
    project_id uuid REFERENCES project (id),
    event text NOT NULL,
    title text NOT NULL,
    link text NOT NULL DEFAULT '',
    read_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT notification_event_not_blank CHECK (btrim(event) <> ''),
    CONSTRAINT notification_title_not_blank CHECK (btrim(title) <> '')
);

CREATE INDEX notification_user_idx ON notification (user_id, read_at, created_at DESC);

CREATE TABLE notify_hook (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL REFERENCES project (id),
    kind text NOT NULL,
    address text NOT NULL,
    events jsonb NOT NULL DEFAULT '[]',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT notify_hook_kind_check CHECK (kind IN ('wecom', 'dingtalk', 'feishu', 'slack')),
    CONSTRAINT notify_hook_address_not_blank CHECK (btrim(address) <> '')
);

CREATE TABLE system_setting (
    key text PRIMARY KEY,
    value jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT system_setting_key_not_blank CHECK (btrim(key) <> '')
);

CREATE TABLE burndown_snapshot (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    version_id uuid NOT NULL REFERENCES version (id),
    day date NOT NULL,
    remaining_tasks integer NOT NULL,
    remaining_hours double precision NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT burndown_day_unique UNIQUE (version_id, day),
    CONSTRAINT burndown_remaining_check CHECK (remaining_tasks >= 0 AND remaining_hours >= 0)
);

CREATE TABLE repo (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL UNIQUE REFERENCES project (id),
    url text NOT NULL,
    credential text NOT NULL DEFAULT '',
    branch text NOT NULL DEFAULT 'main',
    doc_dir text NOT NULL DEFAULT 'docs',
    convention text NOT NULL DEFAULT 'zh',
    last_commit text NOT NULL DEFAULT '',
    webhook_secret text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT repo_url_not_blank CHECK (btrim(url) <> ''),
    CONSTRAINT repo_convention_check CHECK (convention IN ('zh', 'en'))
);

CREATE TABLE artifact (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    repo_id uuid NOT NULL REFERENCES repo (id),
    path text NOT NULL,
    kind text NOT NULL DEFAULT 'doc',
    title text NOT NULL DEFAULT '',
    requirement_code text NOT NULL DEFAULT '',
    commit_id text NOT NULL DEFAULT '',
    author text NOT NULL DEFAULT '',
    committed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT artifact_path_unique UNIQUE (repo_id, path),
    CONSTRAINT artifact_path_not_blank CHECK (btrim(path) <> ''),
    CONSTRAINT artifact_kind_check CHECK (kind IN ('doc', 'image', 'prototype', 'other'))
);

CREATE TABLE lint_issue (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    repo_id uuid NOT NULL REFERENCES repo (id),
    path text NOT NULL,
    rule text NOT NULL,
    message text NOT NULL,
    found_at timestamptz NOT NULL DEFAULT now(),
    resolved_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT lint_issue_path_not_blank CHECK (btrim(path) <> ''),
    CONSTRAINT lint_issue_rule_not_blank CHECK (btrim(rule) <> '')
);

CREATE UNIQUE INDEX lint_issue_open_key ON lint_issue (repo_id, path, rule) WHERE resolved_at IS NULL;

-- +goose StatementBegin
DO $$
DECLARE
    updated_table text;
BEGIN
    FOREACH updated_table IN ARRAY ARRAY[
        'department', 'effort', 'test_case', 'bug', 'test_run', 'test_run_case',
        'doc', 'doc_version', 'doc_requirement', 'attachment', 'notification',
        'notify_hook', 'system_setting', 'burndown_snapshot', 'repo', 'artifact', 'lint_issue'
    ]
    LOOP
        EXECUTE format(
            'CREATE TRIGGER set_updated_at BEFORE UPDATE ON %I FOR EACH ROW EXECUTE FUNCTION set_updated_at()',
            updated_table
        );
    END LOOP;
END;
$$;
-- +goose StatementEnd

-- +goose Down

DROP TABLE IF EXISTS lint_issue, artifact, repo, burndown_snapshot, system_setting, notify_hook,
    notification, attachment, doc_requirement, doc_version, doc, test_run_case, test_run, bug,
    test_case, effort;

DROP TRIGGER IF EXISTS sync_user_admin ON "user";
DROP FUNCTION IF EXISTS sync_user_admin();

ALTER TABLE task DROP CONSTRAINT IF EXISTS task_priority_check, DROP CONSTRAINT IF EXISTS task_hours_check;
ALTER TABLE task DROP COLUMN IF EXISTS priority, DROP COLUMN IF EXISTS due_on,
    DROP COLUMN IF EXISTS estimate_hours, DROP COLUMN IF EXISTS spent_hours, DROP COLUMN IF EXISTS remaining_hours;

ALTER TABLE requirement_phase DROP COLUMN IF EXISTS started_at, DROP COLUMN IF EXISTS passed_at;
ALTER TABLE requirement DROP COLUMN IF EXISTS body, DROP COLUMN IF EXISTS acceptance;

ALTER TABLE project DROP CONSTRAINT IF EXISTS project_status_check, DROP CONSTRAINT IF EXISTS project_dates_check,
    DROP CONSTRAINT IF EXISTS project_bug_seq_check, DROP CONSTRAINT IF EXISTS project_case_seq_check,
    DROP CONSTRAINT IF EXISTS project_run_seq_check;
ALTER TABLE project DROP COLUMN IF EXISTS status, DROP COLUMN IF EXISTS department_id, DROP COLUMN IF EXISTS summary,
    DROP COLUMN IF EXISTS starts_on, DROP COLUMN IF EXISTS ends_on,
    DROP COLUMN IF EXISTS bug_seq, DROP COLUMN IF EXISTS case_seq, DROP COLUMN IF EXISTS run_seq;

ALTER TABLE "user" DROP CONSTRAINT IF EXISTS user_global_role_check, DROP CONSTRAINT IF EXISTS user_failed_logins_check;
ALTER TABLE "user" DROP COLUMN IF EXISTS department_id, DROP COLUMN IF EXISTS job_title, DROP COLUMN IF EXISTS phone,
    DROP COLUMN IF EXISTS global_role, DROP COLUMN IF EXISTS failed_logins, DROP COLUMN IF EXISTS locked_until,
    DROP COLUMN IF EXISTS last_login_at, DROP COLUMN IF EXISTS must_change_password, DROP COLUMN IF EXISTS email_notify;

DROP TABLE IF EXISTS department;
DROP FUNCTION IF EXISTS department_depth_ok();
