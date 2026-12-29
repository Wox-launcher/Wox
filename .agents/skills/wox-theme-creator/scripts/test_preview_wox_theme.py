"""Exercise the read-only authoring workflow with synthetic local responses."""

import base64
import json
import tempfile
import unittest
from io import StringIO
from pathlib import Path
from unittest.mock import patch

import preview_wox_theme as preview
from test_install_wox_theme import mock_theme_server


class PreviewTests(unittest.TestCase):
    def setUp(self):
        work = tempfile.TemporaryDirectory()
        self.addCleanup(work.cleanup)
        self.root = Path(work.name)
        self.source = self.root / "sample.json"
        self.source.write_text("{}")
        self.events = self.root / "events.json"
        self.events.write_text('[{"at": 0, "action": "Show"}]')
        self.reply = {"png": base64.b64encode(b"\x89PNG\r\n\x1a\n").decode(),
                      "width": 800, "height": 420, "diagnostics": [], "replay": True}

    def invoke(self, name, *options, expected=0):
        output = self.root / name
        with mock_theme_server(self.root, response_body=self.reply) as (_, requests):
            with patch("sys.stdout", StringIO()), patch("sys.stderr", StringIO()) as errors:
                status = preview.main([str(self.source), str(output), "--data-dir", str(self.root), *options])
        self.assertEqual(status, expected, errors.getvalue())
        for request in requests:
            self.assertEqual(request["path"], "/api/v1/themes/preview")
            self.assertNotIn("apply", request["body"])
        self.assertEqual(output.exists(), not expected)
        return [r["body"] for r in requests]

    def test_matrix(self):
        cases = self.invoke("states", "--matrix", "--seed", "42")
        index = json.loads((self.root / "states/index.json").read_text())
        self.assertEqual(len(index), 27)
        for state in ("idle", "widgets", "home-results", "home-mixed"):
            self.assertEqual(sum(c["state"] == state and "events" not in c for c in cases), 3)
        self.assertEqual([row["options"] for row in index], cases)
        self.assertEqual({c["width"] for c in cases}, {360, 800, 1200})
        self.assertEqual(sum(c["reducedMotion"] for c in cases), 3)
        self.assertTrue(all(c["seed"] == 42 for c in cases))

    def test_old_build(self):
        del self.reply["replay"]
        self.invoke("frame.png", "--events", str(self.events), expected=1)
        self.invoke("states", "--matrix", expected=1)

    def test_movie_clock(self):
        def encode(command, check):
            self.assertTrue(check)
            Path(command[-1]).write_bytes(b"movie")

        with patch("shutil.which", return_value="ffmpeg"), patch("subprocess.run", side_effect=encode):
            cases = self.invoke("clip.mp4", "--duration", "0.15", "--fps", "20",
                                "--time-ms", "120", "--events", str(self.events))
        self.assertEqual([c["timeMs"] for c in cases], [120, 170, 220])
        self.assertTrue(all(c["events"] == json.loads(self.events.read_text()) for c in cases))

    def test_movie_limit(self):
        self.assertFalse(self.invoke("clip.mp4", "--duration", "2000", expected=1))
