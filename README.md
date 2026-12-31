# Ride-Hailing Lab

Ride-Hailing Lab simulates ride requests in Jakarta. Use the live map to see how road networks affect pickup times and how the backend assigns drivers when many riders request a trip at once.

Try a trip from the National Monument (Monas) to the Hotel Indonesia Roundabout. The two landmarks are about 2.23 km apart in a straight line, but OSRM calculated **4.01 km by road** on the [test dataset](docs/reports/tahap-2.md). That difference helps explain why the closest driver may take longer to arrive.

**All five stages are complete.** The Go API and worker use PostgreSQL, Redis, and OSRM. The English dashboard uses Next.js, TypeScript, Tailwind CSS, and Leaflet. It displays routes, passengers, active orders, and surge zones through Server-Sent Events (SSE). Kafka delivers trip notifications. Each completed ride triggers a simulated payment at the locked fare. Compare [greedy and batched matching](#compare-matching-strategies) using the same requests and fleet.

## Run the demo locally

You’ll need Docker Desktop running Linux containers, PowerShell, and Node.js (tested with 22.20). Start in the repository root.

```powershell
# Run once per version of the road dataset
.\scripts\osrm\prepare.ps1
docker compose --env-file data/osrm/active.env --profile routing up -d --build
Invoke-RestMethod http://127.0.0.1:18080/ready

Set-Location frontend
npm.cmd ci
npm.cmd run build
npm.cmd run start -- --port 13000
```

To skip the road data download, replace the first two commands with `docker compose up -d --build`. The dashboard will label all routes as straight-line estimates. Map tiles still require an internet connection.

### Book a ride

1. Open the [Jakarta dashboard](http://127.0.0.1:13000). Select **Start simulation** to use 16 drivers, 2 automatic orders per minute, and random seed 42. To change these defaults, open **Simulation controls** before starting. Set the order rate to 0 for manual bookings only.
2. Click the map once for pickup and once for the destination, or choose from the suggested locations. Review the route, distance, duration, and fare breakdown. Select **Book ride** while the price is locked. An expired quote requires **Refresh fare** and a new confirmation. The driver marker is blue on the way to pickup and purple during the trip.
3. Keep the trip open through drop-off. Check **Simulated payment** and expand **Trip updates** for the event history in Jakarta time. No money changes hands.
4. Close the tab, reopen the dashboard, and check the active orders list. The worker keeps running while the tab is closed. Pause stops the simulation temporarily. Reset archives the session and its history, then creates an empty session.

### Try a failed payment

Set `payment_scenario` to `fail_first` in [configs/events.yaml](configs/events.yaml) and run `docker compose restart api worker`. Book a new ride. When it finishes, choose **Retry payment**. The history should show a decline and a confirmation. Each attempt has its own idempotency key. Repeating a request with the same key returns its original result. Restore `success` and restart both services before running the default tests.

During an upgrade, the worker publishes older outbox events and keeps their notifications in the original session. Automatic payments apply only to trips completed after migration 004.

### Try surge pricing

For a clear demonstration, start a new session with one driver, zero automatic orders per minute, and seed 42. Select the National Monument and the Hotel Indonesia Roundabout. Open **Simulation controls** and choose **Trigger demand spike**. The simulator requests 30 additional rides around your pickup over 30 seconds of simulation time.

Watch the multiplier on the map and compare it with the original fare. A quote stays locked for 60 seconds. When it expires, refresh it to see the current fare. The multiplier falls gradually once the backlog clears. With only one driver, that can take several minutes.

**Upgrading from Stage 2.** Migration 003 archives the previous session and preserves historical orders with no fare. New clients must call `POST /quotes` with the pickup and destination, then send only `{"quote_id":"…"}` to `POST /orders`. Both requests require the active `X-Run-Id`. See the [PowerShell example](scripts/smoke.ps1).

## How it works and design trade-offs

1. **Simulation.** The [simulator](backend/internal/simulator/engine.go) calls the same HTTP API as the browser and saves a checkpoint in PostgreSQL after each tick. This makes each action easy to trace, although sequential HTTP calls can slow down a tick.
2. **Driver matching.** The default [greedy matcher](backend/internal/matching/matching.go) uses Redis GEOSEARCH to find drivers within 3 km. It considers the nearest drivers in groups of up to 10 and ranks each group by **travel time from the driver to the pickup point** using OSRM Table. This limits routing work but can miss a faster driver in a later group.
3. **Order assignment.** The [assignment transaction](backend/internal/order/postgres.go) rechecks the age of the driver’s location after acquiring the locks. A [partial unique index](backend/migrations/001_core.sql) prevents a driver from holding two active orders. Each order change and its outbox event commit together. Riders can cancel only while an order is `REQUESTED` or `MATCHED`.
4. **Live updates.** The [SSE endpoint](backend/internal/httpapi/dashboard.go) sends the complete list of drivers and active orders with each update. Clients refresh when the shared snapshot expires. [Driver markers](frontend/src/components/DriverMarker.tsx) move between observed positions over roughly one update interval. This adds a small display delay. During zoom, Leaflet controls marker placement so cars stay aligned with the map. Reduced motion skips interpolation. Bandwidth usage grows with the number of drivers and orders. PostgreSQL retains the order history.
5. **Pricing.** The [fare calculator](backend/internal/pricing/fare.go) rounds each charge to whole rupiah. The worker samples waiting orders and available drivers every 5 seconds in 1 km cells, stores a 60-second window in Redis, and smooths the multiplier up to 2.5×. Smoothing reduces sudden jumps but delays the return to normal. Adjust the [pricing parameters](configs/pricing.yaml) before starting the services.
6. **Quote locking.** [PostgreSQL](backend/internal/order/quote.go) locks the quote, checks its expiry against the database clock, and copies the original fare into a single order. Cancellation never releases the quote. A missing pricing sample blocks new quotes until the worker collects fresh data. Existing quotes can still be redeemed.

7. **Delivery.** A single [outbox publisher](backend/internal/events/publisher.go) sends the earliest pending version of each aggregate to a local Kafka KRaft broker. A crash after acknowledgement can produce duplicates. The [consumer](backend/internal/events/consumer.go) saves the notification and its deduplication record in one transaction before committing the offset. The single broker has no failover. Check `GET /events/status` for pending events, retries, oldest pending age, and quarantined records.
8. **Payments.** The worker checks for unpaid completions through the API and sends `POST /payments`. [PostgreSQL](backend/migrations/004_payments.sql) stores the original HTTP response and allows at most one successful payment per order. This adds storage cost and lets a client recover from a lost response even when Kafka is offline.

## Compare matching strategies

Set `strategy` in [configs/matching.yaml](configs/matching.yaml) to `greedy` or `batched`. Restart the worker with `docker compose restart worker` after editing the file. Greedy serves the oldest request first. [Batched matching](backend/internal/matching/batch.go) considers all eligible pairs on a page of up to 50 requests and takes the lowest pickup ETA first. Both strategies recheck the location and use the same PostgreSQL transaction to claim a driver.

**Greedy remains the default.** During two local demand spikes, batching reduced mean pickup ETA from 171 to 158 seconds. The mean of the two runs’ P95 matching times increased from 6.81 to 7.56 seconds. Both strategies matched all 12 orders in each spike. These short trials use accelerated driver motion, so pickup ETA and elapsed wall time have different scales. See the [full results and limitations](docs/reports/tahap-5.md) or [download the CSV](docs/reports/stage-5/benchmark/summary.csv).

To reproduce the comparison, prepare the Jakarta dataset first. Use Python 3.11+ with its standard library and Docker Compose. The runner uses a separate `ride-hailing-experiments` project on port 18085. Each trial archives the previous experiment session. Run one command at a time. The chaos suite temporarily stops OSRM, Redis, Kafka and the worker **only in that project**.

```powershell
python -B scripts/experiments/run.py up
python -B scripts/experiments/run.py benchmark
$results = Get-ChildItem data/experiments -Directory -Filter 'benchmark-*' |
    Sort-Object Name -Descending | Select-Object -First 1
python -B scripts/experiments/metrics.py $results.FullName
python -B scripts/experiments/run.py chaos
python -B scripts/experiments/run.py down
```

Edit [scenarios.json](scripts/experiments/scenarios.json) to change the seed, fleet size, trip coordinates or request schedule. The runner saves raw JSON in `data/experiments`. To verify the committed results without starting Docker, run `python -B scripts/experiments/metrics.py docs/reports/stage-5/benchmark`.

## Run the tests

Open a second terminal in the repository root. Run the smoke test with a session in `READY` or a running session with available drivers. It creates an order in the demo database. The worker handles pickup and drop-off and the script checks the payment replay and five notifications.

```powershell
.\scripts\smoke.ps1
python -B -m unittest discover -s scripts/experiments -v
docker compose -p ride-hailing-test up -d --wait postgres redis kafka
docker compose -p ride-hailing-test run --rm --no-deps tools go test '-tags=integration,kafka' -count=1 ./...
docker compose -p ride-hailing-test run --rm --no-deps tools go test '-tags=integration,kafka' -race -count=3 -v ./...
docker compose -p ride-hailing-test down
Set-Location frontend
npm.cmd run check
npm.cmd run test:e2e
```

The Go tests use separate PostgreSQL, Redis, and Kafka instances. Run `npm.cmd run test:e2e -- motion.spec.ts` with the dashboard running to check interpolation, zoom and reduced motion using synthetic positions. The full browser tests require Chrome, a running dashboard and simulation, and OSRM with the Jakarta dataset. See the [local development guide](docs/local-development.md) for test settings, logs, ports, and shutdown instructions.

In the [Stage 5 regression tests](docs/reports/tahap-5.md), 100 concurrent orders competed for 10 drivers under both matching strategies. Exactly **10 orders were `MATCHED`**, 90 remained `REQUESTED`, and no driver received more than one active order. In a separate test, 100 simultaneous requests shared one quote. One succeeded and the other 99 returned the same order ID with HTTP 409. The payment test returned 100 identical HTTP 201 responses to concurrent requests with one key. During the broker outage test, two events waited in PostgreSQL and both arrived once in the trip history after recovery. The [Stage 3 report](docs/reports/tahap-3.md) also covers the isolated browser test for demand spikes and quote expiry.

## Contributing

Use a short-lived branch for each change and follow the [project’s Git workflow](AGENTS.md#git-dan-github). Write commit messages using Conventional Commits. Push each complete change after the relevant checks pass. The [commit history](https://github.com/AdityaZulkarnaen/ride-hailing-lab/commits/main/) and stage reports track implementation progress.

## Documentation

The detailed project documentation is in Indonesian.

| Topic | Resources |
|---|---|
| System design | [Architecture and decision records](docs/architecture.md) · [Database schema](docs/database.md) · [API](docs/api-design.md) |
| Order assignment | [Order states](docs/state-machine.md) · [Driver search and transactions](docs/matching.md) · [OSRM for Jakarta](docs/routing.md) |
| Pricing and payments | [Surge pricing and quotes](docs/pricing.md) · [Events, notifications, and payments](docs/events.md) |
| Demo | [Simulator](docs/simulator.md) · [UI design](docs/ui-design.md) |
| Development and testing | [Agent guidelines](AGENTS.md) · [Testing strategy](docs/testing.md) · [Stage reports and template](docs/reports/README.md) |

## Map attribution

Road data and map tiles are provided by [© OpenStreetMap contributors](https://www.openstreetmap.org/copyright). The dashboard displays attribution on desktop and mobile. Follow the [OpenStreetMap tile usage policy](https://operations.osmfoundation.org/policies/tiles/) when running the demo.
