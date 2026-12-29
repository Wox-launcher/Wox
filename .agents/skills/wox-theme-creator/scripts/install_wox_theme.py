#!/usr/bin/env python3
"""Package and/or install a local Wox theme into a running Wox instance via the Local HTTP API."""

from __future__ import annotations

import argparse
import json
import os
import re
import sys
import urllib.error
import urllib.request
import zipfile
from pathlib import Path

SKIP_DIR_NAMES = {".git", "__pycache__"}
SKIP_FILE_NAMES = {".DS_Store", "Thumbs.db"}
AUTO_INSTALL_HINT = (
    "Enable Settings > General > Developer > Local HTTP API in Wox and keep Wox running. "
    "The installer discovers the active port and token automatically from wox.control.port / wox.control.token."
)


class InstallError(Exception):
    """Raised when packaging, validating, or installing a theme fails."""


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def _loopback_opener() -> urllib.request.OpenerDirector:
    return urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())


def resolve_wox_data_dir(override: str | None = None) -> Path:
    if override and override.strip():
        return Path(override.strip()).expanduser()
    env_override = os.environ.get("WOX_TEST_DATA_DIR", "").strip()
    if env_override:
        return Path(env_override).expanduser()
    return Path.home() / ".wox"


def resolve_api_port(data_dir: Path, override: int | None = None) -> int:
    value = str(override) if override is not None else os.environ.get("WOX_API_PORT", "").strip()
    discover = not value
    if discover:
        try:
            value = (data_dir / "wox.control.port").read_text(encoding="ascii").strip()
        except (OSError, UnicodeDecodeError) as exc:
            raise InstallError(f"No active Wox Local HTTP API port found. {AUTO_INSTALL_HINT}") from exc
    if not re.fullmatch(r"[0-9]{1,5}", value) or not 1 <= int(value) <= 65535:
        if discover:
            raise InstallError("Invalid wox.control.port. Restart Wox and try again.")
        raise InstallError("Invalid API port. Check --port or WOX_API_PORT.")
    return int(value)


def resolve_api_token(data_dir: Path, override: str | None = None) -> str:
    value = override.strip() if override else os.environ.get("WOX_API_TOKEN", "").strip()
    if value:
        return value
    token_path = data_dir / "wox.control.token"
    try:
        token = token_path.read_text(encoding="ascii").strip()
    except (OSError, UnicodeDecodeError) as exc:
        raise InstallError(f"No Wox Local HTTP API token found. {AUTO_INSTALL_HINT}") from exc
    if not token:
        raise InstallError(f"Empty Wox Local HTTP API token. {AUTO_INSTALL_HINT}")
    return token


def pack_theme_dir(source_dir: Path, output_path: Path) -> Path:
    if not source_dir.is_dir():
        raise InstallError(f"Theme directory not found: {source_dir}")
    manifest_path = source_dir / "theme.json"
    if not manifest_path.is_file():
        raise InstallError(f"Theme directory requires theme.json: {source_dir}")
    try:
        manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
    except (OSError, UnicodeDecodeError, json.JSONDecodeError) as exc:
        raise InstallError(f"Invalid theme.json in {source_dir}: {exc}") from exc
    if not isinstance(manifest, dict) or not str(manifest.get("ThemeId", "")).strip():
        raise InstallError(f"theme.json in {source_dir} is missing a non-empty 'ThemeId'")

    output_path = output_path.resolve()
    if output_path.suffix.lower() != ".wox-theme":
        raise InstallError(f"Output package must end with .wox-theme: {output_path}")
    output_path.parent.mkdir(parents=True, exist_ok=True)

    with zipfile.ZipFile(output_path, "w", compression=zipfile.ZIP_DEFLATED) as zf:
        for entry in sorted(source_dir.rglob("*")):
            if any(part in SKIP_DIR_NAMES for part in entry.relative_to(source_dir).parts):
                continue
            if entry.is_dir() or entry.name in SKIP_FILE_NAMES:
                continue
            if entry.resolve() == output_path:
                continue
            arcname = entry.relative_to(source_dir).as_posix()
            zf.write(entry, arcname=arcname)
    return output_path


