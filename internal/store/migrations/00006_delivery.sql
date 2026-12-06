-- Delivery tables (REQ-010/T4, 模块设计 §15、§20).
-- 00001–00005 stay as they were.

-- +goose Up

-- Composite foreign keys need a unique key on (id, project_id).
ALTER TABLE requirement ADD CONSTRAINT requirement_id_project_unique UNIQUE (id, project_id);

ALTER TABLE requirement
    ADD CONSTRAINT requirement_source_check CHECK (source IN (
        '', 'contract', 'meeting', 'chat', 'email', 'verbal', 'other'
    )),
    ADD COLUMN raised_by text NOT NULL DEFAULT '',
    ADD COLUMN confirmed_by text NOT NULL DEFAULT '',
    ADD COLUMN confirm_via text NOT NULL DEFAULT '',
    ADD COLUMN confirmed_at timestamptz,
    ADD COLUMN related_requirement_id uuid,
    ADD COLUMN relation text NOT NULL DEFAULT '',
    ADD CONSTRAINT requirement_relation_check CHECK (
        (related_requirement_id IS NULL AND relation = '')
        OR (related_requirement_id IS NOT NULL AND relation IN ('supplement', 'change'))
    ),
    ADD CONSTRAINT requirement_not_self CHECK (related_requirement_id IS NULL OR related_requirement_id <> id),
    ADD CONSTRAINT requirement_related_project_fkey
        FOREIGN KEY (related_requirement_id, project_id) REFERENCES requirement (id, project_id);

ALTER TABLE version_phase ADD COLUMN baseline_on date;

CREATE TABLE dependency (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL REFERENCES project (id),
    name text NOT NULL,
    party text NOT NULL,
    contact text NOT NULL DEFAULT '',
    kind text NOT NULL,
    status text NOT NULL DEFAULT 'waiting',
    owner_id uuid REFERENCES "user" (id),
    needed text NOT NULL DEFAULT '',
    progress text NOT NULL DEFAULT '',
    verify_note text NOT NULL DEFAULT '',
    skip_reason text NOT NULL DEFAULT '',
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT dependency_id_project_unique UNIQUE (id, project_id),
    CONSTRAINT dependency_name_not_blank CHECK (btrim(name) <> ''),
    CONSTRAINT dependency_party_not_blank CHECK (btrim(party) <> ''),
    CONSTRAINT dependency_kind_check CHECK (kind IN ('payment', 'invoice', 'hardware', 'system', 'data', 'other')),
    CONSTRAINT dependency_status_check CHECK (status IN (
        'waiting', 'received', 'developing', 'integrating', 'done', 'wont'
    )),
    CONSTRAINT dependency_done_check CHECK (status <> 'done' OR btrim(verify_note) <> ''),
    CONSTRAINT dependency_wont_check CHECK (status <> 'wont' OR btrim(skip_reason) <> ''),
    CONSTRAINT dependency_version_check CHECK (version >= 1)
);

CREATE INDEX dependency_project_idx ON dependency (project_id, status);

CREATE TABLE dependency_requirement (
    dependency_id uuid NOT NULL,
    requirement_id uuid NOT NULL,
    project_id uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (dependency_id, requirement_id),
    CONSTRAINT dependency_requirement_dep_fkey FOREIGN KEY (dependency_id, project_id) REFERENCES dependency (id, project_id),
    CONSTRAINT dependency_requirement_req_fkey FOREIGN KEY (requirement_id, project_id) REFERENCES requirement (id, project_id)
);

ALTER TABLE blocker
    ADD COLUMN dependency_id uuid,
    ADD CONSTRAINT blocker_dependency_project_fkey FOREIGN KEY (dependency_id, project_id) REFERENCES dependency (id, project_id);

CREATE TABLE environment (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL REFERENCES project (id),
    name text NOT NULL,
    purpose text NOT NULL,
    url text NOT NULL DEFAULT '',
    note text NOT NULL DEFAULT '',
    deployed_version_id uuid,
    deployed_commit text NOT NULL DEFAULT '',
    owner_id uuid REFERENCES "user" (id),
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT environment_name_unique UNIQUE (project_id, name),
    CONSTRAINT environment_id_project_unique UNIQUE (id, project_id),
    CONSTRAINT environment_version_project_fkey FOREIGN KEY (deployed_version_id, project_id) REFERENCES version (id, project_id),
    CONSTRAINT environment_name_not_blank CHECK (btrim(name) <> ''),
    CONSTRAINT environment_purpose_check CHECK (purpose IN ('development', 'test', 'acceptance', 'production')),
    CONSTRAINT environment_version_check CHECK (version >= 1)
);

CREATE TABLE deployment (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL,
    environment_id uuid NOT NULL,
    version_id uuid,
    commit_ref text NOT NULL,
    deployed_at timestamptz NOT NULL DEFAULT now(),
    actor_kind text NOT NULL,
    actor_user_id uuid REFERENCES "user" (id),
    actor_agent_id uuid REFERENCES agent (id),
    result text NOT NULL,
    note text NOT NULL DEFAULT '',
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT deployment_id_project_unique UNIQUE (id, project_id),
    CONSTRAINT deployment_environment_project_fkey FOREIGN KEY (environment_id, project_id) REFERENCES environment (id, project_id),
    CONSTRAINT deployment_version_project_fkey FOREIGN KEY (version_id, project_id) REFERENCES version (id, project_id),
    CONSTRAINT deployment_ref_not_blank CHECK (btrim(commit_ref) <> ''),
    CONSTRAINT deployment_result_check CHECK (result IN ('success', 'failed', 'rolled_back')),
    CONSTRAINT deployment_actor_check CHECK (
        (actor_kind = 'human' AND actor_user_id IS NOT NULL AND actor_agent_id IS NULL)
        OR (actor_kind = 'agent' AND actor_agent_id IS NOT NULL AND actor_user_id IS NULL)
    ),
    CONSTRAINT deployment_version_check CHECK (version >= 1)
);

