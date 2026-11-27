-- Keep updated_at honest. now() is frozen at the start of a transaction, so a second
-- write in that transaction would not move the column. clock_timestamp() does.

-- +goose Up

-- +goose StatementBegin
CREATE FUNCTION set_updated_at() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    NEW.updated_at = clock_timestamp();
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$
DECLARE
    updated_table text;
BEGIN
    FOR updated_table IN
        SELECT c.table_name
        FROM information_schema.columns AS c
        WHERE c.table_schema = current_schema()
          AND c.column_name = 'updated_at'
    LOOP
        EXECUTE format(
            'CREATE TRIGGER set_updated_at BEFORE UPDATE ON %I FOR EACH ROW EXECUTE FUNCTION set_updated_at()',
            updated_table
        );
    END LOOP;
END;
$$;
-- +goose StatementEnd

-- +goose Down

DROP FUNCTION IF EXISTS set_updated_at() CASCADE;
