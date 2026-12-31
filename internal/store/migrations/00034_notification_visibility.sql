-- +goose Up
CREATE VIEW visible_notification AS
SELECT n.*
FROM notification n
JOIN member m ON m.project_id = n.project_id AND m.user_id = n.user_id AND m.status = 'active'
WHERE NOT EXISTS (
    SELECT 1 FROM bug b WHERE b.project_id = n.project_id AND b.deleted_at IS NOT NULL
      AND n.link LIKE 'bugs/%' AND b.code = split_part(n.link, '/', 2)
) AND NOT EXISTS (
    SELECT 1 FROM requirement r WHERE r.project_id = n.project_id AND r.deleted_at IS NOT NULL
      AND n.link LIKE 'requirements/%' AND r.code = split_part(n.link, '/', 2)
);

-- Only these short, code-based links can enter the recycle bin.
CREATE INDEX notification_target_idx ON notification (project_id, link)
WHERE link LIKE 'bugs/%' OR link LIKE 'requirements/%';

-- +goose Down
DROP INDEX notification_target_idx;
DROP VIEW visible_notification;
