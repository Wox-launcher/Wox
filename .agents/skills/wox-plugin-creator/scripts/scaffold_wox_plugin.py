#!/usr/bin/env python3
import argparse
import getpass
import http.client
import importlib.util
import json
import re
import shutil
import subprocess
import sys
import urllib.request
import uuid
from pathlib import Path

RUNTIMES = [
    "wasm",
    "nodejs",
    "python",
    "singlefile",
    "singlefile-nodejs",
    "singlefile-python",
]
AUTO_RUNTIME_TYPES = {
    "singlefile": {"nodejs": "singlefile-nodejs", "python": "singlefile-python"},
}
TEMPLATE_REPOS = {
    "nodejs": "https://github.com/Wox-launcher/Wox.Plugin.Template.Nodejs",
    "python": "https://github.com/Wox-launcher/Wox.Plugin.Template.Python",
}
WASM_MIN_WOX_VERSION = "2.5.2"
SINGLE_FILE_MIN_WOX_VERSION = "2.4.2"
DEFAULT_MIN_WOX_VERSION = "2.0.0"
SINGLE_FILE_TEMPLATE_URL = (
    "https://raw.githubusercontent.com/Wox-launcher/Wox/master/"
    ".agents/skills/wox-plugin-creator/assets/single_file_plugin_templates"
)
LOCAL_SINGLE_FILE_TEMPLATE_DIR = (
    Path(__file__).resolve().parent.parent / "assets" / "single_file_plugin_templates"
)
LOCAL_WASM_TEMPLATE_DIR = (
    Path(__file__).resolve().parent.parent / "assets" / "wasm_plugin_template"
)
STARTER_LOGO = LOCAL_WASM_TEMPLATE_DIR / "images" / "app.svg"
ACTION_ICON_DIR = Path(__file__).resolve().parent.parent / "assets" / "iconify" / "action"


SEMVER_RE = re.compile(
    r"^\s*(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-([0-9A-Za-z.-]+))?(?:\+([0-9A-Za-z.-]+))?\s*$",
    re.ASCII,
)
SEMVER_IDENT_RE = re.compile(r"^[0-9A-Za-z-]+$", re.ASCII)


def parse_semver(
    version: str, flag_name: str = "--min-wox-version"
) -> tuple[int, int, int, tuple[str, ...]]:
    """Parse a strict ASCII SemVer 2.0.0 string matching Masterminds/semver/v3."""
    match = SEMVER_RE.match(version)
    if not match:
        raise SystemExit(
            f"Invalid {flag_name}: {version!r} (expected MAJOR.MINOR.PATCH)"
        )
    prerelease_raw = match.group(4)
    prerelease: tuple[str, ...] = ()
    if prerelease_raw is not None:
        parts = prerelease_raw.split(".")
        for part in parts:
            if not part or not SEMVER_IDENT_RE.match(part):
                raise SystemExit(f"Invalid {flag_name} prerelease: {version!r}")
            if part.isascii() and part.isdigit() and len(part) > 1 and part[0] == "0":
                raise SystemExit(
                    f"Invalid {flag_name} prerelease leading zero: {version!r}"
                )
        prerelease = tuple(parts)
    build_raw = match.group(5)
    if build_raw is not None:
        for part in build_raw.split("."):
            if not part or not SEMVER_IDENT_RE.match(part):
                raise SystemExit(f"Invalid {flag_name} build metadata: {version!r}")
    return int(match.group(1)), int(match.group(2)), int(match.group(3)), prerelease


def validate_semver(value: str, flag_name: str) -> str:
    """Validate an explicit SemVer flag value and return it trimmed."""
    parse_semver(value, flag_name=flag_name)
    return value.strip()


def json_string_body(value: str) -> str:
    """Return a JSON-escaped string without surrounding quotes."""
    return json.dumps(value, ensure_ascii=False)[1:-1]


