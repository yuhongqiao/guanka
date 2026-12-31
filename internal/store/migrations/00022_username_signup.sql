-- +goose Up
ALTER TABLE "user"
    ADD COLUMN username text NOT NULL DEFAULT '',
    DROP CONSTRAINT user_email_not_blank,
    ADD CONSTRAINT user_login_present CHECK (btrim(email) <> '' OR btrim(username) <> ''),
    ADD CONSTRAINT user_username_format CHECK (username = '' OR username ~ '^[a-z0-9][a-z0-9._-]{1,31}$');
DROP INDEX user_email_key;
CREATE UNIQUE INDEX user_email_key ON "user" (lower(email)) WHERE email <> '';
CREATE UNIQUE INDEX user_username_key ON "user" (username) WHERE username <> '';

-- +goose Down
-- Refuse the downgrade rather than fabricate an address for a username-only user.
ALTER TABLE "user" ADD CONSTRAINT user_email_not_blank CHECK (btrim(email) <> '');
ALTER TABLE "user" DROP COLUMN username;
DROP INDEX user_email_key;
CREATE UNIQUE INDEX user_email_key ON "user" (lower(email));
