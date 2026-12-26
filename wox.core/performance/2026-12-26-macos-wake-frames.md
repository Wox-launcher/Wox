# macOS launcher wake and first edit

**Decision** — Keep the three-surface limit. A short burst of edits can outpace WindowServer.
Only retry an ordinary frame that failed to acquire a background surface before encoding.
The [worker](../ui/runtime/internal/window/window_darwin.go) releases its renderer lock between attempts.
A synchronous resize can immediately replace the queued list and inherit its damage.

## Which frame was lost?

The [earlier search run](2026-12-26-macos-heap-search.md) started its frame sample after show.
Resetting metrics before the show request captured the initial synchronous submission before AppKit ordered the window.
Focus, a small status repaint and the first edit then triggered several more draws at 750 × 75 logical units.

In a separate 40-wake diagnostic run, all initial frames submitted. All five acquisition misses were asynchronous.
A temporary probe at [surface acquisition](../ui/runtime/internal/window/native_darwin.m) found two same-size surfaces
with zero presentation references but `IOSurfaceIsInUse` still true. The third retained a presentation reference.
Using either old buffer at this point could overwrite compositor-owned pixels.

Delaying partial repaints by 12 ms after show still produced seven misses in 36 attempts. Delaying all passive refreshes
also failed to prevent bursts of interactive updates. Both experiments were removed.
Reusing the built list after 2, 4 and 8 ms avoids rebuilding the widget tree on a transient miss.
Persistent pressure still restores the damage and schedules a redraw. A superseded edit counts as coalesced,
which is included in the aggregate dropped count even when the newer frame covers the old damage.

## Reproduction

2026-12-26, macOS 27.3 arm64, Go 1.26.5. Compare `9b861aa69` with the local worker change in optimized CGO builds
using `sqlite_fts5,wox_automation,wox_ghostty`. Both used a temporary Christmas date override and fresh copies of
the same local settings and cache. No debugger or native probes in the timed runs.

1. Run three pairs of fresh processes, baseline first in pairs 1 and 3. Wait three seconds after automation connects.
   For each activation, reset render metrics while hidden, request show and follow the
   [show readiness checks](../test/smokeperf/reference.go). Verify the input, visibility and a submitted frame.
   Immediately enter `1+1`, wait 85 ms after seeing current results, clear, wait 60 ms, read metrics and hide for 130 ms.
   Discard four warmups, then measure 20 activations per process.
2. In each process, show once per group of 20 searches. Shuffle five copies of `1+1`, `settings`, `wox`, `2+2`
   using Python seeds 123 through 126. Discard the first group. Poll `perf.query_state` at roughly 3 ms intervals.
   Sample main-process physical footprint on result readiness and 85 ms later, then clear and wait 35 ms.
3. Measure visible idle after another 650 ms, then hide. After the last group, verify the window remains hidden
   and sample at 10.6, 11.3 and 12 s. Extend the last pair to 31 and 36 s.
   Use the [macOS footprint counter](../util/processmemory/process_memory_darwin.go), excluding helpers.

## Three pairs

Pool 60 wake cycles and 180 shuffled searches per build. Times are median / nearest-rank P95 in ms.
Submission is the end of the native frame call, before display scanout. The activation transaction can still be open.
The first expanded result is the first submitted 750 × 177 frame after entering `1+1`.

| Metric | Before | After |
| --- | ---: | ---: |
| Show request to initial submission | 4.29 / 6.90 | 4.29 / 7.87 |
| Show request to verified visible and ready | 38.81 / 72.06 | 54.51 / 75.33 |
| First edit to expanded result submission | 8.03 / 12.22 | 8.33 / 15.81 |
| First edit to observed current result | 9.28 / 13.79 | 9.83 / 19.11 |
| Shuffled search to observed current result | 12.00 / 16.86 | 12.62 / 17.32 |
| Native encode and submit during searches | 2.15 / 5.87 | 2.14 / 5.54 |
| Initial submissions | 60/60 | 60/60 |
| Wake cycles, busy drops / coalesced frames | 15 / 1 | 1 / 16 |
| Shuffled searches, busy drops / coalesced frames | 1 / 0 | 0 / 8 |

Wake cycles recorded 465 → 450 built frames, including one still in flight at the new build's sampling cutoff.
Total drops including superseded frames changed from 16 to 17. The new worker avoids most forced redraws,
but these counts do not establish smoother animation. Search medians rose for both calculator inputs
(`1+1` 9.76 → 11.06, `2+2` 10.33 → 10.47) and list inputs (`wox` 14.25 → 14.65, `settings` 13.37 → 14.01).

Show readiness medians by pair were 64.85 → 63.20, 34.60 → 63.50 and 36.39 → 33.33 ms.
One wake in the second candidate process started at height 569 instead of 75. Keeping it preserves the whole series.
Excluding it yielded 53.72 / 75.33 ms for the candidate.

| Main-process footprint (MiB) | Before | After |
| --- | ---: | ---: |
| At search readiness, pooled median | 75.27 | 75.42 |
| Highest sample at search readiness | 82.83 | 87.75 |
| 85 ms after result, pooled median | 75.46 | 75.57 |
| Visible idle, median of nine samples | 70.10 | 70.42 |
| Hidden, median of three process medians | 60.05 | 64.45 |
| Hidden at 36 s, last pair only | 55.03 | 56.41 |

Hidden medians rose in all three pairs (63.11 → 64.45, 60.05 → 66.27, 56.55 → 57.52 MiB).
There is no evidence of a memory saving. The two 36-second measurements matched their respective 31-second samples.
The last pair ran regression tests during the baseline's hidden interval, so treat that comparison as indicative.

## Wake-only repeat

Repeat the identical activation phase in four fresh processes in baseline, candidate, candidate, baseline order.
All 40 measured activations per build started at height 75. Readiness went from 33.30 / 40.70 to 30.88 / 46.09 ms.
Busy drops went from 17 to zero, coalesced frames from zero to 13. The large median readiness increase in the first series
did not repeat. The P95 still increased.

Pooling just the activation phases gives 100 wakes per build. Every initial frame submitted.

| Metric | Before | After |
| --- | ---: | ---: |
| Initial submission (ms) | 4.98 / 6.90 | 4.50 / 7.45 |
| Verified visible and ready (ms) | 36.30 / 69.38 | 37.80 / 73.15 |
| First edit to expanded result submission (ms) | 7.99 / 11.91 | 8.16 / 13.24 |
| First edit to observed result (ms) | 9.11 / 13.79 | 9.20 / 15.54 |
| Built frames | 776 | 742 |
| Busy drops / coalesced frames | 32 / 1 | 1 / 29 |

## What did retrying save?

In a separate 40-activation candidate run including startup, a temporary per-frame counter recorded 18 distinct
frames that encountered a busy surface. A newer frame superseded 17 of them. One edit submitted under its original
frame ID 15.8 ms after the first miss. Most of the effect was carrying damage forward to the result resize.
The lack of a forced redraw does not imply that every intermediate edit reached the display.

[Window tests](../ui/runtime/internal/window/window_darwin_test.go) cover the retry budget, damage transfer, list recycling,
resize and hide. Targeted race checks passed. Next, separate time inside AppKit ordering and focus from the automation
round trips, and compare a single delayed retry with the short series on a workload where results arrive slowly.

[AppKit activation follow-up](2026-12-26-macos-launcher-focus.md) separates the initial submission, key-window notification and automation timings with the same retry policy on both sides.
