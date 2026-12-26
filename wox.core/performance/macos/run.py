"""Compare two Wox commits on one Mac. Only aggregate traces from the current run."""

import argparse
from datetime import datetime
import json
from pathlib import Path
import platform
import re
import subprocess
import tempfile
import time

from prepare import CORE, TAGS, build, output, revision, snapshot
from report import report
from workload import Tree, exercise, input_during, launch, prepare_profile, read_timeline


def machine(label):
    """Record a public alias and performance-relevant hardware without serial numbers."""

    def sysctl(key):
        return output("sysctl", "-n", key)

    displays = output("system_profiler", "SPDisplaysDataType")
    return dict(
        label=label,
        model=sysctl("hw.model"),
        chip=sysctl("machdep.cpu.brand_string"),
        cores=int(sysctl("hw.physicalcpu")),
        gib=int(sysctl("hw.memsize")) // 2**30,
        os=output("sw_vers", "-productVersion"),
        build=output("sw_vers", "-buildVersion"),
        arch=platform.machine(),
        go=output("go", "version"),
        displays=re.findall(r"(?:Resolution|UI Looks like): (.*)", displays),
        power=output("pmset", "-g", "batt").splitlines()[0],
    )


def measure(work, arm, idle_seconds, timeline_ms):
    """Use one fresh clone per process. Never retain histories, logs or socket tokens."""
    with tempfile.TemporaryDirectory(dir=work) as temp:
        profile = Path(temp) / "copy"
        charts = prepare_profile(work / "seed", profile)
        with subprocess.Popen(
            [work / "tree"], stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True
        ) as sampler:
            start = time.monotonic()
            with launch(work / arm / "wox", profile) as (client, pid, root, ms):
                data = exercise(client, Tree(sampler, root, pid), ms, idle_seconds)
                data["input_detected"] = input_during(start)
                if timeline_ms:
                    data["timeline"] = read_timeline(client, profile)
        log = (profile / "data/log/wox.log").read_text(errors="replace")
        data["charts"] = charts
        data["indices"] = re.findall(r"restore loaded persisted sqlite search state: entries=(\d+)", log)
        data["apps"] = re.findall(r"indexed (\d+) apps", log)
        return data


def compare(work, label, refs, idle_seconds, dest, timeline_ms=0):
    """Never import another machine's measurements into this run."""
    host = machine(label)
    if not host["displays"]:
        raise RuntimeError("Missing display information")
    run = dict(
        machine=host,
        started=datetime.now().astimezone().isoformat(),
        refs=refs,
        tags=TAGS,
        idle_seconds=idle_seconds,
        timeline_ms=timeline_ms,
        runs=[],
    )
    for arm in "ABBA":
        print(time.strftime("%T"), arm, refs[arm][:9], flush=True)
        data = measure(work, arm, idle_seconds, timeline_ms)
        measured = machine(label)
        if measured != host:
            raise RuntimeError("Power, display or machine changed during comparison")
        print(time.strftime("%T"), "finished", arm, data["pid"], data["indices"], flush=True)
        run["runs"].append(dict(arm=arm, machine=measured, **data))
    with dest.open("x") as file:
        json.dump(run, file)
    return run


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("before")
    parser.add_argument("after")
    parser.add_argument("--machine", required=True, help="Stable, unique public alias of this Mac")
    parser.add_argument("--out", required=True, type=Path, help="New file for numeric samples")
    parser.add_argument("--home", type=Path, default=Path.home() / ".wox")
    parser.add_argument("--idle-seconds", type=int, default=135)
    parser.add_argument(
        "--timeline-ms",
        type=int,
        default=0,
        help="Trace launcher memory at plugin boundaries and every 10–1000 ms (off by default)",
    )
    args = parser.parse_args()
    if platform.system() != "Darwin" or args.idle_seconds < 60 or args.out.exists():
        parser.error("Requires macOS, at least 60 s idle and a new output path")
    if not re.fullmatch(r"[A-Za-z0-9_.-]+", args.machine):
        parser.error("Use a public machine alias such as lab-mac-01")
    if not args.out.parent.is_dir():
        parser.error("Output directory does not exist")
    if args.timeline_ms and not 10 <= args.timeline_ms <= 1000:
        parser.error("Use --timeline-ms 10 through 1000 or omit it to disable tracing")
    refs = dict(A=revision(args.before), B=revision(args.after))
    with tempfile.TemporaryDirectory(prefix="wox-ab-", dir="/private/tmp") as folder:
        work = Path(folder)
        for arm, sha in refs.items():
            build(work / arm, sha, args.timeline_ms)
        subprocess.run(["go", "build", "-o", work / "tree", "./performance/macos"], cwd=CORE, check=True)
        snapshot(args.home, work / "seed")
        result = compare(work, args.machine, refs, args.idle_seconds, args.out, args.timeline_ms)
    print("\n".join(report(result)))


if __name__ == "__main__":
    main()
