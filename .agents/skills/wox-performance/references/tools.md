# Wox performance tools

Use the [Doctor commands](../../../../www/docs/guide/plugins/system/doctor.md) interactively. RPCs require an authenticated `wox_automation` build. Read credentials from the selected instance's info file and keep them private. See the [dispatcher](../../../../wox.core/ui/automation/server_enabled.go) for parameters.

## Select a tool

| Tool | Scope and use |
| --- | --- |
| `doctor idle` or `perf.idle_monitor` | One quiet interval. Reports refresh sites, layout and frame counts, and repaint area for the launcher and decoration, plus launcher process CPU, memory, Go allocations and GC. |
| `doctor perf` | Wake time, rendering phases, host status, plugin query latency and timeouts. Use it to select a workload for replay. |
| `doctor memory go`, `doctor memory native`, `doctor memory processes` | Inspect retained Go memory, native owners and separate processes. Opening Doctor changes the visible state. |
| `doctor memory profile` or `perf.memory_snapshot` | Capture a heap profile with sampling enabled. The RPC can take a distinct `profilePath` without showing Wox. Use the [memory reference](memory.md#attribute-growth-and-stable-footprint) for paired captures. |
| `perf.runtime_stats` | Identify the PID, effective GOMAXPROCS, heap sampling rate, Go heap, stack, retained bytes and process memory. The CPU driver's `stats` mode exposes these without forcing GC. |
| `perf.soak_stats` | Process memory, Go memory, goroutines, handles or FDs, GPU metrics where available, cumulative CPU time and frames. Compare deltas over a timed interval on the same PID. |
| `window.state` and `perf.query_state` | Check primary visibility with `{"instanceName":"primary"}`. Verify query generation, completion and current results before timing a settled view. Keep search content private. |
| `render.metrics` | Active window frame timings, recent work and logical damage. `render.metrics.reset` discards prior metrics. `render.invalidate` forces a frame. Keep both out of passive observations. |
| `render.repaint_debug` | Locate paint regions with `rainbow`, inspect boundary repaint counts with `counts` or check cache correctness with `verify`. Restore the original mode afterwards. |

## Idle Monitor

- In a running automation build, call `perf.idle_monitor` without parameters to sample the primary launcher in place. Allow 65 seconds for the RPC. On macOS use the [ready-to-run command](../../../../wox.core/performance/2026-12-30-idle-monitor.md) from `wox.core`. For a custom launch, use that instance's automation info file. Check `perf.runtime_stats` for the PID and keep the endpoint credentials private.
- For an interactive check, enter `doctor idle`, press Enter, then switch to the target view or hide Wox. Stay on Doctor only when measuring Doctor itself. Return to `doctor idle` to read or copy the latest successful report. Check its start time and visibility before using it.
- Both paths wait for two seconds of quiet and measure five seconds. Launcher input, focus or visibility changes restart the wait. Only one monitor can run at a time. If interrupted for a minute, repeat when quiet.
- When comparing states, sample settled results, the cleared query with Wox still visible, and hidden Wox separately. Record the wait after clearing or hiding. A hidden sample taken immediately after hide can include cleanup.

### Read the evidence

Read `main` and the optional `accessory` independently. Their percentages use different window sizes. `render.metrics` and `render.repaint_debug` target the active automation window. Check that the launcher owns that surface before correlating them with Idle Monitor.

| Question | Evidence and interpretation |
| --- | --- |
| Who requested a frame? | Rank `sources` by `count` and inspect `kind` and `site`. Divide by `seconds` for requests per second. Requests can merge or produce no frame. `withoutRequest` counts frames with no observed preceding request. |
| Was the list rebuilt? | Compare `frames`, `layouts` and `submissions`. A layout count records frames with layout visits. Inspect `render.metrics` recent frame work, including `layoutVisits`, `boundaryBuilds` and `boundaryReuses`, before attributing work to the list. The recent ring holds only 240 frames. |
| How much changed? | Compare `meanHostPercent` per completed host frame with `meanRasterPercent`, `maxRasterPercent` and `fullRedraws` across successful submissions. A compositor-only submission can have zero raster area. A source average uses only `singleRequestFrames` and may include surface repairs. |
| What did it cost? | `cpuPercent` uses one core as 100%. CPU and memory cover the launcher process, including decoration work. Source counts cannot apportion that cost. Report `startBytes`, `endBytes` and the 250 ms sampled `peakBytes` in MiB. `allocatedBytes / seconds / 2^20` gives Go MiB/s. Check `collections` and longer retained-memory trends before diagnosing a leak. |

### Locate repaint regions

In a development build search for `Toggle repaint highlights` or `重绘调试`. Use `WOX_DEBUG_REPAINT=rainbow` at launch or call `render.repaint_debug` with `{"mode":"rainbow"}` on an automation build. Locate the region, then use `{"mode":"off"}` for baseline and candidate measurements. Restore the original mode after the check.

On macOS, the [renderer](../../../../wox.core/ui/runtime/README.md#animation-damage) outlines pixel-aligned raster clips including IOSurface repairs. Windows and Linux report backend damage estimates. A fallback outline can show the host request and affect rendering. The `counts` and `verify` modes force layout work. Reserve them for boundary repaint counts and cache correctness checks.

### Check monitor overhead

Compare monitor on/off in both orders. In the off run, wait the same quiet period and take two `perf.soak_stats` readings five seconds apart. Use frame deltas and `100 × Δcpu_time_ns / elapsed_ns` for the same PID.

## Workload drivers and process samplers

Build the drivers using [controlled runs](controlled-runs.md). The scripts are grouped by the measurement they own.

| Purpose | Driver or sampler |
| --- | --- |
| Timed CPU and latency | [CPU driver](../scripts/cpu/run-cpu-workload.go) supports `queries`, `hidden`, `profile-queries`, `profile-hidden`, `latency` and `stats`. |
| Process CPU | [macOS](../scripts/cpu/sample-wox-cpu-macos.sh) uses process CPU percentages. [Windows](../scripts/cpu/sample-wox-cpu-windows.ps1) uses processor-time deltas. Both report average, median and maximum. |
| Counted workloads | [Memory driver](../scripts/memory/run-query-workload.go) supports `queries`, `settings` and `profile`. |
| Process memory | [macOS](../scripts/memory/sample-wox-memory-macos.sh) reads physical footprint. [Windows](../scripts/memory/sample-wox-memory.ps1) reads private working set. Compare like counters on the same platform. |
