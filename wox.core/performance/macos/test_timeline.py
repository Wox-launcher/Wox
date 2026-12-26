"""Synthetic traces cover lifecycle overlap and memory accounting without a profile."""

from pathlib import Path
import tempfile
import unittest
from unittest.mock import Mock

from memory_timeline import MIB, decode, peak_metrics, trace_events
from workload import read_timeline


def sample(at, kind, **fields):
    row = dict(
        us=at,
        kind=kind,
        footprint=5 * MIB,
        code=0,
        heap=2 * MIB,
        live=MIB,
        retained=4 * MIB,
        gc=5,
        alloc=10 * MIB,
        forced=1,
        free=0,
        released=MIB,
    )
    row.update(fields)
    return row


def records():
    """Two instances overlap one tick and one stays alive across the final checkpoint."""
    a = dict(op="instance", plugin="a", id=1)
    b = dict(op="instance", plugin="b", id=2)
    return [
        sample(0, "start", footprint=100 * MIB),
        sample(1, "begin", **a, bytes=MIB),
        sample(2, "checkpoint"),
        sample(3, "begin", **b, bytes=MIB),
        sample(4, "resize", **a, bytes=2 * MIB, footprint=12 * MIB),
        sample(5, "end", **a),
        dict(cycle=6, us=6, pause_ns=500_000),
        dict(cycle=7, us=7, pause_ns=800_000),
        sample(8, "tick", code=8 * MIB, heap=7 * MIB, gc=7),
        sample(9, "checkpoint", gc=7),
        sample(10, "stop", gc=7),
    ]


class TimelineTests(unittest.TestCase):
    def test_body_lengths_are_paired_across_overlapping_reads(self):
        a = dict(op="read_body", plugin="a", id=1)
        b = dict(op="read_body", plugin="a", id=2)
        rows = [
            sample(0, "start"),
            sample(1, "begin", **a, bytes=30),
            sample(2, "begin", **b),
            sample(3, "end", **a, bytes=40),
            sample(4, "end", **b, bytes=12),
            sample(5, "begin", op="read_body", plugin="b", id=3, bytes=9),
            sample(6, "stop"),
        ]
        reads = [e["args"] for e in trace_events(dict(pid=12, timeline=rows)) if e["ph"] == "X"]
        self.assertEqual([(r["declared_bytes"], r["bytes"]) for r in reads], [(30, 40), (0, 12), (9, 0)])
        self.assertTrue(reads[2]["still_open"])

    def test_overlap_growth_and_collection(self):
        points, spans, gc = decode(records())
        self.assertEqual([point["instances"] for point in points[1:6]], [1, 1, 2, 2, 1])
        self.assertEqual([point["linear"] // MIB for point in points[1:6]], [1, 1, 2, 3, 1])
        self.assertEqual([s["end"] for s in spans], [5, None])
        self.assertEqual([r["cycle"] for r in gc], [6, 7])

    def test_peak_is_one_point_inside_the_block(self):
        values = list(dict(peak_metrics(records(), [2, 9])).values())
        self.assertEqual(values[0], "12.00 / 0.000")
        self.assertEqual(values[1], "2.00 / 1.00 / 4.00")
        self.assertEqual(values[2], "2 / 3.00 / 0.00")
        self.assertEqual(values[-1], "2 / 1.30")

    def test_export_crossing_spans_on_separate_lanes(self):
        run = dict(pid=12, timeline=records(), idle={"window_us": [2, 9]})
        events = list(trace_events(run))
        spans = [row for row in events if row["ph"] == "X"]
        self.assertEqual([s["dur"] for s in spans], [7, 4, 7])
        self.assertNotEqual(spans[1]["tid"], spans[2]["tid"])
        self.assertTrue(spans[2]["args"]["still_open"])
        self.assertEqual([r["ts"] for r in events if r["ph"] == "i"], [6, 7])
        linear = next(e for e in events if e["name"] == "linear" and e["ts"] == 4)
        self.assertEqual(linear["args"]["value"], 3 * MIB)

    def test_reject_gaps_and_truncation(self):
        for index in (0, 1, 6, 7, -1):
            with self.subTest(index=index), self.assertRaises(ValueError):
                rows = records()
                rows.pop(index)
                decode(rows)
        rows = records()
        rows[5]["plugin"] = "other"
        with self.assertRaises(ValueError):
            decode(rows)
        with self.assertRaises(ValueError):
            list(peak_metrics(records(), [3, 12]))

    def test_stop_before_read(self):
        with tempfile.TemporaryDirectory() as folder:
            client = Mock()
            path = Path(folder) / "automation.json.memory"
            client.call.side_effect = lambda _: path.write_text('{"kind":"start"}\n')
            with self.assertRaises(ValueError):
                read_timeline(client, path.parent)
            client.call.assert_called_once_with("baseline.timeline.stop")
