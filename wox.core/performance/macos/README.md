# One Mac, two Wox revisions

Use this replay to measure the combined effect of a series of changes. Keep
[CI smoke budgets](../../test/smoke/perf/README.md) separate. The comparisons
here depend on a local profile, installed apps, display and foreground state.
See the [MBP-M3Max-01 baseline](../2026-12-26-macos-end-to-end.md) for an
example with a separate longer idle check.

## Run

Use an unlocked Mac with APFS, the Go toolchain from `wox.core/go.mod`, Xcode
and Python 3.10 or later. Stage the usual Wox hosts, skills, licenses and Ghostty
build dependencies first. Choose two trusted commits that support the same
automation API and data schema. From `wox.core` run

```sh
mkdir -p .tmp
python3 -B performance/macos/run.py dfa7839a6 fe73a9b2e \
  --machine lab-mac-01 --out .tmp/same-mac.json
python3 -B performance/macos/report.py .tmp/same-mac.json
```

Replace `lab-mac-01` with an alias unique to the physical machine. Reuse it on
that Mac only. The report includes the alias, model, CPU, core count, RAM, OS
build, Go version, screen configuration and power source. No serial number,
hostname or hardware UUID is needed. Do not plug in, change screens, type into
Wox, compile, attach a profiler or change the foreground app during the run.
The script shows and hides real windows. An already running Wox stays outside
the test process tree and may compete for global services or hotkeys.

Both versions run twice in A, B, B, A order. The runner checks the environment
before the series and after every arm. It rejects changes in the recorded
machine configuration, missing workload blocks and different index or chart
counts. When individual result counts differ within either pair, the report
keeps the per-run columns and omits the combined table. A match confirms row
counts only. It cannot verify ranking or which animation frames were visible.
Compare only the columns of the same report. Re-run both versions if
the machine, workload or data changes. A second Mac of the same model needs
its own complete replay.

If the computer is also in use, interpret the run as a workload observation.
At the end of each block and process the driver checks macOS's elapsed time
since the last hardware input. It stores a boolean, never keystrokes, clicks,
pointer coordinates or window titles. Hardware input during a run suppresses
the combined summary. Keep the original samples, including spikes. A quiet
input device does not guarantee an idle system. Other programs can consume
CPU or cause work inside Wox even when nobody touches the computer.

The default hidden observation is 135 seconds per process, enough for both
cleanup stages and multiple one-minute refreshes. Use `--idle-seconds 1800`
for a 30-minute observation per process. Avoid inferring day-long stability
from short runs.

## Isolation and build

- [Preparation](prepare.py) exports committed source trees into a private
  temporary directory. Both use the same staged local dependencies, CGO,
  `sqlite_fts5,wox_automation,wox_ghostty` and `-X wox/util.ProdEnv=true`.
  This is an optimized executable with automation enabled. It does not use
  Delve or the signed release packaging step.
- The default input is `~/.wox` with a `wox-user` subdirectory. Override it
  with `--home`. Back up SQLite via read-only connections and clone the plugin
  files, settings, themes, caches and index. Give each process a fresh copy.
  Set the stock chart timestamps in each copy to 39 seconds before launch
  so the charts reach the same point in their refresh interval. Leave ordinary
  plugin networking and scheduling enabled. No search result is executed.
- In the exported trees only, omit smoke fixtures, point cloud sync to a
  closed loopback port and insert identical counters for Go allocations,
  GC cycles, WASM init starts and widget provider calls. Code drift that makes
  a hook ambiguous stops the build. Disable telemetry and onboarding, and use
  per-run authenticated Unix sockets. The runner checks the supervisor and
  launcher against the new process group and stops only that group.
- The JSON file contains measurements, temporary PIDs, OS process names,
  environment metadata and counts. Keep it outside Git. Each block's
  `processes` entry records per-PID CPU in nanoseconds and pairs of sample
  index and physical bytes, without command-line arguments. The Markdown
  report omits process names. The source copies, raw logs and profiles
  are temporary. Record a sanitized summary in the [performance log](../README.md).

## What the numbers mean

1. Start the normal bootstrap and supervisor. Time through the first successful
   runtime probe and check for a visible input and submitted frame. The second
   figure excludes the driver's separate parent PID check. OS page caches may
   already be warm. Issue a first search after three seconds.
2. [Replay](workload.py) 40 warm-up searches, hide for ten seconds, then
   perform 12 wake, calculator and clear cycles. A wake requires a visible
   window, input node and native submission since reset. Clearing checks for
   empty input and a fresh submission. The latter may be a feedback frame.
3. Issue 80 complete queries with clears, then 120 prefix edits without
   clears. Use a fixed public vocabulary against the real plugin and index
   data. Poll every 3 ms plus RPC time. Only accept a new query ID with the
   requested text and current retained rows. Record first visible and complete
   separately. These are driver observations, before any guarantee of display
   scanout. Native frame counters include animations, feedback and retries.
   Dropped frames and lost searches have different denominators.
4. Return home for five seconds. Count actual provider calls and WASM
   initialization starts separately. A provider can serve multiple cards
   and its network request count is unknown. Time three Settings opens through
   the search field. Sample one second after opening and one second after
   closing. Verify the launcher surface returns, then measure hidden idle
   starting from that last closed checkpoint, without repeated automation
   RPCs, and wake once more.
5. The [external sampler](tree_darwin.go) uses Wox's macOS process utilities.
   It records the launcher's physical footprint and the sum for the supervisor
   and all observed descendants, including the launcher. Per-process sums can
   count shared pages more than once. System services outside the tree are
   excluded. Sample once per completed edit and once per hidden second.
   Report median memory, observed peaks and three-sample medians ending at
   idle checkpoints. CPU uses user plus system time, with 100% equal to one
   logical core. Tree CPU sums positive deltas for PIDs in adjacent samples,
   so short-lived jobs can be missed. Allocation and GC counters cover the
   launcher's Go runtime only. Report CPU time per edit alongside utilization
   because faster responses change the duration of a replay.

Combined timings use nearest-rank percentiles of pooled observations. Startup,
the first Settings open, the first-close memory delta and the final hidden
checkpoint are means of the two process values. Utilization uses total CPU
time over total wall time. A short-lived tree member only counts as transient
for a Settings cycle if it is present during the open sample and absent at
both adjacent closed samples.

Run the offline checks with `python3 -B -m unittest discover -s performance/macos`.
