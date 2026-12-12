#!/usr/bin/env python3
"""Package a staged Wox plugin directory and/or install a .wox package into a running Wox instance."""

from __future__ import annotations

import argparse
import csv
import hashlib
import json
import os
import re
import socket
import stat
import subprocess
import sys
import tempfile
import urllib.error
import urllib.parse
import urllib.request
import zipfile
from pathlib import Path

SKIP_DIR_NAMES = {".git", "__pycache__"}
SKIP_FILE_NAMES = {".DS_Store", "Thumbs.db"}
AUTO_INSTALL_HINT = (
    "To install future builds automatically, enable Settings > General > Developer > Local HTTP API in Wox. "
    "Keep Wox running. The installer detects the port automatically."
)


class InstallError(Exception):
    """Raised when packaging or installing a .wox plugin fails."""


def _slugify(name: str) -> str:
    slug = re.sub(r"[^a-zA-Z0-9._-]+", "-", name.strip()).strip("-.").lower()
    return slug or "wox-plugin"


class UseInstaller(InstallError):
    """The request needs the interactive installer."""


class LocalAPIUnavailable(UseInstaller):
    """Only this fallback benefits from a hint about enabling automatic installs."""


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def _loopback_opener() -> urllib.request.OpenerDirector:
    # Bypass system HTTP proxies so local 127.0.0.1 control calls never route through a proxy.
    return urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())


def resolve_wox_data_dir(override: str | None = None) -> Path:
    if override and override.strip():
        return Path(override.strip()).expanduser()
    env_override = os.environ.get("WOX_TEST_DATA_DIR", "").strip()
    if env_override:
        return Path(env_override).expanduser()
    return Path.home() / ".wox"


def resolve_api_port(data_dir: Path, override: int | None = None) -> int:
    """Prefer explicit overrides, otherwise use only the port advertised by Wox."""
    value = str(override) if override is not None else os.environ.get("WOX_API_PORT", "").strip()
    discover = not value
    if discover:
        # The token survives shutdown. Never send it to a guessed port when the API is off.
        try:
            value = (data_dir / "wox.control.port").read_text(encoding="ascii").strip()
        except (OSError, UnicodeDecodeError) as exc:
            raise LocalAPIUnavailable(f"No active API port found. {AUTO_INSTALL_HINT} Or use --mode ui.") from exc
    if not re.fullmatch(r"[0-9]{1,5}", value) or not 1 <= int(value) <= 65535:
        if discover:
            raise LocalAPIUnavailable("Invalid wox.control.port. Restart Wox or use --mode ui.")
        raise InstallError("Invalid API port. Check --port or WOX_API_PORT.")
    return int(value)


def validate_wox_package(package_path: Path) -> dict:
    if not package_path.exists():
        raise InstallError(f"Plugin package not found: {package_path}")
    if package_path.is_dir():
        raise InstallError(f"Expected a .wox file, got directory: {package_path}")
    if package_path.suffix.lower() != ".wox":
        raise InstallError(f"Plugin package must have a .wox extension: {package_path}")

    try:
        with zipfile.ZipFile(package_path, "r") as zf:
            try:
                raw = zf.read("plugin.json")
            except KeyError as exc:
                raise InstallError(f"plugin.json not found at archive root of {package_path}") from exc
    except zipfile.BadZipFile as exc:
        raise InstallError(f"Invalid .wox archive {package_path}: {exc}") from exc

    try:
        manifest = json.loads(raw.decode("utf-8"))
    except (UnicodeDecodeError, json.JSONDecodeError) as exc:
        raise InstallError(f"Invalid plugin.json in {package_path}: {exc}") from exc

    if not isinstance(manifest, dict) or not str(manifest.get("Id", "")).strip():
        raise InstallError(f"plugin.json in {package_path} is missing a non-empty 'Id'")
    return manifest


