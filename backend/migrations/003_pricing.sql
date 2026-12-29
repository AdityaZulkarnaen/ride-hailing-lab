-- A historical order has no known fare. Preserve it and its events as-is.
UPDATE runs SET archived_at=clock_timestamp() WHERE archived_at IS NULL;
INSERT INTO runs DEFAULT VALUES;

CREATE TABLE quotes (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id uuid NOT NULL REFERENCES runs(id),
    pickup_lat double precision NOT NULL,
    pickup_lon double precision NOT NULL,
    destination_lat double precision NOT NULL,
    destination_lon double precision NOT NULL,
    route jsonb NOT NULL,
    cell_id text NOT NULL,
    fare_breakdown jsonb NOT NULL,
    total_idr bigint NOT NULL CHECK(total_idr >= 0),
    created_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL CHECK(expires_at > created_at),
    UNIQUE(run_id,id)
);
CREATE TRIGGER quotes_run BEFORE INSERT OR UPDATE ON quotes FOR EACH ROW EXECUTE FUNCTION guard_run();

ALTER TABLE orders
    ADD COLUMN price_source text NOT NULL DEFAULT 'legacy',
    ADD COLUMN quote_id uuid UNIQUE,
    ADD COLUMN fare_idr bigint CHECK(fare_idr >= 0),
    ADD FOREIGN KEY (run_id,quote_id) REFERENCES quotes(run_id,id);
ALTER TABLE orders ALTER COLUMN price_source SET DEFAULT 'quote';
ALTER TABLE orders ADD CONSTRAINT require_quote
    CHECK(price_source='quote' AND quote_id IS NOT NULL AND fare_idr IS NOT NULL) NOT VALID;

ALTER TABLE runs ADD COLUMN spike jsonb;
