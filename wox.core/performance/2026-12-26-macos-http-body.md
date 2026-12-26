# Concurrent HTTP response reads on macOS

**Decision** — Keep the [new in-memory reader](../plugin/api_http.go) in
the shared synchronous plugin HTTP API. Both builds include the earlier
[WASM batch encoding change](2026-12-26-macos-wasm-http-batch.md).
All four large bodies lacked a positive Content-Length. Go 1.26.5's
`io.ReadAll` grows a list of chunks, joins them into a byte slice and
then the old caller copied that slice to a string. Binary responses also
needed a contiguous Base64 buffer.

Reuse a 32 KiB first block per active reader. Additional blocks stay local
to the read. After EOF, copy into an exactly sized string builder, using a
single Base64 encoder when needed. Small text responses need one copy out
of the reusable block. No body aliases the pool. Keep the raw-byte limit,
shared retained-byte budget, cancellation handling and cache streaming.

**Setup** — 2026-12-26, MBP-M3Max-01, Mac15,11, Apple M3 Max, 14 cores,
36 GiB, macOS 27.3 (26C62), arm64, 3456 × 2234 Retina, battery, Go 1.26.5.
Both builds used 55326d1a1 with the same local unified refresh, encoder
and instrumentation changes. Only B changed the reader. The disposable
launchers reported 2.5.5 for installed plugin compatibility.

**Reproduce** — Use optimized automation builds and one live profile
snapshot with the [macOS runner](macos/README.md). Align cache ages in
isolated copies so the same six requests are due. Keep real networking,
disable telemetry and isolate sync. Hide two seconds after readiness,
warm for ten seconds and sample 63 seconds per process in A, B, B, A order.
A preliminary probe with input and a different request count was separate.
Each measured run had 37 synchronous HTTP attempts, six WASM initialization
starts and 1,372,521 bytes returned across four bodies in the target batch.

| Launcher metric | A1 | B1 | B2 | A2 |
| --- | ---: | ---: | ---: | ---: |
| Hardware input detected | No | No | Yes | Yes |
| Go allocations during reads (MiB) | 5.22 | 2.75 | 6.14 | 4.54 |
| Physical peak during reads (MiB) | 85.08 | 83.95 | 87.85 | 91.88 |
| Hidden Go allocation (MiB) | 42.34 | 44.41 | 43.74 | 46.54 |
| Hidden physical peak (MiB) | 86.86 | 85.61 | 89.81 | 92.67 |
| Peak time (s) | 7.82 | 5.24 | 7.42 | 49.31 |
| Last three samples, median (MiB) | 70.69 | 74.74 | 76.30 | 78.83 |
| Scheduled callback (ms) | 3195 | 3200 | 3258 | 1464 |
| Last HTTP completion to callback return (ms) | 78.20 | 72.13 | 78.78 | 78.77 |

**Interpretation** — Sample physical footprint at 50 ms and event
boundaries. Sum Go TotalAlloc deltas over the union of the large batch's
`read_body` intervals. These counters include other work in the process.
Report the runs separately because there was input during the second pair.
In B2 another plugin completed a refresh while several bodies were being
read. A2 spent much less time waiting for HTTP. In B1 the 10–15 second
window alone allocated 2.90 MiB compared with 0.06 MiB in A1, long before
the target batch at 48 seconds. Three of four peaks also preceded the
batch. The measurements do not establish a consistent reduction in
end-to-end latency, total process allocations or sustained footprint.

**CPU controls** — Disable timeline collection, retain the same request and
initialization counts, and repeat in A, B, B, A order. All four runs detected
input. The first A process tree grew from three to seven processes around
30 seconds. Keep that sample separate. CPU uses user plus system time with
one logical core at 100%. The second pair also saw different background work.
There is no reliable CPU improvement in these observations.

| 63 seconds, timeline disabled | A1 | B1 | B2 | A2 |
| --- | ---: | ---: | ---: | ---: |
| Launcher CPU | 7.013% | 1.501% | 1.887% | 1.756% |
| Process tree CPU | 7.042% | 1.529% | 1.921% | 1.791% |
| Launcher Go allocation (MiB) | 193.25 | 55.32 | 56.90 | 44.28 |
| Launcher peak at 1 Hz (MiB) | 110.88 | 107.86 | 89.50 | 88.91 |

**Controlled replay** — Use the [HTTP benchmark](../plugin/api_http_body_test.go)
with four concurrent synthetic text responses sized to match the live reads
(113,760, 113,965, 373,479 and 771,317 bytes). Keep all four strings alive
through the join and use a shared batch budget. This isolates assembly from
the network, TLS, decompression and other plugins.

```sh
cd wox.core
go test -tags sqlite_fts5 -count=3 -run '^$' -bench '^BenchmarkHttpFetchBody$/./^Concurrent$' -benchtime=500ms -benchmem ./plugin
```

Across three runs the median fell from 4.24 to 2.61 MiB per batch, 109 to
57 allocations and 350 to 208 µs (348–370 and 194–215 µs). A first attempt
with 32 KiB overflow blocks used 33 allocations for 768 KiB of text, above
the old 27. Allowing 64 KiB blocks after the first two reduced that to 18.
The final block may have unused capacity until assembly finishes. Future
peak investigations should separate simultaneous WASM starts from reads
and compare matching input and helper activity.
