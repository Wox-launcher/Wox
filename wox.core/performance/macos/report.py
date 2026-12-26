"""Emit Markdown for one complete same-machine run, never pool historical results."""

import json
import math
from pathlib import Path
from statistics import mean, median
import sys

from memory_timeline import MIB, peak_metrics


def percentile(values, fraction):
    """Use nearest rank, retaining zero-duration values and excluding missing rows."""
    ordered = sorted(v for v in values if v is not None)
    if not ordered:
        return None
    return ordered[math.ceil(len(ordered) * fraction) - 1]


def timing(values):
    if not any(v is not None for v in values):
        return "n/a"
    return " / ".join(f"{percentile(values, p):.2f}" for p in (0.5, 0.95))


def memory(samples):
    """Return the main process and simultaneous whole-tree footprints in MiB."""
    return " / ".join(f"{median(row[k] for row in samples) / MIB:.1f}" for k in ("main", "tree"))


def cpu(block, skip=0):
    """Measure CPU as a percentage of one core over the same wall-clock interval."""
    start, main, tree = block["intervals"][skip - 1] if skip else (0, 0, 0)
    duration = block["seconds"] - start
    return " / ".join(
        f"{(block[k] - before / 1e9) * 100 / duration:.2f}"
        for k, before in (("main_cpu", main), ("tree_cpu", tree))
    )


def validate(data):
    """Reject incomplete comparisons and changes in the machine or replay."""
    host = data["machine"]
    runs = data["runs"]
    if not host["label"].strip() or not host["displays"]:
        raise ValueError("Missing test machine or screen")
    if [r["arm"] for r in runs] != list("ABBA"):
        raise ValueError("Expected one complete ABBA comparison")
    for r in runs:
        if bool(data.get("timeline_ms")) != ("timeline" in r):
            raise ValueError("Inconsistent timeline instrumentation")
        if r.get("machine", host) != host:
            raise ValueError("Cannot compare different machines or power/display settings")
        if (
            len(r["wakes"]) != 12
            or len(r["settings"]) != 3
            or len(r["clear"]["result"]["queries"]) != 80
            or len(r["prefix"]["result"]["queries"]) != 120
            or len(r["idle"]["memory"]) != data["idle_seconds"] + 2
        ):
            raise ValueError("Incomplete workload")
        if any(r[key] != runs[0][key] for key in ("charts", "indices", "apps")):
            raise ValueError("Index or widget configuration changed")


def row_matches(a, b, phase):
    """Identical input text can yield different rows when the foreground app changes."""
    left = a[phase]["result"]["queries"]
    right = b[phase]["result"]["queries"]
    return sum(x[2] == y[2] for x, y in zip(left, right, strict=True))


def summary(runs):
    """Pool edit latencies and weight CPU by wall time across both launches."""
    yield "Startup to verified input, mean (ms)", f'{mean(r["ready_ms"] for r in runs):.1f}'
    for i, name in enumerate(("Wake", "Wake through result", "Clear")):
        yield name + " p50 / p95 (ms)", timing([w[i] for r in runs for w in r["wakes"]])
    for phase in ("clear", "prefix"):
        blocks = [r[phase] for r in runs]
        edits = [row for b in blocks for row in b["result"]["queries"]]
        yield phase + " first result p50 / p95 (ms)", timing([e[0] for e in edits])
        yield phase + " median (MiB)", memory([m for b in blocks for m in b["memory"]])
        yield (
            phase + " CPU (%)",
            " / ".join(
                f'{100 * sum(b[key] for b in blocks) / sum(b["seconds"] for b in blocks):.2f}'
                for key in ("main_cpu", "tree_cpu")
            ),
        )
        yield phase + " launcher KiB per input", f'{sum(b["alloc"] for b in blocks)/len(edits)/1024:.0f}'
    first = [r["settings"][0] for r in runs]
    yield "First Settings open, mean (ms)", f'{mean(c["ms"] for c in first):.1f}'
    growth = [(c["closed"]["tree"] - c["before"]["tree"]) / MIB for c in first]
    yield "First close, mean tree change (MiB)", f"{mean(growth):+.1f}"
    yield (
        "End of idle, mean checkpoint (MiB)",
        " / ".join(
            f'{mean(median(m[key] for m in r["idle"]["memory"][-4:-1]) for r in runs) / MIB:.1f}'
            for key in ("main", "tree")
        ),
    )


