import contextlib
import http.server
import io
import json
import tempfile
import threading
import unittest
import zipfile
from pathlib import Path

from install_wox_plugin import (
    package_plugin_dir,
    run_cli,
    validate_wox_package,
)


class MockWoxHandler(http.server.BaseHTTPRequestHandler):
    server_version = "MockWox/1.0"

    def log_message(self, format, *args):
        return

    def do_GET(self):
        if self.path == "/ping":
            body = json.dumps({"Success": True, "Message": "", "Data": "pong"}).encode("utf-8")
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return
        self.send_response(404)
        self.end_headers()

    def do_POST(self):
        length = int(self.headers.get("Content-Length", "0"))
        raw = self.rfile.read(length).decode("utf-8")
        payload = json.loads(raw) if raw else {}
        state = self.server.state

        if self.path == "/plugin/install":
            if state.get("install_404"):
                self.send_response(404)
                self.end_headers()
                return
            auth = self.headers.get("Authorization", "")
            if auth != f"Bearer {state['token']}":
                body = json.dumps({"Success": False, "Message": "unauthorized", "Data": ""}).encode("utf-8")
                self.send_response(401)
                self.send_header("Content-Type", "application/json")
                self.end_headers()
                self.wfile.write(body)
                return
            state["install_calls"].append(payload)
            if state.get("install_error"):
                body = json.dumps(
                    {"Success": False, "Message": state["install_error"], "Data": ""}
                ).encode("utf-8")
            else:
                body = json.dumps(
                    {
                        "Success": True,
                        "Message": "",
                        "Data": {
                            "pluginId": "demo-id",
                            "name": "Demo Plugin",
                            "version": "1.2.3",
                            "runtime": "WASM",
                            "triggerKeywords": ["demo"],
                        },
                    }
                ).encode("utf-8")
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.end_headers()
            self.wfile.write(body)
            return

        if self.path == "/deeplink":
            state["deeplink_calls"].append(payload)
            body = json.dumps({"Success": True, "Message": "", "Data": ""}).encode("utf-8")
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.end_headers()
            self.wfile.write(body)
            return

        self.send_response(404)
        self.end_headers()


@contextlib.contextmanager
def mock_wox_server(data_dir: Path, token: str | None = "secret-token", install_404: bool = False):
    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), MockWoxHandler)
    server.state = {
        "token": token or "",
        "install_404": install_404,
        "install_error": None,
        "install_calls": [],
        "deeplink_calls": [],
    }
    port = server.server_address[1]
    (data_dir / "wox.lock").write_text(str(port), encoding="utf-8")
    if token is not None:
        (data_dir / "wox.control.token").write_text(token, encoding="utf-8")
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        yield server
    finally:
        server.shutdown()
        server.server_close()


def create_staged_plugin(root: Path, entry: str = "plugin.wasm") -> Path:
    dist = root / "dist"
    (dist / "images").mkdir(parents=True, exist_ok=True)
    manifest = {
        "Id": "demo-id",
        "Name": "Demo Plugin",
        "Version": "1.2.3",
        "Runtime": "WASM",
        "Entry": entry,
    }
    (dist / "plugin.json").write_text(json.dumps(manifest), encoding="utf-8")
    if entry:
        (dist / entry).write_bytes(b"\x00asm\x01\x00\x00\x00")
    (dist / "images" / "app.png").write_bytes(b"png")
    return dist


