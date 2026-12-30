# Holiday decoration startup and playback on Windows

## Main window wake after hiding

On WIN-155H-01, match a main hotkey callback to a show-position bounds
update and the next active launcher focus event within 1.5 s. Across
70 matched wakes in a 36-minute log window, the median was 43 ms with
a renderer initialization between callback and focus (4 samples) and
26 ms without one (66 samples). The last 37 wakes had a median of 27 ms
and a maximum of 45 ms. A 42 ms wake after 36 s out of focus included
initialization. The next eight took 14–29 ms. Focus timestamps exclude
key delivery and do not measure when pixels reach the display.

Use the same optimized WARP build as the typing probe below. In a temporary
Go overlay, shorten the hidden renderer trim timer from 30 s to 400 ms.
Run a nonactivating 800 × 74 launcher with the normal warm utility
`DwmFlush` wait enabled. Exclude the initial show. Repeat five cycles
of trimmed/off, trimmed/New Year, warm/New Year, warm/off. Keep the
window visible for 165 ms and hidden for 580 ms or 120 ms. Check the
renderer handle before each show and time stages with QueryPerformanceCounter.

| Median ms | Recreate | Draw first frame | DWM wait | Set visible through show return |
| --- | ---: | ---: | ---: | ---: |
| Trimmed, off | 13.69 | 3.29 | 0 | 19.41 |
| Trimmed, New Year | 13.73 | 3.79 | 0 | 20.87 |
| Warm, New Year | 0 | 0.98 | 13.88 | 17.67 |
| Warm, off | 0 | 0.68 | 5.72 | 12.47 |

The warm wait ranged from 4.45 to 23.19 ms. Fixed ordering, switching
decorations and refresh timing confound the total show comparison.
Recreation costs were similar with either setting. Keep delayed trim
for hidden memory savings and the warm wait to avoid exposing blank
content. The 50 ms accessory timer starts after the owner submits its
frame and adds no synchronous wait to show.

## New Year train during typing and deletion

Keep the normal 60 Hz clock, speed, reflections and artwork. In the
[launcher](../ui/launcher/app.go), publish every result batch but coalesce
provisional redraw and resize requests for one frame when a Windows top
accessory has a pending animation tick. A final response still sizes the
window immediately. On a query state transition the [seasonal scene](../ui/launcher/theme_motion.go)
reads the new state on its pending tick. An extra redraw before the deadline
could resubmit the previous pose.

Use WIN-155H-01 as below, at 250% with optimized Windows test builds from
`f24e496fc` plus the earlier holiday changes and the same local damage
tracking edits in both arms. Run an isolated native launcher widget host
with a real attached 800 × 136 logical unit strip, WARP, normal motion
and synthetic result rows. Exercise setQuery and applyResults directly.
No plugins, keyboard dispatch, IME or network are involved.

Start a new train pass each run. Add or remove one character every 100 ms
from 1.2 through 8.5 s, cycling between zero and six characters. For edit
tick n (12–85), post four snapshots k (0–3) at 2, 8, 14 and 20 ms with
1 + (5n + 5k) mod 9 rows, zero on clears. Mark the fourth final.
Record QueryPerformanceCounter at frame entry, after recording and at
OnFramePresented. Compare successive successful accessory submissions
from 1.15 to 8.65 s in before/after then after/before order. These times
exclude scanout. DXGI frame statistics updated irregularly and could not
identify individual displayed poses.

| Run | Submitted | P95 gap ms | P99 gap ms | Max gap ms | Gaps over 25 ms | Repeated playhead | Main draws between first and last sample |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Before 1 | 435 | 25.38 | 32.48 | 46.44 | 22 | 13 | 781 |
| After 1 | 440 | 17.96 | 21.34 | 114.63 | 3 | 0 | 636 |
| After 2 | 444 | 18.36 | 24.34 | 37.31 | 4 | 0 | 641 |
| Before 2 | 434 | 22.61 | 34.87 | 40.04 | 18 | 10 | 782 |

The two runs together had 40 → 7 long gaps and 23 → 0 repeated playheads.
One severe outlier remained. The 114.63 ms gap included about 100.53 ms
between returning from the Go draw callback and reporting native presentation.
This probe cannot separate scheduling, encoding and driver waits. Capture
those phases separately if long stalls recur.

A fixed-height synthetic window had no gaps over 25 ms during 3.4 seconds
of edits. In separate stress runs, skipping foreground invalidation left
31 long gaps and requesting native vsync directly left 50. Publishing only
final batches produced zero but would discard intermediate results.
An early variant coalesced only sizes and forced synchronous strip redraws.
It had one long gap per run, but main draws rose to 852 and 835. Normal
strip invalidation with size coalescing alone also performed well in a
single run. Avoid forcing a nested native paint. Keep immediate final
results and allow provisional updates to wait up to one frame plus UI
dispatch time.

## Preparation and layout

