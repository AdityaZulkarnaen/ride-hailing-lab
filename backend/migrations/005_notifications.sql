CREATE INDEX outbox_pending_version ON outbox(aggregate_type, aggregate_id, aggregate_version)
    WHERE published_at IS NULL;

CREATE TABLE processed_events (
    consumer_name text NOT NULL,
    event_id uuid NOT NULL,
    processed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (consumer_name,event_id)
);

CREATE TABLE notifications (
    event_id uuid NOT NULL,
    recipient_id text NOT NULL,
    run_id uuid NOT NULL,
    order_id uuid NOT NULL,
    event_type text NOT NULL,
    aggregate_version integer NOT NULL,
    version_gap boolean NOT NULL,
    occurred_at timestamptz NOT NULL,
    PRIMARY KEY(event_id,recipient_id)
);
CREATE INDEX notifications_trip ON notifications(run_id,order_id,occurred_at);

CREATE TABLE quarantined_events (
    topic text NOT NULL,
    partition_id integer NOT NULL,
    kafka_offset bigint NOT NULL,
    raw_message bytea NOT NULL,
    reason text NOT NULL,
    failed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(topic,partition_id,kafka_offset)
);
