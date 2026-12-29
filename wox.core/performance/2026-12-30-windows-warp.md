# Windows WARP uploads and repeated animation paints

The WARP image cache retained many large, obsolete poses after batching.
Recycling their textures, limiting backdrop work and scheduling passive
caret blinks with animation reduced result-view CPU by 24.5% and peak
private working set by 1.5–4.7 MiB in two paired runs. The improvement
did not consistently extend to typing.

Revisit the [mixed drawing results](2026-12-29-windows-woxview.md#mixed-morph-and-deformation-batches)
on WIN-155H-01 using Wox `94a88fb0b` and the same Koi & Inkstone 1.14.0
JSON on both sides. The machine has a Core Ultra 7 155H and Windows 11
build 26300. Use optimized Go 1.27.3 windows/amd64 builds with
`sqlite_fts5,wox_automation`, WARP, 250% scaling and a 750-unit logical
launcher width. Power state was not recorded. Freeze unrelated work in
progress at the baseline revision via Go overlays. Each launch uses new
offline data directories, seeded animation choices, no external plugins,
the previous startup exclusions and `_NO_DEBUG_HEAP=1`.
Only Wox process CPU and memory are measured. DWM is a separate process.
No profiler, forced collection or working set trimming runs during replay.

## Where the bytes and redraws went

The Direct2D renderer cached uploaded images by immutable ID, up to
128 entries and 32 MiB. A new path pose gets a new ID. When drawn
separately, the smaller fin-only image shared the slots with the larger
body image. With mixing, nearly all recent poses in the cache were
larger, full-box images. This is
a bounded cache effect. A reduction in bytes generated per second does
not imply a reduction in bytes resident at a given time.

For an attribution check, toggle only the eligibility of deformation
layers in the same instrumented binary. Warm four query cycles, type
four more and measure an eight-second result view. Count the main
renderer's own resources after each submission, separately from the
working set. PID 6388 (mixed) uploaded 484 images in 482 submissions
and retained a median 8.11 MiB. PID 11384 (separate) uploaded 984 in
497 submissions and retained 5.43 MiB. With only WARP texture reuse,
PID 19760 needed one creation for 461 uploads and retained 3.89 MiB.
The latter pilot also had a 90.21 ms input submission P95 and took
6.90 seconds to type four cycles versus 5.07 seconds for PID 6388.
Do not use pilot CPU or latency as the release comparison.

New poses may refill matching WARP RGBA textures that have not been
referenced since the start of this draw. An image already used in the
current submission keeps its pixels through EndDraw. A retained list
can always replay the original immutable pixels. Ordinary icons and
static path stacks stay on the existing cache path.

The mixed pilot submitted 482 result frames in 8.04 seconds, all with
a theme wake. It still repainted a row of 1,845 × 161 physical pixels
for each pose. An initial attempt to compare identically culled lists
(PID 19200) left 573 of 613 submissions at that same size. The capture
showed **complete** command lists with a partial native repaint and
one stationary material with a 36-unit sampling margin. A blanket
material exclusion prevented the comparison, and the renderer replayed
the backdrop effect even when its output missed the scissor.

Keep the complete recording requirement. Compare a partial native update
only when it is disjoint from every blur sampling halo and has matching
command structure, viewport, scale and plane state. Restrict changes to
the original repaint and combine the old and new footprints with damage
missed by the second swap-chain buffer. An untransformed material outside
the output scissor and outside compositing groups can also skip the
backdrop copy and blur. At 250% scaling the offscreen WARP test compares
the retained result pixel-for-pixel with a fresh full replay.

In the separate pilot, 16 main-window submissions in eight seconds
occurred without a theme wake at roughly 500 ms intervals. Pending
damage expanded from the row into the editor for these frames and the
following buffer repair. The cadence matches the caret timer. Dispatch
a passive blink to the UI thread when a local scheduler exists, check
that input has not reset the blink and join the shared deadline. An
edit still restores the caret immediately. No input or presentation is
discarded based solely on the time since the preceding frame.

## Real launcher replay

Repeat the [typing and result workload](2026-12-29-windows-woxview.md#live-launcher-comparison)
with a 12-second hidden startup, four seconds visible, one priming edit,
four discarded cycles and 16 measured seven-character queries. Verify
visibility, exact query text, clearing and all 112 timed edits. Observe
the empty window for eight seconds, hold a fixed query for 1.8 seconds
and measure three consecutive 20-second blocks, checking visibility and
text at each boundary. After hiding, wait 15 seconds and sample five
more. Discard launches that lose the expected state. An early diagnostic
launch lost the expected result and is excluded.

Both arms use the same temporary measurement hooks and native bridge.
The control passes a zero transient flag to preserve the original
raster cache behavior and uses the original damage rules, material
replay and blink timer. Record renderer resource counters and dirty
rectangles for each submission. Count main and auxiliary windows
separately. The capture adds overhead, including a per-frame record and
comparison when a prior command list is retained. Its storage affects
absolute resident sizes.

CPU is relative to one logical core. Go allocated is the change in
`TotalAlloc` and GC is the change in `NumGC`. All memory columns are
MiB. PWS is the sampled private working set. Retained is Go `Sys`
minus `HeapReleased` at the end of the interval. Timings cover the
automation text call through the first successful main render return
and exclude hardware input, IME processing and scanout.

The first pair ran optimized then control. The second ran control then
optimized. Two lines of summary output and the block samples for PID
31088 were lost. The frame log and edit timings survived. Dashes mark
unavailable values. Repeat the entire optimized run once in a fresh
process (PID 17528) and report it separately from the paired totals.

| Build | PID | State | Seconds | Main frames | CPU | Go allocated | GC | PWS median / max | Go retained |
| --- | ---: | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 optimized | 33288 | Typing | 20.18 | 1125 | 181.85% | 443.69 | 44 | 124.48 / 129.59 | 56.16 |
| 1 optimized | 33288 | Empty | 8.03 | 482 | 66.14% | 52.33 | 5 | 115.77 / 125.63 | 55.80 |
| 1 optimized | 33288 | Result 1 | 20.08 | 1204 | 36.34% | 226.11 | 20 | 112.37 / 115.56 | 56.49 |
| 1 optimized | 33288 | Result 2 | 20.08 | 1206 | 37.97% | 222.20 | 19 | 113.30 / 117.61 | 56.24 |
| 1 optimized | 33288 | Result 3 | 20.09 | 1206 | 33.52% | 231.58 | 21 | 117.76 / 119.77 | 55.93 |
| 1 optimized | 33288 | Hidden | 5.02 | 0 | 0.62% | 0.19 | 0 | 106.90 / 106.91 | 44.08 |
| 1 control | 23484 | Typing | 20.20 | 1121 | 158.80% | 441.08 | 44 | 121.33 / 127.53 | 56.01 |
| 1 control | 23484 | Empty | 8.05 | 492 | 63.26% | 48.03 | 4 | 119.96 / 122.94 | 56.57 |
| 1 control | 23484 | Result 1 | 20.09 | 1240 | 39.83% | 232.44 | 20 | 116.26 / 117.96 | 56.46 |
| 1 control | 23484 | Result 2 | 20.08 | 1243 | 38.67% | 228.87 | 21 | 117.76 / 119.53 | 56.49 |
| 1 control | 23484 | Result 3 | 20.13 | 1214 | 56.12% | 232.98 | 21 | 120.14 / 121.30 | 57.21 |
| 1 control | 23484 | Hidden | 5.02 | 0 | 0.31% | 0.19 | 0 | 104.41 / 104.41 | 45.70 |
| 2 control | 11088 | Typing | 20.45 | 1078 | 145.08% | 447.80 | 43 | 123.43 / 126.87 | 57.61 |
| 2 control | 11088 | Empty | 8.05 | 481 | 71.45% | 46.98 | 5 | 124.22 / 126.50 | 58.19 |
| 2 control | 11088 | Result 1 | 20.09 | 1204 | 48.44% | 225.98 | 19 | 119.98 / 121.84 | 57.69 |
| 2 control | 11088 | Result 2 | 20.08 | 1234 | 47.08% | 227.22 | 20 | 121.91 / 122.59 | 57.69 |
| 2 control | 11088 | Result 3 | 20.13 | 1229 | 46.64% | 235.46 | 21 | 120.82 / 123.09 | 56.85 |
| 2 control | 11088 | Hidden | 5.13 | 0 | 4.26% | 5.23 | 0 | 107.73 / 111.05 | 48.53 |
| 2 optimized | 31088 | Typing | — | 1128 | — | — | — | — | — |
| 2 optimized | 31088 | Empty | — | 478 | — | — | — | — | — |
| 2 optimized | 31088 | Result 1 | 20.37 | 1166 | 35.29% | 219.55 | 20 | 108.96 / 112.30 | 56.63 |
| 2 optimized | 31088 | Result 2 | 20.23 | 1190 | 29.34% | 219.64 | 19 | 112.76 / 114.62 | 56.66 |
| 2 optimized | 31088 | Result 3 | 20.11 | 1203 | 36.68% | 231.00 | 21 | 116.54 / 118.41 | 56.67 |
| 2 optimized | 31088 | Hidden | 5.02 | 0 | 2.49% | 5.17 | 0 | 102.98 / 105.98 | 48.42 |
| Repeat optimized | 17528 | Typing | 20.39 | 1070 | 165.21% | 436.72 | 42 | 118.20 / 124.30 | 54.55 |
| Repeat optimized | 17528 | Empty | 8.03 | 481 | 72.94% | 52.17 | 5 | 115.46 / 118.77 | 55.35 |
| Repeat optimized | 17528 | Result 1 | 20.09 | 1202 | 32.28% | 226.07 | 20 | 114.14 / 114.80 | 56.02 |
| Repeat optimized | 17528 | Result 2 | 20.13 | 1195 | 29.41% | 220.17 | 19 | 113.68 / 116.10 | 56.31 |
| Repeat optimized | 17528 | Result 3 | 20.10 | 1201 | 32.03% | 230.26 | 21 | 117.46 / 119.81 | 56.65 |
| Repeat optimized | 17528 | Hidden | 5.02 | 0 | 0.31% | 0.18 | 0 | 104.51 / 104.51 | 44.80 |

| Build | Typing PWS by eight-query block | Dispatch P50 / P95 / max ms | Submit P50 / P95 / max ms |
| --- | ---: | ---: | ---: |
| 1 optimized | 121.39 / 126.40 | 0.53 / 3.49 / 36.06 | 3.75 / 11.49 / 44.23 |
| 1 control | 119.61 / 124.16 | 0.52 / 4.40 / 27.42 | 3.77 / 8.93 / 34.78 |
| 2 control | 122.17 / 123.96 | 0.55 / 11.75 / 27.34 | 5.44 / 23.96 / 31.41 |
| 2 optimized | — | 0.53 / 3.85 / 26.22 | 4.35 / 11.77 / 33.30 |
| Repeat optimized | 117.47 / 119.48 | 0.55 / 8.81 / 43.77 | 4.87 / 18.34 / 52.53 |

| Build | Result seconds | Frames | CPU | CPU ms/frame | Allocated MiB | GC | Allocated KiB/frame | PWS peak MiB |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 optimized | 60.25 | 3616 | 35.94% | 5.99 | 679.89 | 60 | 192.54 | 119.77 |
| 1 control | 60.30 | 3697 | 44.88% | 7.32 | 694.29 | 62 | 192.31 | 121.30 |
| 2 control | 60.30 | 3667 | 47.39% | 7.79 | 688.66 | 60 | 192.31 | 123.09 |
| 2 optimized | 60.71 | 3559 | 33.77% | 5.76 | 670.19 | 60 | 192.83 | 118.41 |
| Repeat optimized | 60.32 | 3598 | 31.24% | 5.24 | 676.50 | 60 | 192.53 | 119.81 |

### Paint counts on the result view

Count main render returns within each result window and how many occurred
without a main theme wake since the preceding render. A short interval
is under 6 ms between consecutive render returns. This does not establish
identical pixels. Area is the average native repaint rectangle in physical
pixels, with a zero rectangle counted as the full client. Native time
includes command submission, EndDraw and Present. It measures elapsed
time including the temporary counters and command comparison. Resident
is the median of the main renderer's tracked bitmap and scratch resources,
a subset of process memory.

| Build | Other window frames | Without theme wake | Short intervals | Mean pixels | Median pixels | Native median / P95 µs | Resident MiB | Creates / uploads / evictions |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 optimized | 419 | 4 | 1 | 115,829 | 59,270 | 559 / 1,405 | 3.82 | 1 / 3,616 / 0 |
| 1 control | 408 | 109 | 68 | 312,402 | 297,045 | 1,078 / 2,569 | 8.02 | 3,717 / 3,717 / 3,717 |
| 2 control | 420 | 65 | 52 | 306,894 | 297,045 | 1,083 / 2,094 | 8.02 | 3,686 / 3,686 / 3,686 |
| 2 optimized | 410 | 1 | 7 | 100,960 | 53,380 | 1,055 / 2,169 | 3.84 | 2 / 3,558 / 0 |
| Repeat optimized | 420 | 2 | 2 | 103,635 | 56,862 | 543 / 1,443 | 3.84 | 2 / 3,598 / 0 |

The two controls used 46.13% of one core over 120.60 seconds and the
two optimized launches used 34.85% over 120.96 seconds, a 24.5% relative
reduction. CPU per main frame fell from 7.56 to 5.88 ms. That figure covers
the entire process, including other windows. Main submissions fell
from 61.1 to 59.3 per second. Average repaint area fell from about 310,000 to
108,000 physical pixels. The native median fell substantially in the
first pair but changed little in the second. Average time inside
`wox_renderer_end_frame` alone rose from 262 to 642 µs and from 249 to
862 µs, even as the average time for the whole submission fell from
1,209 to 771 µs and from 1,197 to 1,059 µs. A faster Present cannot
explain these measurements.

Result frames without a theme wake fell from 174 to 5 and short intervals
from 120 to 8. There were no exact command repeats among the 7,046
comparable optimized result frames. The controls
did not retain comparable lists for this view. Some commands did repeat
in the empty window. In the first pair, 60 of 492 control submissions
and 55 of 482 optimized submissions had identical commands. Keep exposure
repairs, presentation callbacks and other submissions even when the
commands match. The extra caret
wakes occurred with separate drawing too, so they do not by themselves
explain the earlier mixed CPU increase.

Result PWS peaks fell by 1.53 and 4.68 MiB. The tracked renderer reduction
is more consistent. Total Go allocation fell from 1,382.95 to 1,350.08 MiB,
while allocation per main frame stayed near 192 KiB and collections
fell from 122 to 120. PWS still grew between some 20-second blocks.
A minute cannot establish whether memory grows without bound. All four
hidden samples had zero main frames and zero collections.

During typing, the first and second controls had 824/1,121 and 785/1,078
full main repaints, compared with 823/1,125 and 822/1,128 optimized.
Editor changes, window size changes and query traffic remain. In the
first pair typing CPU rose from 158.80% to 181.85% and submit P95 rose
from 8.93 to 11.49 ms. In the second pair P95 fell from 23.96 to 11.77 ms.
The repeat measured 165.21% CPU and 18.34 ms P95 while typing. Its
result CPU was 31.24%, with 60 collections and a PWS peak of 119.81 MiB.

### When text submission was slow

Pool 224 edits per build from the two pairs, retaining the chronological
order within each seven-character query. Using the nearest rank, submission
P95 was 16.63 ms for control and 11.51 ms for optimized. Eleven control
and five optimized edits took over 16.67 ms. No first character exceeded
that threshold. Four of the five optimized cases occurred on characters
two and three. The extra optimized run had another seven slow edits in
112, so the improvement is sensitive to the run.

The three longest waits before the optimized UI callback were all second
characters. For each, inspect main and auxiliary render returns between
automation entry and the start of the text callback. The auxiliary target
was 173 physical pixels high. Times below are in milliseconds.

| PID | Dispatch | Submit | Main / auxiliary returns while waiting | Longest auxiliary end-frame call |
| --- | ---: | ---: | ---: | ---: |
| 33288 | 31.57 | 39.66 | 2 / 2 | 10.61 |
| 33288 | 36.06 | 44.23 | 2 / 2 | 23.44 |
| 31088 | 26.22 | 33.30 | 1 / 2 | 12.59 |

This overlap identifies a place to investigate. The call bundles Direct2D
EndDraw and DXGI Present. Collect separate timings on both windows before
changing pacing or assuming that a queued flip can be skipped.

### Replay without the per-frame recorder

Remove the extra command comparison, resource sampling and frame array.
Keep the automation timestamps and process counters. Run control followed
by optimized with 32 measured query cycles, 224 edits, an eight-second
empty window and a single 20-second result block. The changed observation
cost and workload make this a separate comparison.

| Build | PID | State | Seconds | Main frames | CPU | Go allocated | GC | PWS median / max | Go retained |
| --- | ---: | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Control | 24724 | Typing | 40.15 | 2282 | 173.70% | 889.59 | 103 | 122.38 / 126.68 | 51.60 |
| Control | 24724 | Empty | 8.03 | 498 | 74.32% | 42.94 | 4 | 115.26 / 122.11 | 52.31 |
| Control | 24724 | Result | 20.08 | 1244 | 46.00% | 228.89 | 24 | 112.61 / 114.31 | 51.91 |
| Control | 24724 | Hidden | 5.02 | 0 | 0.93% | 0.19 | 0 | 98.53 / 98.53 | 40.59 |
| Optimized | 32072 | Typing | 40.36 | 2258 | 174.60% | 885.47 | 102 | 114.08 / 117.77 | 51.14 |
| Optimized | 32072 | Empty | 8.03 | 482 | 68.09% | 41.78 | 5 | 106.05 / 114.04 | 52.59 |
| Optimized | 32072 | Result | 20.07 | 1204 | 33.08% | 221.95 | 22 | 104.45 / 106.30 | 52.03 |
| Optimized | 32072 | Hidden | 5.02 | 0 | 0.93% | 0.19 | 0 | 91.79 / 91.79 | 40.74 |

| Build | Typing PWS by eight-query block | Dispatch P50 / P95 / max ms | Submit P50 / P95 / max ms |
| --- | ---: | ---: | ---: |
| Control | 119.87 / 121.40 / 123.93 / 124.27 | 0.00 / 2.29 / 6.21 | 3.25 / 6.65 / 10.41 |
| Optimized | 110.72 / 112.78 / 115.05 / 115.11 | 0.51 / 2.22 / 27.83 | 3.27 / 6.16 / 37.44 |

In this pair the typing PWS peak fell by 8.91 MiB. The median rose
between the first and last blocks in both builds. Allocation and GC
were similar, and typing CPU went from 173.70% to 174.60% of one core.
The benefit to input memory varied across the longer and shorter runs.

The result CPU improvement persisted without the recorder, from 46.00%
to 33.08% of one core. Submit P95 for typing fell from 6.65 to 6.16 ms
but the worst sample rose from 10.41 to 37.44 ms. No control edits
exceeded 16.67 ms. Four optimized edits did, on characters two, three,
four and two. Each spent 22.74–27.83 ms waiting for dispatch. This
replay cannot attribute those waits to a particular window. The input
stalls remain open.

Keep the WARP upload reuse and smaller animation redraws for the
consistent result-view savings. Preserve immediate edit invalidation and
the existing fallback when a blink cannot join the animation clock.
Measure main and auxiliary queue waits during the early query updates
before changing input scheduling.
