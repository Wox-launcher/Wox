# Windows hidden memory and file counts

Keep the segment heap and lazy retention of plugin tool validators.
In the [final optimized pair](#isolated-launcher-replay) the launcher
used 3.19 and 6.72 MiB less private working set after two separate hides.
The live debug session still ran the original executable. The 70 MiB
target remains unverified with the full background workload.

Use the existing directory ordinals for [file count reconciliation](../util/filesearch/column/store.go).
Keep the [hidden cleanup schedule](../ui/README.md#windows-hidden-memory-lifecycle).
The recount explains some temporary allocation. Its effect on the launcher's
settled private working set remains unmeasured.

## Running launcher

On 2026-12-30, WIN-155H-01, Core Ultra 7 155H, 32 GiB, Windows 11 build
26300, 1920 × 1200, WARP. Power source and effective DPI were not recorded.
PID 9644 ran `837aa7b85`, Go 1.27.3 windows/amd64, `all=-N -l`,
`sqlite_fts5,wox_automation,wox_ghostty`, 512 KiB heap sampling. Debug heap
mode was unknown. The launcher had been running for 37 minutes with normal
background activity and an illustrated theme. No restart, forced GC, injected
queries or Settings cycles. Exclude helpers and the index service.

From 16:23:23 to 16:25:23 sample `window.state` for primary,
`perf.runtime_stats` and private commit every five seconds. All 25 samples
were hidden. The latest preceding hide in the log was at 16:18:59.

| MiB | First | Minimum | Median | Maximum | Last |
| --- | ---: | ---: | ---: | ---: | ---: |
| Private working set | 86.94 | 86.55 | 94.86 | 106.80 | 86.55 |
| Private commit | 156.39 | 155.02 | 165.57 | 177.52 | 155.02 |
| Go HeapAlloc | 29.18 | 28.51 | 35.08 | 46.58 | 28.90 |

The process used 4.17 CPU seconds in 120 seconds. No sustained growth
in this interval. The [December 26 WARP run](2026-12-26-windows-render-idle.md)
reached 71.0 MiB at 46 seconds with an optimized executable, different
display and a controlled workload. These runs cannot isolate a code regression.

Outside the series, compare `perf.memory_snapshot` profiles at 16:22:03
and 16:25:36 using `go tool pprof -alloc_space -base`. Sampled allocation
included widget refresh (45.2 MiB), NTFS replay (35.5 MiB), scheduled tasks
(27.7 MiB) and recounting visible entries (16.8 MiB). Profiling itself
allocated memory. These cumulative values do not measure retained objects.
The first profile attributed 3.5 MiB of in-use samples to decoration
preparation and 3.2 MiB to v3 theme parsing. The second native snapshot
found 47.8 MiB in Go arenas, 28.6 MiB in Windows heaps including 13.4 MiB
free, 9.7 MiB in other private allocations and 1.0 MiB in thread stacks.

## Isolated recount

Compare `1d6507835` with the local change, optimized Go 1.27.3.
Run `go test ./util/filesearch/column -run '^$' -bench '^BenchmarkCountVisibleEntries$' -benchmem -benchtime=5x -count=3`.
The [synthetic snapshot](../util/filesearch/column/maintenance_test.go)
has 200,000 directories with nine files each and one deleted directory.
Median time fell from 64.94 to 20.30 ms and allocation from 9.02 to
0.20 MiB per call. Both counted 1,799,991 files and 1,999,990 entries.
A temporary comparison with the previous traversal agreed on 50,000
seeded combinations of parent changes, missing IDs, deletions and cycles.

In separate test processes with `GOGC=50`, construct the same columns in
memory, wait 300 ms and sample Windows counters immediately before and
after one recount. Run old/new, new/old, old/new (PIDs 8208/21644,
16080/28388, 25916/15100). No collections occurred during the call.
Private working set increased by 12.29–12.34 MiB before and 2.59–2.61 MiB
after. Private commit increased by 9.04–9.11 and 0.13–0.22 MiB respectively.
These deltas include first touches of the synthetic arrays. A mapped
index can fault in clean directory pages and journal edges still require
ID lookups. Compare identical profiles, build flags, display, theme and
journal activity across several five-minute reconciliation intervals
before assigning a steady-state saving to the launcher.

## Retained allocations after a long hide

PID 9644 was still hidden about 21 minutes after dismissal. A separate
snapshot attributed 49.26 MiB to Go arenas and 31.84 MiB to native heaps,
including 13.14 MiB of resident free ranges. The in-use profile attributed
about 2.5 MiB to tool registration. Seven more hidden samples at five-second
intervals from 16:56:26 to 16:56:56 ranged from 86.24 to 93.73 MiB of
private working set. HeapAlloc rose from 27.86 to 36.84 MiB and fell to
32.05 MiB while private working set stayed high.

Keep the [Windows segment heap](../resource/wox.exe.manifest) for native
allocations and [defer keeping tool validators](../plugin/plugin_tool_schema.go)
until first use. The [manifest setting](https://learn.microsoft.com/en-us/windows/desktop/sbscs/application-manifests#heaptype)
applies at process startup. A segment heap snapshot reported zero free
ranges. Heap enumeration can differ across allocators, so compare the OS
private working set and private commit directly. No working set eviction,
additional forced GC or change to the 10/30/35-second cleanup schedule.

### Registration and first use

Keep the manifest in memory. Register 51 synthetic tools with 10 optional
string inputs and 12 optional string outputs each. In a standalone optimized
Go test process, measure the HeapAlloc delta across registration after GC
at both boundaries. List the catalog ten times, then invoke every tool twice
through the in-process manager, once per pass. Use three fresh processes
per version in old/new, new/old, old/new order.

| Median per run | Before | After |
| --- | ---: | ---: |
| Extra live Go heap after registration (MiB) | 2.074 | 0.331 |
| Registration (ms) | 71.62 | 61.26 |
| Listing all tools (ms) | 1.87 | 1.45 |
| Mean first call per tool (ms) | 0.014 | 0.273 |

Some fast passes were below timer resolution. Interpret first use as a
roughly 0.3 ms cost for these schemas. Each contract is still checked at
registration. Store the normalized catalog JSON and the original validated
JSON because serializing a typed schema may drop an empty enum. Concurrent
first calls share one validator. Savings shrink as more tools are used.

### Isolated launcher replay

Same machine, display, Go version and tags as above. Use optimized development
builds of `1d6507835` with the local recount in both versions. Regenerate
the Windows resource with the same version and icon. Use a fresh isolated
user directory per launch, WARP, `_NO_DEBUG_HEAP=1`, 512 KiB heap sampling
and the same 1,254,521-byte illustrated theme. Disable onboarding, telemetry,
updates, external plugins and desktop integration in temporary test builds.
No full file index, personal settings or live widget workload. Add the 51
synthetic tools through manifest registration. Only measure the launcher.

Wait three seconds after automation is ready, show for 750 ms, then repeat
`1+1`, `settings`, `wox`, `readme` ten times. Poll the first visible result
or completion every 6 ms. Wait 155 ms, sample, clear and wait 75 ms.
After two seconds idle, hide and sample at 2, 13, 32, 37, 45, 47 and 49 s.
Use the median of the last three samples. Show again, wait 80 ms, repeat
three groups of four queries and hide again. Finally time show through
the first calculator result. Never execute a result.

Early row counts varied as startup work completed. All four optimized
launches returned 1, 13, 80 and 4 rows throughout the second block. Build
and test work overlapped some intervals, so latency and CPU are descriptive.
The first candidate used just catalog JSON. The reverse-order run also kept
the original validator input to preserve empty constraints.

| Build in launch order (PID) | Visible after 40 (MiB) | Hidden after 40 (MiB) | Hidden after 12 more (MiB) | Show / through result (ms) |
| --- | ---: | ---: | ---: | ---: |
| Before (27324) | 86.46 | 54.21 | 54.48 | 36 / 71 |
| First candidate (3284) | 80.69 | 48.86 | 49.30 | 29 / 70 |
| Final (5568) | 79.27 | 50.83 | 51.21 | 42 / 77 |
| Before (8740) | 90.58 | 54.02 | 57.93 | 42 / 90 |

In the final pair, hidden private commit fell from 105.35 to 101.97 MiB
and from 109.51 to 102.64 MiB. HeapAlloc fell from 16.88 to 15.05 MiB
and from 21.80 to 14.90 MiB. The high second baseline makes 6.72 MiB an
optimistic estimate. First result p95 for the 12 warm searches went from
34 to 37 ms and 39 to 55 ms (nearest rank, the maximum of 12). Launcher
CPU for the first block rose from 30.94 to 38.69 seconds in the first
pair and fell from 44.27 to 32.38 in the reverse pair. These runs do
not establish a speed improvement.

### Debug build check

Repeat the first block only with `-gcflags="all=-N -l"` in both builds,
without attaching a debugger. Old PID 22368 and final PID 22024 used
86.80 and 81.63 MiB while visible. Median hidden private working set
fell from 53.71 to 48.70 MiB, commit from 105.49 to 100.07 MiB and
HeapAlloc from 16.91 to 15.00 MiB. First result p50/p95 went from
32/40 to 32/39 ms. One wake per process took 40/32 ms to show and
92/73 ms through the calculator result. Early row counts varied here too.

The isolated baseline remains well below the running launcher even with
debug flags. To evaluate the 70 MiB target, compare the same full workload
before and after a normal rebuild and restart. Match the theme, widget
activity, index state and uptime, then sample across multiple background
reconciliation intervals. Do not add the recount allocation reduction to
the private working set delta.

### Other candidates

Before adding synthetic tools, run just the first 40 searches. Default
heap (PID 5696) settled at 50.57 MiB. The initial segment heap prototype
(9884) reached 48.47 MiB. That prototype used a minimal Windows resource,
so repeat with complete resources in the paired tests above.

Dropping decoded motion plans on hide (32336) reached 48.82 MiB, but
show went from 38 to 106 ms and show through the first result from 73 to
144 ms. Keep the plans to avoid rebuilding the drawing on the wake path.
