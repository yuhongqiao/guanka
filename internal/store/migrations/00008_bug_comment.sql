-- Comments can hang on a bug (REQ-016). 00001–00007 stay as they were.

-- +goose Up

ALTER TABLE comment ADD COLUMN bug_id uuid REFERENCES bug (id);

ALTER TABLE comment DROP CONSTRAINT comment_target_check;
ALTER TABLE comment ADD CONSTRAINT comment_target_check CHECK (
    (bug_id IS NULL AND requirement_id IS NOT NULL AND task_id IS NULL AND review_id IS NULL)
    OR (bug_id IS NULL AND requirement_id IS NULL AND task_id IS NOT NULL AND review_id IS NULL)
    OR (bug_id IS NULL AND requirement_id IS NULL AND task_id IS NULL AND review_id IS NOT NULL)
    OR (bug_id IS NOT NULL AND requirement_id IS NULL AND task_id IS NULL AND review_id IS NULL)
);

CREATE INDEX comment_bug_idx ON comment (bug_id);

-- +goose Down

DROP INDEX IF EXISTS comment_bug_idx;
ALTER TABLE comment DROP CONSTRAINT comment_target_check;
ALTER TABLE comment DROP COLUMN bug_id;
ALTER TABLE comment ADD CONSTRAINT comment_target_check CHECK (
    (requirement_id IS NOT NULL AND task_id IS NULL AND review_id IS NULL)
    OR (requirement_id IS NULL AND task_id IS NOT NULL AND review_id IS NULL)
    OR (requirement_id IS NULL AND task_id IS NULL AND review_id IS NOT NULL)
);
