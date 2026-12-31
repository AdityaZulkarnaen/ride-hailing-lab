"""Recompute the cohort metrics from a saved benchmark, without Docker."""
import csv
import json
import math
import statistics
import sys
from datetime import datetime
from pathlib import Path

from lab import require, verify


def mean(values):
    return round(statistics.mean(values), 3) if values else None


def metrics(record, plan):
    scenario = next(s for s in plan["scenarios"] if s["name"] == record["scenario"])
    scheduled = plan[scenario["schedule"]]
    requests = record["requests"]
    require(len(requests) == len(scheduled), "incomplete replay")
    audit = record["audit"]
    verify(audit, [req["id"] for req in requests])
    start = datetime.fromisoformat(record["start"])
    duration = plan["observe_seconds"]
    drivers = scenario["drivers"]
    require(len(record["initial"]) == drivers, "wrong fleet size")
    latency, eta, waits, remaining = [], [], [], []
    used = set()
    busy = 0.0
    completed = cancelled = fallback = route_fallback = 0
    for order in audit["orders"]:
        # The delivery drain cannot improve the measured match or completion rate.
        def seconds(field):
            stamp = order[field]
            return (datetime.fromisoformat(stamp) - start).total_seconds() if stamp else math.inf

        request = seconds("requested_at")
        match = seconds("matched_at")
        pickup = seconds("picked_up_at")
        end = seconds("completed_at")
        cancel = seconds("cancelled_at")
        require(0 <= request < duration and request <= match <= pickup <= end, "invalid times")
        route_fallback += int(order["route_fallback"])
        if match <= duration:
            require(order["driver"] in record["initial"], "unknown driver")
            latency.append((match - request) * 1000)
            eta.append(order["eta"])
            fallback += int(order["fallback"])
            busy += min(duration, end, cancel) - match
            used.add(order["driver"])
        if pickup <= duration:
            waits.append(pickup - request)
        elif cancel > duration:
            remaining.append(duration - request)
        completed += end <= duration
        cancelled += cancel <= duration

    matched = len(eta)
    n = len(requests)
    delays = [r["offset"] - row[0] for r, row in zip(requests, scheduled)]
    return dict(scenario=scenario["name"], repeat=record["repeat"], strategy=record["strategy"],
                orders=n, matched=matched, match_pct=round(100 * matched / n, 2),
                p95_ms=round(sorted(latency)[math.ceil(0.95 * matched) - 1], 2) if matched else None,
                eta_s=mean(eta), picked_up=len(waits), wait_s=mean(waits),
                waiting=len(remaining), oldest_waiting_s=round(max(remaining), 3) if remaining else None,
                cancelled=cancelled, completed=completed, drivers=drivers, unused=drivers - len(used),
                busy_s=round(busy, 3), utilization_pct=round(100 * busy / (drivers * duration), 2),
                accepted_per_s=round(n / duration, 3), completed_per_s=round(completed / duration, 3),
                pickup_fallback=fallback, route_fallback=route_fallback,
                pickup_fallback_pct=round(100 * fallback / matched, 2) if matched else None,
                route_fallback_pct=round(100 * route_fallback / n, 2),
                rejected_pct=round(100 * (len(scheduled) - n) / len(scheduled), 2),
                overlaps=audit["overlaps"],
                max_input_lag_ms=round(max(delays) * 1000, 1))


def summarize(folder):
    plan = json.loads((folder / "settings.json").read_text())["plan"]
    rows = []
    for scenario in plan["scenarios"]:
        for repeat, strategies in enumerate(plan["strategy_order"], 1):
            fleet = None
            for strategy in strategies:
                path = folder / f"{scenario['name']}-{repeat}-{strategy}.json"
                record = json.loads(path.read_text())
                require((record["scenario"], record["repeat"], record["strategy"]) ==
                        (scenario["name"], repeat, strategy), "incorrect run label")
                require(fleet is None or record["initial"] == fleet, f"initial positions differ: {path}")
                fleet = record["initial"]
                rows.append(metrics(record, plan))
    with (folder / "summary.csv").open("w", newline="", encoding="utf-8") as output:
        writer = csv.DictWriter(output, fieldnames=rows[0], lineterminator="\n")
        writer.writeheader()
        writer.writerows(rows)
    print(len(rows), "runs verified")


if __name__ == "__main__":
    summarize(Path(sys.argv[1]))