def validate_local_input(target: Path) -> Path:
    resolved = target.expanduser().resolve()
    if not resolved.exists():
        raise InstallError(f"Theme path not found: {resolved}")
    if resolved.is_dir():
        if not (resolved / "theme.json").is_file():
            raise InstallError(f"Theme directory requires theme.json: {resolved}")
        return resolved
    if resolved.suffix.lower() not in {".json", ".wox-theme"}:
        raise InstallError(f"Expected a .json file, .wox-theme archive, or directory containing theme.json: {resolved}")
    return resolved


def install_theme(path: Path, *, apply: bool, port: int, token: str) -> dict:
    payload = json.dumps({"path": str(path), "apply": apply}).encode("utf-8")
    req = urllib.request.Request(
        f"http://127.0.0.1:{port}/api/v1/themes/install",
        data=payload,
        method="POST",
        headers={
            "Authorization": f"Bearer {token}",
            "Content-Type": "application/json",
        },
    )
    opener = _loopback_opener()
    try:
        with opener.open(req, timeout=120) as resp:
            body = resp.read().decode("utf-8")
            return json.loads(body)
    except urllib.error.HTTPError as exc:
        raw = exc.read().decode("utf-8", errors="replace")
        code = ""
        message = raw.strip()
        try:
            err = json.loads(raw).get("error", {})
            if isinstance(err, dict):
                code = str(err.get("code", ""))
                message = str(err.get("message") or code or message)
        except json.JSONDecodeError:
            pass
        detail = f"{code}: {message}" if code and message and code != message else (message or f"HTTP {exc.code}")
        raise InstallError(f"Theme installation failed (HTTP {exc.code}): {detail}") from exc
    except (urllib.error.URLError, OSError) as exc:
        raise InstallError(f"Could not connect to Wox Local HTTP API at 127.0.0.1:{port}: {exc}. {AUTO_INSTALL_HINT}") from exc


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(description="Validate, install, and apply a local Wox theme via the Local HTTP API.")
    parser.add_argument("path", help="Path to a .json theme file, a .wox-theme archive, or a directory containing theme.json.")
    parser.add_argument("--pack", metavar="OUTPUT", help="When PATH is a directory, pack it into a .wox-theme archive at OUTPUT before installing.")
    parser.add_argument("--no-apply", action="store_true", help="Install the theme without switching to it immediately.")
    parser.add_argument("--port", type=int, help="Override Local HTTP API port (default: discover from wox.control.port).")
    parser.add_argument("--token", help="Override Local HTTP API bearer token (default: discover from wox.control.token).")
    parser.add_argument("--data-dir", help="Override Wox data directory (default: ~/.wox or $WOX_TEST_DATA_DIR).")
    parser.add_argument("--json", action="store_true", help="Print the JSON response.")
    return parser


def main(argv: list[str] | None = None) -> int:
    parser = build_parser()
    args = parser.parse_args(argv)
    try:
        target = validate_local_input(Path(args.path))
        if args.pack:
            if not target.is_dir():
                raise InstallError("--pack requires PATH to be a theme directory containing theme.json.")
            target = pack_theme_dir(target, Path(args.pack).expanduser())

        data_dir = resolve_wox_data_dir(args.data_dir)
        port = resolve_api_port(data_dir, args.port)
        token = resolve_api_token(data_dir, args.token)
        result = install_theme(target, apply=not args.no_apply, port=port, token=token)
    except InstallError as exc:
        if args.json:
            print(json.dumps({"ok": False, "error": str(exc)}, ensure_ascii=False))
        else:
            print(f"Error: {exc}", file=sys.stderr)
        return 1

    if args.json:
        print(json.dumps(result, ensure_ascii=False))
    else:
        status = "installed and applied" if result.get("applied") else "installed"
        print(f"Theme {result.get('name')} ({result.get('themeId')}, schema v{result.get('schemaVersion')}) {status}.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
