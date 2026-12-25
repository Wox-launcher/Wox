import json
import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock

import scaffold_wox_plugin as scaffold


class ScaffoldWoxPluginTest(unittest.TestCase):
    def test_scaffold_wasm_plugin_creates_expected_files(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            out = Path(tmp) / "MyWasmPlugin"
            argv = [
                "scaffold_wox_plugin.py",
                "--type",
                "wasm",
                "--output-dir",
                str(out),
                "--name",
                "My Wasm Plugin",
                "--trigger-keywords",
                "mw, wasm",
            ]
            with mock.patch.object(sys, "argv", argv):
                scaffold.main()

            manifest = json.loads((out / "plugin.json").read_text(encoding="utf-8"))
            self.assertEqual(manifest["Runtime"], "WASM")
            self.assertEqual(manifest["Entry"], "plugin.wasm")
            self.assertEqual(manifest["MinWoxVersion"], scaffold.WASM_MIN_WOX_VERSION)
            self.assertEqual(manifest["TriggerKeywords"], ["mw", "wasm"])
            self.assertEqual(manifest["SupportedOS"], ["Windows", "Darwin", "Linux"])

            cargo_toml = (out / "Cargo.toml").read_text(encoding="utf-8")
            self.assertIn('wox-plugin = "0.1.12"', cargo_toml)
            self.assertIn('name = "wox-plugin-my-wasm-plugin"', cargo_toml)

            lib_rs = (out / "src" / "lib.rs").read_text(encoding="utf-8")
            self.assertIn("export_wox_plugin!(MyPlugin);", lib_rs)
            self.assertIn("fn build_result(", lib_rs)
            self.assertIn("WoxImage::svg(COPY_ICON_SVG)", lib_rs)
            copy_svg = (scaffold.ACTION_ICON_DIR / "copy.svg").read_text(encoding="utf-8").strip()
            self.assertIn(f'const COPY_ICON_SVG: &str = r#"{copy_svg}"#;', lib_rs)
            self.assertIn("ResultPayloadType::Url", lib_rs)
            self.assertIn('"wox-docs"', lib_rs)
            self.assertIn("No matching items", lib_rs)

            with self.assertRaises(SystemExit):
                with mock.patch.object(sys, "argv", argv):
                    scaffold.main()

    def test_scaffold_wasm_plugin_escapes_special_json_characters(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            out = Path(tmp) / "SpecialApp"
            name = 'My "App"'
            description = "Line1\nC:\\path\\to\\file"
            author = 'O\'Brien "Dev"'
            argv = [
                "scaffold_wox_plugin.py",
                "--type",
                "wasm",
                "--output-dir",
                str(out),
                "--name",
                name,
                "--description",
                description,
                "--author",
                author,
                "--trigger-keywords",
                "app",
            ]
            with mock.patch.object(sys, "argv", argv):
                scaffold.main()

            manifest = json.loads((out / "plugin.json").read_text(encoding="utf-8"))
            self.assertEqual(manifest["Name"], name)
            self.assertEqual(manifest["Description"], description)
            self.assertEqual(manifest["Author"], author)
            self.assertEqual(manifest["TriggerKeywords"], ["app"])

    def test_resolve_min_wox_version_enforces_floors(self) -> None:
        self.assertEqual(scaffold.resolve_min_wox_version("wasm", ""), "2.5.2")
        self.assertEqual(scaffold.resolve_min_wox_version("wasm", "2.5.2"), "2.5.2")
        self.assertEqual(scaffold.resolve_min_wox_version("wasm", "2.5.2+build.1"), "2.5.2+build.1")
        self.assertEqual(scaffold.resolve_min_wox_version("wasm", "2.5.3-rc.1"), "2.5.3-rc.1")
        self.assertEqual(scaffold.resolve_min_wox_version("wasm", "2.5.3"), "2.5.3")
        for bad in ("2.4.5", "2.5.1", "2.5.2-rc.1", "2.5.2-beta.1"):
            with self.assertRaises(SystemExit, msg=f"expected {bad} to be rejected"):
                scaffold.resolve_min_wox_version("wasm", bad)

        self.assertEqual(scaffold.resolve_min_wox_version("singlefile-nodejs", ""), "2.4.2")
        self.assertEqual(scaffold.resolve_min_wox_version("singlefile-nodejs", "2.4.5"), "2.4.5")
        for bad in ("2.0.0", "2.4.2-rc.1"):
            with self.assertRaises(SystemExit, msg=f"expected {bad} to be rejected"):
                scaffold.resolve_min_wox_version("singlefile-nodejs", bad)

        for invalid in (
            "not-a-version",
            "2.5.2-",
            "2.5.3-rc.01",
            "2.5.2+build..x",
            "２.５.２",
            "01.0.0",
        ):
            with self.assertRaises(SystemExit, msg=f"expected {invalid} to fail parsing"):
                scaffold.resolve_min_wox_version("wasm", invalid)

        with tempfile.TemporaryDirectory() as tmp:
            bad_ver_argv = [
                "scaffold_wox_plugin.py",
                "--type",
                "wasm",
                "--output-dir",
                str(Path(tmp) / "BadVer"),
                "--name",
                "BadVer",
                "--trigger-keywords",
                "bv",
                "--version",
                "2.5.3-rc.01",
            ]
            with self.assertRaises(SystemExit):
                with mock.patch.object(sys, "argv", bad_ver_argv):
                    scaffold.main()

    def test_single_file_templates_escape_special_json_characters(self) -> None:
        name = 'My "App"'
        description = "Line1\nC:\\path\\to\\file"
        author = 'O\'Brien "Dev"'
        for plugin_type, prefix, ext in (
            ("singlefile-nodejs", "//", "js"),
            ("singlefile-python", "#", "py"),
        ):
            with self.subTest(plugin_type=plugin_type):
                with tempfile.TemporaryDirectory() as tmp:
                    out = Path(tmp) / f"Wox.Plugin.Special.{ext}"
                    argv = [
                        "scaffold_wox_plugin.py",
                        "--type",
                        plugin_type,
                        "--output-dir",
                        str(out),
                        "--name",
                        name,
                        "--description",
                        description,
                        "--author",
                        author,
                        "--trigger-keywords",
                        "sp",
                    ]
                    with (
                        mock.patch.object(
                            scaffold.urllib.request,
                            "urlopen",
                            side_effect=OSError("offline"),
                        ),
                        mock.patch.object(sys, "argv", argv),
                    ):
                        scaffold.main()

                    source = out.read_text(encoding="utf-8")
                    header_lines = []
                    for line in source.splitlines():
                        stripped = line.strip()
                        if not stripped:
                            continue
                        if stripped.startswith(prefix):
                            header_lines.append(stripped[len(prefix) :])
                        else:
                            break
                    manifest = json.loads("\n".join(header_lines))
                    self.assertEqual(manifest["Name"], name)
                    self.assertEqual(manifest["Description"], description)
                    self.assertEqual(manifest["Author"], author)
                    self.assertEqual(manifest["TriggerKeywords"], ["sp"])
                    if ext == "py":
                        compile(source, str(out), "exec")
                    else:
                        self.assertIn("require(\"@wox-launcher/wox-plugin\")", source)
                        self.assertNotIn("Do not import @wox-launcher/wox-plugin", source)

    def test_version_flag_and_single_pass_rendering(self) -> None:
        tricky_name = "Test {{.TriggerKeywordsJSON}}"
        with tempfile.TemporaryDirectory() as tmp:
            wasm_dir = Path(tmp) / "WasmVer"
            with mock.patch.object(
                sys,
                "argv",
                [
                    "scaffold_wox_plugin.py",
                    "--type",
                    "wasm",
                    "--output-dir",
                    str(wasm_dir),
                    "--name",
                    tricky_name,
                    "--trigger-keywords",
                    "wv",
                ],
            ):
                scaffold.main()
            wasm_manifest = json.loads((wasm_dir / "plugin.json").read_text(encoding="utf-8"))
            self.assertEqual(wasm_manifest["Version"], "0.1.0")
            self.assertEqual(wasm_manifest["Name"], tricky_name)

            wasm_dir_custom = Path(tmp) / "WasmCustomVer"
            with mock.patch.object(
                sys,
                "argv",
                [
                    "scaffold_wox_plugin.py",
                    "--type",
                    "wasm",
                    "--output-dir",
                    str(wasm_dir_custom),
                    "--name",
                    "Custom",
                    "--trigger-keywords",
                    "wc",
                    "--version",
                    "1.2.3",
                ],
            ):
                scaffold.main()
            wasm_custom_manifest = json.loads(
                (wasm_dir_custom / "plugin.json").read_text(encoding="utf-8")
            )
            self.assertEqual(wasm_custom_manifest["Version"], "1.2.3")

            for plugin_type, prefix, ext in (
                ("singlefile-nodejs", "//", "js"),
                ("singlefile-python", "#", "py"),
            ):
                with self.subTest(plugin_type=plugin_type):
                    out = Path(tmp) / f"Wox.Plugin.Ver.{ext}"
                    with (
                        mock.patch.object(
                            scaffold.urllib.request,
                            "urlopen",
                            side_effect=OSError("offline"),
                        ),
                        mock.patch.object(
                            sys,
                            "argv",
                            [
                                "scaffold_wox_plugin.py",
                                "--type",
                                plugin_type,
                                "--output-dir",
                                str(out),
                                "--name",
                                tricky_name,
                                "--trigger-keywords",
                                "tv",
                                "--version",
                                "1.2.3",
                            ],
                        ),
                    ):
                        scaffold.main()
                    source = out.read_text(encoding="utf-8")
                    header_lines = []
                    for line in source.splitlines():
                        stripped = line.strip()
                        if not stripped:
                            continue
                        if stripped.startswith(prefix):
                            header_lines.append(stripped[len(prefix) :])
                        else:
                            break
                    manifest = json.loads("\n".join(header_lines))
                    self.assertEqual(manifest["Version"], "1.2.3")
                    self.assertEqual(manifest["Name"], tricky_name)
                    if ext == "py":
                        compile(source, str(out), "exec")

    def test_fetch_single_file_template_falls_back_to_local_copy(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            fallback_dir = Path(tmp)
            expected = "// local fallback template\n"
            (fallback_dir / "template.js").write_text(expected, encoding="utf-8")
            with (
                mock.patch.object(scaffold, "LOCAL_SINGLE_FILE_TEMPLATE_DIR", fallback_dir),
                mock.patch.object(scaffold.urllib.request, "urlopen", side_effect=OSError("offline")),
            ):
                got = scaffold.fetch_single_file_template("js")
        self.assertEqual(got, expected)


if __name__ == "__main__":
    unittest.main()