def compare_semver(left: str, right: str) -> int:
    """Compare two SemVer 2.0.0 strings, matching Core's Masterminds/semver/v3 order."""
    lmaj, lmin, lpat, lpre = parse_semver(left)
    rmaj, rmin, rpat, rpre = parse_semver(right)
    if (lmaj, lmin, lpat) != (rmaj, rmin, rpat):
        return -1 if (lmaj, lmin, lpat) < (rmaj, rmin, rpat) else 1
    if not lpre and not rpre:
        return 0
    if not lpre:
        return 1
    if not rpre:
        return -1
    for l_id, r_id in zip(lpre, rpre):
        if l_id == r_id:
            continue
        l_num = l_id.isdigit()
        r_num = r_id.isdigit()
        if l_num and r_num:
            return -1 if int(l_id) < int(r_id) else 1
        if l_num != r_num:
            return -1 if l_num else 1
        return -1 if l_id < r_id else 1
    if len(lpre) == len(rpre):
        return 0
    return -1 if len(lpre) < len(rpre) else 1


def resolve_min_wox_version(plugin_type: str, requested: str) -> str:
    """Resolve and validate MinWoxVersion against the runtime's required floor."""
    if plugin_type == "wasm":
        floor = WASM_MIN_WOX_VERSION
    elif plugin_type.startswith("singlefile-"):
        floor = SINGLE_FILE_MIN_WOX_VERSION
    else:
        floor = DEFAULT_MIN_WOX_VERSION

    if not requested.strip():
        return floor

    if compare_semver(requested, floor) < 0:
        raise SystemExit(
            f"--min-wox-version {requested} is below the required floor {floor} for {plugin_type} plugins"
        )
    return requested.strip()


def fetch_single_file_template(ext: str) -> str:
    """Read the latest single-file template from GitHub, falling back to the local asset copy."""
    url = f"{SINGLE_FILE_TEMPLATE_URL}/template.{ext}"
    try:
        with urllib.request.urlopen(url, timeout=30) as response:
            return response.read().decode("utf-8")
    except (OSError, http.client.HTTPException, UnicodeDecodeError) as exc:
        local_template = LOCAL_SINGLE_FILE_TEMPLATE_DIR / f"template.{ext}"
        if local_template.is_file():
            print(
                f"Warning: could not fetch {url} ({exc}); using local fallback {local_template}",
                file=sys.stderr,
            )
            return local_template.read_text(encoding="utf-8")
        raise SystemExit(
            f"Could not download the plugin template from {url}: {exc}"
        ) from exc


def prepare_clone_target(path: Path, force: bool) -> None:
    if path.exists():
        if force:
            shutil.rmtree(path)
        elif any(path.iterdir()):
            raise SystemExit(
                f"Output directory not empty: {path}. Use --force to overwrite."
            )
        else:
            path.rmdir()


def run(cmd: list[str]) -> None:
    subprocess.run(cmd, check=True)


def apply_placeholders(path: Path, values: dict[str, str]) -> None:
    try:
        content = path.read_text(encoding="utf-8")
    except UnicodeDecodeError:
        return
    updated = render_template(content, values)
    if updated != content:
        path.write_text(updated, encoding="utf-8")


def apply_placeholders_in_tree(root: Path, values: dict[str, str]) -> None:
    for path in root.rglob("*"):
        if ".git" in path.parts:
            continue
        if path.is_file():
            apply_placeholders(path, values)


PLACEHOLDER_RE = re.compile(r"\{\{\.?([A-Za-z0-9_]+)\}\}")


def render_template(content: str, values: dict[str, str]) -> str:
    """Replace placeholders in a single pass so substituted values are never re-expanded."""
    return PLACEHOLDER_RE.sub(
        lambda match: values[match.group(1)] if match.group(1) in values else match.group(0),
        content,
    )


def sanitize_plugin_name(name: str) -> str:
    cleaned = "".join(ch for ch in name if ch.isalnum())
    return cleaned or "Plugin"


def sanitize_crate_slug(name: str) -> str:
    slug = re.sub(r"[^a-z0-9]+", "-", name.lower()).strip("-")
    return slug or "example"


def default_single_file_entry(name: str, ext: str) -> str:
    safe_name = sanitize_plugin_name(name)
    return f"Wox.Plugin.{safe_name}.{ext}"


def user_single_file_plugins_dir() -> Path:
    return Path.home() / ".wox" / "wox-user" / "plugins" / "single-file"


