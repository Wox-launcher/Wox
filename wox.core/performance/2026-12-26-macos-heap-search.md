# Why hidden footprint stayed high and search timings disagreed on macOS

**Decision** — Keep the 10- and 30-second cleanup stages. Reduce repeated permission checks, reuse short text layouts and discard queued frames on focus loss.
Keep the [earlier icon and display list changes](2026-12-26-macos-untagged.md). Native frame times improved consistently. Hidden footprint varied in both directions.

## Setup

2026-12-26, macOS 27.3 arm64, Go 1.26.5, optimized CGO builds with `sqlite_fts5,wox_automation,wox_ghostty`, no Delve.
Both builds started from `c9bd93182` with local changes including the earlier icon and display list work.
Each process used an isolated copy of the same local data and caches with Christmas animation enabled by a date override.
Only main-process physical footprint is reported. The exact working trees and temporary instrumentation were not archived.

## Did Go release pages?

In a standalone Go program, touch each page of a 32 MiB array, drop the reference, call `debug.FreeOSMemory` and read physical footprint
with `proc_pid_rusage` after 100 ms. Run `/usr/bin/true` via `os/exec` at the indicated point and wait for exit. Repeat allocation and release without a child.

| Child launch in first cycle | After first release (MiB) | After second release (MiB) |
| --- | ---: | ---: |
| None | 4.92 | 5.27 |
| Before allocation | 4.38 | 4.48 |
| After touching pages | 34.02 | 6.02 |

In the last case HeapAlloc fell to 0.28 MiB and HeapReleased rose by about 32 MiB on the first release.
Go's `MADV_FREE_REUSABLE` call and an immediate drop in macOS footprint can diverge. Child launch timing mattered in this probe.
It does not establish how much of Wox's footprint is due to child launches.

In a separate Wox run with `GODEBUG=scavtrace=1`, issue 40 searches, settle on the homepage for 750 ms and hide.
Both forced scavenges ran. From second 9 to 36, HeapAlloc fell from 12.03 to 7.72 MiB, HeapReleased rose from 10.58 to 15.19 MiB,
and physical footprint fell only from 64.61 to 64.44 MiB. At 36 seconds the old process used 60.89 MiB with 7.67 MiB of HeapAlloc.

## Which work could we avoid?

- [Doctor checks](../ui/doctor_toolbar.go) now wait 350 ms after clearing input on macOS. A superseding query or hidden launcher skips the check.
  Opening the window still checks immediately. Polling children every 5 ms during the 40 searches observed 11 permission helpers before and one after.
  The new build started a second helper after settling. These counts are lower bounds.
- [CoreText](../ui/runtime/internal/window/native_darwin.m) reuses up to 64 short lines per window keyed by text, resolved font and color.
  In separate 60-query diagnostic runs, median text drawing fell from 1.36 to 0.54 ms. The candidate also included an experimental toolbar background change.
  Background time went from 1.29 to 1.36 ms and that change was dropped.
- [Focus loss](../ui/runtime/internal/window/window_darwin.go) now discards pending and spare display lists as explicit hide does.
  [Window tests](../ui/runtime/internal/window/window_darwin_test.go), [pixel comparisons](../ui/runtime/internal/window/text_darwin_test.go)
  at 1×, 1.5× and 2×, [Doctor cancellation](../ui/doctor_toolbar_darwin_test.go) and targeted race checks passed.

## Repeated launches

Run four pairs of fresh processes, baseline first in pairs 1 and 4. Each PID runs ten cycles of `1+1`, `settings`, `wox`, `2+2`, including the first query.
Wait 85 ms after seeing results, clear, then wait 35 ms. Measure visible idle after 650 ms and hidden footprint at 10.6, 11.2, 12 and 14 seconds.
Use the median of per-process medians for memory. Pool the 160 queries per version for latency.
Search ends when automation sees a current result, including a roughly 3 ms polling interval. Native time covers encoding and submission of presented frames.

| Metric | Before | After | Across pairs |
| --- | ---: | ---: | --- |
| Search P50 / P95 (ms) | 14.95 / 25.62 | 13.80 / 23.46 | Both lower in 3 of 4 |
| Native P50 / P95 (ms) | 3.10 / 5.94 | 2.46 / 5.51 | Both lower in 4 of 4 |
| Settled result (MiB) | 72.09 | 72.86 | Lower in 2 of 4 |
| Visible idle (MiB) | 66.13 | 67.04 | Lower in 1 of 4 |
| Hidden idle (MiB) | 61.80 | 62.29 | Lower in 2 of 4 |
| Dropped frames, total | 8 | 10 | Lower in 1 of 4 |

## Contrary evidence and next check

In a separate 40-query warm-up plus 100 shuffled searches per build, hidden footprint fell from 62.16 to 58.60 MiB.
Search P50 rose from 13.28 to 13.66 ms, P95 fell from 19.32 to 17.91 ms, CPU time rose from 7.63 to 7.90 seconds and GC stayed at 82 cycles.
Both long-list query medians improved while both calculator medians increased. Report query families alongside the mixed median.
The new process was 4.41 MiB below its 40-query baseline after 140 queries and 1.59 MiB below its first closed-Settings sample after 16 cycles.
Neither series showed sustained growth. These samples cover the parent only.

To check the earlier regression, match the first nonempty result to its frame ID in four diagnostic builds. Each ran 60 searches with identical query order.
Keep Doctor and text changes constant. Measure from input to the native presentation callback, before display scanout.

| Icon optimization | List reuse | First frame P50 / P95 (ms) | Go allocation (MiB) |
| --- | --- | ---: | ---: |
| Off | Off | 13.19 / 17.52 | 213.20 |
| On | Off | 11.58 / 18.69 | 220.64 |
| Off | On | 12.28 / 16.49 | 190.06 |
| On | On | 12.50 / 16.43 | 183.88 |

List reuse reduced allocation and P95 in both comparisons. One process per combination leaves the original P50 regression unexplained.
In the warmed series, all recorded drops (2 before, 5 after) occurred on the first 750 × 75 input-only frame with surface backpressure.
Next, trace surface availability at window expansion separately from first-result delivery. The repeated-launch series recorded only total drops.

[Follow-up on wake frames](2026-12-26-macos-wake-frames.md) moved the counter reset before show. The first recorded input-only frame in the warmed series could already be a later repaint.
