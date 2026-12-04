-- blob_id is the git object id of the file contents. commit_id stays the commit
-- that first synced those contents. review_item.snapshot is the files linked to
-- the requirement when the review was requested. NULL means the review was
-- requested before snapshots existed, or the project had no repository.
-- 00001–00017 stay as they were.

-- +goose Up

ALTER TABLE artifact ADD COLUMN blob_id text NOT NULL DEFAULT '';

ALTER TABLE review_item ADD COLUMN snapshot jsonb;

-- +goose Down

ALTER TABLE review_item DROP COLUMN snapshot;

ALTER TABLE artifact DROP COLUMN blob_id;
