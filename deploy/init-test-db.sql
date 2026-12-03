-- Runs once when the dev database volume is created: a separate database for tests.
CREATE DATABASE guanka_test;
-- End-to-end tests. An existing volume does not re-run this file; web/e2e/serve.ts creates it before the server starts.
CREATE DATABASE guanka_e2e;
