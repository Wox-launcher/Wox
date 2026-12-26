"""Opt-in memory probes for disposable launcher builds only."""

from pathlib import Path
import shutil
import subprocess

IMPORT = 'import (\n "wox/performance/macos/timeline"'


def install(root, interval_ms, replace):
    """Never modify the checkout or the shared Go module cache."""
    if not 10 <= interval_ms <= 1000:
        raise ValueError("Timeline interval must be between 10 and 1000 ms")
    target = root / "performance/macos/timeline"
    target.mkdir(parents=True, exist_ok=True)
    shutil.copyfile(Path(__file__).parent / "timeline/record.go", target / "record.go")

    host = "plugin/host/wasm/host.go"
    abi = "plugin/host/wasm/abi.go"
    mapped = "plugin/host/wasm/memory_mapped.go"
    server = "ui/automation/server_enabled.go"
    lifecycle = "plugin/process_lifecycle.go"
    unified = "plugin/unified_refresh.go"
    for file in (
        "main.go",
        server,
        "plugin/plugin_loader.go",
        "plugin/manager.go",
        lifecycle,
        "plugin/widgets.go",
        "plugin/api_http.go",
        host,
        abi,
        mapped,
    ):
        replace(root, file, "import (", IMPORT)

    start = "supervisor.GetManager().RecordRunStart(ctx, supervisor.GetManager().IsChildArg(os.Args))"
    replace(
        root,
        "main.go",
        start,
        start
        + f"""
        if err := timeline.Start(os.Getenv("WOX_AUTOMATION_INFO_FILE")+".memory", {interval_ms * 1_000_000}); err != nil {{
            panic(err)
        }}""",
    )
    case = 'case "baseline.stats":'
    replace(
        root,
        server,
        case,
        """
    case "baseline.timeline.stop":
        return resultOrError(true, timeline.Stop())
    """
        + case,
    )
    replace(
        root,
        server,
        '"alloc": s.TotalAlloc,',
        '"at_us": uint64(timeline.Checkpoint()), "alloc": s.TotalAlloc,',
    )

    def scoped(file, anchor, owner, op):
        replace(root, file, anchor, f"defer timeline.Begin({owner}, timeline.{op}, 0).End()\n" + anchor)

    def around(file, call, owner, op):
        # Narrow the span to the call even if the caller later waits for other work.
        replace(
            root,
            file,
            call,
            f"traceCall := timeline.Begin({owner}, timeline.{op}, 0)\n{call}\ntraceCall.End()",
        )

    scoped(
        "plugin/plugin_loader.go",
        "instance.InitStartTimestamp = util.GetSystemTimestamp()",
        "instance.Metadata.Id",
        "Init",
    )
    scoped("plugin/api_http.go", "baseline.HTTP.Add(1)", "a.pluginInstance.Metadata.Id", "HTTP")
    # Separate waiting for headers from reading and materializing an in-memory response.
    body = "var responseReader io.Reader = response.Body"
    if body in (root / "plugin/api_http.go").read_text():
        replace(
            root,
            "plugin/api_http.go",
            body,
            """bodySpan := timeline.Begin(a.pluginInstance.Metadata.Id, timeline.ReadBody, uint64(max(response.ContentLength, 0)))
            defer func() { bodySpan.EndWithBytes(uint64(len(result.Body)+len(result.BodyBase64))) }()
            """
            + body,
        )
    around(
        "plugin/manager.go", "response = (*producer).Query(ctx, query)", "pluginInstance.Metadata.Id", "Query"
    )
    around("plugin/widgets.go", "result, err = p.GetWidgetSnapshots(ctx, option)", "i.Metadata.Id", "Widgets")
    if (root / unified).exists():
        replace(root, unified, "import (", IMPORT)
        scoped(unified, "baseline.Unified.Add(1)", "i.Metadata.Id", "Refresh")
        scoped(lifecycle, "return dispatcher.RunScheduled(ctx, d.Handler)", "i.Metadata.Id", "Scheduled")
    else:
        around(
            lifecycle,
            "err = dispatcher.RunScheduled(WithBackgroundSchedule(ctx), d.Handler)",
            "i.Metadata.Id",
            "Scheduled",
        )

    scoped(host, "wasmBytes, err := os.ReadFile(entryPath)", "metadata.Id", "Load")
    around(host, "compiled, err := rt.CompileModule(ctx, wasmBytes)", "metadata.Id", "Compile")
    scoped(host, "runtimedebug.FreeOSMemory()", '""', "Reclaim")
    # The individual requests have already ended when Core serializes a full batch.
    encode = "data := encodeHostAPIResponse(resp)"
    if encode not in (root / abi).read_text():
        encode = "enc := json.NewEncoder(&buf)"
    replace(
        root,
        abi,
        encode,
        """var encoded timeline.Span
        if _, ok := resp.Result.(plugin.HttpFetchBatchResult); ok {
            encoded = timeline.Begin(p.metadata.Id, timeline.EncodeBatch, 0)
        }
        """
        + encode,
    )
    replace(
        root,
        abi,
        "allocFn := p.fnAlloc",
        """if encoded.ID != 0 {
            encoded.End()
            defer timeline.Begin(p.metadata.Id, timeline.CopyBatch, uint64(len(data))).End()
        }
        allocFn := p.fnAlloc""",
    )
    # A guest can be replaced inside one host after a trap. Follow the actual mapping.
    replace(root, mapped, "type guestMemory struct {", "type guestMemory struct {\ntrace timeline.Span")
    replace(
        root,
        host,
        "p.mod = mod",
        """p.mod = mod
        p.memory.trace = timeline.Begin(p.metadata.Id, timeline.Instance, uint64(mod.Memory().Size()))""",
    )
    ret = "return m.data[:size:size]"
    replace(root, "plugin/host/wasm/memory_unix.go", ret, "m.trace.Resize(size)\n" + ret)
    replace(root, mapped, "*m = guestMemory{}", "m.trace.End()\n*m = guestMemory{}")

    # A private dependency copy lets the sampler follow executable pages through their finalizers.
    # Neither a guest close nor the end of CompileModule tells us when they unmap.
    module = "github.com/tetratelabs/wazero"
    folder = subprocess.check_output(
        ["go", "list", "-m", "-f", "{{.Dir}}", module], cwd=root, text=True
    ).strip()
    copy = root.parent / "wazero"
    subprocess.run(["cp", "-cR", folder, copy], check=True)
    # The module cache contains read-only directories. The runner owns this clone.
    subprocess.run(["chmod", "-R", "u+w", copy], check=True)
    hook = copy / "internal/platform/platform.go"
    replace(hook.parent, hook.name, "import (", IMPORT)
    replace(
        hook.parent,
        hook.name,
        "return mmapCodeSegment(size)",
        """
        b, err := mmapCodeSegment(size)
        if err == nil { timeline.CodeMapping(len(b), 1) }
        return b, err""",
    )
    replace(
        hook.parent,
        hook.name,
        "return munmapCodeSegment(code)",
        """
        err := munmapCodeSegment(code)
        if err == nil { timeline.CodeMapping(len(code), -1) }
        return err""",
    )
    subprocess.run(["go", "mod", "edit", "-replace=" + module + "=../wazero"], cwd=root, check=True)
