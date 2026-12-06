-- name: GetSetting :one
SELECT key, value::text AS value
FROM system_setting
WHERE key = $1;

-- name: UpsertSetting :exec
INSERT INTO system_setting (key, value)
VALUES ($1, $2)
ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value;
