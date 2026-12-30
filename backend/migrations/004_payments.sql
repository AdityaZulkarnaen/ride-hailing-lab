-- Existing trips predate automated payment. Only new completions enter the queue.
ALTER TABLE orders ADD COLUMN auto_payment boolean NOT NULL DEFAULT false;
CREATE INDEX orders_auto_payment ON orders(run_id,completed_at,id) WHERE auto_payment;

CREATE TABLE payments (
    id uuid PRIMARY KEY,
    run_id uuid NOT NULL REFERENCES runs(id),
    order_id uuid NOT NULL REFERENCES orders(id),
    amount_idr bigint NOT NULL CHECK (amount_idr >= 0),
    status text NOT NULL CHECK (status IN ('SUCCEEDED','FAILED')),
    idempotency_key text NOT NULL UNIQUE,
    request_fingerprint text NOT NULL,
    response_status integer NOT NULL,
    response_body bytea NOT NULL,
    created_at timestamptz NOT NULL
);
CREATE UNIQUE INDEX payments_one_success ON payments(order_id) WHERE status='SUCCEEDED';
CREATE INDEX payments_history ON payments(order_id,created_at DESC);
