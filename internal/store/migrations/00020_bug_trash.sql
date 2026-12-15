-- +goose Up
ALTER TABLE bug ADD COLUMN deleted_at timestamptz;

-- +goose Down
ALTER TABLE bug DROP COLUMN deleted_at;
