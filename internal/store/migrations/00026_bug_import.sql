-- +goose Up
ALTER TABLE agent ADD COLUMN import_bug_grantor_id uuid REFERENCES "user"(id);

-- External names are display-only. They must not become local identities or permissions.
ALTER TABLE bug
    ADD COLUMN import_source text NOT NULL DEFAULT '',
    ADD COLUMN external_id text NOT NULL DEFAULT '',
    ADD COLUMN import_agent_id uuid,
    ADD COLUMN external_reporter text NOT NULL DEFAULT '',
    ADD COLUMN external_assignee text NOT NULL DEFAULT '',
    ADD COLUMN external_resolver text NOT NULL DEFAULT '',
    ADD COLUMN external_closer text NOT NULL DEFAULT '',
    ADD FOREIGN KEY (import_agent_id, project_id) REFERENCES agent(id, project_id),
    ADD CHECK ((import_source = '' AND external_id = '' AND import_agent_id IS NULL)
            OR (import_source <> '' AND external_id <> '' AND import_agent_id IS NOT NULL)),
    DROP CONSTRAINT bug_reporter_check,
    ADD CONSTRAINT bug_reporter_check CHECK (
        (reporter_kind = 'human' AND reporter_user_id IS NOT NULL AND reporter_agent_id IS NULL)
        OR (reporter_kind = 'agent' AND reporter_user_id IS NULL AND reporter_agent_id IS NOT NULL)
        OR (reporter_kind = 'external' AND reporter_user_id IS NULL AND reporter_agent_id IS NULL
            AND external_reporter <> '' AND import_agent_id IS NOT NULL)
    );
CREATE UNIQUE INDEX bug_import_unique ON bug (project_id, import_source, external_id) WHERE external_id <> '';

-- +goose Down
DELETE FROM agent_closure_preview WHERE operation = 'import_bugs';
UPDATE bug SET reporter_kind = 'agent', reporter_agent_id = import_agent_id WHERE reporter_kind = 'external';
ALTER TABLE bug DROP CONSTRAINT bug_reporter_check,
    ADD CONSTRAINT bug_reporter_check CHECK (
        (reporter_kind = 'human' AND reporter_user_id IS NOT NULL AND reporter_agent_id IS NULL)
        OR (reporter_kind = 'agent' AND reporter_user_id IS NULL AND reporter_agent_id IS NOT NULL)
    ),
    DROP COLUMN import_source, DROP COLUMN external_id, DROP COLUMN import_agent_id,
    DROP COLUMN external_reporter, DROP COLUMN external_assignee, DROP COLUMN external_resolver, DROP COLUMN external_closer;
ALTER TABLE agent DROP COLUMN import_bug_grantor_id;
