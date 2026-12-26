# WASM batch HTTP response allocations on macOS

**Decision** — Keep the [large-batch encoder](../plugin/host/wasm/http_batch.go).
The Go JSON encoder constructs a whole value before writing to its destination.
A cold allocation profile of six synthetic XML bodies (1,405,095 encoded bytes)
attributed 4.28 MiB to string escaping and 4.74 MiB to buffer growth, including
the final write to the host buffer. The guest copy follows both of these.

For at least 32 KiB of combined bodies, reserve space for common escapes and
encode text in chunks of up to 32 KiB, preserving UTF-8 boundaries. Keep the
existing wire format, HTML escaping policy and 32 MiB limit on encoded payloads.
Update the [byte comparison test](../plugin/host/wasm/http_batch_test.go)
when adding fields to the batch or item result types.

**Setup** — 2026-12-26, MBP-M3Max-01, Mac15,11, Apple M3 Max, 14 cores,
36 GiB, macOS 27.3 (26C62), arm64, 3456 × 2234 Retina, battery, Go 1.26.5.
Both arms used 55326d1a1 with the same local unified refresh and measurement
changes, including a temporary 2.5.5 version for installed plugin compatibility.
Only B included the encoder change. The [macOS runner](macos/README.md)
built optimized automation launchers. Each used a separate copy of one
local profile with live HTTP, isolated cloud sync and telemetry disabled.

**Reproduce** — Use the runner's launch and idle blocks. Align cache ages
in the copies so the same six requests are due. Hide two seconds after
readiness, warm for ten seconds, then sample 63 seconds in A, B, B, A order.
Use a 50 ms timeline plus operation boundaries. No input was detected.
Each run recorded 37 HTTP attempts and five WASM initialization starts.
The largest batch measured 1,403,832–1,403,839 bytes. No other instrumented
plugin operation overlapped its encode span.

| Main process | A1 | B1 | B2 | A2 |
| --- | ---: | ---: | ---: | ---: |
| Go allocation during encoding (MiB) | 8.28 | 1.46 | 1.46 | 7.95 |
| Physical footprint change during encoding (MiB) | +6.92 | +1.39 | +1.36 | +6.59 |
| Encode (ms) | 8.67 | 5.84 | 7.09 | 8.12 |
| Last HTTP completion to scheduled return (ms) | 78.52 | 75.17 | 79.51 | 79.32 |
| Full scheduled callback (ms) | 3841 | 3398 | 3530 | 3206 |
| Hidden Go allocation (MiB) | 46.09 | 39.50 | 38.69 | 44.55 |
| Hidden GC completions | 12 | 11 | 11 | 12 |
| Hidden physical peak (MiB) | 85.64 | 85.05 | 85.83 | 89.71 |
| Peak / encode start (s) | 49.62 / 51.61 | 49.57 / 51.18 | 48.95 / 51.30 | 48.89 / 50.95 |
| Last three one-second samples, median (MiB) | 69.91 | 72.03 | 73.58 | 75.67 |

**Interpretation** — Allocation is the process-wide Go TotalAlloc delta.
The encode span excludes the guest copy, which added 1.11 MiB of physical
footprint in all four runs. Average encoding allocation fell 82%. All observed
peaks occurred while HTTP was pending. Final footprint averaged 72.79 and
72.81 MiB. Network timing accounts for almost all the difference in full
callback means. This sample supports a reduction in temporary allocations.
It cannot establish a sustained memory or end-to-end latency improvement.

**CPU control** — Rebuild both with timeline collection disabled. One
additional 63-second pair had the same request and initialization counts
and no detected input. Launcher CPU was 1.422% → 1.440% of one logical
core, and observed process-tree CPU was 1.470% → 1.485%. The 50 ms probe
runs averaged 1.972% → 1.953% in the launcher. There is no convincing CPU
change. Go allocation without probes fell from 45.48 to 38.73 MiB.

**Tradeoff** — In fresh processes a single synthetic encode dropped from
9,484,984 bytes in 291 allocations to 1,650,072 bytes in 120 allocations.
Repeat the following commands with `-benchtime=350ms`
for a warm pool. In three warm runs the standard encoder reused large buffers
and took 1.06 ms per batch. Chunking took 1.20–1.21 ms and allocated about
65 objects instead of 22. Revisit the threshold for workloads with continuous
large batches. To investigate the earlier peak, measure concurrent reads
and body conversion before the batch returns. See the [response read follow-up](2026-12-26-macos-http-body.md).

```sh
cd wox.core
go test -tags sqlite_fts5 -run '^$' -bench '^BenchmarkHTTPBatchEncoding$/^Standard$' -benchmem -benchtime=1x ./plugin/host/wasm
go test -tags sqlite_fts5 -run '^$' -bench '^BenchmarkHTTPBatchEncoding$/^Host$' -benchmem -benchtime=1x ./plugin/host/wasm
```
