-- The test facts a testing or release review had when it was approved.
-- Pending reviews keep reading the live numbers. 00001–00015 stay as they were.

-- +goose Up

CREATE TABLE review_test_fact (
    review_id uuid NOT NULL REFERENCES review (id),
    requirement_id uuid NOT NULL REFERENCES requirement (id),
    run_code text NOT NULL DEFAULT '',
    case_count integer NOT NULL,
    executed integer NOT NULL,
    passed integer NOT NULL,
    failed integer NOT NULL,
    blocked integer NOT NULL,
    skipped integer NOT NULL,
    pending integer NOT NULL,
    pass_rate integer NOT NULL,
    open_bugs integer NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (review_id, requirement_id),
    CONSTRAINT review_test_fact_count_check CHECK (
        case_count >= 0 AND executed >= 0 AND passed >= 0 AND failed >= 0
        AND blocked >= 0 AND skipped >= 0 AND pending >= 0
        AND pass_rate >= 0 AND pass_rate <= 100 AND open_bugs >= 0
    )
);

CREATE TRIGGER set_updated_at BEFORE UPDATE ON review_test_fact
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down

DROP TABLE review_test_fact;