def package_plugin_dir(source_dir: Path, output_path: Path) -> tuple[Path, dict, list[str]]:
    if not source_dir.exists() or not source_dir.is_dir():
        raise InstallError(f"Plugin build directory not found: {source_dir}")

    manifest_path = source_dir / "plugin.json"
    if not manifest_path.is_file():
        raise InstallError(f"Missing plugin.json in build directory: {source_dir}")

    try:
        manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
    except (OSError, UnicodeDecodeError, json.JSONDecodeError) as exc:
        raise InstallError(f"Failed to parse {manifest_path}: {exc}") from exc

    if not isinstance(manifest, dict) or not str(manifest.get("Id", "")).strip():
        raise InstallError(f"{manifest_path} is missing a non-empty 'Id'")

    entry = str(manifest.get("Entry", "") or "").strip()
    if entry:
        entry_path = source_dir / Path(entry)
        if not entry_path.is_file():
            raise InstallError(f"Declared Entry '{entry}' not found in {source_dir}")

    output_path = output_path.resolve()
    if output_path.suffix.lower() != ".wox":
        raise InstallError(f"Output package must end with .wox: {output_path}")
    output_path.parent.mkdir(parents=True, exist_ok=True)

    entries: list[str] = []
    with zipfile.ZipFile(output_path, "w", compression=zipfile.ZIP_DEFLATED) as zf:
        for root, dirs, files in os.walk(source_dir):
            dirs[:] = sorted(d for d in dirs if d not in SKIP_DIR_NAMES)
            for filename in sorted(files):
                if filename in SKIP_FILE_NAMES:
                    continue
                file_path = Path(root) / filename
                if file_path.resolve() == output_path:
                    continue
                arcname = file_path.relative_to(source_dir).as_posix()
                zf.write(file_path, arcname)
                entries.append(arcname)

    return output_path, manifest, entries


def _post_json(
    url: str,
    payload: dict,
    headers: dict[str, str] | None = None,
    timeout: float = 120.0,
) -> tuple[int, dict]:
    data = json.dumps(payload).encode("utf-8")
    req_headers = {"Content-Type": "application/json"}
    if headers:
        req_headers.update(headers)
    req = urllib.request.Request(url, data=data, headers=req_headers, method="POST")
    opener = _loopback_opener()
    try:
        with opener.open(req, timeout=timeout) as resp:
            status = resp.status
            raw = resp.read().decode("utf-8", errors="replace")
    except urllib.error.HTTPError as exc:
        with exc:
            raw = exc.read().decode("utf-8", errors="replace")
        try:
            parsed = json.loads(raw)
        except json.JSONDecodeError:
            parsed = {}
        return exc.code, parsed
    except OSError as exc:
        if isinstance(getattr(exc, "reason", exc), ConnectionRefusedError):
            raise LocalAPIUnavailable(f"Connection refused. {AUTO_INSTALL_HINT} Or use --mode ui.") from exc
        raise InstallError(f"Request to {url} failed: {exc}") from exc

    try:
        parsed = json.loads(raw)
    except json.JSONDecodeError as exc:
        raise InstallError(f"Invalid JSON response from {url}: {raw!r}") from exc
    return status, parsed


def install_via_direct_api(
    port: int,
    token: str,
    package_path: Path,
    timeout: float = 120.0,
) -> dict:
    status, body = _post_json(
        f"http://127.0.0.1:{port}/api/v1/plugins/install",
        {"path": str(package_path.resolve())},
        headers={"Authorization": f"Bearer {token}"},
        timeout=timeout,
    )
    if status == 401:
        raise InstallError("401 Unauthorized. Check the developer API token and --wox-data-dir.")
    if status == 409 and body.get("error", {}).get("code") == "requiresInteraction":
        raise UseInstaller("Plugin permissions require review. Use --mode ui.")
    if status != 200 or not isinstance(body, dict) or not body.get("pluginId"):
        raise InstallError(f"Wox could not install {package_path} (HTTP {status}).")
    return body


def _data_dir_candidates(data_dir: Path) -> list[str]:
    # Go's localipc hashes filepath.Clean(dataDir) without resolving symlinks; also try realpath
    # in case the caller passed a symlinked path (such as /tmp vs /private/tmp on macOS).
    raw = os.path.normpath(os.path.abspath(str(data_dir)))
    resolved = os.path.normpath(os.path.realpath(str(data_dir)))
    return [raw] if raw == resolved else [raw, resolved]


def _unix_instance_socket_path(data_dir_clean: str, uid: int) -> tuple[Path, Path]:
    digest = hashlib.sha256(data_dir_clean.encode("utf-8")).digest()[:12].hex()
    ipc_dir = Path(f"/tmp/wox-{uid}-{digest}")
    return ipc_dir, ipc_dir / "instance"


def _windows_instance_pipe_path(data_dir_clean: str, sid: str) -> str:
    digest = hashlib.sha256(data_dir_clean.lower().encode("utf-8")).digest()[:12].hex()
    return rf"\\.\pipe\Wox-{sid}-{digest}-instance"


def _current_windows_sid() -> str:
    try:
        res = subprocess.run(
            ["whoami", "/user", "/fo", "csv", "/nh"],
            capture_output=True,
            text=True,
            timeout=5,
            check=False,
        )
    except OSError:
        return ""
    if res.returncode != 0:
        return ""
    for row in csv.reader(res.stdout.splitlines()):
        if len(row) >= 2 and row[1].strip().startswith("S-1-"):
            return row[1].strip()
    return ""