def metrics(run):
    """Display the individual process runs so order effects remain visible."""
    yield "Supervisor / launcher PID", f'{run["supervisor"]} / {run["pid"]}'
    states = {None: "unknown", True: "yes", False: "no"}
    yield (
        "Hardware input during run / hidden",
        " / ".join(states[b.get("input_detected")] for b in (run, run["idle"])),
    )
    yield "Launch to automation ready (ms)", f'{run["start_ms"]:.1f}'
    yield "Launch to verified input (ms)", f'{run["ready_ms"]:.1f}'
    yield "At startup (MiB)", memory([run["start_memory"]])
    yield (
        "First search, first / complete (ms)",
        " / ".join("n/a" if t is None else f"{t:.1f}" for t in run["first_query"][:2]),
    )
    for i, phase in enumerate(
        ("Wake", "Wake through calculator result", "Clear to empty input and submission")
    ):
        yield phase + " p50 / p95 (ms)", timing([row[i] for row in run["wakes"]])
    yield "Warm homepage (MiB)", memory([run["home"]])
    for name in ("clear", "prefix"):
        block = run[name]
        result = block["result"]
        queries = result["queries"]
        yield name + " first result p50 / p95 (ms)", timing([row[0] for row in queries])
        yield name + " complete p50 / p95 (ms)", timing([row[1] for row in queries])
        yield (
            name + " nonempty / total rows",
            f"{sum(q[0] is not None for q in queries)} / {sum(q[2] for q in queries)}",
        )
        yield name + " submitted / dropped frames", f'{result["presented"]} / {result["dropped"]}'
        yield name + " CPU (%)", cpu(block)
        yield (
            name + " CPU per input (ms)",
            " / ".join(f"{block[k] * 1000 / len(queries):.2f}" for k in ("main_cpu", "tree_cpu")),
        )
        yield (
            name + " launcher KiB per input / GC",
            f'{block["alloc"] / 1024 / len(queries):.0f} / {block["gc"]}',
        )
        yield name + " median (MiB)", memory(block["memory"])
        yield (
            name + " sampled peak (MiB)",
            " / ".join(f'{max(row[k] for row in block["memory"]) / MIB:.1f}' for k in ("main", "tree")),
        )
    for phase in ("clear", "prefix", "widgets", "idle"):
        yield phase + " provider calls / WASM starts", f'{run[phase]["widgets"]} / {run[phase]["wasm"]}'
        if "unified" in run[phase]:
            yield (
                phase + " unified calls / plugin HTTP attempts",
                f'{run[phase]["unified"]} / {run[phase]["http"]}',
            )
    yield "Homepage after five seconds (MiB)", memory(run["widgets"]["memory"][-3:])
    cycles = run["settings"]
    yield "Settings opens (ms)", ", ".join(f'{row["ms"]:.1f}' for row in cycles)
    delta = cycles[0]["closed"]["tree"] - cycles[0]["before"]["tree"]
    yield "First close, tree change (MiB)", f"{delta/MIB:+.2f}"
    for phase in ("before", "active", "closed"):
        yield "Settings " + phase + " (MiB)", memory([row[phase] for row in cycles])
    yield "Settings close 1, 2, 3 tree (MiB)", ", ".join(f'{row["closed"]["tree"]/MIB:.1f}' for row in cycles)
    yield "Transient descendants per Settings cycle", ", ".join(str(len(row["transient"])) for row in cycles)
    hidden = run["idle"]
    for t in sorted({10, 30, 45, len(hidden["memory"]) - 2}):
        yield f"Hidden through {t} s (MiB)", memory(hidden["memory"][t - 2 : t + 1])
    peak = max(hidden["memory"], key=lambda m: m["tree"])
    yield "At hidden tree peak (MiB)", memory([peak])
    yield "Processes at hidden tree peak", str(peak["count"])
    yield "Hidden CPU (%)", cpu(hidden)
    yield "Hidden CPU after 45 s (%)", cpu(hidden, 45)
    yield "Hidden launcher allocations (MiB) / GC", f'{hidden["alloc"]/MIB:.1f} / {hidden["gc"]}'
    if "timeline" in run:
        yield from peak_metrics(run["timeline"], hidden["window_us"])
    yield "First wake after idle (ms)", f'{run["resume_ms"]:.2f}'
    resumed = run["resume_query"][0]
    yield "Calculator after idle (ms)", f"{resumed:.2f}" if resumed is not None else "n/a"


