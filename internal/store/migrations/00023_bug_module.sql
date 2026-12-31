-- +goose Up
CREATE TABLE bug_module (
    project_id uuid NOT NULL REFERENCES project (id),
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    name text NOT NULL CHECK (char_length(btrim(name)) BETWEEN 1 AND 40),
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, id)
);
CREATE UNIQUE INDEX bug_module_name_unique ON bug_module (project_id, lower(name));

ALTER TABLE bug ADD COLUMN module_id uuid,
    ADD CONSTRAINT bug_module_fk FOREIGN KEY (project_id, module_id)
    REFERENCES bug_module (project_id, id);
CREATE INDEX bug_module_idx ON bug (project_id, module_id);

-- +goose Down
ALTER TABLE bug DROP COLUMN module_id;
DROP TABLE bug_module;