def _forward_via_unix_ipc(data_dir: Path, deeplink: str, timeout: float = 15.0) -> bool:
    if not hasattr(socket, "AF_UNIX") or not hasattr(os, "getuid"):
        return False
    uid = os.getuid()
    payload = (json.dumps([deeplink]) + "\n").encode("utf-8")
    for cleaned in _data_dir_candidates(data_dir):
        ipc_dir, sock_path = _unix_instance_socket_path(cleaned, uid)
        try:
            dir_stat = os.lstat(ipc_dir)
            if not stat.S_ISDIR(dir_stat.st_mode) or stat.S_IMODE(dir_stat.st_mode) != 0o700 or dir_stat.st_uid != uid:
                continue
            sock_stat = os.lstat(sock_path)
            if not stat.S_ISSOCK(sock_stat.st_mode) or sock_stat.st_uid != uid:
                continue
            with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as conn:
                conn.settimeout(min(2.0, timeout))
                conn.connect(str(sock_path))
                conn.settimeout(timeout)
                conn.sendall(payload)
                if conn.recv(1) == b"\x01":
                    return True
        except OSError:
            continue
    return False


def _forward_via_windows_ipc(data_dir: Path, deeplink: str) -> bool:
    sid = _current_windows_sid()
    if not sid:
        return False
    payload = (json.dumps([deeplink]) + "\n").encode("utf-8")
    for cleaned in _data_dir_candidates(data_dir):
        pipe_path = _windows_instance_pipe_path(cleaned, sid)
        try:
            with open(pipe_path, "r+b", buffering=0) as pipe:
                pipe.write(payload)
                pipe.flush()
                if pipe.read(1) == b"\x01":
                    return True
        except OSError:
            continue
    return False


def forward_via_instance_ipc(data_dir: Path, deeplink: str, timeout: float = 15.0) -> bool:
    """Deliver a deeplink directly to the running Wox instance owning data_dir."""
    if sys.platform == "win32":
        return _forward_via_windows_ipc(data_dir, deeplink)
    return _forward_via_unix_ipc(data_dir, deeplink, timeout=timeout)


def install_via_deeplink_ui(
    package_path: Path,
    data_dir: Path | None = None,
    timeout: float = 15.0,
) -> dict:
    deeplink = "wox://install?path=" + urllib.parse.quote(str(package_path.resolve()), safe="")
    # Prefer the running Wox instance's local IPC socket/pipe so dev builds and
    # custom --wox-data-dir instances receive the installer instead of a different
    # OS-registered Wox app bundle.
    if data_dir is not None and forward_via_instance_ipc(data_dir, deeplink, timeout=timeout):
        return {"deeplink": deeplink, "transport": "ipc"}
    if sys.platform == "win32":
        os.startfile(deeplink)
    else:
        opener = "open" if sys.platform == "darwin" else "xdg-open"
        if subprocess.run([opener, deeplink]).returncode:
            raise InstallError("Cannot open the Wox installer. Check that Wox is installed.")
    return {"deeplink": deeplink, "transport": "os"}


def _default_output_path(source_dir: Path, manifest: dict) -> Path:
    name = str(manifest.get("Name", "") or "").strip()
    if not name or name.startswith("i18n:"):
        name = source_dir.parent.name if source_dir.name == "dist" else source_dir.name
    return source_dir.parent / f"{_slugify(name)}.wox"


