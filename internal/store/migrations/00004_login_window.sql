-- When the current run of failed logins started. REQ-012 locks an account
-- after five failures inside 15 minutes. 00003 has the counter and the lock
-- deadline, but not the start of that window.

-- +goose Up
ALTER TABLE "user" ADD COLUMN failed_window_at timestamptz;

-- +goose Down
ALTER TABLE "user" DROP COLUMN IF EXISTS failed_window_at;
