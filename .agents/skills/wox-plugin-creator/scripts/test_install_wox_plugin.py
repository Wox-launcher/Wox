import contextlib
import http.server
import io
import json
import os
import shutil
import socket
import tempfile
import threading
import unittest
from unittest.mock import patch
import zipfile
from pathlib import Path

from install_wox_plugin import (
    InstallError,
    _unix_instance_socket_path,
    _windows_instance_pipe_path,
    package_plugin_dir,
    resolve_api_port,
    run_cli,
    validate_wox_package,
)


class MockWoxHandler(http.server.BaseHTTPRequestHandler):
    server_version = "MockWox/1.0"

    def log_message(self, format, *args):
        return

    def do_POST(self):
        length = int(self.headers.get("Content-Length", "0"))
        raw = self.rfile.read(length).decode("utf-8")
        payload = json.loads(raw) if raw else {}
        state = self.server.state

        if self.path != "/api/v1/plugins/install":
            self.send_error(404)
            return
        if self.headers.get("Authorization") != f"Bearer {state['token']}":
            self.send_response(401)
            body = {"error": {"code": "unauthorized"}}
        elif state["needs_review"]:
            self.send_response(409)
            body = {"error": {"code": "requiresInteraction"}}
        else:
            state["install_calls"].append(payload)
            self.send_response(200)
            body = {"pluginId": "demo-id", "name": "Demo Plugin", "version": "1.2.3", "triggerKeywords": ["demo"]}
        self.send_header("Content-Type", "application/json")
        self.end_headers()
        self.wfile.write(json.dumps(body).encode("utf-8"))


