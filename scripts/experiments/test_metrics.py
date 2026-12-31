"""Small synthetic cohorts to check denominators and the observation cutoff."""
import unittest

from metrics import metrics


def timestamp(seconds):
    return f"2026-01-01T00:00:{seconds:02d}+00:00"


def ride(name, start, match, pickup, end):
    names = ["requested", "matched", "picked_up", "completed"]
    stamps = dict(zip(names, [start, match, pickup, end]))
    history = ["order." + key for key, value in stamps.items() if value is not None]
    return dict(id=name, driver="A" if match else None, history=history, version=len(history),
                status=history[-1].split(".")[1].upper(), route_fallback=False, fallback=False,
                eta=15 if match else None, cancelled_at=None,
                **{k + "_at": timestamp(v) if v is not None else None for k, v in stamps.items()})


def measure(orders):
    events = sum(o["version"] for o in orders)
    audit = dict(orders=orders, events=events, published=events, notified=events,
                 overlaps=0, bad_locations=0, bad_quotes=0, bad_payments=0,
                 missing_effects=0, payments=0)
    record = dict(start=timestamp(0), audit=audit, scenario="test", strategy="greedy",
                  repeat=1, initial={"A": [], "B": []},
                  requests=[{"id": o["id"], "offset": 0} for o in orders])
    return metrics(record, dict(observe_seconds=10, pairs=[[0]] * len(orders),
                               scenarios=[dict(name="test", drivers=2, schedule="pairs")]))


class MetricsTest(unittest.TestCase):
    def test_cutoff(self):
        result = measure([ride("one", 0, 2, 4, 11), ride("two", 1, 12, 14, 18)])
        self.assertEqual(result["match_pct"], 50)
        self.assertEqual(result["p95_ms"], 2000)
        self.assertEqual(result["wait_s"], 4)
        self.assertEqual(result["oldest_waiting_s"], 9)
        self.assertEqual(result["utilization_pct"], 40)
        self.assertEqual(result["completed"], 0)
        self.assertEqual(result["unused"], 1)

    def test_no_matches(self):
        result = measure([ride("one", 0, None, None, None)])
        self.assertEqual(result["waiting"], 1)
        self.assertIsNone(result["p95_ms"])
        self.assertIsNone(result["wait_s"])
        self.assertIsNone(result["eta_s"])
        self.assertIsNone(result["pickup_fallback_pct"])

    def test_invalid_history(self):
        with self.assertRaisesRegex(RuntimeError, "skipped state"):
            measure([ride("broken", 0, None, 2, 3)])