def choose_local_runtime() -> str:
    script = Path(__file__).with_name("detect_local_runtime.py")
    spec = importlib.util.spec_from_file_location("detect_local_runtime", script)
    if spec is None or spec.loader is None:
        raise SystemExit(f"Unable to load runtime detector: {script}")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module.choose_runtime()


def resolve_auto_runtime_type(plugin_type: str) -> str:
    mapping = AUTO_RUNTIME_TYPES.get(plugin_type)
    if mapping is None:
        return plugin_type
    runtime = choose_local_runtime()
    resolved = mapping.get(runtime)
    if resolved is None:
        raise SystemExit(
            "No usable Node.js 20+ or Python 3.10+ found. "
            "Install one of them, or pass an explicit --type."
        )
    return resolved


def resolve_single_file_output(
    output_dir: Path, entry: str, ext: str, force: bool
) -> tuple[Path, str]:
    """Write one plugin file. The live user directory is already populated."""
    if output_dir.suffix.lower() == f".{ext}":
        if output_dir.exists() and output_dir.is_dir():
            raise SystemExit(f"Output path is a directory: {output_dir}")
        if output_dir.exists() and not force:
            raise SystemExit(
                f"Output file already exists: {output_dir}. Use --force to overwrite."
            )
        output_dir.parent.mkdir(parents=True, exist_ok=True)
        return output_dir, output_dir.name

    output_dir.mkdir(parents=True, exist_ok=True)
    output_path = output_dir / entry
    if output_path.exists() and not force:
        raise SystemExit(
            f"Output file already exists: {output_path}. Use --force to overwrite."
        )
    return output_path, output_path.name


def scaffold_wasm_plugin(
    output_dir: Path,
    values: dict[str, str],
    version: str,
    trigger_keywords: list[str],
    force: bool,
) -> None:
    """Copy and render the Rust WASM starter template into output_dir."""
    if not LOCAL_WASM_TEMPLATE_DIR.is_dir():
        raise SystemExit(f"WASM template directory not found: {LOCAL_WASM_TEMPLATE_DIR}")
    copy_icon = (ACTION_ICON_DIR / "copy.svg").read_text(encoding="utf-8").strip()
    prepare_clone_target(output_dir, force)
    render_values = {
        **values,
        "CopyIconSVG": copy_icon,
        "CrateName": f"wox-plugin-{sanitize_crate_slug(values['Name'])}",
        "Version": version,
    }
    for src in LOCAL_WASM_TEMPLATE_DIR.rglob("*"):
        if src.is_dir():
            continue
        rel = src.relative_to(LOCAL_WASM_TEMPLATE_DIR)
        dest = output_dir / rel
        dest.parent.mkdir(parents=True, exist_ok=True)
        if rel.as_posix() == "plugin.json":
            # Serialize manifest fields structurally so quotes, newlines, and Windows paths stay valid JSON.
            manifest = json.loads(src.read_text(encoding="utf-8"))
            manifest["Id"] = values["PluginID"]
            manifest["Name"] = values["Name"]
            manifest["Description"] = values["Description"]
            manifest["Author"] = values["Author"]
            manifest["Version"] = version
            manifest["MinWoxVersion"] = values["MinWoxVersion"]
            manifest["TriggerKeywords"] = trigger_keywords
            dest.write_text(
                json.dumps(manifest, indent=2, ensure_ascii=False) + "\n",
                encoding="utf-8",
            )
            continue
        dest.write_text(
            render_template(src.read_text(encoding="utf-8"), render_values),
            encoding="utf-8",
        )


