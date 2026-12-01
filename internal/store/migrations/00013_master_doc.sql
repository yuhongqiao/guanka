-- Master documents, versions and baselines (REQ-031).
-- 00001–00012 stay as they were.

-- +goose Up

CREATE TABLE master_doc (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL REFERENCES project (id),
    kind text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT master_doc_kind_check CHECK (kind IN ('requirements', 'prototype', 'design', 'test_plan')),
    CONSTRAINT master_doc_project_kind_key UNIQUE (project_id, kind)
);

CREATE TABLE master_doc_version (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    doc_id uuid NOT NULL REFERENCES master_doc (id),
    project_id uuid NOT NULL REFERENCES project (id),
    number integer NOT NULL,
    format text NOT NULL,
    body text NOT NULL DEFAULT '',
    file_name text NOT NULL DEFAULT '',
    file_size bigint NOT NULL DEFAULT 0,
    file_hash text NOT NULL DEFAULT '',
    media_type text NOT NULL DEFAULT '',
    note text NOT NULL,
    requirements text[] NOT NULL DEFAULT '{}',
    submitter_kind text NOT NULL,
    submitter_user_id uuid,
    submitter_agent_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT master_doc_version_number_positive CHECK (number >= 1),
    CONSTRAINT master_doc_version_format_check CHECK (format IN ('markdown', 'html', 'zip', 'pdf', 'image', 'file')),
    CONSTRAINT master_doc_version_note_not_blank CHECK (btrim(note) <> ''),
    CONSTRAINT master_doc_version_doc_number_key UNIQUE (doc_id, number),
    CONSTRAINT master_doc_version_submitter_check CHECK (
        (submitter_kind = 'human' AND submitter_user_id IS NOT NULL AND submitter_agent_id IS NULL)
        OR (submitter_kind = 'agent' AND submitter_agent_id IS NOT NULL AND submitter_user_id IS NULL)
    )
);

CREATE INDEX master_doc_version_doc_idx ON master_doc_version (doc_id, number);

CREATE TABLE baseline (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL REFERENCES project (id),
    version_id uuid NOT NULL,
    name text NOT NULL,
    trigger text NOT NULL,
    actor_kind text NOT NULL,
    actor_user_id uuid,
    actor_agent_id uuid,
    requirements_snapshot jsonb NOT NULL,
    testing_snapshot jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT baseline_project_name_key UNIQUE (project_id, name),
    CONSTRAINT baseline_trigger_check CHECK (trigger IN ('design_passed', 'version_closed', 'manual')),
    CONSTRAINT baseline_version_fkey FOREIGN KEY (version_id, project_id) REFERENCES version (id, project_id),
    CONSTRAINT baseline_name_not_blank CHECK (char_length(btrim(name)) BETWEEN 1 AND 80),
    CONSTRAINT baseline_actor_check CHECK (
        (actor_kind = 'human' AND actor_user_id IS NOT NULL AND actor_agent_id IS NULL)
        OR (actor_kind = 'agent' AND actor_agent_id IS NOT NULL AND actor_user_id IS NULL)
    )
);

CREATE UNIQUE INDEX baseline_design_once ON baseline (version_id) WHERE trigger = 'design_passed';
CREATE UNIQUE INDEX baseline_close_once ON baseline (version_id) WHERE trigger = 'version_closed';
CREATE INDEX baseline_version_idx ON baseline (version_id, created_at);

CREATE TABLE baseline_doc (
    baseline_id uuid NOT NULL REFERENCES baseline (id),
    kind text NOT NULL,
    version_number integer,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (baseline_id, kind),
    CONSTRAINT baseline_doc_kind_check CHECK (kind IN ('requirements', 'prototype', 'design', 'test_plan')),
    CONSTRAINT baseline_doc_number_check CHECK (version_number IS NULL OR version_number >= 1)
);

CREATE TABLE review_master_version (
    review_id uuid NOT NULL REFERENCES review (id),
    kind text NOT NULL,
    version_number integer,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (review_id, kind),
    CONSTRAINT review_master_kind_check CHECK (kind IN ('requirements', 'prototype', 'design', 'test_plan')),
    CONSTRAINT review_master_number_check CHECK (version_number IS NULL OR version_number >= 1)
);

ALTER TABLE requirement
    ADD COLUMN affected_docs text[] NOT NULL DEFAULT '{}',
    ADD CONSTRAINT requirement_affected_docs_check CHECK (
        affected_docs <@ ARRAY['requirements', 'prototype', 'design', 'test_plan', 'none']::text[]
        AND NOT ('none' = ANY (affected_docs) AND cardinality(affected_docs) <> 1)
    );

CREATE TRIGGER set_updated_at BEFORE UPDATE ON master_doc
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER set_updated_at BEFORE UPDATE ON master_doc_version
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER set_updated_at BEFORE UPDATE ON baseline
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER set_updated_at BEFORE UPDATE ON baseline_doc
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER set_updated_at BEFORE UPDATE ON review_master_version
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down

DROP TABLE review_master_version;
DROP TABLE baseline_doc;
DROP TABLE baseline;
DROP TABLE master_doc_version;
DROP TABLE master_doc;

ALTER TABLE requirement DROP CONSTRAINT requirement_affected_docs_check;
ALTER TABLE requirement DROP COLUMN affected_docs;