def report(data):
    """Label every comparison with its machine, build, power and screen profile."""
    validate(data)
    host = data["machine"]
    yield f'### {host["label"]} · {host["model"]} · {host["chip"]} · {host["cores"]} cores · {host["gib"]} GiB'
    yield ""
    yield f'{data["started"]} · macOS {host["os"]} ({host["build"]}) · {host["go"]} · {host["power"]} · {", ".join(host["displays"])}'
    yield ""
    yield f'A `{data["refs"]["A"][:9]}` → B `{data["refs"]["B"][:9]}`. Each column is a fresh supervised run. Memory and CPU pairs show **launcher / tree**.'
    if data.get("timeline_ms"):
        yield f'Launcher timeline at {data["timeline_ms"]} ms plus event boundaries. Diagnostic probes affect timing. Logical guest sizes, mapped code, Go counters and footprint are separate measures.'
    first = data["runs"][0]
    yield f'Index entries {", ".join(first["indices"]) or "unknown"} · apps {", ".join(first["apps"]) or "unknown"} · aligned charts {first["charts"]} · {data["idle_seconds"]} s hidden per run.'
    yield ""
    a1, b1, b2, a2 = data["runs"]
    matches = True
    for name, a, b in (("A1 vs B1", a1, b1), ("A2 vs B2", a2, b2)):
        clears, edits = row_matches(a, b, "clear"), row_matches(a, b, "prefix")
        matches &= (clears, edits) == (80, 120)
        yield f"- {name} matched row counts on {clears}/80 searches and {edits}/120 prefix edits."
    yield ""
    yield "Timings observe retained UI state. Check dropped frames before interpreting CPU or latency. Matching counts do not verify ranking."
    yield ""
    if any(r.get("input_detected") or r["idle"].get("input_detected") for r in data["runs"]):
        yield "Mixed use detected. Combined summary omitted. The individual observations below include all activity."
    elif matches:
        if any(r.get("input_detected") is None for r in data["runs"]):
            yield "Hardware input was not monitored. Treat this historical summary as observational."
            yield ""
        yield "| Combined metric | A | B |"
        yield "| --- | ---: | ---: |"
        for (label, left), (_, right) in zip(summary([a1, a2]), summary([b1, b2]), strict=True):
            yield f"| {label} | {left} | {right} |"
    else:
        yield "Combined summary omitted because per-input row counts changed."
    yield ""
    yield "| Metric | A1 | B1 | B2 | A2 |"
    yield "| --- | ---: | ---: | ---: | ---: |"
    for row in zip(*(metrics(run) for run in data["runs"]), strict=True):
        yield "| " + row[0][0] + " | " + " | ".join(value for _, value in row) + " |"


if __name__ == "__main__":
    if len(sys.argv) != 2:
        sys.exit("Usage: python3 report.py samples.json")
    print("\n".join(report(json.loads(Path(sys.argv[1]).read_text()))))
