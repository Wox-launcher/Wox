"""Reconstruct overlapping launcher activity on the sampler's monotonic clock."""

MIB = 1024**2


def decode(rows):
    """Join by span ID, including simultaneous HTTP calls and replacement modules."""
    if not rows or rows[0].get("kind") != "start" or rows[-1].get("kind") != "stop":
        raise ValueError("Incomplete memory timeline")
    active = {}
    samples, spans, collections = [], [], []
    cycle = rows[0]["gc"]
    for row in rows:
        if "cycle" in row:
            cycle += 1
            if row["cycle"] != cycle:
                raise ValueError("Missing GC event")
            collections.append(row)
            continue
        if samples and row["us"] < samples[-1]["us"]:
            raise ValueError("Timeline clock moved backwards")
        if row["footprint"] <= 0 or row["code"] < 0:
            raise ValueError("Invalid launcher memory counter")
        kind = row["kind"]
        if kind == "begin":
            key = row["id"]
            if key in active:
                raise ValueError("Duplicate span")
            active[key] = dict(
                start=row["us"],
                op=row["op"],
                plugin=row.get("plugin", ""),
                size=row.get("bytes", 0),
                end=None,
            )
            if row["op"] == "read_body":
                active[key]["declared"] = row.get("bytes", 0)
                active[key]["size"] = 0
            spans.append(active[key])
        elif kind in ("resize", "end"):
            key = row["id"]
            if (
                key not in active
                or active[key]["op"] != row["op"]
                or active[key]["plugin"] != row.get("plugin", "")
                or (kind == "resize" and row["op"] != "instance")
            ):
                raise ValueError("Missing span start")
            if kind == "resize":
                active[key]["size"] = row.get("bytes", 0)
            else:
                span = active.pop(key)
                span["end"] = row["us"]
                if span["op"] == "read_body":
                    span["size"] = row.get("bytes", 0)
        sizes = [s["size"] for s in active.values() if s["op"] == "instance"]
        samples.append(dict(row, instances=len(sizes), linear=sum(sizes)))
    if cycle < samples[-1]["gc"]:
        raise ValueError("Truncated GC history")
    return samples, spans, collections


def peak_metrics(rows, window):
    """Report the counters at one physical peak, never their independent maxima."""
    samples, spans, collections = decode(rows)
    start, end = window
    if not samples[0]["us"] <= start < end <= samples[-1]["us"]:
        raise ValueError("Measurement window outside timeline")
    points = [p for p in samples if start <= p["us"] <= end]
    if len(points) < 2:
        raise ValueError("Missing timeline samples")
    peak = max(points, key=lambda p: p["footprint"])
    yield (
        "Hidden launcher peak (MiB) / time (s)",
        f'{peak["footprint"]/MIB:.2f} / {(peak["us"]-start)/1e6:.3f}',
    )
    yield (
        "Go objects / last live / retained at peak (MiB)",
        " / ".join(f"{peak[k]/MIB:.2f}" for k in ("heap", "live", "retained")),
    )
    yield (
        "WASM count / linear / mapped code at peak (MiB)",
        (f'{peak["instances"]} / {peak["linear"]/MIB:.2f} / {peak["code"]/MIB:.2f}'),
    )
    tasks = {
        " ".join((s["op"], s["plugin"])).strip()
        for s in spans
        if s["start"] <= peak["us"] and (s["end"] is None or peak["us"] < s["end"])
    }
    yield "Operations open at peak", ", ".join(sorted(tasks)) or "none"
    pauses = [r["pause_ns"] for r in collections if start <= r["us"] < end]
    yield "Hidden GC completions / total pause (ms)", f"{len(pauses)} / {sum(pauses)/1e6:.2f}"


def trace_events(run):
    """Export one launch for local viewers supporting the Chrome trace format."""
    samples, spans, collections = decode(run["timeline"])
    pid = run["pid"]
    end = samples[-1]["us"]
    for phase in ("clear", "prefix", "widgets", "idle"):
        if phase in run:
            left, right = run[phase]["window_us"]
            yield dict(ph="X", name=phase, ts=left, dur=right - left, pid=pid, tid=1)

    # Two parallel providers or HTTP calls can cross. A single thread track
    # would turn those intervals into an invalid nesting of synchronous calls.
    lanes = []
    for span in spans:
        start = span["start"]
        stop = end if span["end"] is None else span["end"]
        lane = next((i for i, until in enumerate(lanes) if until <= start), len(lanes))
        if lane == len(lanes):
            lanes.append(stop)
        else:
            lanes[lane] = stop
        args = {"still_open": span["end"] is None, "bytes": span["size"]}
        if "declared" in span:
            args["declared_bytes"] = span["declared"]
        yield dict(
            ph="X",
            name=(span["op"] + " " + span["plugin"]).strip(),
            ts=start,
            dur=stop - start,
            pid=pid,
            tid=lane + 3,
            args=args,
        )
    for row in collections:
        yield dict(
            ph="i",
            s="t",
            name="GC complete",
            ts=row["us"],
            pid=pid,
            tid=2,
            args={"cycle": row["cycle"], "pause_ns": row["pause_ns"]},
        )
    for point in samples:
        for key in (
            "footprint",
            "heap",
            "live",
            "retained",
            "free",
            "released",
            "alloc",
            "code",
            "linear",
            "instances",
            "forced",
        ):
            yield dict(ph="C", name=key, ts=point["us"], pid=pid, tid=1, args={"value": point[key]})


def main():
    import argparse
    import json
    from pathlib import Path

    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("samples", type=Path)
    parser.add_argument("output", type=Path)
    parser.add_argument("--run", choices=("A1", "B1", "B2", "A2"), required=True)
    args = parser.parse_args()
    data = json.loads(args.samples.read_text())
    runs = data["runs"]
    if [r["arm"] for r in runs] != list("ABBA") or not data.get("timeline_ms"):
        parser.error("Expected an ABBA run with --timeline-ms")
    run = runs[("A1", "B1", "B2", "A2").index(args.run)]
    with args.output.open("x") as out:
        # Avoid holding an expanded counter series for a long idle run in RAM.
        out.write('{"traceEvents":[')
        for index, event in enumerate(trace_events(run)):
            if index:
                out.write(",")
            json.dump(event, out, separators=(",", ":"))
        out.write("]}")


if __name__ == "__main__":
    main()