@contextlib.contextmanager
def mock_wox_server(data_dir: Path, token: str | None = "secret-token", needs_review: bool = False):
    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), MockWoxHandler)
    server.state = {
        "token": token or "",
        "needs_review": needs_review,
        "install_error": None,
        "install_calls": [],
        "deeplink_calls": [],
    }
    port = server.server_address[1]
    (data_dir / "wox.control.port").write_text(str(port), encoding="ascii")
    if token is not None:
        (data_dir / "wox.control.token").write_text(token, encoding="utf-8")
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        def record(deeplink):
            server.state["deeplink_calls"].append({"deeplink": deeplink})

        with patch.dict("os.environ", {"WOX_API_PORT": ""}), patch("install_wox_plugin.subprocess.run") as run, patch("os.startfile", create=True, side_effect=record):
            run.return_value.returncode = 0
            run.side_effect = lambda args: record(args[1]) or run.return_value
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
    def test_api_port_tracks_live_changes_and_respects_overrides(self):
        with tempfile.TemporaryDirectory() as tmp, patch.dict("os.environ", {"WOX_API_PORT": ""}):
            root = Path(tmp)
            port_file = root / "wox.control.port"
            port_file.write_text("34989", encoding="ascii")
            self.assertEqual(resolve_api_port(root), 34989)
            port_file.write_text("43210\n", encoding="ascii")
            self.assertEqual(resolve_api_port(root), 43210)
            with patch.dict("os.environ", {"WOX_API_PORT": "43211"}):
                self.assertEqual(resolve_api_port(root), 43211)
                self.assertEqual(resolve_api_port(root, 43212), 43212)
                with self.assertRaises(InstallError):
                    resolve_api_port(root, 0)
            with patch.dict("os.environ", {"WOX_API_PORT": "invalid"}):
                with self.assertRaises(InstallError):
                    resolve_api_port(root)

    def test_missing_or_invalid_discovery_never_sends_the_persisted_token(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            dist = create_staged_plugin(root)
            port_file = root / "wox.control.port"
            with mock_wox_server(root) as srv, patch("install_wox_plugin._post_json") as post:
                port_file.unlink()
                for contents in (None, b"", b"0", b"65536", b"1234/path", b"\xff"):
                    with self.subTest(contents=contents):
                        if contents is not None:
                            port_file.write_bytes(contents)
                        stdout = io.StringIO()
                        with contextlib.redirect_stdout(stdout):
                            code = run_cli(["--dir", str(dist), "--wox-data-dir", str(root), "--json"])
                        self.assertEqual(code, 0)
                        resp = json.loads(stdout.getvalue())
                        self.assertEqual(resp["mode"], "ui")
                        self.assertIn("autoInstallHint", resp)
                post.assert_not_called()
                self.assertEqual(len(srv.state["deeplink_calls"]), 6)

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
                self.assertNotIn("autoInstallHint", resp)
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
                self.assertNotIn("Local HTTP API", stderr.getvalue())
                self.assertEqual(srv.state["deeplink_calls"], [])

    def test_ui_install_suggests_automation_only_when_api_unavailable(self):
        for case in ("no_token", "needs_review", "explicit_ui"):
            with self.subTest(case=case):
                with tempfile.TemporaryDirectory() as tmp:
                    root = Path(tmp)
                    data_dir = root / "wox-data"
                    data_dir.mkdir()
                    dist = create_staged_plugin(root)
                    token = None if case == "no_token" else "tok-abc"
                    with mock_wox_server(
                        data_dir, token=token, needs_review=(case == "needs_review")
                    ) as srv:
                        args = ["--dir", str(dist), "--wox-data-dir", str(data_dir), "--json"]
                        if case == "explicit_ui":
                            args.extend(["--mode", "ui"])
                        stdout = io.StringIO()
                        with contextlib.redirect_stdout(stdout):
                            code = run_cli(args)
                        self.assertEqual(code, 0)
                        resp = json.loads(stdout.getvalue())
                        self.assertFalse(resp["installed"])
                        self.assertEqual(resp["mode"], "ui")
                        if case == "no_token":
                            self.assertIn("Settings > General > Developer > Local HTTP API", resp["autoInstallHint"])
                        else:
                            self.assertNotIn("autoInstallHint", resp)
                        self.assertEqual(len(srv.state["deeplink_calls"]), 1)
                        self.assertTrue(
                            srv.state["deeplink_calls"][0]["deeplink"].startswith(
                                "wox://install?path="
                            )
                        )
                        self.assertTrue(Path(resp["packagePath"]).is_file())

    def test_connection_refused_suggests_automation_after_opening_installer(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            dist = create_staged_plugin(root)
            with mock_wox_server(root) as srv, patch("install_wox_plugin._loopback_opener") as opener:
                opener.return_value.open.side_effect = ConnectionRefusedError()
                stdout = io.StringIO()
                with contextlib.redirect_stdout(stdout):
                    code = run_cli(["--dir", str(dist), "--wox-data-dir", str(root)])
                self.assertEqual(code, 0)
                self.assertEqual(len(srv.state["deeplink_calls"]), 1)
                message = stdout.getvalue()
                self.assertIn("Press Enter", message)
                self.assertIn("install future builds automatically", message)
                self.assertIn("Settings > General > Developer > Local HTTP API", message)
                self.assertIn("detects the port automatically", message)

    def test_direct_mode_explains_how_to_enable_api(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            data_dir = root / "wox-data"
            data_dir.mkdir()
            dist = create_staged_plugin(root)
            stderr = io.StringIO()
            with contextlib.redirect_stderr(stderr):
                code = run_cli(["--mode", "direct", "--dir", str(dist), "--wox-data-dir", str(data_dir)])
            self.assertEqual(code, 1)
            self.assertIn("Settings > General > Developer", stderr.getvalue())

    @unittest.skipUnless(hasattr(socket, "AF_UNIX") and hasattr(os, "getuid"), "Unix domain sockets required")
    def test_ui_mode_prefers_running_instance_ipc_over_os_handler(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            data_dir = root / "wox-data"
            data_dir.mkdir()
            dist = create_staged_plugin(root)
            out = root / "demo.wox"
            package_plugin_dir(dist, out)

            uid = os.getuid()
            ipc_dir, sock_path = _unix_instance_socket_path(os.path.normpath(os.path.abspath(str(data_dir))), uid)
            ipc_dir.mkdir(mode=0o700, exist_ok=True)
            os.chmod(ipc_dir, 0o700)
            received: list[list[str]] = []
            server_sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
            try:
                server_sock.bind(str(sock_path))
                os.chmod(sock_path, 0o600)
                server_sock.listen(4)

                def accept_once():
                    try:
                        conn, _ = server_sock.accept()
                    except OSError:
                        return
                    with conn:
                        raw = conn.recv(65536).decode("utf-8")
                        received.append(json.loads(raw))
                        conn.sendall(b"\x01")

                thread = threading.Thread(target=accept_once, daemon=True)
                thread.start()

                with mock_wox_server(data_dir, token="tok-abc", needs_review=True) as srv:
                    stdout = io.StringIO()
                    with contextlib.redirect_stdout(stdout):
                        code = run_cli([str(out), "--wox-data-dir", str(data_dir), "--json"])
                thread.join(timeout=2)
                self.assertEqual(code, 0)
                resp = json.loads(stdout.getvalue())
                self.assertFalse(resp["installed"])
                self.assertEqual(resp["mode"], "ui")
                self.assertEqual(resp["data"]["transport"], "ipc")
                self.assertEqual(srv.state["deeplink_calls"], [])
                self.assertEqual(len(received), 1)
                self.assertEqual(received[0], [resp["data"]["deeplink"]])
            finally:
                server_sock.close()
                shutil.rmtree(ipc_dir, ignore_errors=True)

    @unittest.skipUnless(hasattr(socket, "AF_UNIX") and hasattr(os, "getuid"), "Unix domain sockets required")
    def test_ui_mode_skips_unsafe_ipc_directory_and_falls_back_to_os(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            data_dir = root / "wox-data"
            data_dir.mkdir()
            dist = create_staged_plugin(root)
            out = root / "demo.wox"
            package_plugin_dir(dist, out)

            uid = os.getuid()
            ipc_dir, sock_path = _unix_instance_socket_path(os.path.normpath(os.path.abspath(str(data_dir))), uid)
            ipc_dir.mkdir(mode=0o755, exist_ok=True)
            os.chmod(ipc_dir, 0o755)
            server_sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
            try:
                server_sock.bind(str(sock_path))
                server_sock.listen(1)
                with mock_wox_server(data_dir, token="tok-abc", needs_review=True) as srv:
                    stdout = io.StringIO()
                    with contextlib.redirect_stdout(stdout):
                        code = run_cli([str(out), "--wox-data-dir", str(data_dir), "--json"])
                self.assertEqual(code, 0)
                resp = json.loads(stdout.getvalue())
                self.assertEqual(resp["data"]["transport"], "os")
                self.assertEqual(len(srv.state["deeplink_calls"]), 1)
            finally:
                server_sock.close()
                shutil.rmtree(ipc_dir, ignore_errors=True)

    def test_windows_instance_pipe_path_matches_localipc_convention(self):
        pipe = _windows_instance_pipe_path(r"C:\Users\Dev\.wox", "S-1-5-21-100")
        self.assertTrue(pipe.startswith(r"\\.\pipe\Wox-S-1-5-21-100-"))
        self.assertTrue(pipe.endswith("-instance"))
        self.assertEqual(pipe, _windows_instance_pipe_path(r"c:\users\dev\.wox", "S-1-5-21-100"))


if __name__ == "__main__":
    unittest.main()
