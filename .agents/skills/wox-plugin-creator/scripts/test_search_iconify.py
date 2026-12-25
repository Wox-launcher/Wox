import contextlib
import io
import unittest
from unittest import mock

import search_iconify as icons


class BundledActionTest(unittest.TestCase):
    def test_offline_action_constants_preserve_catalog_artwork(self) -> None:
        parser = icons.build_parser()
        for output_format, declaration in {
            "raw": "<svg",
            "rust": 'pub const ACTION_COPY_ORIGINAL_SVG: &str = r#"',
            "js": "const ACTION_COPY_ORIGINAL_SVG = `",
            "ts": "export const ACTION_COPY_ORIGINAL_SVG = `",
            "py": 'ACTION_COPY_ORIGINAL_SVG = """',
        }.items():
            with self.subTest(output_format=output_format):
                args = parser.parse_args(
                    ["action", "copy-original", "popup", "--format", output_format]
                )
                out = io.StringIO()
                with (
                    mock.patch.object(icons, "http_get_text", side_effect=AssertionError),
                    contextlib.redirect_stdout(out),
                ):
                    self.assertEqual(args.func(args), 0)
                self.assertTrue(out.getvalue().startswith(declaration))
                for verb in args.verbs:
                    path = icons.ACTION_ICON_DIR / f"{verb}.svg"
                    svg = path.read_text(encoding="utf-8").strip()
                    self.assertIn(svg, out.getvalue())

    def test_missing_verb_fails_before_export(self) -> None:
        with contextlib.redirect_stderr(io.StringIO()), self.assertRaises(SystemExit):
            icons.build_parser().parse_args(["action", "copy", "no-such-verb"])
