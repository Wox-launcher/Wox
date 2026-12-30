---
name: wox-performance
description: Diagnose and optimize Wox performance, including macOS and Windows process sampling. Use for idle refreshes, repaint highlights, rendering, CPU hotspots, pprof and native profiles, memory leaks and footprint, settings cleanup, query latency, and reproducible before/after measurements.
---

# Wox Performance

Check the [performance history](../../../wox.core/performance/README.md) first for the symptom, comparable workloads and unresolved questions. Preserve the current process and view when investigating a live symptom.

## Choose the next measurement

Read only the relevant reference. If the cause is unclear, start with the least disruptive observation and follow the evidence.

| Symptom or task | Start here |
| --- | --- |
| Wox keeps refreshing without input, or highlights cover a large area | Use [Idle Monitor and repaint highlights](references/tools.md#idle-monitor). Compare requests, layouts and submissions per window. |
| High CPU during queries, rendering or after hide | Use the [CPU reference](references/cpu.md) for process samples, Go and native stacks, and attribution. Check background tasks and helper PIDs when few frames are submitted. |
| High memory, growth after searches, settings or onboarding | Use the [memory reference](references/memory.md) for footprint, repeated checkpoints, heap profiles and native ownership. |
| Slow wake or query results | Inspect `doctor perf`, then measure [query latency](references/controlled-runs.md#query-latency) when needed. |
| Which command, RPC, metric or sampler to use | See the [tool catalog](references/tools.md) for scope, units and measurement side effects. |

## Shared workflow

1. Define the workload and a measurable success criterion. Separate active queries, settled results, cleared visible input and hidden Wox. Include the states needed to reproduce the symptom and check for regressions.
2. For replay, use [controlled runs](references/controlled-runs.md) for the platform setup, driver builds, PID checks, warm-up and checkpoints. Keep one launcher PID per series. Warm each build or startup configuration independently. Track [helper processes](../../../wox.core/ui/README.md#helper-processes) separately.
3. Match machine, power, display scale, build flags, debug mode, runtime settings, profile snapshot, enabled features, renderer, theme, window size, input sequence and result state. Vary one suspected cause at a time.
4. Keep sample cadence and time since the transition fixed. Run expensive profiles, native stacks and latency tests in separate replays. Keep compilation, tests and forced invalidations outside sample windows. If unexpected startup work, indexing, input, timeouts or a PID change disturb a measurement, record why and repeat the affected interval.

## Compare and report

- For optimization, reproduce the cost and identify a likely owner before editing. Make a focused change, format and test it, then rebuild and repeat the original workload. For a measurement-only request, report findings without changing the product.
- Compare each state separately. Include units, sample counts, ranges, absolute and percentage changes where meaningful. Repeat close results in alternating order. Check CPU, process footprint, Go retained memory, query latency, first use after hidden cleanup and visible behavior when affected. Verify decisive gains in an optimized build before generalizing debug results.
- Report machine alias, OS and architecture, revision, build settings, process scope and PIDs, warm-up, workload, checkpoints, uncertainty and tradeoffs. For idle reports include leading request sites, layout and submission counts and area by window. Separate observed changes from proposed explanations.
- For measured decisions, use the [history template](../../../wox.core/performance/README.md#recording-a-result), including useful negative results, and link the entry. Skip routine tests and read-only investigations. Keep raw profiles, endpoint credentials, personal data and machine-local paths out of the repository.
