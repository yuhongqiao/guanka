-- Comments and attachments can hang on an external dependency (REQ-025).
-- 00001–00008 stay as they were.

-- +goose Up

ALTER TABLE comment ADD COLUMN dependency_id uuid REFERENCES dependency (id);

ALTER TABLE comment DROP CONSTRAINT comment_target_check;
ALTER TABLE comment ADD CONSTRAINT comment_target_check CHECK (
    (dependency_id IS NULL AND bug_id IS NULL AND requirement_id IS NOT NULL AND task_id IS NULL AND review_id IS NULL)
    OR (dependency_id IS NULL AND bug_id IS NULL AND requirement_id IS NULL AND task_id IS NOT NULL AND review_id IS NULL)
    OR (dependency_id IS NULL AND bug_id IS NULL AND requirement_id IS NULL AND task_id IS NULL AND review_id IS NOT NULL)
    OR (dependency_id IS NULL AND bug_id IS NOT NULL AND requirement_id IS NULL AND task_id IS NULL AND review_id IS NULL)
    OR (dependency_id IS NOT NULL AND bug_id IS NULL AND requirement_id IS NULL AND task_id IS NULL AND review_id IS NULL)
);

CREATE INDEX comment_dependency_idx ON comment (dependency_id);

ALTER TABLE attachment DROP CONSTRAINT attachment_object_check;
ALTER TABLE attachment ADD CONSTRAINT attachment_object_check CHECK (object_type IN (
    'requirement', 'task', 'bug', 'test_case', 'comment', 'doc', 'dependency'
));

-- +goose Down

ALTER TABLE attachment DROP CONSTRAINT attachment_object_check;
ALTER TABLE attachment ADD CONSTRAINT attachment_object_check CHECK (object_type IN (
    'requirement', 'task', 'bug', 'test_case', 'comment', 'doc'
));

DROP INDEX IF EXISTS comment_dependency_idx;
ALTER TABLE comment DROP CONSTRAINT comment_target_check;
ALTER TABLE comment DROP COLUMN dependency_id;
ALTER TABLE comment ADD CONSTRAINT comment_target_check CHECK (
    (bug_id IS NULL AND requirement_id IS NOT NULL AND task_id IS NULL AND review_id IS NULL)
    OR (bug_id IS NULL AND requirement_id IS NULL AND task_id IS NOT NULL AND review_id IS NULL)
    OR (bug_id IS NULL AND requirement_id IS NULL AND task_id IS NULL AND review_id IS NOT NULL)
    OR (bug_id IS NOT NULL AND requirement_id IS NULL AND task_id IS NULL AND review_id IS NULL)
);
