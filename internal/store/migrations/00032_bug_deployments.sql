-- +goose Up
ALTER TABLE bug ADD CONSTRAINT bug_id_project_unique UNIQUE (id, project_id);
ALTER TABLE deployment ADD COLUMN bug_only boolean NOT NULL DEFAULT false,
    DROP CONSTRAINT deployment_ref_not_blank,
    ADD CONSTRAINT deployment_ref_required CHECK (bug_only OR btrim(commit_ref) <> '');

CREATE TABLE deployment_bug (
    deployment_id uuid NOT NULL,
    bug_id uuid NOT NULL,
    project_id uuid NOT NULL,
    activations integer NOT NULL,
    PRIMARY KEY (deployment_id, bug_id),
    FOREIGN KEY (deployment_id, project_id) REFERENCES deployment (id, project_id),
    FOREIGN KEY (bug_id, project_id) REFERENCES bug (id, project_id)
);
CREATE INDEX deployment_bug_round_idx ON deployment_bug (bug_id, activations);

-- Only explicit changes to this fix affect its availability in an environment.
CREATE VIEW live_bug_release AS
SELECT latest.bug_id, latest.environment_id, latest.deployment_id, latest.deployed_at
FROM (
    SELECT DISTINCT ON (db.bug_id, d.environment_id)
        db.bug_id, d.environment_id, db.deployment_id, d.deployed_at, d.result
    FROM deployment_bug db
    JOIN bug b ON b.id = db.bug_id AND b.activations = db.activations
    JOIN deployment d ON d.id = db.deployment_id
    WHERE d.result <> 'failed' AND b.resolution = 'fixed'
    ORDER BY db.bug_id, d.environment_id, d.deployed_at DESC, d.created_at DESC, d.id DESC
) latest WHERE latest.result = 'success';

-- +goose Down
DROP VIEW live_bug_release;
DROP TABLE deployment_bug;
ALTER TABLE bug DROP CONSTRAINT bug_id_project_unique;
UPDATE deployment SET commit_ref = 'bug-release:' || id::text WHERE commit_ref = '';
ALTER TABLE deployment DROP CONSTRAINT deployment_ref_required, DROP COLUMN bug_only,
    ADD CONSTRAINT deployment_ref_not_blank CHECK (btrim(commit_ref) <> '');
