"""Build both Git revisions outside the checkout and clone one local Wox profile."""

from pathlib import Path
import sqlite3
import subprocess

import timeline_hooks

CORE = Path(__file__).resolve().parents[2]
TAGS = "sqlite_fts5,wox_automation,wox_ghostty"


def output(*args):
    return subprocess.check_output(args, cwd=CORE, text=True).strip()


def revision(ref):
    return output("git", "rev-parse", "--verify", "--end-of-options", ref + "^{commit}")


def clone(source, dest):
    """Use APFS clones so large plugin and image caches need little extra space."""
    subprocess.run(["cp", "-cR", source, dest], check=True)


def replace(root, file, before, after):
    """Fail closed on code drift, especially around the sync endpoint."""
    path = root / file
    text = path.read_text()
    if text.count(before) != 1:
        raise ValueError(f"Check the measurement hook in {file} for this revision")
    path.write_text(text.replace(before, after))


def instrument(root):
    """Insert the same counters in both disposable trees without changing the checkout."""
    replace(root, "main.go", '_ "wox/plugin/system/smoke_automation"', "")
    replace(
        root,
        "cloud_sync_bootstrap.go",
        "baseURL := resolveCloudSyncBaseURL(ctx)",
        'baseURL := "http://127.0.0.1:1"',
    )
    counters = root / "internal/baseline"
    counters.mkdir()
    (counters / "stats.go").write_text("""package baseline

import "sync/atomic"

var Init, Widgets, Unified, HTTP atomic.Uint64
""")
    for file in ("plugin/plugin_loader.go", "plugin/widgets.go", "ui/automation/server_enabled.go"):
        replace(root, file, "import (", 'import (\n "wox/internal/baseline"')
    init = 'logger.Info(ctx, fmt.Sprintf("start init plugin: %s", queryDiagnosticPluginLabel(instance)))'
    replace(
        root,
        "plugin/plugin_loader.go",
        init,
        init
        + """
    if strings.EqualFold(instance.Metadata.Runtime, string(PLUGIN_RUNTIME_WASM)) { baseline.Init.Add(1) }""",
    )
    call = "result, err = p.GetWidgetSnapshots(ctx, option)"
    replace(root, "plugin/widgets.go", call, "baseline.Widgets.Add(1)\n" + call)
    # A shared call can return many cards. Scheduled-only work is not a widget call.
    unified = "plugin/unified_refresh.go"
    if (root / unified).exists():
        replace(root, unified, "import (", 'import (\n "wox/internal/baseline"')
        call = "result, err = p.Refresh(runCtx, option)"
        replace(
            root,
            unified,
            call,
            """baseline.Unified.Add(1)
            if len(option.Widgets)+len(option.Candidates)>0 { baseline.Widgets.Add(1) }
            """
            + call,
        )
    # Count each synchronous HTTP attempt after permission checks, including batch items.
    replace(root, "plugin/api_http.go", "import (", 'import (\n "wox/internal/baseline"')
    call = "response, err := client.Do(request)"
    replace(root, "plugin/api_http.go", call, "baseline.HTTP.Add(1)\n" + call)
    replace(
        root,
        "ui/automation/server_enabled.go",
        'case "perf.runtime_stats":',
        """
    case "baseline.stats":
        var s runtime.MemStats
        runtime.ReadMemStats(&s)
        return map[string]uint64{
            "alloc": s.TotalAlloc, "gc": uint64(s.NumGC),
            "wasm": baseline.Init.Load(), "widgets": baseline.Widgets.Load(),
            "unified": baseline.Unified.Load(), "http": baseline.HTTP.Load(),
        }, nil
    case "perf.runtime_stats":""",
    )


def build(dest, sha, timeline_ms=0):
    """Export tracked sources and supply the same locally staged dependencies."""
    dest.mkdir()
    with subprocess.Popen(
        ["git", "archive", sha, "wox.core"], cwd=CORE.parent, stdout=subprocess.PIPE
    ) as archive:
        subprocess.run(["tar", "-xf", "-"], cwd=dest, stdin=archive.stdout, check=True)
    if archive.returncode:
        raise RuntimeError("Git export failed")
    root = dest / "wox.core"
    stage(root)
    compile_launcher(root, timeline_ms)


def stage(root):
    """Copy identical dependencies into a private source tree."""
    for dep in (
        "resource/hosts",
        "resource/licenses/catalog",
        "resource/ai/skills",
        "plugin/system/shell/interactive/.build",
    ):
        source = CORE / dep
        if not source.is_dir():
            raise RuntimeError(f"Missing staged dependency {dep}")
        (root / dep).mkdir(exist_ok=True, parents=True)
        subprocess.run(["cp", "-cR", str(source) + "/.", root / dep], check=True)


def compile_launcher(root, timeline_ms=0):
    """Instrument only the exported sources, then build an optimized launcher."""
    instrument(root)
    if timeline_ms:
        timeline_hooks.install(root, timeline_ms, replace)
    subprocess.run(
        ["go", "build", "-tags=" + TAGS, "-ldflags=-X wox/util.ProdEnv=true", "-o", root.parent / "wox", "."],
        cwd=root,
        check=True,
    )


def backup(source, dest):
    with sqlite3.connect(source.resolve().as_uri() + "?mode=ro", uri=True) as db:
        with sqlite3.connect(dest) as copy:
            db.backup(copy)


def snapshot(home, dest):
    """Keep databases, indices, plugin data and caches private to the experiment."""
    user = home / "wox-user"
    (dest / "user").mkdir(parents=True)
    (dest / "data/filesearch").mkdir(parents=True)
    for name in ("plugins", "plugin-data", "themes", "settings"):
        if (user / name).exists():
            clone(user / name, dest / "user" / name)
    for name in ("hosts", "cache", "filesearch/columns"):
        if (home / name).exists():
            clone(home / name, dest / "data" / name)
    backup(user / "wox.db", dest / "user/wox.db")
    backup(home / "filesearch/metadata.db", dest / "data/filesearch/metadata.db")
