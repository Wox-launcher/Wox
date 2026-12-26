# macOS search response and homepage action costs

**Decision** — Keep both [Core changes](../plugin/manager.go) from the
[built-in query audit](2026-12-26-macos-builtin-queries.md). Empty plugin replies still
resolve layout, empty state and query context. They skip default actions. The first
eligible result loads [homepage membership](../setting/homepage.go) once per execution
using the search context. Subsequent action updates read current membership separately.

## Results

Each cell compares the baseline with the change. The last column uses medians of the
three process values. First result means a visible row belonging to the current query
in the retained UI frame. Completion requires that frame to reflect the finished query.
Plugin span runs from the first plugin start log to the last finish log, at millisecond
resolution. The empty job mean covers start to finish logs for plugins returning no rows.

| Metric | Pair 1 | Pair 2 | Pair 3 | Median |
| --- | ---: | ---: | ---: | ---: |
| Complete text, first result P50 (ms) | 13.38 → 11.57 | 12.18 → 9.58 | 11.60 → 9.63 | 12.18 → 9.63 |
| Complete text, first result P95 (ms) | 23.33 → 20.96 | 18.58 → 17.28 | 16.90 → 14.88 | 18.58 → 17.28 |
| Complete text, completion P95 (ms) | 23.33 → 20.96 | 18.58 → 17.28 | 16.90 → 14.88 | 18.58 → 17.28 |
| Prefixes, first result P50 (ms) | 13.27 → 9.38 | 12.08 → 7.83 | 12.10 → 7.32 | 12.10 → 7.83 |
| Prefixes, first result P95 (ms) | 25.31 → 26.27 | 24.12 → 23.68 | 23.57 → 23.75 | 24.12 → 23.75 |
| Prefixes, completion P95 (ms) | 34.12 → 34.79 | 36.35 → 32.94 | 32.98 → 32.27 | 34.12 → 32.94 |
| Empty job mean, complete text (ms) | 1.79 → 0.25 | 1.69 → 0.24 | 1.65 → 0.22 | 1.69 → 0.24 |
| Plugin span P50, complete text (ms) | 5 → 2 | 5 → 2 | 5 → 2 | 5 → 2 |
| Plugin span P50, prefixes (ms) | 8 → 3 | 8 → 3 | 8 → 3 | 8 → 3 |

All 19 built-ins started for each input. For 1,395 paired observations across completed
text and prefix replays, the per-plugin row counts agreed in all 26,505 comparisons. This
does not check row ordering. The prefix P95 moved in both directions between pairs.
[Media Player](../plugin/system/mediaplayer/mediaplayer.go) finished last in five prefix
searches per process with more than 40 ms from start to finish. [URL](../plugin/system/url.go)
also appeared in the slow tail. Investigate these separately from default actions.

The next table uses a separate fixed-rate block with no clears between edits. CPU counts
user and system time of the launcher process via getrusage, with 100% representing one
logical core. It excludes the driver, plugin hosts and helper processes. Allocation figures
are differences in Go TotalAlloc and Mallocs divided by 220 edits. They include the UI,
background work and automation. Physical footprint is a point-in-time macOS reading.

| Metric | Pair 1 | Pair 2 | Pair 3 | Median |
| --- | ---: | ---: | ---: | ---: |
| Process CPU (% of one core) | 97.11 → 50.23 | 101.09 → 51.61 | 92.46 → 54.16 | 97.11 → 51.61 |
| CPU ms per edit | 77.70 → 40.19 | 80.88 → 41.29 | 73.98 → 43.33 | 77.70 → 41.29 |
| Go KiB per edit | 4,327 → 4,121 | 4,097 → 3,783 | 4,149 → 3,774 | 4,149 → 3,783 |
| Go objects per edit | 33,225 → 27,358 | 31,758 → 25,608 | 31,782 → 25,774 | 31,782 → 25,774 |
| GC cycles per block | 96 → 90 | 89 → 84 | 88 → 85 | 89 → 85 |
| Homepage reads per block | 3,757 → 249 | 3,768 → 247 | 3,770 → 258 | 3,768 → 249 |
| End-of-block physical footprint (MiB) | 207.4 → 207.6 | 210.0 → 206.2 | 210.0 → 204.8 | 210.0 → 206.2 |
| Hidden CPU (% of one core) | 0.50 → 0.48 | 0.47 → 0.43 | 0.51 → 0.51 | 0.50 → 0.48 |

The fixed block used about 47% less CPU time per edit and 9% less allocation by volume.
The initial batches perform zero or one homepage read per search. The counter includes
later action updates, so the total can exceed 220. Hidden CPU was similar. The footprint
difference varied across pairs and does not establish a retained-memory improvement.

## Clearing the input

The full text latency block repeatedly displayed the homepage. It showed a separate
regression in whole-process allocation. Keep both measurements when evaluating this change.

