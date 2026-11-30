-- Agreed date on an external dependency (REQ-025, 模块设计 §20.2).
-- 00001–00009 stay as they were.

-- +goose Up

ALTER TABLE dependency ADD COLUMN agreed_on date;

-- +goose Down

ALTER TABLE dependency DROP COLUMN agreed_on;
