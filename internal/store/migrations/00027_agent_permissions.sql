-- +goose Up
ALTER TABLE agent
    ADD COLUMN edit_project_grantor_id uuid REFERENCES "user"(id),
    ADD COLUMN manage_versions_grantor_id uuid REFERENCES "user"(id),
    ADD COLUMN manage_sprints_grantor_id uuid REFERENCES "user"(id),
    ADD COLUMN edit_environments_grantor_id uuid REFERENCES "user"(id),
    ADD COLUMN add_decisions_grantor_id uuid REFERENCES "user"(id),
    ADD COLUMN create_baselines_grantor_id uuid REFERENCES "user"(id),
    ADD COLUMN manage_milestones_grantor_id uuid REFERENCES "user"(id),
    ADD COLUMN withdraw_reviews_grantor_id uuid REFERENCES "user"(id),
    ADD COLUMN delete_bugs_grantor_id uuid REFERENCES "user"(id),
    ADD COLUMN delete_bug_modules_grantor_id uuid REFERENCES "user"(id),
    ADD COLUMN delete_attachments_grantor_id uuid REFERENCES "user"(id),
    ADD COLUMN delete_plan_lines_grantor_id uuid REFERENCES "user"(id),
    ADD COLUMN delete_milestones_grantor_id uuid REFERENCES "user"(id),
    ADD COLUMN edit_departments_grantor_id uuid REFERENCES "user"(id),
    ADD COLUMN delete_departments_grantor_id uuid REFERENCES "user"(id),
    ADD COLUMN edit_users_grantor_id uuid REFERENCES "user"(id),
    ADD COLUMN disable_users_grantor_id uuid REFERENCES "user"(id);

-- +goose Down
ALTER TABLE agent
    DROP COLUMN edit_project_grantor_id,
    DROP COLUMN manage_versions_grantor_id,
    DROP COLUMN manage_sprints_grantor_id,
    DROP COLUMN edit_environments_grantor_id,
    DROP COLUMN add_decisions_grantor_id,
    DROP COLUMN create_baselines_grantor_id,
    DROP COLUMN manage_milestones_grantor_id,
    DROP COLUMN withdraw_reviews_grantor_id,
    DROP COLUMN delete_bugs_grantor_id,
    DROP COLUMN delete_bug_modules_grantor_id,
    DROP COLUMN delete_attachments_grantor_id,
    DROP COLUMN delete_plan_lines_grantor_id,
    DROP COLUMN delete_milestones_grantor_id,
    DROP COLUMN edit_departments_grantor_id,
    DROP COLUMN delete_departments_grantor_id,
    DROP COLUMN edit_users_grantor_id,
    DROP COLUMN disable_users_grantor_id;
