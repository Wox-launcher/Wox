#!/usr/bin/env python3
"""Detect usable local Wox plugin toolchains and runtimes.

By default prints `nodejs`, `python`, or `none` (when both Node.js 20+ and
Python 3.10+ are present, Node.js wins). With `--json`, reports active and
alternate Rust/WASM toolchains alongside Node.js and Python.
"""

from __future__ import annotations

import argparse
import json
import os
import re
import shutil
import subprocess
import sys
from pathlib import Path

MIN_NODE = (20, 0, 0)
MIN_PYTHON = (3, 10, 0)
WASM_TARGET = "wasm32-wasip1"


def parse_version(text: str) -> tuple[int, int, int] | None:
    match = re.search(r"(\d+)\.(\d+)\.(\d+)", text)
    if match:
        return int(match.group(1)), int(match.group(2)), int(match.group(3))
    match = re.search(r"(\d+)\.(\d+)", text)
    if match:
        return int(match.group(1)), int(match.group(2)), 0
    return None


def command_version(args: list[str]) -> tuple[int, int, int] | None:
    try:
        completed = subprocess.run(
            args,
            capture_output=True,
            text=True,
            timeout=5,
            check=False,
        )
    except (OSError, subprocess.TimeoutExpired):
        return None
    return parse_version((completed.stdout or "") + (completed.stderr or ""))


def has_nodejs() -> bool:
    if shutil.which("node") is None:
        return False
    version = command_version(["node", "--version"])
    return version is not None and version >= MIN_NODE


def python_version_commands() -> list[list[str]]:
    commands: list[list[str]] = []
    names = ("python3", "python") if sys.platform != "win32" else ("py", "python", "python3")
    for name in names:
        if shutil.which(name) is None:
            continue
        if name == "py":
            commands.append(["py", "-3", "--version"])
        else:
            commands.append([name, "--version"])
    return commands


def has_python() -> bool:
    for args in python_version_commands():
        version = command_version(args)
        if version is not None and version >= MIN_PYTHON:
            return True
    return False


def rustc_supports_wasm(rustc_path: str) -> bool:
    """Verify the given rustc binary actually has std/core rlibs for wasm32-wasip1."""
    try:
        completed = subprocess.run(
            [rustc_path, "--print", "target-libdir", "--target", WASM_TARGET],
            capture_output=True,
            text=True,
            timeout=5,
            check=False,
        )
    except (OSError, subprocess.TimeoutExpired):
        return False
    if completed.returncode != 0:
        return False
    libdir_text = completed.stdout.strip()
    if not libdir_text:
        return False
    libdir = Path(libdir_text)
    if not libdir.is_dir():
        return False
    return any(libdir.glob("libcore*.rlib"))


def alternate_cargo_bin_dirs() -> list[Path]:
    """Return standard Cargo bin directories that may host a rustup toolchain."""
    candidates: list[Path] = []
    cargo_home = os.environ.get("CARGO_HOME", "").strip()
    if cargo_home:
        candidates.append(Path(cargo_home).expanduser() / "bin")
    candidates.append(Path.home() / ".cargo" / "bin")

    seen: set[Path] = set()
    unique: list[Path] = []
    for candidate in candidates:
        resolved = candidate.resolve() if candidate.exists() else candidate
        if resolved not in seen:
            seen.add(resolved)
            unique.append(candidate)
    return unique


def _toolchain_binaries_in_dir(bin_dir: Path) -> tuple[str, str] | None:
    exe_suffix = ".exe" if sys.platform == "win32" else ""
    cargo_path = bin_dir / f"cargo{exe_suffix}"
    rustc_path = bin_dir / f"rustc{exe_suffix}"
    if cargo_path.is_file() and rustc_path.is_file():
        return str(cargo_path), str(rustc_path)
    return None


def detect_rust_toolchains() -> dict[str, object]:
    """Inspect active PATH rustc and alternate Cargo bin toolchains separately."""
    active_cargo = shutil.which("cargo")
    active_rustc = shutil.which("rustc")
    active_has_rust = bool(active_cargo and active_rustc)
    active_wasm = rustc_supports_wasm(active_rustc) if active_has_rust and active_rustc else False

    active_real = Path(active_rustc).resolve() if active_rustc else None
    alternate_rust = False
    alternate_wasm_bin: str | None = None

    for bin_dir in alternate_cargo_bin_dirs():
        binaries = _toolchain_binaries_in_dir(bin_dir)
        if binaries is None:
            continue
        _, alt_rustc = binaries
        if active_real is not None and Path(alt_rustc).resolve() == active_real:
            continue
        alternate_rust = True
        if alternate_wasm_bin is None and rustc_supports_wasm(alt_rustc):
            alternate_wasm_bin = str(bin_dir)

    wasm_toolchain_bin: str | None = None
    if active_wasm and active_rustc:
        wasm_toolchain_bin = str(Path(active_rustc).parent)
    elif alternate_wasm_bin is not None:
        wasm_toolchain_bin = alternate_wasm_bin

    return {
        "wasm": active_wasm,
        "wasm_in_alternate_toolchain": (not active_wasm) and (alternate_wasm_bin is not None),
        "wasm_toolchain_bin": wasm_toolchain_bin,
        "active_rustc": active_rustc,
        "rust": active_has_rust or alternate_rust,
    }


def has_rust() -> bool:
    return bool(detect_rust_toolchains()["rust"])


def has_rust_wasm() -> bool:
    info = detect_rust_toolchains()
    return bool(info["wasm"] or info["wasm_in_alternate_toolchain"])


def choose_from_flags(node_ok: bool, python_ok: bool) -> str:
    if node_ok:
        return "nodejs"
    if python_ok:
        return "python"
    return "none"


def choose_runtime() -> str:
    return choose_from_flags(has_nodejs(), has_python())


def detect_environment() -> dict[str, object]:
    """Inspect local Rust/WASM, Node.js, and Python readiness."""
    rust_info = detect_rust_toolchains()
    node_ok = has_nodejs()
    python_ok = has_python()
    script_runtime = choose_from_flags(node_ok, python_ok)
    wasm_usable = bool(rust_info["wasm"] or rust_info["wasm_in_alternate_toolchain"])
    preferred_available_runtime = "wasm" if wasm_usable else script_runtime
    return {
        **rust_info,
        "nodejs": node_ok,
        "python": python_ok,
        "script_runtime": script_runtime,
        "preferred_available_runtime": preferred_available_runtime,
    }


def main() -> None:
    parser = argparse.ArgumentParser(description="Detect local Wox plugin runtimes")
    parser.add_argument(
        "--json",
        action="store_true",
        help="Print structured toolchain status including active and alternate Rust/WASM support",
    )
    args = parser.parse_args()
    if args.json:
        print(json.dumps(detect_environment()))
    else:
        print(choose_runtime())


if __name__ == "__main__":
    main()
