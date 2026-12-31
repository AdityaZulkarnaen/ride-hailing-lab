"""Stop only one service of the disposable experiment project at a time."""
import time
from datetime import datetime, timezone

from lab import Lab, PLAN, compose, output, require, trip, verify, wait_for, write_json


def exercise(lab, service, record):
    row = PLAN["regular"][0]
    journey = trip(row)
    stats = lab.api("/events/status")
    require(stats["pending"] == 0, "unexpected backlog before outage")
    require(lab.api("/routes", journey)["estimator"] == "osrm", "OSRM not ready")
    # A locked fare is valid even when Redis cannot serve a new quote.
    quote = lab.api("/quotes", journey, 201) if service == "redis" else None
    before = lab.api("/simulation")
    record["tick"] = before["tick"]
    record["stopped_at"] = datetime.now(timezone.utc).isoformat()
    start = time.monotonic()
    try:
        compose("stop", service)
        record["stop_ms"] = round((time.monotonic() - start) * 1000)
        if service == "osrm":
            quote = lab.api("/quotes", journey, 201)
            require(quote["route"]["is_estimate"], "missing route fallback")
            record["route"] = quote["route"]["estimator"]
        if service == "redis":
            error = lab.api("/quotes", journey, 503)["error"]["code"]
            require(error == "SURGE_UNAVAILABLE", "wrong pricing error")
            record["rejected_quote"] = error
        order = lab.book(row, quote)
        record["order"] = order
        path = "/orders/" + order
        if service in ("redis", "worker"):
            time.sleep(2)
            require(lab.api(path)["status"] == "REQUESTED", "unexpected allocation")
        if service == "osrm":
            wait_for(lambda: lab.api(path)["driver_id"], "fallback match")
            require(lab.api(path)["pickup_is_estimate"], "missing ETA fallback")
        if service == "kafka":
            wait_for(lambda: lab.api("/events/status")["retries"] > stats["retries"],
                     "publisher retry")
            pending = lab.api("/events/status")["pending"]
            require(pending > 0 and not lab.api(path + "/notifications"), "outbox not buffered")
            record["pending_offline"] = pending
        record["offline"] = lab.api(path)["status"]
    finally:
        # Restore even when an assertion fails. Time includes the Compose call.
        recover = time.monotonic()
        record["restore_at"] = datetime.now(timezone.utc).isoformat()
        record["outage_ms"] = round((recover - start) * 1000)
        compose("start", service)

    def elapsed():
        return round((time.monotonic() - recover) * 1000)

    record["start_ms"] = elapsed()
    if service == "osrm":
        wait_for(lambda: lab.api("/routes", journey)["estimator"] == "osrm", "road routes")
        record["ready_ms"] = elapsed()
        require(not lab.api("/quotes", journey, 201)["route"]["is_estimate"], "still fallback")
    elif service == "redis":
        wait_for(lambda: lab.api("/ready", expected=(200, 503)).get("status") == "ready",
                 "Redis readiness")
        record["ready_ms"] = elapsed()
        restored = datetime.fromisoformat(record["restore_at"])

        def fresh():
            zones = lab.api("/surge?lat=-6.1754&lon=106.8272", expected=(200, 503))
            if not isinstance(zones, list) or not zones:
                return False
            if datetime.fromisoformat(zones[0]["sampled_at"]) <= restored:
                return False
            drivers = lab.api("/drivers")
            return len(drivers) == len(record["initial"]) and all(
                d["location"] and datetime.fromisoformat(d["location"]["observed_at"]) > restored
                for d in drivers)

        wait_for(fresh, "fresh driver locations and pricing")
        lab.api("/quotes", journey, 201)
        wait_for(lambda: lab.api(path)["driver_id"], "delayed matching")
    elif service == "kafka":
        wait_for(lambda: lab.api("/events/status")["pending"] == 0, "outbox drain")
        record["ready_ms"] = elapsed()
        wait_for(lambda: lab.api(path + "/notifications"), "notification delivery")
    else:
        wait_for(lambda: lab.api("/simulation")["tick"] > before["tick"], "worker tick")
        record["ready_ms"] = elapsed()
        wait_for(lambda: lab.api(path)["driver_id"], "order recovery")
    record["recovered_ms"] = elapsed()

    wait_for(lambda: lab.api(path)["status"] == "COMPLETED", "trip completion")
    payment = wait_for(lambda: lab.api(path + "/payment"), "payment")
    replay = lab.api("/payments", {"order_id": order}, 201, "sim:" + order + ":1")
    require(payment["status"] == "SUCCEEDED" and payment == replay, "payment replay mismatch")
    record["replay_identical"] = True
    record["audit"] = lab.finish()
    verify(record["audit"], [order])
    require(len(lab.api(path + "/notifications")) == 5, "notification history")


def chaos():
    lab = Lab()
    folder = output("chaos")
    for service in ("osrm", "redis", "kafka", "worker"):
        for strategy in PLAN["strategy_order"][0]:
            name = service + "-" + strategy
            print("Starting", name, flush=True)
            record = {"service": service, "strategy": strategy}
            try:
                record["initial"] = lab.start(strategy, 6)
                record["run"] = lab.run
                exercise(lab, service, record)
                print(name, "recovered in", record["recovered_ms"], "ms", flush=True)
            except Exception as error:
                record["error"] = str(error)
                raise
            finally:
                write_json(folder / (name + ".json"), record)
