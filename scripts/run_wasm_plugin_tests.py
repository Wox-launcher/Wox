"""Run a trusted plugin's own Go integration tests against this Wox checkout."""

import argparse
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile


def main() -> int:
    """Use a temporary Go overlay so neither checkout needs copied test sources."""
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("plugin", type=Path, nargs="?", default=Path.cwd())
    args = parser.parse_args()
    plugin = args.plugin.resolve()
    source = plugin / "tests" / "wasm_integration_test.go"
    if not source.is_file() or not (plugin / "plugin.json").is_file():
        parser.error("Expected plugin.json and tests/wasm_integration_test.go in the plugin checkout")
    core = Path(__file__).resolve().parents[1] / "wox.core"
    target = core / "plugin" / "host" / "wasm" / "external_integration_test.go"
    if target.exists():
        parser.error(f"Overlay would shadow {target}")
    with tempfile.TemporaryDirectory() as tmp:
        overlay = Path(tmp) / "overlay.json"
        overlay.write_text(json.dumps({"Replace": {str(target): str(source)}}), encoding="utf-8")
        env = dict(
            os.environ,
            WOX_TEST_PLUGIN_DIR=str(plugin),
            WOX_TEST_DATA_DIR=tmp,
            WOX_TEST_USER_DIR=str(Path(tmp) / "user"),
            WOX_TEST_DISABLE_TELEMETRY="true",
        )
        command = [
            "go", "test", "-json", "-tags", "sqlite_fts5", "-overlay", str(overlay),
            "-count=1", "-run", "^TestExternalPlugin", "./plugin/host/wasm",
        ]
        # Go exits successfully even when a filter or build constraint excludes every test.
        passed = False
        with subprocess.Popen(command, cwd=core, env=env, stdout=subprocess.PIPE, encoding="utf-8") as proc:
            for line in proc.stdout:
                event = json.loads(line)
                sys.stdout.write(event.get("Output", ""))
                if event["Action"] == "pass" and event.get("Test", "").startswith("TestExternalPlugin"):
                    passed = True
        if proc.returncode:
            return proc.returncode
        if not passed:
            parser.error("No TestExternalPlugin tests passed. Check the test names, build constraints and skips.")
        return 0


if __name__ == "__main__":
    raise SystemExit(main())
