-- A signed acceptance scan hangs on the review (REQ-024).
-- 00001–00010 stay as they were.

-- +goose Up

ALTER TABLE attachment DROP CONSTRAINT attachment_object_check;
ALTER TABLE attachment ADD CONSTRAINT attachment_object_check CHECK (object_type IN (
    'requirement', 'task', 'bug', 'test_case', 'comment', 'doc', 'dependency', 'review'
));

-- +goose Down

ALTER TABLE attachment DROP CONSTRAINT attachment_object_check;
ALTER TABLE attachment ADD CONSTRAINT attachment_object_check CHECK (object_type IN (
    'requirement', 'task', 'bug', 'test_case', 'comment', 'doc', 'dependency'
));