def run_cli(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(
        description="Package a staged plugin directory and/or install a .wox package into a running Wox instance."
    )
    parser.add_argument(
        "target",
        nargs="?",
        help="Path to a .wox package file, or a staged plugin directory containing plugin.json.",
    )
    parser.add_argument(
        "--dir",
        dest="source_dir",
        help="Staged plugin directory containing plugin.json (packaged into .wox before installing).",
    )
    parser.add_argument(
        "--output",
        help="Output .wox file path when packaging from --dir or a directory target.",
    )
    parser.add_argument(
        "--package-only",
        action="store_true",
        help="Only create the .wox package without installing into Wox.",
    )
    parser.add_argument("--port", type=int, help="Override WOX_API_PORT and Wox's auto-detected local API port.")
    parser.add_argument(
        "--mode",
        choices=["auto", "direct", "ui"],
        default="auto",
        help="Install mode: direct (authenticated API), ui (open Wox installer), or auto (default).",
    )
    parser.add_argument(
        "--wox-data-dir",
        help="Override Wox data directory (defaults to WOX_TEST_DATA_DIR or ~/.wox).",
    )
    parser.add_argument(
        "--timeout",
        type=float,
        default=120.0,
        help="Timeout in seconds for direct install (default: 120).",
    )
    parser.add_argument(
        "--json",
        action="store_true",
        help="Print machine-readable JSON output.",
    )

    args = parser.parse_args(argv)

    if args.source_dir and args.target:
        parser.error("Provide either positional target or --dir, not both.")
    if not args.source_dir and not args.target:
        parser.error("Provide a .wox file path or --dir <staged-build-dir>.")

    raw_input = Path(args.source_dir or args.target).expanduser()
    is_dir_input = bool(args.source_dir) or raw_input.is_dir()

    if not is_dir_input and args.package_only:
        parser.error("--package-only requires a directory input.")
    if not is_dir_input and args.output:
        parser.error("--output can only be used when packaging a directory.")

    temp_dir: tempfile.TemporaryDirectory[str] | None = None
    try:
        if is_dir_input:
            if args.output:
                package_path = Path(args.output).expanduser().resolve()
            elif args.package_only:
                manifest_probe = json.loads((raw_input / "plugin.json").read_text(encoding="utf-8"))
                package_path = _default_output_path(raw_input.resolve(), manifest_probe).resolve()
            else:
                temp_dir = tempfile.TemporaryDirectory(prefix="wox-pkg-")
                package_path = Path(temp_dir.name) / "plugin.wox"

            package_path, manifest, entries = package_plugin_dir(raw_input, package_path)
            if args.package_only:
                result = {
                    "packaged": True,
                    "packagePath": str(package_path),
                    "pluginId": manifest.get("Id", ""),
                    "version": manifest.get("Version", ""),
                    "entries": entries,
                }
                if args.json:
                    print(json.dumps(result, ensure_ascii=False))
                else:
                    print(f"Packaged {package_path} ({len(entries)} entries)")
                return 0
        else:
            package_path = raw_input.resolve()
            manifest = validate_wox_package(package_path)

        def persist_for_ui() -> Path:
            if temp_dir is not None:
                # UI deeplink returns before Wox reads the archive, so persist next to source_dir.
                persisted = _default_output_path(raw_input.resolve(), manifest).resolve()
                persisted.write_bytes(package_path.read_bytes())
                return persisted
            return package_path

        wox_data_dir = resolve_wox_data_dir(args.wox_data_dir)
        installed_mode = args.mode
        install_data: dict = {}
        auto_install_hint = ""

        if args.mode != "ui":
            try:
                port = resolve_api_port(wox_data_dir, args.port)
                token_path = wox_data_dir / "wox.control.token"
                token = token_path.read_text(encoding="utf-8").strip() if token_path.is_file() else ""
                if not token:
                    raise LocalAPIUnavailable(f"No API token found. {AUTO_INSTALL_HINT} Or use --mode ui.")
                install_data = install_via_direct_api(port, token, package_path, timeout=args.timeout)
                installed_mode = "direct"
            except UseInstaller as exc:
                if args.mode == "direct":
                    raise
                installed_mode = "ui"
                if isinstance(exc, LocalAPIUnavailable):
                    auto_install_hint = AUTO_INSTALL_HINT
        if installed_mode == "ui":
            package_path = persist_for_ui()
            install_data = install_via_deeplink_ui(package_path, wox_data_dir)

        output = {
            "installed": installed_mode == "direct",
            "mode": installed_mode,
            "packagePath": str(package_path) if temp_dir is None or installed_mode == "ui" else "",
            "data": install_data,
        }
        if auto_install_hint:
            output["autoInstallHint"] = auto_install_hint
        if args.json:
            print(json.dumps(output, ensure_ascii=False))
        elif installed_mode == "direct":
            keywords = ", ".join(install_data.get("triggerKeywords") or [])
            name = install_data.get("name") or manifest.get("Name") or manifest.get("Id")
            version = install_data.get("version") or manifest.get("Version") or ""
            print(
                f"Installed {name} v{version} ({install_data.get('pluginId', manifest.get('Id', ''))})"
                + (f" [keywords: {keywords}]" if keywords else "")
            )
        else:
            print(
                f"Opened Wox installer for {package_path}. Press Enter in Wox to complete installation."
            )
            if auto_install_hint:
                print(auto_install_hint)
        return 0
    except (InstallError, OSError, json.JSONDecodeError) as exc:
        print(f"Error: {exc}", file=sys.stderr)
        return 1
    finally:
        if temp_dir is not None:
            temp_dir.cleanup()


if __name__ == "__main__":
    sys.exit(run_cli())
