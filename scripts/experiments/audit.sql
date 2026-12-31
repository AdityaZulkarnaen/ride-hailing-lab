-- One consistent read after pause. Include work after the cutoff in the
-- invariant checks, but the comparison only counts events within the window.
WITH rides AS (
    SELECT o.*, d.display_name AS driver, q.total_idr, q.expires_at,
           (q.route->>'is_estimate')::boolean AS route_fallback
    FROM orders o
    JOIN quotes q ON q.id=o.quote_id AND q.run_id=o.run_id
    LEFT JOIN drivers d ON d.id=o.driver_id
    WHERE o.run_id=:'run'
), events AS (
    SELECT * FROM outbox WHERE run_id=:'run'
), charges AS (
    SELECT * FROM payments WHERE run_id=:'run'
), trips AS (
    SELECT r.id, r.driver, r.status, r.requested_at, r.matched_at, r.picked_up_at,
           r.completed_at, r.cancelled_at, r.pickup_eta_seconds AS eta,
           r.pickup_is_estimate AS fallback, r.route_fallback,
           r.fare_idr, r.version,
           (SELECT array_agg(e.event_type ORDER BY e.aggregate_version)
            FROM events e WHERE e.aggregate_type='order' AND e.aggregate_id=r.id) AS history
    FROM rides r
)
SELECT json_build_object(
    'orders', (SELECT json_agg(t ORDER BY requested_at,id) FROM trips t),
    'overlaps', (SELECT count(*) FROM rides a JOIN rides b
        ON a.driver_id=b.driver_id AND a.id<b.id
       AND a.matched_at<coalesce(b.completed_at,b.cancelled_at,'infinity')
       AND b.matched_at<coalesce(a.completed_at,a.cancelled_at,'infinity')),
    'bad_locations', (SELECT count(*) FROM rides WHERE matched_at IS NOT NULL AND
        (location_observed_at IS NULL OR matched_at-location_observed_at NOT BETWEEN
          interval '0 seconds' AND interval '30 seconds')),
    'bad_quotes', (SELECT count(*)-count(DISTINCT quote_id)
        + count(*) FILTER(WHERE requested_at>=expires_at OR fare_idr IS DISTINCT FROM total_idr)
        FROM rides),
    'payments', (SELECT count(*) FROM charges),
    'bad_payments', (SELECT count(*) FROM rides r WHERE
        (SELECT count(*) FROM charges c WHERE c.order_id=r.id AND c.status='SUCCEEDED')
        <> (r.status='COMPLETED')::integer)
        + (SELECT count(*) FROM charges c JOIN rides r ON c.order_id=r.id
           WHERE c.amount_idr<>r.fare_idr OR NOT EXISTS (
             SELECT FROM events e WHERE e.aggregate_type='payment' AND e.aggregate_id=c.id
             AND e.event_type='payment.'||lower(c.status))),
    'events', (SELECT count(*) FROM events),
    'published', (SELECT count(*) FROM events WHERE published_at IS NOT NULL),
    'notified', (SELECT count(*) FROM notifications WHERE run_id=:'run'),
    'missing_effects', (SELECT count(*) FROM events e WHERE NOT EXISTS (
        SELECT FROM notifications n JOIN processed_events p USING(event_id)
        WHERE n.event_id=e.event_id AND n.run_id=e.run_id AND n.event_type=e.event_type
          AND n.order_id=CASE WHEN e.aggregate_type='order' THEN e.aggregate_id
                              ELSE (e.payload->>'order_id')::uuid END)),
    'retries', (SELECT coalesce(sum(attempts),0) FROM events)
);
