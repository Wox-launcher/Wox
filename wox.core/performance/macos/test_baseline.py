"""Guard the comparison boundaries without launching Wox or using a profile."""

from contextlib import closing
import json
from pathlib import Path
import shutil
import sqlite3
import tempfile
import unittest
from unittest.mock import patch

from report import cpu, memory, report, row_matches, timing, validate
from workload import Client, prefixes, prepare_profile


def series():
    """Only populate the fields used to accept or reject comparisons."""
    host = dict(label="test-mac", displays=["3456 x 2234"], power="battery")
    runs = [
        dict(
            arm=arm,
            machine=host.copy(),
            charts=4,
            apps=["290"],
            indices=["44000"],
            wakes=[None] * 12,
            settings=[None] * 3,
            clear={"result": {"queries": [None] * 80}},
            prefix={"result": {"queries": [None] * 120}},
            idle={"memory": [None] * 62},
        )
        for arm in "ABBA"
    ]
    return dict(machine=host, runs=runs, idle_seconds=60)


class BaselineTests(unittest.TestCase):
    @patch("workload.clone", shutil.copytree)
    def test_align_only_cached_charts_in_profile_copy(self):
        instances = [
            {"WidgetId": "first", "Snapshot": {"Chart": {"type": "line"}}},
            {"WidgetId": "second", "Snapshot": {"Charts": [{"type": "bar"}]}},
            {"WidgetId": "third", "Snapshot": {"ChartPages": [{"Title": "Page"}]}},
            {"WidgetId": "first", "Snapshot": {"Title": "Text only"}},
            {"WidgetId": "empty", "Snapshot": None},
            {"WidgetId": "pending"},
        ]
        with tempfile.TemporaryDirectory() as tmp:
            seed, copy = Path(tmp) / "seed", Path(tmp) / "copy"
            (seed / "user").mkdir(parents=True)
            with closing(sqlite3.connect(seed / "user/wox.db")) as db, db:
                db.execute("CREATE TABLE wox_settings (key TEXT, value TEXT)")
                db.execute(
                    "INSERT INTO wox_settings VALUES (?, ?)",
                    ("HomepageWidgetLayout", json.dumps({"Instances": instances})),
                )
            self.assertEqual(prepare_profile(seed, copy), 3)
            with closing(sqlite3.connect(copy / "user/wox.db")) as db:
                updated = json.loads(db.execute("SELECT value FROM wox_settings").fetchone()[0])["Instances"]
            self.assertEqual(len({item.pop("UpdatedAt") for item in updated[:3]}), 1)
            self.assertEqual(updated, instances)

    def test_same_hardware_does_not_authorize_mixing_machines(self):
        data = series()
        validate(data)
        for key, value in (("label", "another-mac"), ("power", "AC"), ("displays", ["other"])):
            with self.subTest(key=key):
                changed = series()
                changed["runs"][1]["machine"][key] = value
                with self.assertRaises(ValueError):
                    validate(changed)

    def test_incomplete_replay_and_different_index_are_rejected(self):
        data = series()
        data["runs"][-1]["indices"] = ["45000"]
        with self.assertRaises(ValueError):
            validate(data)
        data = series()
        data["runs"][1]["prefix"]["result"]["queries"].pop()
        with self.assertRaises(ValueError):
            validate(data)
        data["runs"].pop()
        with self.assertRaises(ValueError):
            validate(data)

    def test_query_rejects_old_generation_and_other_text(self):
        client = Client({})
        stale = dict(queryId="old", queryText="wo", visible=True, complete=True, resultCount=4)
        other = dict(stale, queryId="new", queryText="wrong")
        current = dict(stale, queryId="latest", resultCount=1)
        # Read the old ID, set the new text, then poll for the current result.
        with patch.object(client, "call", side_effect=[stale, True, stale, other, current]):
            self.assertEqual(client.query("wo")[2], 1)

    def test_equal_total_rows_can_hide_a_workload_change(self):
        left = {"clear": {"result": {"queries": [(1, 2, 3), (1, 2, 4)]}}}
        right = {"clear": {"result": {"queries": [(1, 2, 4), (1, 2, 3)]}}}
        self.assertEqual(row_matches(left, right, "clear"), 0)

    def test_mixed_use_retains_rows_without_combining(self):
        data = series()
        data.update(started="test", refs=dict(A="before", B="after"))
        data["machine"].update(model="Mac", chip="M", cores=8, gib=16, os="test", build="1", go="go")
        for r in data["runs"]:
            r["machine"] = data["machine"].copy()
            r["input_detected"] = False
            for phase in ("clear", "prefix"):
                rows = r[phase]["result"]["queries"]
                rows[:] = [(1, 2, 3)] * len(rows)
        data["runs"][1]["idle"]["input_detected"] = True
        with patch("report.metrics", return_value=[("Observed", "42")]):
            text = "\n".join(report(data))
        self.assertIn("Mixed use detected", text)
        self.assertNotIn("Combined metric", text)
        self.assertIn("| Observed | 42 | 42 | 42 | 42 |", text)

    def test_units_and_missing_results(self):
        self.assertEqual(timing([None, 0, 1, 2, 4]), "1.00 / 4.00")
        self.assertEqual(timing([None]), "n/a")
        self.assertEqual(memory([{"main": 2**20, "tree": 3 * 2**20}]), "1.0 / 3.0")
        block = dict(main_cpu=2.0, tree_cpu=3.5, seconds=2, intervals=[[1, 1e9, 2e9]])
        self.assertEqual(cpu(block, skip=1), "100.00 / 150.00")
        self.assertEqual(len(prefixes()), 120)


if __name__ == "__main__":
    unittest.main()