| Metric | Pair 1 | Pair 2 | Pair 3 | Median |
| --- | ---: | ---: | ---: | ---: |
| Go KiB per search and clear | 6,670 → 10,051 | 6,551 → 10,472 | 9,304 → 10,438 | 6,670 → 10,438 |
| GC cycles per block | 245 → 348 | 238 → 380 | 335 → 376 | 245 → 376 |
| Process CPU (% of one core) | 98.35 → 96.97 | 94.28 → 102.08 | 112.70 → 102.68 | 98.35 → 102.08 |
| Homepage reads per block | 5,889 → 375 | 5,886 → 351 | 5,883 → 360 | 5,886 → 360 |

From the first measured search to the first prefix, the three baseline logs recorded
0, 0 and 223 third-party initialization starts. The changed runs recorded 424, 345 and 344.
Both builds also had 344 Node.js connection failures per run in this window. Each fixed
block recorded three initialization starts and zero connection failures. These are
concurrent observations. They do not establish which change in timing caused extra starts.

**Allocation profiles.** Use separate processes with `GODEBUG=memprofilerate=16384`
(PIDs 95059 and 95593). Take deltas of cumulative pprof alloc_space and alloc_objects
after warm-up, 180 search-and-clear inputs, and the fixed 220-edit block. In the fixed
block, cumulative response finalization went from about 1,274 to 957 KiB per edit
(11,699 to 6,906 objects). The homepage lookup within it fell from about 291 to 18 KiB
(4,235 to 263 objects). Stack totals overlap. In the search-and-clear block both builds
recorded one third-party initialization start before continuous input. Whole-process
allocation then fell from 6,906 to 6,439 KiB per cycle. This profiled run did not reproduce
the extra initializations seen in the timing runs.

A second replay with lighter sampling (`GODEBUG=memprofilerate=262144`, PIDs 96628
changed and 97374 baseline) used three consecutive 110-query blocks, clearing after each
input. In the changed run, [widget refresh](../plugin/widgets.go) entered process activation
and [WASM loading](../plugin/host/wasm/host.go). The WASM loader accounted for about
3,538, 3,377 and 3,418 KiB per cycle, respectively, including wazero compilation.
The baseline showed the same path at 2,211, 3,357 and 3,450 KiB per cycle. In blocks
two and three, each version logged 110 third-party initialization starts per block.
Total Go KiB per cycle fell from 10,976 to 10,599 and from 11,138 to 10,739. This
supports a separate widget cost that varies with the number of activations.

**Next check** — Trace [widget refresh deadlines and cancellation](../plugin/widgets.go)
and [on-demand retirement](../plugin/process_lifecycle.go) per owner across short returns
to the homepage. Identify why a canceled or repeated refresh can cause another activation.
Keep the existing widget and plugin lifetime policies unchanged in this comparison.

The [homepage return investigation](2026-12-26-macos-widget-reentry.md) held both
action changes constant and traced the repeated starts to cancellation before
the widget service could record a new refresh timestamp.

## Reproduction and limitations

- 2026-12-26, macOS arm64, Go 1.26.5. Compare revision `f749cef31` with the two local changes.
  Build with CGO, `sqlite_fts5,wox_automation,wox_ghostty` and `-X wox/util.ProdEnv=true`.
  The same temporary overlays count calls at the SQLite reader and expose Go and process
  counters. Omit the smoke fixtures and keep synchronization disconnected and telemetry off.
- Use a fresh isolated copy of one live SQLite backup, plugin data, themes, preferences,
  caches and file index for each process. Each loaded 44,681 file records and 290 apps. The running Wox retained its
  normal permissions. The test copies lacked browser bookmark access and could not bind
  the live developer API port. They received input through their own local automation sockets.
- Run baseline/change, change/baseline, baseline/change. PIDs in order were 89729, 90625, 91563, 92405, 93264 and 94170. Warm each process
  with 40 completed queries, hide for ten seconds, then show it again. No profiling during
  timing. No result actions were executed by the replay.
- Filter the local history for unscoped text with no refinements or context data. Use 317 short
  letter or CJK tokens and 28 arithmetic, unit or alphanumeric inputs. Shuffle with Python
  Random(47), then sample 30 ASCII tokens of at least four characters from the original list
  for the first four prefixes of each. These inputs come from a new snapshot. Compare only
  within this series.
- For 345 complete texts, poll [automation state](../ui/launcher/automation_perf.go) with a
  3 ms sleep between calls. Wait for a new query ID, matching text and a completed frame.
  Hold 35 ms, clear, wait 30 ms. Repeat for the 120 prefixes with a 45 ms hold and no
  intermediate clears. Use nearest-rank percentiles. Polling includes RPC and scheduling time.
- For CPU and allocations, issue the first 100 texts followed by the 120 prefixes at 80 ms
  intervals, sampling the state once at 67 ms. A later edit may supersede unfinished work.
  All six blocks started 220 searches and each had six missing Media Player finishes.
  Five input intervals overran in the first changed run, with a maximum overrun of 119 ms.
  Neither of the other two pairs had an overrun and both confirmed the CPU reduction. Hide for one second and sample five seconds of background CPU. This short
  window does not measure steady-state memory after idle cleanup.
