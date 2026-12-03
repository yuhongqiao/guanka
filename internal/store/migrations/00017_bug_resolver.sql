-- Who resolved a bug, when that person is an AI. resolved_by stays the human.
-- Old rows keep resolver_kind NULL and are not backfilled. 00001–00016 stay as they were.

-- +goose Up

ALTER TABLE bug
    ADD COLUMN resolver_kind text,
    ADD COLUMN resolver_agent_id uuid REFERENCES agent (id);

ALTER TABLE bug ADD CONSTRAINT bug_resolver_check CHECK (
    resolver_kind IS NULL
    OR (resolver_kind = 'human' AND resolved_by IS NOT NULL AND resolver_agent_id IS NULL)
    OR (resolver_kind = 'agent' AND resolver_agent_id IS NOT NULL AND resolved_by IS NULL)
);

-- +goose Down

ALTER TABLE bug DROP CONSTRAINT bug_resolver_check;
ALTER TABLE bug DROP COLUMN resolver_agent_id;
ALTER TABLE bug DROP COLUMN resolver_kind;
