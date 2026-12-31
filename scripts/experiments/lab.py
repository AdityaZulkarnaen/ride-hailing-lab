"""Isolated HTTP client and Compose controls shared by both experiments."""
import json
import os
import re
import subprocess
import time
from pathlib import Path
from urllib.error import HTTPError
from urllib.request import Request, urlopen

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
DATA = ROOT / "data" / "experiments"
CONFIG = DATA / "configs"
PLAN = json.loads((HERE / "scenarios.json").read_text())
BASE = "http://127.0.0.1:18085"
PROJECT = "ride-hailing-experiments"
COMPOSE = ["docker", "compose", "-p", PROJECT, "-f", "compose.yaml",
           "-f", "scripts/experiments/compose.yaml", "--env-file",
           "data/osrm/active.env", "--profile", "routing"]


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def compose(*args, sql=None):
    result = subprocess.run(COMPOSE + list(args), cwd=ROOT, text=True,
                            env={**os.environ, "API_PORT": "18085"},
                            input=sql, stdout=subprocess.PIPE, check=True, timeout=180)
    return result.stdout.strip()


def configure(strategy):
    require(strategy in ("greedy", "batched"), "invalid strategy")
    CONFIG.mkdir(parents=True, exist_ok=True)
    for source in (ROOT / "configs").glob("*.yaml"):
        text = source.read_text(encoding="utf-8")
        if source.name == "matching.yaml":
            text = re.sub(r"(?m)^strategy: .*", f"strategy: {strategy}", text)
        if source.name == "simulation.yaml":
            text = re.sub(r"(?m)^time_scale: .*", f"time_scale: {PLAN['time_scale']}", text)
        (CONFIG / source.name).write_text(text, encoding="utf-8")


def wait_for(fn, label, timeout=PLAN["recovery_timeout"]):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        if result := fn():
            return result
        time.sleep(0.1)
    raise TimeoutError(label)


def trip(row):
    _, lat, lon, dest_lat, dest_lon = row
    return {"pickup": {"lat": lat, "lon": lon},
            "destination": {"lat": dest_lat, "lon": dest_lon}}


class Lab:
    def __init__(self):
        # Never reset the regular demo or stop services in another project.
        require(compose("port", "api", "8080") == "127.0.0.1:18085", "wrong API binding")
        self.run = ""
        self.run = self.api("/simulation")["run_id"]

    def api(self, path, body=None, expected=200, key=None):
        headers = {"Content-Type": "application/json", "X-Run-Id": self.run}
        if key:
            headers["Idempotency-Key"] = key
        payload = json.dumps(body).encode() if body is not None else None
        req = Request(BASE + path, data=payload, headers=headers)
        try:
            response = urlopen(req, timeout=8)
        except HTTPError as error:
            response = error
        with response:
            data = json.load(response)
            statuses = expected if isinstance(expected, tuple) else (expected,)
            require(response.status in statuses, f"{path}: {response.status} {data}")
            return data

    def start(self, strategy, count):
        self.run = self.api("/simulation/reset", {})["run_id"]
        configure(strategy)
        compose("restart", "worker")
        self.api("/simulation/start", {"driver_count": count, "orders_per_minute": 0,
                                       "seed": PLAN["seed"]})
        wait_for(lambda: self.api("/simulation")["tick"] >= PLAN["warmup_ticks"], "warmup")
        drivers = self.api("/drivers")
        require(len(drivers) == count and all(d["available"] for d in drivers), "fleet")
        return {d["display_name"]: [d["location"]["lat"], d["location"]["lon"]]
                for d in drivers}

    def book(self, row, quote=None):
        if quote is None:
            quote = self.api("/quotes", trip(row), 201)
        order = self.api("/orders", {"quote_id": quote["quote_id"]}, 201)
        require(order["fare_idr"] == quote["fare"]["total_idr"], "changed fare")
        return order["id"]

    def audit(self):
        sql = (HERE / "audit.sql").read_text(encoding="utf-8")
        return json.loads(compose("exec", "-T", "postgres", "psql", "-XAtq",
                                  "-v", "ON_ERROR_STOP=1", "-v", "run=" + self.run,
                                  "-U", "ride", "-d", "ride", sql=sql))

    def finish(self):
        time.sleep(PLAN["drain_seconds"])
        # Let the simulator issue outstanding payments before freezing the cohort.
        wait_for(lambda: not self.api("/payments/pending"), "payments")
        self.api("/simulation/pause", {})
        def delivered():
            audit = self.audit()
            if audit["published"] == audit["events"] == audit["notified"]:
                return audit
        return wait_for(delivered, "outbox and notifications")


def verify(audit, ids):
    for key in ("overlaps", "bad_locations", "bad_quotes", "bad_payments", "missing_effects"):
        require(audit[key] == 0, f"{key}: {audit[key]}")
    orders = audit["orders"] or []
    require(sorted(o["id"] for o in orders) == sorted(ids), "cohort mismatch")
    require(sum(o["version"] for o in orders) + audit["payments"] == audit["events"]
            == audit["published"] == audit["notified"], "event count mismatch")
    for order in orders:
        steps = [("requested_at", "requested"), ("matched_at", "matched"),
                 ("picked_up_at", "picked_up"), ("completed_at", "completed")]
        actual = [(order[k], s) for k, s in steps if order[k]]
        names = [s for _, s in actual]
        require(names == [s for _, s in steps[:len(names)]], "skipped state")
        require(order["cancelled_at"] is None and names[-1].upper() == order["status"],
                "unexpected terminal state")
        require(order["history"] == ["order." + s for s in names]
                and order["version"] == len(names), "invalid event history")
        require(bool(order["driver"]) == bool(order["matched_at"]), "missing assignment")


def write_json(path, data):
    path.write_text(json.dumps(data, indent=2) + "\n", encoding="utf-8")


def output(kind):
    folder = DATA / (kind + "-" + time.strftime("%Y%m%d-%H%M%S"))
    folder.mkdir(parents=True)
    active = (ROOT / "data/osrm/active.env").read_text(encoding="utf-8-sig")
    dataset = re.search(r"(?m)^OSRM_DATA=(.+)$", active).group(1).strip()
    meta = json.loads((ROOT / "data/osrm" / dataset / "dataset.json").read_text(encoding="utf-8-sig"))
    write_json(folder / "settings.json", {"dataset": meta, "plan": PLAN,
               "config": {p.name: p.read_text(encoding="utf-8") for p in sorted((ROOT / "configs").glob("*.yaml"))}})
    print(folder, flush=True)
    return folder