Keep both follow-up changes to `426fc66ea`. The accessory reuses pending
assets for the same viewport and WoxView samples moving particles during
paint. The launcher can handle input during rasterization. No frame rate
or artwork changes were made.

## Implementation results

### Late preparation on the launcher

Use the [setup below](#reproduction-and-scope) and run optimized launcher
test binaries in before/after, after/before, before/after order. Each run
starts 15 new Lunar New Year scenes per scale with a mounted motion plan.
Call prepareHolidayDecorationForFrame, queue worker completions, and call
the real accessory draw callback after a simulated 50 ms lead. If deferred,
process the callback and draw immediately on invalidation. Include commit
and both draw calls in UI time, excluding the time spent waiting. Measure
elapsed time from starting preparation through the first nonempty display
list. Native presentation, OS scheduling of the repaint and the actual lead
from first launcher present are outside this test.

| Scale | UI ms before → after | Worst UI ms before → after | Elapsed ms before → after | Deferrals after | Repaints requested |
| --- | ---: | ---: | ---: | ---: | ---: |
| 200% | 1.00 → 0.88 | 78.41 → 2.66 | 51.05 → 52.52 | 27/45 | 27 |
| 250% | 67.47 → 0.59 | 135.48 → 2.37 | 117.21 → 67.01 | 45/45 | 45 |

Times are medians of three run medians except for the worst individual
UI sample. At 250% no worker beat 50 ms on either side. Median Go allocation
per opening fell from 17.90 to 9.41 MiB, including work on both threads.
Elapsed run medians after the change ranged from 65.01 to 108.41 ms at
250%. At 200%, 29 baseline and 18 updated jobs were ready at 50 ms.
Scheduling varied enough that an earlier visible frame is not guaranteed.

An initial 100 ms timeout still allowed a duplicate synchronous build on a
slow run, with 150.71 ms of UI work and 302.92 ms elapsed. Removed the
timeout. Built-in preparation is local raster work. A matching first paint
waits asynchronously for completion, including in reduced motion. A failed
worker permits a normal paint. Changed inputs, closed scenes and cache
trims revoke the old job. Under memory pressure, wake preparation may be
skipped and the first draw may still be synchronous.

### Retained particles in the implementation

Recheck Christmas with the same probe and instrumentation on both sides.
Run before/after and after/before with three runs per block. The median of
six means went from 23.39 to 9.36 µs for Go recording and 0.194 to 0.184 ms
with WARP. Go allocation fell from 16,260 to 835 B/frame. Collections
went from 80–85 to 4 per 12,000 frames. All 64 upper-strip WARP pixel
checksums and command counts matched at the sample times below.

The 20-second CPU pairs were 13.36% → 10.39% and 8.36% → 11.79% of one
logical CPU. Both reduced collections from 11 to 1–2. The evidence supports
lower allocation and recording cost. It does not establish a consistent
process CPU reduction. Check full-window opens on other renderers before
generalizing these results.

## Migration baseline and initial experiments

### First frame

Median milliseconds over 11 fresh scenes per cell. Cold includes construction,
compilation, update and first command recording. The last two columns split a
separate run at the boundary between preparing assets and applying them. The
remaining work includes construction, applying the result and recording.
Neither case includes native presentation.

| Scene | Scale | Cold before | Cold now | Prepare | Remaining |
| --- | ---: | ---: | ---: | ---: | ---: |
| Christmas | 200% | 9.39 | 8.97 | 7.71 | 0.08 |
| New Year | 200% | 14.80 | 13.41 | 12.72 | 1.93 |
| Lunar New Year | 200% | 50.05 | 50.43 | 50.87 | 0.57 |
| Christmas | 250% | 15.54 | 12.88 | 14.16 | 0.10 |
| New Year | 250% | 21.99 | 23.19 | 18.56 | 2.93 |
| Lunar New Year | 250% | 62.40 | 70.88 | 66.15 | 0.52 |

[Wake preparation](../ui/launcher/theme_motion.go) starts before first
presentation when memory pressure permits. The accessory is scheduled 50 ms
after presentation. If its first [draw](../ui/launcher/holiday_decoration.go)
beats the posted callback, it invalidates that generation. The worker can
still finish while [Update](../ui/launcher/decoration/lunarnewyear/celebration.go)
builds the missing assets synchronously.

To isolate that race, start Prepare in a goroutine, sleep for a fixed lead,
apply a ready result or discard a late one, and time the first update and
recording. Join the worker before the next scene. These are simulated leads,
so the table cannot predict the miss rate in a live launcher.

| Scale | Ready at 50 ms | Ready at 65 ms | Ready at 80 ms | Median synchronous work after a 50 ms miss |
| --- | ---: | ---: | ---: | ---: |
| 200% | 6/15 | 15/15 | 15/15 | 49.52 ms |
| 250% | 0/15 | 3/15 | 15/15 | 65.58 ms |

This motivated reusing matching in-flight work. A fixed longer delay
also affects warm opens. One remaining opportunity is to prepare scenery
separately from sprites when only width changes.
Over 15 changes at 250%, preparing at widths 760 and 770 took 67.59 ms
median, while returning to 750 with the existing atlas via Update and
recording took 33.11 ms. The widths and endpoints differ slightly.

### Warm playback at 200%

The first pair of columns includes Go scene updates and command recording.
WARP adds rendering the full upper strip with one final readback amortized
over the run. P95 measures individual submissions without that final drain.
Values are medians across three runs per variant.

| Scene | Go µs before → now | Go B/frame before → now | WARP mean ms before → now | Current WARP P95 ms | Edge changes / 1,200 |
| --- | ---: | ---: | ---: | ---: | ---: |
| Christmas | 11.08 → 20.96 | 91 → 16,226 | 1.185 → 0.179 | 0.237 | 8 |
| New Year | 8.51 → 11.28 | 167 → 303 | 4.060 → 0.277 | 0.565 | 817 |
| Lunar New Year | 6.90 → 9.04 | 59 → 154 | 2.645 → 0.170 | 0.456 | 284 |

Go recording grew for all three. The large WARP win mostly comes from
[marking the generated rasters as supersampled](../ui/launcher/decoration/internal/art/image.go).
The [Windows renderer](../ui/runtime/internal/window/renderer_windows.cpp)
can then use linear or multisample linear filtering instead of high-quality
cubic. Changing only that flag in the old artwork gave 0.090, 0.245 and
0.167 ms/frame respectively in one control run. This does not establish a
speedup on other backends or equivalent pixels across the migration.

### Christmas particle experiment

In a 4,800-frame allocation profile at rate 1, 68% of allocated bytes
passed through the WoxView node builder. Ordinary particles mark the entire
[decoration](../ui/woxview/decoration.go) dynamic, forcing tree construction
and layout each frame. A temporary Go overlay retained the layout and
sampled the clock in the [particle painter](../ui/woxview/node_particles.go).

Across three runs, Go recording fell from 20.88 to 8.70 µs/frame and
16,260 to 835 B/frame including the same timing instrumentation. Collections
fell from 83 to 4 per 12,000 frames. WARP means fell from 0.187 to 0.163 ms.
Command counts and WARP pixel checksums matched for 64 upper-strip frames
sampled every 17 ticks, the last 16 shifted forward 660 seconds. WoxView,
Christmas and decoration package tests passed with the overlay. The follow-up
adds tests for pause, reduced motion, animation deadlines and scale changes.

### Paced process CPU

Run a fresh process per case, warm it as below, then sleep to absolute
deadlines for 20 seconds. Divide the change in process kernel plus user
time from GetProcessTimes by elapsed wall time. One fully occupied logical
CPU is 100%. This includes WARP worker threads, timers and the last readback.
It excludes live presentation, owner rasterization and other launcher work.

| Scene | 60 Hz CPU | Experiment |
| --- | ---: | --- |
| Christmas | 9.69%, 10.16% | Retaining particle layout used 6.48%, 9.61% in reversed pair order. Both pairs went from 11 collections to 2. The CPU savings varied. |
| New Year | 23.12%, 23.83% | Taking every second tick with twice the visible delta used 12.19% at 30 Hz in one run. |
| Lunar New Year | 13.98% | One run at 60 Hz. |

Check the cost of New Year reflections in the live owner before changing
their update policy. Consider 30 Hz for power saving only after checking
train and firework smoothness. Keep normal playback at 60 Hz.

## Reproduction and scope

2026-12-30 on WIN-155H-01, Core Ultra 7 155H, about 31 GiB usable RAM,
Windows 11 build 26300 amd64, AC power. Optimized Go 1.27.3 with eight
Go processors and the render loop locked to one OS thread. Compare
`70f517a7f` holiday code with `426fc66ea` in the same temporary probe,
using the committed Windows runtime on both sides via Go overlay. No user
profile, plugins or visible window were involved.

1. Select each scene by ID with a dark palette, logical width 750, heights
   90/136/136, owner height 200, radius 14 and density 1. Use January 1,
   2027 at 01:00 UTC, fallback translation and text metrics, no active query
   and normal motion. Use the same scene and painter across warm frames.
2. Call the old Draw or the new Update and DecorationPainter.Paint. Reset
   both display lists as the window does each frame. Clear alone sets the
   background and leaves prior commands in place. Record the launcher
   foreground on edge changes. Rasterize only the upper list through the
   native offscreen Direct2D WARP renderer. Edge changes can invalidate
   small regions and do not imply full launcher repaints.
3. Warm 60 frames from second 30. Replay ticks 0–1199 at 60 Hz with opening
   on tick zero. Run three pairs in old/new, new/old, old/new order.
   For Go alone repeat the timeline ten times per run with a single opening.
   Collect once before each run. Use QueryPerformanceCounter for frame
   timings because the initial wall clock quantized short frames to zero.
   Take allocation deltas from runtime.MemStats in a separate pass without
   per-frame counter calls. The overlay experiment keeps identical counter
   overhead on both sides.
