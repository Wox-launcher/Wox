# Repeated WASM starts on homepage return

**Decision** — Keep both [search action changes](2026-12-26-macos-search-actions.md).
Change the [homepage refresh lifetime](../plugin/widgets.go) without changing the SDK,
plugin code, WASM idle policy or desktop refresh clock.

Clearing the query exposes the cached homepage. Once the four charts were due,
each clear started one shared provider batch. Typing again canceled it, discarded
its response and released its claims before either a success timestamp or a retry
deadline could be recorded. The on-demand runtime retired. The next clear still
found the same cards overdue and loaded the same plugin again.

Show cached cards immediately and wait out the remaining 250 ms query quiet period
before automatic open work. Background scheduling still checks each card's grant.
An automatic batch may survive leaving the homepage only if every member can run
in the background. Revoking permission cancels the batch. Canceled replies cannot
overwrite a later request. Manual and resize dispatch bypass the quiet period.

## Natural replay

Two runs per build, with the original refresh timestamps. For each run, measure
345 searches with a clear after every input. The first baseline hit an overdue
chart. In the second it already had a fresh snapshot. The delay until a card is
due strongly affects allocation totals.

| Metric | Before (PIDs 99043, 220) | After (PIDs 1987, 2275) |
| --- | ---: | ---: |
| WASM initialization starts | 344, 0 | 0, 0 |
| Open requests for the zero-interval Node.js provider | 345, 345 | 0, 0 |
| Completed frame p50 (ms) | 9.95, 9.82 | 10.63, 10.50 |
| Completed frame p95 (ms) | 17.06, 18.55 | 17.05, 16.83 |
| Go allocation (KiB per search and clear) | 10,226, 6,001 | 5,764, 5,811 |
| Main process CPU (% of one core) | 102.87, 78.35 | 67.41, 66.61 |
| GC cycles | 380, 234 | 220, 224 |

The next 120 prefix edits without clears had completion p95 of 37.33 and 34.65 ms
before, 30.36 and 30.40 ms after. The following 120 fixed-rate clears still
started three WASM plugins per changed run, including a successful chart update.
During 220 continuous fixed-rate edits, CPU ranges overlapped (53.40–56.15%
before and 52.56–56.20% after).

## Controlled replay

In each disposable copy set only the four chart timestamps to 39 seconds before
launch. Their 60 second interval expires during rapid clears. Run the first
160 completed searches, then the next 120 inputs at 100 ms intervals, clearing
at 70 ms. Stay on the homepage for three seconds to include the final refresh.
Compare initialization, CPU and allocation over all 280 cycles including that
settling period. Latency covers the first 160 searches only.

| Before → after | Pair 1 | Pair 2 | Pair 3 |
| --- | ---: | ---: | ---: |
| Launch order (PID) | 2594 then 3291 | 4121 (after) then 4325 | 5062 then 5710 |
| Chart load entries | 125 → 1 | 255 → 1 | 251 → 1 |
| Chart initialization starts | 125 → 1 | 253 → 1 | 251 → 1 |
| Canceled chart batches | 124 → 0 | 254 → 0 | 250 → 0 |
| All WASM initialization starts | 125 → 1 | 254 → 1 | 252 → 2 |
| Main process CPU (% of one core) | 71.20 → 57.85 | 85.24 → 59.67 | 84.64 → 60.08 |
| CPU ms per cycle | 73.04 → 59.84 | 89.64 → 61.71 | 86.93 → 62.18 |
| Go KiB per cycle | 7,960 → 5,782 | 9,879 → 5,770 | 9,770 → 5,743 |
| Go allocations per cycle | 48,240 → 33,471 | 62,716 → 33,487 | 62,289 → 33,497 |
| GC cycles | 246 → 186 | 301 → 184 | 297 → 182 |
| Completed frame p50 (ms) | 9.09 → 11.26 | 9.34 → 11.26 | 9.94 → 11.68 |
| Completed frame p95 (ms) | 13.00 → 20.45 | 17.77 → 17.29 | 14.13 → 16.91 |

All six processes accepted one chart batch. In the last changed run a read-only
check confirmed all four stored snapshots and four newer timestamps. One other
provider timed out during startup in pair 2. Ordinary scheduled loads can still
occur independently. In pair 1 an old-build request completed between the two
blocks, ending the repeated starts early.

The foreground app changed the [Menus](../plugin/system/menus_darwin.go) result
count in pair 1 (919 → 174). In pairs 2 and 3 each run had 4,380 completed-frame
rows and 3,040 plugin completions across 160 searches. Pooling those two pairs
gives 84.94% → 59.87% CPU, 9,824 → 5,757 KiB per cycle and 62,502 → 33,492
allocations per cycle. The fixed-rate block overran four intervals before and
none after. In the separate latency block, p50 rose from 9.62 to 11.53 ms and
p95 from 15.93 to 17.29 ms. The median span from first plugin start to last
finish stayed at 2 ms. Its p95 moved from 6–7 to 8 ms.

**Tradeoff and next check** — Cached cards remain visible while an automatic open
waits. The change reduces repeated activation and CPU usage. Search latency did
not improve consistently. Trace input dispatch through the first rendered frame
with a fixed foreground application to separate plugin cost, UI scheduling and
the polling interval. Allocation totals do not establish a steady-state memory saving.

The [input to submission follow-up](2026-12-26-macos-input-submission.md) timed
the result frame inside the launcher and compared it with the polling endpoint.

## Reproduction

- macOS arm64, Go 1.26.5, revision `f749cef31` with both local search optimizations
  in both builds. Use CGO, `sqlite_fts5,wox_automation,wox_ghostty` and
  `-X wox/util.ProdEnv=true`. Use the same temporary automation and logging overlays.
  Count [load entries](../plugin/host/wasm/host.go), [initialization starts](../plugin/plugin_loader.go),
  provider requests, canceled replies and accepted snapshots separately. Starts
  count calls into initialization. A load can be canceled before that point.
- Use fresh copies of one local database, installed plugins and caches. Restore
  43,287 index entries and index 290 apps. Omit smoke fixtures, disconnect sync,
  disable telemetry, use private automation sockets and execute no results.
  The existing developer port was occupied and Safari bookmarks were unavailable.
- Follow the [search replay](2026-12-26-macos-search-actions.md#reproduction-and-limitations)
  input selection, shuffle, warm-up (40 searches, hide ten seconds), 3 ms polling,
  35 ms hold and 30 ms clear. Only count a current query's completed frame.
  Wall time includes automation. Read Go TotalAlloc, Mallocs and NumGC deltas and
  process user plus system time with [getrusage](../ui/automation/soak_unix.go).
  Counters cover the whole launcher including UI, embedded WASM and trace logging.
  They exclude the driver, external hosts and helpers. No forced GC.
