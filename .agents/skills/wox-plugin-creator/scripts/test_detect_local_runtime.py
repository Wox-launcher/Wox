import subprocess
import tempfile
import unittest
from pathlib import Path
from unittest import mock

import detect_local_runtime as detector


class DetectLocalRuntimeTest(unittest.TestCase):
    def test_choose_from_flags(self) -> None:
        self.assertEqual(detector.choose_from_flags(True, True), "nodejs")
        self.assertEqual(detector.choose_from_flags(True, False), "nodejs")
        self.assertEqual(detector.choose_from_flags(False, True), "python")
        self.assertEqual(detector.choose_from_flags(False, False), "none")

    def test_detect_environment_prefers_active_wasm(self) -> None:
        rust_info = {
            "wasm": True,
            "wasm_in_alternate_toolchain": False,
            "wasm_toolchain_bin": "/opt/cargo/bin",
            "active_rustc": "/opt/cargo/bin/rustc",
            "rust": True,
        }
        with (
            mock.patch.object(detector, "detect_rust_toolchains", return_value=rust_info),
            mock.patch.object(detector, "has_nodejs", return_value=True),
            mock.patch.object(detector, "has_python", return_value=True),
        ):
            env = detector.detect_environment()
        self.assertEqual(env["preferred_available_runtime"], "wasm")
        self.assertEqual(env["script_runtime"], "nodejs")
        self.assertTrue(env["wasm"])

    def test_detect_environment_prefers_alternate_wasm_when_available(self) -> None:
        rust_info = {
            "wasm": False,
            "wasm_in_alternate_toolchain": True,
            "wasm_toolchain_bin": "/Users/test/.cargo/bin",
            "active_rustc": "/opt/homebrew/bin/rustc",
            "rust": True,
        }
        with (
            mock.patch.object(detector, "detect_rust_toolchains", return_value=rust_info),
            mock.patch.object(detector, "has_nodejs", return_value=False),
            mock.patch.object(detector, "has_python", return_value=True),
        ):
            env = detector.detect_environment()
        self.assertFalse(env["wasm"])
        self.assertTrue(env["wasm_in_alternate_toolchain"])
        self.assertEqual(env["wasm_toolchain_bin"], "/Users/test/.cargo/bin")
        self.assertEqual(env["preferred_available_runtime"], "wasm")
        self.assertEqual(env["script_runtime"], "python")

    def test_detect_environment_falls_back_when_no_wasm(self) -> None:
        rust_info = {
            "wasm": False,
            "wasm_in_alternate_toolchain": False,
            "wasm_toolchain_bin": None,
            "active_rustc": "/opt/homebrew/bin/rustc",
            "rust": True,
        }
        with (
            mock.patch.object(detector, "detect_rust_toolchains", return_value=rust_info),
            mock.patch.object(detector, "has_nodejs", return_value=False),
            mock.patch.object(detector, "has_python", return_value=True),
        ):
            env = detector.detect_environment()
        self.assertEqual(env["preferred_available_runtime"], "python")
        self.assertEqual(env["script_runtime"], "python")

    def test_rustc_supports_wasm_requires_core_rlib(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            libdir = Path(tmp)
            completed = subprocess.CompletedProcess(
                args=["rustc", "--print", "target-libdir", "--target", detector.WASM_TARGET],
                returncode=0,
                stdout=str(libdir) + "\n",
                stderr="",
            )
            with mock.patch.object(detector.subprocess, "run", return_value=completed):
                self.assertFalse(detector.rustc_supports_wasm("/fake/rustc"))
                (libdir / "libcore-1234.rlib").write_bytes(b"")
                self.assertTrue(detector.rustc_supports_wasm("/fake/rustc"))

    def test_detect_rust_toolchains_reports_alternate_cargo_bin(self) -> None:
        exe_suffix = ".exe" if detector.sys.platform == "win32" else ""
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            brew_bin = root / "brew"
            cargo_bin = root / "cargo"
            brew_bin.mkdir()
            cargo_bin.mkdir()
            for d in (brew_bin, cargo_bin):
                (d / f"cargo{exe_suffix}").write_text("", encoding="utf-8")
                (d / f"rustc{exe_suffix}").write_text("", encoding="utf-8")

            def fake_which(name: str) -> str | None:
                if name in ("cargo", "rustc"):
                    return str(brew_bin / f"{name}{exe_suffix}")
                return None

            def fake_wasm(rustc_path: str) -> bool:
                return Path(rustc_path).resolve() == (cargo_bin / f"rustc{exe_suffix}").resolve()

            with (
                mock.patch.object(detector.shutil, "which", side_effect=fake_which),
                mock.patch.object(detector, "alternate_cargo_bin_dirs", return_value=[cargo_bin]),
                mock.patch.object(detector, "rustc_supports_wasm", side_effect=fake_wasm),
            ):
                info = detector.detect_rust_toolchains()

        self.assertFalse(info["wasm"])
        self.assertTrue(info["wasm_in_alternate_toolchain"])
        self.assertEqual(info["wasm_toolchain_bin"], str(cargo_bin))
        self.assertTrue(info["rust"])

    def test_detect_rust_toolchains_windows_exe_suffix(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            active_bin = root / "active"
            cargo_bin = root / "cargo"
            active_bin.mkdir()
            cargo_bin.mkdir()
            for d in (active_bin, cargo_bin):
                (d / "cargo.exe").write_text("", encoding="utf-8")
                (d / "rustc.exe").write_text("", encoding="utf-8")

            def fake_which(name: str) -> str | None:
                if name in ("cargo", "rustc"):
                    return str(active_bin / f"{name}.exe")
                return None

            def fake_wasm(rustc_path: str) -> bool:
                return Path(rustc_path).resolve() == (cargo_bin / "rustc.exe").resolve()

            with (
                mock.patch.object(detector.sys, "platform", "win32"),
                mock.patch.object(detector.shutil, "which", side_effect=fake_which),
                mock.patch.object(detector, "alternate_cargo_bin_dirs", return_value=[cargo_bin]),
                mock.patch.object(detector, "rustc_supports_wasm", side_effect=fake_wasm),
            ):
                info = detector.detect_rust_toolchains()

        self.assertFalse(info["wasm"])
        self.assertTrue(info["wasm_in_alternate_toolchain"])
        self.assertEqual(info["wasm_toolchain_bin"], str(cargo_bin))
        self.assertTrue(info["rust"])


if __name__ == "__main__":
    unittest.main()
