"""Replay a fixed workload against the isolated Docker Compose project."""
import argparse
import time

from lab import Lab, PLAN, compose, configure, output, require, verify, write_json


def benchmark():
    lab = Lab()
    folder = output("benchmark")
    for scenario in PLAN["scenarios"]:
        schedule = PLAN[scenario["schedule"]]
        for repeat, strategies in enumerate(PLAN["strategy_order"], 1):
            for strategy in strategies:
                name = f"{scenario['name']}-{repeat}-{strategy}"
                print("Starting", name, flush=True)
                record = {"scenario": scenario["name"], "strategy": strategy,
                          "repeat": repeat, "requests": []}
                try:
                    record["initial"] = lab.start(strategy, scenario["drivers"])
                    record["run"] = lab.run
                    record["start"] = lab.api("/ready")["server_time"]
                    start = time.monotonic()
                    for row in schedule:
                        time.sleep(max(0, start + row[0] - time.monotonic()))
                        offset = time.monotonic() - start
                        order = lab.book(row)
                        record["requests"].append({"offset": round(offset, 4), "id": order})
                    left = start + PLAN["observe_seconds"] - time.monotonic()
                    require(left > 0, "input exceeded the observation window")
                    time.sleep(left)
                    record["audit"] = lab.finish()
                    verify(record["audit"], [r["id"] for r in record["requests"]])
                    print(name, "verified", record["audit"]["events"], "events", flush=True)
                except Exception as error:
                    record["error"] = str(error)
                    raise
                finally:
                    write_json(folder / (name + ".json"), record)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=["up", "benchmark", "chaos", "down"])
    action = parser.parse_args().action
    if action == "up":
        configure("greedy")
        compose("up", "-d", "--build")
    elif action == "down":
        compose("down")
    elif action == "benchmark":
        benchmark()
    else:
        from chaos import chaos
        chaos()
