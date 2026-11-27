-- M1 tables. repo, artifact and lint_issue are M2 and are not created here.
-- Every table has created_at and updated_at. requirement_phase and task carry
-- version for optimistic locking. Requirement numbers are allocated from project.requirement_seq.
-- Rule numbers in comments refer to docs/3_方案/总体方案.md §7.

-- +goose Up

CREATE TABLE "user" (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email text NOT NULL,
    name text NOT NULL,
    password_hash text NOT NULL,
    is_admin boolean NOT NULL DEFAULT false,
    status text NOT NULL DEFAULT 'active',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT user_status_check CHECK (status IN ('active', 'disabled')),
    CONSTRAINT user_email_not_blank CHECK (btrim(email) <> ''),
    CONSTRAINT user_name_not_blank CHECK (btrim(name) <> '')
);

-- Case-insensitive, so Ada@example.com and ada@example.com cannot both sign in.
CREATE UNIQUE INDEX user_email_key ON "user" (lower(email));

CREATE TABLE session (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    token_hash bytea NOT NULL UNIQUE,
    user_id uuid NOT NULL REFERENCES "user" (id),
    expires_at timestamptz NOT NULL,
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX session_user_idx ON session (user_id);

CREATE TABLE project (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code text NOT NULL,
    name text NOT NULL,
    owner_id uuid NOT NULL REFERENCES "user" (id),
    requirement_seq integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT project_code_unique UNIQUE (code),
    CONSTRAINT project_code_not_blank CHECK (btrim(code) <> ''),
    CONSTRAINT project_name_not_blank CHECK (btrim(name) <> ''),
    CONSTRAINT project_requirement_seq_check CHECK (requirement_seq >= 0)
);

CREATE INDEX project_owner_idx ON project (owner_id);

CREATE TABLE agent (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL REFERENCES project (id),
    name text NOT NULL,
    kind text NOT NULL,
    owner_id uuid NOT NULL REFERENCES "user" (id),
    token_hash bytea NOT NULL UNIQUE,
    last_used_at timestamptz,
    enabled boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT agent_kind_check CHECK (kind IN ('claude', 'codex', 'other')),
    CONSTRAINT agent_name_not_blank CHECK (btrim(name) <> ''),
    -- Target of member_agent_project_fkey.
    CONSTRAINT agent_id_project_unique UNIQUE (id, project_id)
);

CREATE INDEX agent_project_idx ON agent (project_id);
CREATE INDEX agent_owner_idx ON agent (owner_id);

-- A member is a person or an AI, never both. kind says which id is set.
CREATE TABLE member (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL REFERENCES project (id),
    kind text NOT NULL,
    user_id uuid REFERENCES "user" (id),
    agent_id uuid,
    role text NOT NULL,
    status text NOT NULL DEFAULT 'active',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT member_kind_check CHECK (kind IN ('human', 'agent')),
    CONSTRAINT member_role_check CHECK (role IN ('manager', 'developer', 'tester', 'business', 'guest')),
    CONSTRAINT member_status_check CHECK (status IN ('active', 'disabled')),
    CONSTRAINT member_subject_check CHECK (
        (kind = 'human' AND user_id IS NOT NULL AND agent_id IS NULL)
        OR (kind = 'agent' AND agent_id IS NOT NULL AND user_id IS NULL)
    ),
    -- An AI member must be an agent of the same project.
    CONSTRAINT member_agent_project_fkey FOREIGN KEY (agent_id, project_id) REFERENCES agent (id, project_id)
);

CREATE UNIQUE INDEX member_human_key ON member (project_id, user_id) WHERE user_id IS NOT NULL;
CREATE UNIQUE INDEX member_agent_key ON member (project_id, agent_id) WHERE agent_id IS NOT NULL;

CREATE TABLE phase_config (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL REFERENCES project (id),
    phase text NOT NULL,
    pass_rule text NOT NULL DEFAULT 'all',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT phase_config_unique UNIQUE (project_id, phase),
    CONSTRAINT phase_config_phase_check CHECK (phase IN (
        'requirement', 'prototype', 'design', 'development', 'testing', 'release'
    )),
    CONSTRAINT phase_config_pass_rule_check CHECK (pass_rule IN ('all', 'any'))
);

-- Approvers are people. The application also checks they are human members of the project.
CREATE TABLE phase_approver (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    phase_config_id uuid NOT NULL REFERENCES phase_config (id),
    user_id uuid NOT NULL REFERENCES "user" (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT phase_approver_unique UNIQUE (phase_config_id, user_id)
);

CREATE INDEX phase_approver_user_idx ON phase_approver (user_id);

CREATE TABLE phase_criterion (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    phase_config_id uuid NOT NULL REFERENCES phase_config (id),
    position integer NOT NULL,
    text text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT phase_criterion_unique UNIQUE (phase_config_id, position),
    CONSTRAINT phase_criterion_position_check CHECK (position >= 0),
    CONSTRAINT phase_criterion_text_not_blank CHECK (btrim(text) <> '')
);

CREATE TABLE version (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL REFERENCES project (id),
    code text NOT NULL,
    scope text NOT NULL DEFAULT '',
    status text NOT NULL DEFAULT 'open',
    -- Counts tasks that are not attached to a requirement.
    task_seq integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT version_code_unique UNIQUE (project_id, code),
    CONSTRAINT version_code_not_blank CHECK (btrim(code) <> ''),
    CONSTRAINT version_status_check CHECK (status IN ('open', 'closed')),
    CONSTRAINT version_task_seq_check CHECK (task_seq >= 0),
    -- Target of requirement_version_project_fkey.
    CONSTRAINT version_id_project_unique UNIQUE (id, project_id)
);

CREATE TABLE version_phase (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    version_id uuid NOT NULL REFERENCES version (id),
    phase text NOT NULL,
    planned_on date,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT version_phase_unique UNIQUE (version_id, phase),
    CONSTRAINT version_phase_phase_check CHECK (phase IN (
        'requirement', 'prototype', 'design', 'development', 'testing', 'release'
    ))
);

CREATE TABLE requirement (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL REFERENCES project (id),
    version_id uuid NOT NULL,
    number integer NOT NULL,
    code text NOT NULL,
    name text NOT NULL,
    priority text NOT NULL DEFAULT 'medium',
    source text NOT NULL DEFAULT '',
    owner_id uuid REFERENCES "user" (id),
    doc_path text NOT NULL DEFAULT '',
    -- Counts tasks attached to this requirement. Version-level tasks use version.task_seq.
    task_seq integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT requirement_number_unique UNIQUE (project_id, number),
    CONSTRAINT requirement_code_unique UNIQUE (project_id, code),
    CONSTRAINT requirement_number_check CHECK (number > 0),
    CONSTRAINT requirement_name_not_blank CHECK (btrim(name) <> ''),
    CONSTRAINT requirement_priority_check CHECK (priority IN ('low', 'medium', 'high')),
    CONSTRAINT requirement_task_seq_check CHECK (task_seq >= 0),
    -- The version must belong to the same project.
    CONSTRAINT requirement_version_project_fkey FOREIGN KEY (version_id, project_id) REFERENCES version (id, project_id),
    -- Target of task_requirement_version_fkey.
    CONSTRAINT requirement_id_version_unique UNIQUE (id, version_id)
);

CREATE INDEX requirement_version_idx ON requirement (version_id);
CREATE INDEX requirement_owner_idx ON requirement (owner_id);

CREATE TABLE blocker (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL REFERENCES project (id),
    summary text NOT NULL,
    waiting_on text NOT NULL DEFAULT '',
    started_on date NOT NULL DEFAULT CURRENT_DATE,
    status text NOT NULL DEFAULT 'open',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT blocker_summary_not_blank CHECK (btrim(summary) <> ''),
    CONSTRAINT blocker_status_check CHECK (status IN ('open', 'cleared'))
);

CREATE INDEX blocker_project_idx ON blocker (project_id, status);

CREATE TABLE blocker_requirement (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    blocker_id uuid NOT NULL REFERENCES blocker (id),
    requirement_id uuid NOT NULL REFERENCES requirement (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT blocker_requirement_unique UNIQUE (blocker_id, requirement_id)
);

CREATE INDEX blocker_requirement_req_idx ON blocker_requirement (requirement_id);

CREATE TABLE review (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    version_id uuid NOT NULL REFERENCES version (id),
    phase text NOT NULL,
    applicant_kind text NOT NULL,
    applicant_user_id uuid REFERENCES "user" (id),
    applicant_agent_id uuid REFERENCES agent (id),
    self_check text NOT NULL DEFAULT '',
    status text NOT NULL DEFAULT 'pending',
    issues text NOT NULL DEFAULT '',
    deadline date,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT review_phase_check CHECK (phase IN (
        'requirement', 'prototype', 'design', 'development', 'testing', 'release'
    )),
    CONSTRAINT review_status_check CHECK (status IN ('pending', 'passed', 'conditional', 'rejected', 'withdrawn')),
    CONSTRAINT review_applicant_check CHECK (
        (applicant_kind = 'human' AND applicant_user_id IS NOT NULL AND applicant_agent_id IS NULL)
        OR (applicant_kind = 'agent' AND applicant_agent_id IS NOT NULL AND applicant_user_id IS NULL)
    ),
    -- Rule 6: a conditional pass keeps the votes' issues and the earliest deadline.
    CONSTRAINT review_conditional_check CHECK (
        status <> 'conditional' OR (btrim(issues) <> '' AND deadline IS NOT NULL)
    )
);

CREATE INDEX review_version_idx ON review (version_id, phase, status);

CREATE TABLE review_item (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    review_id uuid NOT NULL REFERENCES review (id),
    requirement_id uuid NOT NULL REFERENCES requirement (id),
    -- M1 stores the links the applicant typed. M2 replaces them with a commit id.
    artifact_links jsonb NOT NULL DEFAULT '[]',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT review_item_unique UNIQUE (review_id, requirement_id)
);

CREATE INDEX review_item_requirement_idx ON review_item (requirement_id);

CREATE TABLE review_vote (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    review_id uuid NOT NULL REFERENCES review (id),
    user_id uuid NOT NULL REFERENCES "user" (id),
    conclusion text NOT NULL,
    comment text NOT NULL DEFAULT '',
    checks jsonb NOT NULL DEFAULT '[]',
    issues text NOT NULL DEFAULT '',
    deadline date,
    voted_at timestamptz NOT NULL DEFAULT now(),
    voter_ip text,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT review_vote_unique UNIQUE (review_id, user_id),
    CONSTRAINT review_vote_conclusion_check CHECK (conclusion IN ('pass', 'conditional', 'reject')),
    -- Rule 6: every conditional vote carries its own issues and deadline.
    CONSTRAINT review_vote_conditional_check CHECK (
        conclusion <> 'conditional' OR (btrim(issues) <> '' AND deadline IS NOT NULL)
    )
);

CREATE INDEX review_vote_user_idx ON review_vote (user_id);

-- The phase can point at one review. A pending status is impossible without that
-- pointer. Another review row can still be inserted; the application has to set
-- this column for the phase to enter pending review.
CREATE TABLE requirement_phase (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    requirement_id uuid NOT NULL REFERENCES requirement (id),
    phase text NOT NULL,
    status text NOT NULL,
    note text NOT NULL DEFAULT '',
    editor_kind text,
    editor_user_id uuid REFERENCES "user" (id),
    editor_agent_id uuid REFERENCES agent (id),
    blocked_from text,
    blocker_id uuid REFERENCES blocker (id),
    pending_review_id uuid REFERENCES review (id),
    forced_open boolean NOT NULL DEFAULT false,
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT requirement_phase_unique UNIQUE (requirement_id, phase),
    CONSTRAINT requirement_phase_phase_check CHECK (phase IN (
        'requirement', 'prototype', 'design', 'development', 'testing', 'release'
    )),
    CONSTRAINT requirement_phase_status_check CHECK (status IN (
        'not_started', 'in_progress', 'pending_review', 'passed', 'blocked', 'skipped'
    )),
    CONSTRAINT requirement_phase_version_check CHECK (version >= 1),
    CONSTRAINT requirement_phase_editor_check CHECK (
        (editor_kind IS NULL AND editor_user_id IS NULL AND editor_agent_id IS NULL)
        OR (editor_kind = 'human' AND editor_user_id IS NOT NULL AND editor_agent_id IS NULL)
        OR (editor_kind = 'agent' AND editor_agent_id IS NOT NULL AND editor_user_id IS NULL)
    ),
    -- Rule 3: only a not-started or in-progress phase can be blocked. A phase pending
    -- review keeps its review until the review is withdrawn or rejected.
    CONSTRAINT requirement_phase_blocked_check CHECK (
        (status = 'blocked' AND blocker_id IS NOT NULL AND blocked_from IN ('not_started', 'in_progress'))
        OR (status <> 'blocked' AND blocker_id IS NULL AND blocked_from IS NULL)
    ),
    CONSTRAINT requirement_phase_review_check CHECK (
        (status = 'pending_review' AND pending_review_id IS NOT NULL)
        OR (status <> 'pending_review' AND pending_review_id IS NULL)
    )
);

CREATE INDEX requirement_phase_blocker_idx ON requirement_phase (blocker_id);
CREATE INDEX requirement_phase_review_idx ON requirement_phase (pending_review_id);

CREATE TABLE task (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    version_id uuid NOT NULL REFERENCES version (id),
    phase text NOT NULL,
    requirement_id uuid,
    number integer NOT NULL,
    code text NOT NULL,
    name text NOT NULL,
    done_when text NOT NULL DEFAULT '',
    assignee_kind text,
    assignee_user_id uuid REFERENCES "user" (id),
    assignee_agent_id uuid REFERENCES agent (id),
    status text NOT NULL DEFAULT 'not_started',
    evidence text NOT NULL DEFAULT '',
    cancel_reason text NOT NULL DEFAULT '',
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT task_number_check CHECK (number > 0),
    CONSTRAINT task_name_not_blank CHECK (btrim(name) <> ''),
    CONSTRAINT task_phase_check CHECK (phase IN (
        'requirement', 'prototype', 'design', 'development', 'testing', 'release'
    )),
    CONSTRAINT task_status_check CHECK (status IN ('not_started', 'in_progress', 'pending_review', 'passed', 'cancelled')),
    -- Rule 5: a project manager cancels a task only with a reason.
    CONSTRAINT task_cancel_reason_check CHECK (status <> 'cancelled' OR btrim(cancel_reason) <> ''),
    CONSTRAINT task_version_check CHECK (version >= 1),
    CONSTRAINT task_assignee_check CHECK (
        (assignee_kind IS NULL AND assignee_user_id IS NULL AND assignee_agent_id IS NULL)
        OR (assignee_kind = 'human' AND assignee_user_id IS NOT NULL AND assignee_agent_id IS NULL)
        OR (assignee_kind = 'agent' AND assignee_agent_id IS NOT NULL AND assignee_user_id IS NULL)
    ),
    -- A task attached to a requirement is in that requirement's version.
    CONSTRAINT task_requirement_version_fkey FOREIGN KEY (requirement_id, version_id) REFERENCES requirement (id, version_id)
);

-- REQ-012/T1 and REQ-013/T1 can both exist. A version-level T1 cannot be repeated.
CREATE UNIQUE INDEX task_requirement_number_key ON task (requirement_id, number) WHERE requirement_id IS NOT NULL;
CREATE UNIQUE INDEX task_requirement_code_key ON task (requirement_id, code) WHERE requirement_id IS NOT NULL;
CREATE UNIQUE INDEX task_version_number_key ON task (version_id, number) WHERE requirement_id IS NULL;
CREATE UNIQUE INDEX task_version_code_key ON task (version_id, code) WHERE requirement_id IS NULL;

CREATE INDEX task_requirement_idx ON task (requirement_id);
CREATE INDEX task_assignee_user_idx ON task (assignee_user_id);
CREATE INDEX task_assignee_agent_idx ON task (assignee_agent_id);

CREATE TABLE decision (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL REFERENCES project (id),
    summary text NOT NULL,
    reason text NOT NULL,
    impact text NOT NULL DEFAULT '',
    decided_by uuid NOT NULL REFERENCES "user" (id),
    decided_on date NOT NULL DEFAULT CURRENT_DATE,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT decision_summary_not_blank CHECK (btrim(summary) <> ''),
    CONSTRAINT decision_reason_not_blank CHECK (btrim(reason) <> '')
);

CREATE INDEX decision_project_idx ON decision (project_id, decided_on);

CREATE TABLE comment (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL REFERENCES project (id),
    requirement_id uuid REFERENCES requirement (id),
    task_id uuid REFERENCES task (id),
    review_id uuid REFERENCES review (id),
    author_kind text NOT NULL,
    author_user_id uuid REFERENCES "user" (id),
    author_agent_id uuid REFERENCES agent (id),
    body text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT comment_body_not_blank CHECK (btrim(body) <> ''),
    CONSTRAINT comment_target_check CHECK (
        (requirement_id IS NOT NULL AND task_id IS NULL AND review_id IS NULL)
        OR (requirement_id IS NULL AND task_id IS NOT NULL AND review_id IS NULL)
        OR (requirement_id IS NULL AND task_id IS NULL AND review_id IS NOT NULL)
    ),
    CONSTRAINT comment_author_check CHECK (
        (author_kind = 'human' AND author_user_id IS NOT NULL AND author_agent_id IS NULL)
        OR (author_kind = 'agent' AND author_agent_id IS NOT NULL AND author_user_id IS NULL)
    )
);

CREATE INDEX comment_requirement_idx ON comment (requirement_id);
CREATE INDEX comment_task_idx ON comment (task_id);
CREATE INDEX comment_review_idx ON comment (review_id);
CREATE INDEX comment_project_idx ON comment (project_id, created_at);

CREATE TABLE activity (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid REFERENCES project (id),
    actor_kind text NOT NULL,
    actor_user_id uuid REFERENCES "user" (id),
    actor_agent_id uuid REFERENCES agent (id),
    source text NOT NULL,
    action text NOT NULL,
    object_type text NOT NULL,
    object_id uuid,
    detail jsonb NOT NULL DEFAULT '{}',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT activity_source_check CHECK (source IN ('web', 'mcp', 'webhook', 'job')),
    CONSTRAINT activity_actor_check CHECK (
        (actor_kind = 'human' AND actor_user_id IS NOT NULL AND actor_agent_id IS NULL)
        OR (actor_kind = 'agent' AND actor_agent_id IS NOT NULL AND actor_user_id IS NULL)
        OR (actor_kind = 'system' AND actor_user_id IS NULL AND actor_agent_id IS NULL)
    )
);

CREATE INDEX activity_project_idx ON activity (project_id, created_at DESC);
CREATE INDEX activity_object_idx ON activity (object_type, object_id);
CREATE INDEX activity_actor_user_idx ON activity (actor_user_id);
CREATE INDEX activity_actor_agent_idx ON activity (actor_agent_id);

-- +goose Down

DROP TABLE activity;
DROP TABLE comment;
DROP TABLE decision;
DROP TABLE task;
DROP TABLE requirement_phase;
DROP TABLE review_vote;
DROP TABLE review_item;
DROP TABLE review;
DROP TABLE blocker_requirement;
DROP TABLE blocker;
DROP TABLE requirement;
DROP TABLE version_phase;
DROP TABLE version;
DROP TABLE phase_criterion;
DROP TABLE phase_approver;
DROP TABLE phase_config;
DROP TABLE member;
DROP TABLE agent;
DROP TABLE project;
DROP TABLE session;
DROP TABLE "user";
