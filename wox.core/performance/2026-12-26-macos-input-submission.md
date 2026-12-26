# macOS input to first result frame

**Decision** — Keep the [homepage refresh policy](2026-12-26-macos-widget-reentry.md)
and both [query action optimizations](2026-12-26-macos-search-actions.md).
Skip redraws for [unchanged suggestions](../ui/launcher/completion.go) and
reduce how long a large background or border occupies the [Quartz renderer](../ui/runtime/internal/window/native_darwin.m).
Keep immediate text feedback, the existing flush policy and the synchronous resize frame.

## Why the earlier timing changed

The [automation observer](../ui/launcher/automation_perf.go) reads the retained
widget tree. During a synchronous resize, the main thread usually finishes
submitting the native frame before it services the next poll. At constant size,
the tree can be observable while the render worker is still drawing. Polls also
include transport, a 3 ms sleep and scheduling. Their difference from native
timing varies in both directions.

Replayed the first 160 searches with clears in two processes. Both included
the action changes. PID 7537 used the original widget cancellation policy and
PID 7182 kept the fix. Medians in ms are independent, so they do not add up.

| Interval | Original widgets | Fixed widgets |
| --- | ---: | ---: |
| Driver to observed result | 10.24 | 11.82 |
| Editor entry to first result submission | 8.53 | 9.13 |
| Editor entry to first Core flush | 2.44 | 2.57 |
| Response dispatch to UI callback | 0.01 | 0.01 |
| Invalidation through start of result frame | 0.86 | 0.85 |
| Result frame build | 0.79 | 0.84 |
| Native result frame encoding and submission | 3.73 | 4.03 |

For the 138 inputs with matching row counts, submission medians were 8.43 and
9.02 ms. In a separate fixed-rate block with clears the direction reversed
(8.88 to 8.31 ms). The prior change's apparent slowdown includes observation
timing. This comparison gives no evidence of a new two-millisecond wait in
the widget code. The old build also did much more work during the 160 clears
(101.75% vs 72.66% CPU). Clock frequency and core placement were uncontrolled.

## Renderer contention

An edit schedules text feedback immediately. If the query returns while the
old rows are being drawn, [the new list waits for the renderer](../ui/runtime/internal/window/window_darwin.go).
For a size change, applying bounds takes the same lock and renders the new size
on the main thread. A separate per-command trace (PID 8783) found median fill
and stroke costs of 0.86 and 0.57 ms on the result frame, 0.55 and 0.38 ms
on the text feedback frame during clears. Continuous input repaints more content.

The [completion reply](../ui/launcher/typed_query.go) also scheduled a redraw
when no suggestion was visible and none arrived, or the text editor had already
reused the same suffix. This can put another frame of old results ahead of the
new rows. Update the acceptance metadata every time the current query gets a
valid reply. Only repaint when the visible prefix or suffix changes, appears or
disappears. [Regression coverage](../ui/launcher/completion_test.go) includes
metadata-only changes and stale replies.

Quartz processes the bounding box of a rounded path even when the middle of a
thin stroke is empty. Use separate rectangular clips for the edges, preserving
the original curves. Use a straight center for opaque fills. The first prototype
changed antialiasing in 10 of 135 comparisons, including clipped paths and half-pixel
strokes. Discarded those measurements. Restrict the fast path to aligned,
untransformed, unclipped large shapes on integral scales outside composite groups.

The final helper matched the original path byte for byte in 2,650 deterministic
Core Graphics comparisons, including 978 fast-path draws. Cases included negative
origins, fractional scales, rotation, clips, fractional borders and translucent
paint. The [native damage test](../ui/runtime/internal/window/damage_darwin_test.go)
also compares a full frame with a partial repaint on a retained bitmap.

## Native input and result submission

Two processes per build, 75 native digit edits per process with a stable window
size. Both builds submitted a frame with current rows for all 150 edits. Times
below use pooled samples, in milliseconds. Each row has its own distribution.

| Interval, p50 / p95 | Before (9025, 12426) | After (13570, 13674) |
| --- | ---: | ---: |
| Text input to feedback frame | 4.66 / 10.87 | 4.10 / 6.90 |
| Text input to first Core flush | 2.95 / 9.34 | 2.59 / 5.53 |
| Response dispatch to UI callback | 0.02 / 0.07 | 0.01 / 0.06 |
| Result invalidation to build start | 0.14 / 0.37 | 0.14 / 0.26 |
| Build end to render worker start | 1.29 / 4.83 | 0.72 / 1.62 |
| Native result drawing and submission | 2.94 / 4.32 | 2.34 / 3.15 |
| Text input to first result submission | 7.91 / 18.12 | 6.59 / 10.25 |

The result list was ready while the first feedback frame was encoding in
128/150 and 132/150 edits respectively. Worker scheduling and rendering both
matter here. Core flush times varied too, so the entire p95 improvement cannot
be attributed to painting. After moving the repaint decision into the query
controller for testing, one more run (16527) submitted 75/75 native edits with
6.39/9.49 ms p50/p95.

## History replay