CREATE INDEX deployment_environment_idx ON deployment (environment_id, deployed_at);

CREATE TABLE deployment_requirement (
    deployment_id uuid NOT NULL,
    requirement_id uuid NOT NULL,
    project_id uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (deployment_id, requirement_id),
    CONSTRAINT deployment_requirement_dep_fkey FOREIGN KEY (deployment_id, project_id) REFERENCES deployment (id, project_id),
    CONSTRAINT deployment_requirement_req_fkey FOREIGN KEY (requirement_id, project_id) REFERENCES requirement (id, project_id)
);

CREATE TABLE credential (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL,
    environment_id uuid,
    dependency_id uuid,
    name text NOT NULL,
    kind text NOT NULL,
    purpose text NOT NULL,
    allow_ai boolean NOT NULL DEFAULT false,
    secret bytea NOT NULL DEFAULT ''::bytea,
    file_name text NOT NULL DEFAULT '',
    file_hash text NOT NULL DEFAULT '',
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT credential_environment_project_fkey FOREIGN KEY (environment_id, project_id) REFERENCES environment (id, project_id),
    CONSTRAINT credential_dependency_project_fkey FOREIGN KEY (dependency_id, project_id) REFERENCES dependency (id, project_id),
    CONSTRAINT credential_name_not_blank CHECK (btrim(name) <> ''),
    CONSTRAINT credential_kind_check CHECK (kind IN ('password', 'certificate', 'key')),
    CONSTRAINT credential_purpose_check CHECK (purpose IN ('test', 'production')),
    CONSTRAINT credential_parent_check CHECK (
        (environment_id IS NOT NULL AND dependency_id IS NULL)
        OR (environment_id IS NULL AND dependency_id IS NOT NULL)
    ),
    CONSTRAINT credential_payload_check CHECK (
        (octet_length(secret) > 0 AND file_hash = '' AND file_name = '')
        OR (octet_length(secret) = 0 AND btrim(file_hash) <> '' AND btrim(file_name) <> '')
    ),
    CONSTRAINT credential_ai_check CHECK (purpose <> 'production' OR NOT allow_ai),
    CONSTRAINT credential_version_check CHECK (version >= 1)
);

CREATE INDEX credential_project_idx ON credential (project_id);

CREATE TABLE credential_grant (
    credential_id uuid NOT NULL REFERENCES credential (id),
    user_id uuid NOT NULL REFERENCES "user" (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (credential_id, user_id)
);

CREATE TABLE plan_change (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL,
    version_id uuid NOT NULL,
    phase text NOT NULL,
    old_planned date,
    new_planned date,
    reason text NOT NULL,
    changed_by uuid NOT NULL REFERENCES "user" (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT plan_change_version_project_fkey FOREIGN KEY (version_id, project_id) REFERENCES version (id, project_id),
    CONSTRAINT plan_change_phase_check CHECK (phase IN (
        'requirement', 'prototype', 'design', 'development', 'testing', 'release'
    )),
    CONSTRAINT plan_change_reason_check CHECK (btrim(reason) <> ''),
    CONSTRAINT plan_change_dates_check CHECK (old_planned IS DISTINCT FROM new_planned)
);

CREATE INDEX plan_change_version_idx ON plan_change (version_id, created_at);

CREATE TRIGGER set_updated_at BEFORE UPDATE ON dependency
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER set_updated_at BEFORE UPDATE ON environment
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER set_updated_at BEFORE UPDATE ON deployment
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER set_updated_at BEFORE UPDATE ON credential
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down

DROP TABLE IF EXISTS plan_change;
DROP TABLE IF EXISTS credential_grant;
DROP TABLE IF EXISTS credential;
DROP TABLE IF EXISTS deployment_requirement;
DROP TABLE IF EXISTS deployment;
DROP TABLE IF EXISTS environment;
ALTER TABLE blocker DROP CONSTRAINT IF EXISTS blocker_dependency_project_fkey;
ALTER TABLE blocker DROP COLUMN IF EXISTS dependency_id;
DROP TABLE IF EXISTS dependency_requirement;
DROP TABLE IF EXISTS dependency;

ALTER TABLE version_phase DROP COLUMN IF EXISTS baseline_on;

ALTER TABLE requirement DROP CONSTRAINT IF EXISTS requirement_related_project_fkey;
ALTER TABLE requirement DROP CONSTRAINT IF EXISTS requirement_not_self;
ALTER TABLE requirement DROP CONSTRAINT IF EXISTS requirement_relation_check;
ALTER TABLE requirement DROP CONSTRAINT IF EXISTS requirement_source_check;
ALTER TABLE requirement DROP COLUMN IF EXISTS relation;
ALTER TABLE requirement DROP COLUMN IF EXISTS related_requirement_id;
ALTER TABLE requirement DROP COLUMN IF EXISTS confirmed_at;
ALTER TABLE requirement DROP COLUMN IF EXISTS confirm_via;
ALTER TABLE requirement DROP COLUMN IF EXISTS confirmed_by;
ALTER TABLE requirement DROP COLUMN IF EXISTS raised_by;
ALTER TABLE requirement DROP CONSTRAINT IF EXISTS requirement_id_project_unique;
