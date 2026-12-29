CREATE TABLE runs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    archived_at timestamptz
);
CREATE UNIQUE INDEX runs_current ON runs ((true)) WHERE archived_at IS NULL;
INSERT INTO runs DEFAULT VALUES;

CREATE TABLE drivers (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id uuid NOT NULL REFERENCES runs(id),
    display_name text NOT NULL CHECK (length(btrim(display_name)) BETWEEN 1 AND 100),
    online boolean NOT NULL,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (run_id, id)
);

CREATE TABLE orders (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id uuid NOT NULL REFERENCES runs(id),
    pickup_lat double precision NOT NULL,
    pickup_lon double precision NOT NULL,
    destination_lat double precision NOT NULL,
    destination_lon double precision NOT NULL,
    status text NOT NULL DEFAULT 'REQUESTED',
    version integer NOT NULL DEFAULT 1,
    driver_id uuid,
    requested_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    matched_at timestamptz,
    picked_up_at timestamptz,
    completed_at timestamptz,
    cancelled_at timestamptz,
    pickup_eta_seconds integer CHECK (pickup_eta_seconds >= 0),
    pickup_estimator text,
    pickup_is_estimate boolean,
    location_observed_at timestamptz,
    FOREIGN KEY (run_id, driver_id) REFERENCES drivers(run_id, id),
    CHECK (
        (status = 'REQUESTED' AND driver_id IS NULL) OR
        (status IN ('MATCHED', 'PICKED_UP', 'COMPLETED') AND driver_id IS NOT NULL) OR
        status = 'CANCELLED'
    )
);

CREATE UNIQUE INDEX orders_one_active_per_driver ON orders(driver_id)
    WHERE status IN ('MATCHED', 'PICKED_UP');
CREATE INDEX orders_waiting ON orders(run_id, requested_at, id)
    WHERE status = 'REQUESTED';

CREATE TABLE outbox (
    event_id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id uuid NOT NULL REFERENCES runs(id),
    aggregate_type text NOT NULL,
    aggregate_id uuid NOT NULL,
    aggregate_version integer NOT NULL,
    event_type text NOT NULL,
    schema_version integer NOT NULL DEFAULT 1,
    payload jsonb NOT NULL,
    occurred_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    published_at timestamptz,
    attempts integer NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (aggregate_type, aggregate_id, aggregate_version)
);
CREATE INDEX outbox_pending ON outbox(next_attempt_at, occurred_at, event_id)
    WHERE published_at IS NULL;