With the same 4,644 final rows across 160 searches with clears (PIDs 11596 and
13128), every first result frame involved a synchronous resize and submitted.
Median time from invalidation to the start of the build fell from 0.99 to
0.60 ms, and drawing from 4.17 to 3.30 ms. Input to first result p50/p95 fell
from 9.62/15.41 to 7.99/13.97 ms. Go allocation per cycle went from 7,099 to
6,863 KiB, object count from 35,278 to 35,430 and CPU from 74.31% to 72.16%.
In the next 120 fixed-rate clears p50/p95 went from 9.30/14.23 to 7.62/12.37 ms
and bytes from 4,908 to 4,728 KiB. CPU rose from 56.57% to 57.74%.

To control for process differences, toggle the original and changed paths in
one temporary build, in original, changed, changed, original order. Replay
identical inputs in each block. In PID 14996 use 80 searches with clears, 60
prefixes and 100 paced edits per block. All 160 searches per mode submitted
with the same 4,338 final rows. Of 160 completion callbacks in each mode, 144
had no hint before or after. Count extra submissions before results beyond the
first feedback frame per edit. These fell from 69 to 8. First result p50/p95
fell from 8.99/16.84 to 7.20/12.85 ms. The first block allocated more than the
last block in the same mode. Repeat after warming the exact set of searches.

### Warm, same-process comparison

PID 15890 used the same order. Warm up the next 80 searches from the replay
once, then alternate modes in four blocks. Each block has the same 80 searches
at 100 ms intervals, clearing at 70 ms, followed by 60 continuous prefixes.
Wait 45 ms after each observed completion in the prefix block. All 280 edits
per mode submitted at least one frame with current rows. Both modes had two
incomplete queries at the 58 ms check during clears. All four prefix blocks
ended with 5,517 result rows each.

| Metric | Search and clear, before → after | Prefix, before → after |
| --- | ---: | ---: |
| First result p50 (ms) | 7.54 → 5.90 | 13.26 → 11.21 |
| First result p95 (ms) | 11.88 → 9.53 | 26.50 → 25.80 |
| Extra pre-result frames | 79 → 7 | 44 → 4 |
| Main process CPU (% of one core) | 45.56 → 41.09 | 62.11 → 56.01 |
| CPU ms per edit | 45.59 → 41.12 | 44.07 → 40.27 |
| Go KiB per edit | 4,115 → 3,563 | 5,886 → 5,227 |
| Go allocations per edit | 27,921 → 26,953 | 32,939 → 30,022 |
| GC cycles | 73 → 64 | 68 → 59 |

The search and clear column includes the return to the homepage in resource
counters. The two changes were enabled together. These samples do not establish
an independent CPU saving for either change or a reduction in resident memory.

### Missing submissions

The continuous blocks were less reliable across launches. PID 13128 built
current results for all 120 prefixes, but only 66 had a recorded submission.
There were 75 background surface-busy drops in that interval versus one for
PID 11596. A retry or a newer edit may supersede a dropped frame. There is no
one-to-one mapping between drops and unsubmitted queries. Repeating the changed
build (15488) gave 120/120 and one drop, with a different foreground menu and
10,469 final rows instead of 9,575. The 220-edit paced blocks submitted
214/220 before and 185/220 and 216/220 after. In PID 14996 coverage was 91/120
versus 101/120 for prefixes and 185/200 versus 168/200 for paced edits. Omit
these blocks from the speed and resource comparison to avoid rewarding lost work.

**Next check** — Trace each of the [three surfaces](2026-12-26-macos-wake-frames.md)
through asynchronous presentation and compositor release in a sustained busy
interval. Match window visibility and the foreground application. Keep the
existing surface limit and retry policy until that evidence is available.

## Reproduction

- 2026-12-26, macOS 27.3 arm64, Go 1.26.5. Build revision `f749cef31` plus
  the local action and widget changes, with and without both UI changes.
  Use CGO, `sqlite_fts5,wox_automation,wox_ghostty` and `-X wox/util.ProdEnv=true`.
  Use separate copies of one local snapshot, restoring 44,007 file index
  entries and indexing 290 apps. Leave the running launcher alone. Use private
  automation sockets with sync and telemetry disabled. Safari bookmarks were
  unavailable and the existing developer API port was occupied. No result actions.
- Follow the [widget replay](2026-12-26-macos-widget-reentry.md#controlled-replay)
  with fresh history, the four chart timestamps set to 39 seconds before launch
  in the copies, the same shuffle and a 40-query warm-up. Measure 160
  searches with clears, 120 fixed-rate clears, a 3 s pause, 120 continuous
  prefixes and 220 edits at 80 ms intervals. Read Go TotalAlloc and Mallocs
  and launcher user plus system CPU time around each block. One logical core
  equals 100%. Helpers, external hosts and the driver are outside these counters.
- Use the same temporary in-memory timestamps for both builds. Link editor
  entry, Core start, first flush, UI dispatch, row publication, frame build,
  encoding start and successful native end-frame return by query ID. Keep
  the first frame with current rows separate from the earlier input-only frame.
  A successful return measures submission before compositor scanout. Exclude
  edits without a recorded submission from latency percentiles and keep them
  in resource totals. Use nearest-rank percentiles.
- For native typing, target only the test PID with Core Graphics key events.
  Clear, seed an arithmetic query and append five digits, waiting 85 ms after
  each visible result. Drop two of 17 groups per process. Start timing inside
  the [text input handler](../ui/launcher/app.go). This excludes OS key delivery.