def main() -> None:
    parser = argparse.ArgumentParser(description="Scaffold Wox plugins")
    parser.add_argument("--type", required=True, choices=RUNTIMES)
    parser.add_argument(
        "--output-dir",
        default="",
        help=(
            "Plugin output path. Required except for single-file SDK plugins, "
            "which default to ~/.wox/wox-user/plugins/single-file/"
        ),
    )
    parser.add_argument("--plugin-id", default="")
    parser.add_argument("--name", default="")
    parser.add_argument("--description", default="")
    parser.add_argument("--trigger-keywords", default="")
    parser.add_argument("--author", default="")
    parser.add_argument("--version", default="")
    parser.add_argument("--min-wox-version", default="")
    parser.add_argument("--entry", default="")
    parser.add_argument("--force", action="store_true")

    args = parser.parse_args()
    args.type = resolve_auto_runtime_type(args.type)
    if args.type.startswith("singlefile-"):
        if args.output_dir:
            output_dir = Path(args.output_dir).expanduser().resolve()
        else:
            output_dir = user_single_file_plugins_dir()
    else:
        if not args.output_dir:
            raise SystemExit("--output-dir is required")
        output_dir = Path(args.output_dir).expanduser().resolve()

    if not args.name:
        raise SystemExit("--name is required")

    trigger_keywords = [
        kw.strip() for kw in args.trigger_keywords.split(",") if kw.strip()
    ]
    trigger_keywords_json = json.dumps(trigger_keywords)

    if not trigger_keywords:
        raise SystemExit("--trigger-keywords is required")

    plugin_id = args.plugin_id or str(uuid.uuid4())
    description = args.description or args.name
    author = args.author or getpass.getuser()
    if args.version.strip():
        version = validate_semver(args.version, "--version")
    else:
        version = "0.1.0" if args.type == "wasm" else "1.0.0"
    min_wox_version = resolve_min_wox_version(args.type, args.min_wox_version)

    runtime = ""
    if args.type == "wasm":
        runtime = "WASM"
    elif args.type == "singlefile-python":
        runtime = "PYTHON"
    elif args.type == "singlefile-nodejs":
        runtime = "NODEJS"

    values = {
        "PluginID": plugin_id,
        "Name": args.name,
        "Description": description,
        "Author": author,
        "Version": version,
        "TriggerKeywordsJSON": trigger_keywords_json,
        "Runtime": runtime,
        "MinWoxVersion": min_wox_version,
    }

    if args.type == "wasm":
        scaffold_wasm_plugin(output_dir, values, version, trigger_keywords, args.force)
        print(f"Scaffolded wasm plugin into {output_dir}")
        return

    if args.type in TEMPLATE_REPOS:
        prepare_clone_target(output_dir, args.force)
        run(
            ["git", "clone", "--depth", "1", TEMPLATE_REPOS[args.type], str(output_dir)]
        )
        # Both official packages already reference and ship images/app.svg.
        (output_dir / "images").mkdir(exist_ok=True)
        shutil.copyfile(STARTER_LOGO, output_dir / "images" / "app.svg")
        apply_placeholders_in_tree(output_dir, values)
        print(f"Cloned {args.type} template into {output_dir}")
        return

    if args.type.startswith("singlefile-"):
        ext = "js" if args.type == "singlefile-nodejs" else "py"
        entry = args.entry or default_single_file_entry(args.name, ext)
        output_path, entry_name = resolve_single_file_output(output_dir, entry, ext, args.force)
        template = fetch_single_file_template(ext)
        # Remote templates may predate the bundled logo. Only replace the metadata field.
        logo = "".join(
            line.strip() for line in STARTER_LOGO.read_text(encoding="utf-8").splitlines()
        )
        template = re.sub(
            r'^((?://|#)\s+"Icon":\s*)".*"(,?)$',
            lambda match: match[1] + json.dumps("svg:" + logo) + match[2],
            template,
            count=1,
            flags=re.MULTILINE,
        )
        escaped_values = {
            key: (value if key == "TriggerKeywordsJSON" else json_string_body(value))
            for key, value in values.items()
        }
        escaped_values["ENTRY"] = json_string_body(entry_name)
        rendered = render_template(template, escaped_values)
        if args.version.strip() and '"Version": "1.0.0"' in rendered:
            # Handle older remote templates that still hardcode "Version": "1.0.0".
            rendered = rendered.replace(
                '"Version": "1.0.0"',
                f'"Version": "{json_string_body(version)}"',
                1,
            )
        output_path.write_text(rendered, encoding="utf-8")
        print(f"Scaffolded {args.type} plugin at {output_path}")
        return

    raise SystemExit(f"Unsupported plugin type: {args.type}")


if __name__ == "__main__":
    main()
