#!/usr/bin/env python3
"""Unit tests for install_wox_theme.py."""

from __future__ import annotations

import base64
import contextlib
import http.server
import json
import tempfile
import threading
import unittest
import zipfile
from io import StringIO
from pathlib import Path
from unittest.mock import patch

import install_wox_theme as cli
import preview_wox_theme as preview


@contextlib.contextmanager
def mock_theme_server(data_dir: Path, token: str = "secret-token", status: int = 200, response_body: dict | None = None):
    received: list[dict] = []

    class Handler(http.server.BaseHTTPRequestHandler):
        def do_POST(self):
            length = int(self.headers.get("Content-Length", "0"))
            raw = self.rfile.read(length).decode("utf-8")
            received.append({
                "path": self.path,
                "auth": self.headers.get("Authorization"),
                "body": json.loads(raw) if raw else {},
            })
            if self.path not in ("/api/v1/themes/install", "/api/v1/themes/preview"):
                self.send_response(404)
                self.end_headers()
                self.wfile.write(b'{"error":{"code":"notFound"}}')
                return
            if self.headers.get("Authorization") != f"Bearer {token}":
                self.send_response(401)
                self.end_headers()
                self.wfile.write(b'{"error":{"code":"unauthorized"}}')
                return
            body = response_body
            if body is None:
                body = {"themeId": "ink", "name": "Ink", "version": "1.0.0", "schemaVersion": 3, "applied": received[-1]["body"].get("apply", True)}
            payload = json.dumps(body).encode("utf-8")
            self.send_response(status)
            self.send_header("Content-Type", "application/json")
            self.end_headers()
            self.wfile.write(payload)

        def log_message(self, format, *args):
            return

    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    port = server.server_address[1]
    (data_dir / "wox.control.port").write_text(str(port), encoding="ascii")
    (data_dir / "wox.control.token").write_text(token, encoding="ascii")
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        yield port, received
    finally:
        server.shutdown()
        server.server_close()


class InstallWoxThemeTests(unittest.TestCase):
    def test_preview_never_installs(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            source = root / "sample.json"
            source.write_text("{}", encoding="utf-8")
            output = root / "sample.png"
            png = b"\x89PNG\r\n\x1a\n"
            body = {"png": base64.b64encode(png).decode(), "diagnostics": []}
            with mock_theme_server(root, response_body=body) as (_, received):
                with patch("sys.stdout", StringIO()):
                    code = preview.main([str(source), str(output), "--data-dir", tmp, "--seed", "17"])
            self.assertEqual(code, 0)
            self.assertEqual(output.read_bytes(), png)
            self.assertEqual(len(received), 1)
            self.assertEqual(received[0]["path"], "/api/v1/themes/preview")
            self.assertEqual(received[0]["body"]["seed"], 17)
            self.assertNotIn("apply", received[0]["body"])

    def test_install_json_default_apply(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            theme_file = root / "ink.json"
            theme_file.write_text('{"SchemaVersion":3,"ThemeId":"ink","ThemeName":"Ink"}', encoding="utf-8")
            with mock_theme_server(root) as (_, received):
                buf = StringIO()
                with patch("sys.stdout", buf):
                    code = cli.main([str(theme_file), "--data-dir", str(root), "--json"])
            self.assertEqual(code, 0)
            self.assertEqual(len(received), 1)
            self.assertEqual(received[0]["path"], "/api/v1/themes/install")
            self.assertEqual(received[0]["auth"], "Bearer secret-token")
            self.assertEqual(received[0]["body"], {"path": str(theme_file.resolve()), "apply": True})
            self.assertTrue(json.loads(buf.getvalue())["applied"])

    def test_install_dir_pack_and_no_apply(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            theme_dir = root / "my-theme"
            (theme_dir / "art").mkdir(parents=True)
            (theme_dir / "theme.json").write_text('{"SchemaVersion":3,"ThemeId":"pkg","ThemeName":"Pkg"}', encoding="utf-8")
            (theme_dir / "art" / "bg.png").write_bytes(b"fake")
            (theme_dir / ".DS_Store").write_bytes(b"ignored")
            out_pkg = root / "dist" / "pkg.wox-theme"

            with mock_theme_server(root) as (_, received):
                buf = StringIO()
                with patch("sys.stdout", buf):
                    code = cli.main([str(theme_dir), "--pack", str(out_pkg), "--no-apply", "--data-dir", str(root), "--json"])
            self.assertEqual(code, 0)
            self.assertTrue(out_pkg.is_file())
            with zipfile.ZipFile(out_pkg, "r") as zf:
                names = set(zf.namelist())
            self.assertEqual(names, {"theme.json", "art/bg.png"})
            self.assertEqual(received[0]["body"], {"path": str(out_pkg.resolve()), "apply": False})

    def test_missing_port_prints_hint(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            theme_file = root / "ink.json"
            theme_file.write_text('{"SchemaVersion":3,"ThemeId":"ink","ThemeName":"Ink"}', encoding="utf-8")
            err_buf = StringIO()
            with patch.dict("os.environ", {"WOX_API_PORT": ""}, clear=False), patch("sys.stderr", err_buf):
                code = cli.main([str(theme_file), "--data-dir", str(root)])
            self.assertEqual(code, 1)
            self.assertIn("Local HTTP API", err_buf.getvalue())

    def test_http_422_surfaces_validation_message(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            theme_file = root / "bad.json"
            theme_file.write_text('{"SchemaVersion":3}', encoding="utf-8")
            err_body = {"error": {"code": "installFailed", "message": "Effects.Default.Saturation: invalid value"}}
            with mock_theme_server(root, status=422, response_body=err_body):
                err_buf = StringIO()
                with patch("sys.stderr", err_buf):
                    code = cli.main([str(theme_file), "--data-dir", str(root)])
            self.assertEqual(code, 1)
            self.assertIn("Effects.Default.Saturation: invalid value", err_buf.getvalue())


if __name__ == "__main__":
    unittest.main()
