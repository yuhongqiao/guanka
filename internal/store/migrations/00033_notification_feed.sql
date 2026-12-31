-- +goose Up
CREATE INDEX notification_feed_idx ON notification (user_id, created_at DESC, id DESC);

-- +goose Down
DROP INDEX notification_feed_idx;