class InstallWoxPluginTest(unittest.TestCase):
    def test_package_plugin_dir_uses_forward_slashes_and_validates(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            dist = create_staged_plugin(root)
            out = root / "demo.wox"
            pkg_path, manifest, entries = package_plugin_dir(dist, out)
            self.assertEqual(pkg_path, out.resolve())
            self.assertEqual(manifest["Id"], "demo-id")
            self.assertIn("images/app.png", entries)
            self.assertIn("plugin.json", entries)
            self.assertIn("plugin.wasm", entries)
            with zipfile.ZipFile(out, "r") as zf:
                for name in zf.namelist():
                    self.assertNotIn("\\", name)
            parsed = validate_wox_package(out)
            self.assertEqual(parsed["Version"], "1.2.3")

    def test_package_plugin_dir_rejects_missing_entry(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            dist = create_staged_plugin(root, entry="missing.wasm")
            (dist / "missing.wasm").unlink()
            with self.assertRaisesRegex(Exception, "Declared Entry"):
                package_plugin_dir(dist, root / "out.wox")

    def test_direct_install_with_token_and_json_output(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            data_dir = root / "wox-data"
            data_dir.mkdir()
            dist = create_staged_plugin(root)
            out = root / "demo.wox"
            package_plugin_dir(dist, out)

            with mock_wox_server(data_dir, token="tok-abc") as srv:
                stdout = io.StringIO()
                with contextlib.redirect_stdout(stdout):
                    code = run_cli(
                        [str(out), "--wox-data-dir", str(data_dir), "--json"]
                    )
                self.assertEqual(code, 0)
                resp = json.loads(stdout.getvalue())
                self.assertTrue(resp["installed"])
                self.assertEqual(resp["mode"], "direct")
                self.assertEqual(resp["data"]["pluginId"], "demo-id")
                self.assertEqual(len(srv.state["install_calls"]), 1)
                self.assertEqual(srv.state["deeplink_calls"], [])

    def test_unauthorized_does_not_fallback_to_deeplink(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            data_dir = root / "wox-data"
            data_dir.mkdir()
            dist = create_staged_plugin(root)
            out = root / "demo.wox"
            package_plugin_dir(dist, out)

            with mock_wox_server(data_dir, token="server-token") as srv:
                (data_dir / "wox.control.token").write_text("wrong-token", encoding="utf-8")
                stderr = io.StringIO()
                with contextlib.redirect_stderr(stderr):
                    code = run_cli([str(out), "--wox-data-dir", str(data_dir)])
                self.assertEqual(code, 1)
                self.assertIn("401 Unauthorized", stderr.getvalue())
                self.assertEqual(srv.state["deeplink_calls"], [])

    def test_auto_mode_falls_back_to_ui_when_token_missing_or_404(self):
        for case in ("no_token", "http_404"):
            with self.subTest(case=case):
                with tempfile.TemporaryDirectory() as tmp:
                    root = Path(tmp)
                    data_dir = root / "wox-data"
                    data_dir.mkdir()
                    dist = create_staged_plugin(root)
                    token = None if case == "no_token" else "tok-abc"
                    with mock_wox_server(
                        data_dir, token=token, install_404=(case == "http_404")
                    ) as srv:
                        stdout = io.StringIO()
                        with contextlib.redirect_stdout(stdout):
                            code = run_cli(
                                ["--dir", str(dist), "--wox-data-dir", str(data_dir), "--json"]
                            )
                        self.assertEqual(code, 0)
                        resp = json.loads(stdout.getvalue())
                        self.assertFalse(resp["installed"])
                        self.assertEqual(resp["mode"], "ui")
                        self.assertEqual(len(srv.state["deeplink_calls"]), 1)
                        self.assertTrue(
                            srv.state["deeplink_calls"][0]["deeplink"].startswith(
                                "wox://install?path="
                            )
                        )
                        self.assertTrue(Path(resp["packagePath"]).is_file())

    def test_missing_wox_lock_fails_clearly(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            data_dir = root / "wox-data"
            data_dir.mkdir()
            dist = create_staged_plugin(root)
            stderr = io.StringIO()
            with contextlib.redirect_stderr(stderr):
                code = run_cli(["--dir", str(dist), "--wox-data-dir", str(data_dir)])
            self.assertEqual(code, 1)
            self.assertIn("does not appear to be running", stderr.getvalue())


if __name__ == "__main__":
    unittest.main()
