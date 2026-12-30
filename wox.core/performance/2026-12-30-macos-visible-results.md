# High memory with unchanged visible results on macOS

The [Doctor glance](../plugin/system/doctor/doctor_memory.go) showed 194.7 MB.
It reports the launcher's physical footprint in binary units. The window
kept drawing at about 60 Hz after search completed. The observed footprint
stayed high without sustained growth. An isolated comparison found that
reusing the result layout reduced CPU by 44% and allocation by 81% with
macOS damage tracking. The visible footprint did not consistently fall.

## Conditions

MBP-M3Max-01, Mac15,11, M3 Max, 36 GiB, macOS 27.3 (26C62), arm64,
built-in 3456 × 2234 Retina display, AC power. Revision `9588f8ea9`,
Go 1.26.5, `-gcflags="all=-N -l"`, `sqlite_fts5,wox_automation,wox_ghostty`,
512 KiB heap sampling. The existing development launcher (PID 82696)
had been running for 91 minutes with warm caches and multiple theme changes.
No restart, synthetic input, visibility change or forced GC during collection.
This differs from the [isolated optimized replay](2026-12-30-theme-memory-replay.md).

Hold a completed search with 23 results and animated artwork behind the
list. Poll `window.state` and `perf.soak_stats` every five seconds for two
minutes. Split the series at the logged theme install and change, excluding
the transition sample. Only the primary process is included.

| Visible interval | Samples | Median footprint (MiB) | Range (MiB) |
| --- | ---: | ---: | ---: |
| First 20 s | 5 | 193.1 | 192.2–197.5 |
| Final 90 s | 19 | 186.4 | 183.8–190.3 |

The first `vmmap -summary` measured 198.6 MiB, including 27.7 MiB of dirty
IOSurfaces. Malloc zones reported 23.1 MiB allocated and 22.2 MiB of
fragmentation. A second check measured 184.8 MiB, 29.1 MiB of dirty
IOSurfaces and 22.2 MiB of fragmentation. Go's retained estimate was
97.4 MiB at the start of polling, including 51.6 MiB of allocated heap.
These counters overlap and come from different instants.

## Steady playback after switching themes

Two `render.metrics` reads five seconds apart showed 303 more presents.
In each sample, 239 of the latest 240 frames damaged an 800 × 499 region
of the 800 × 566 logical window. Typical frames made 213 layout visits
and drew 27 text runs. Process CPU averaged about 48% of one core over
the final 90 seconds.

Compare two `perf.memory_snapshot` profiles 40 seconds apart, starting
37 seconds after the theme change. TotalAlloc rose 750.75 MiB across
48 collections. The sampled live heap fell from 39.1 to 37.5 MiB.
In the `pprof -alloc_space -base` delta, 674 of 735 sampled MiB passed
through [Host.Frame](../ui/widget/host.go), including 138 MiB building
results and 75 MiB painting the theme sequence.

## Repainting the mounted layout

[Theme playback](../ui/launcher/theme_motion.go) now advances the sequence
on a bounded timer tick and repaints the last layout. It records current
paint commands without rebuilding the list or publishing new semantics.
Pending widget updates, full invalidation, a size or scale change and active
widget animations still require a normal frame. The macOS renderer compares
complete commands and redraws the old and new positions when both are
clear of the stationary toolbar's blur sampling area. A material change
or overlap keeps the wider damage. No extra full-window bitmap is needed.

### Isolated comparison

Use the same Mac, toolchain and tags as above. Compare `9588f8ea9` and the
working tree with default compiler optimizations. Launch each executable
directly with a fresh copy of the same isolated test profile. The existing
development process remained separate. Count only the benchmark launcher
PID, including its accessory, excluding WindowServer and helpers.

Use Koi 1.15.0 at 800 × 566 logical units, 2×, normal density, eight
visible rows. Temporary build overlays on both revisions set the motion
seed to 42 and the `wox-smoke list-500` fixture to 23 rows. Wait four
seconds after startup, show the launcher, submit the fixture query with a
trailing space and wait four seconds after completion. Hold for 12 seconds,
send 16 down and 16 up key pairs at 100 ms intervals, then alternate
calculator and list queries 40 times at 140 ms intervals. Wait two seconds
and hold the list for six seconds. Clear, wait 1.5 seconds and measure
three seconds of empty playback.

Run in baseline, candidate, candidate, baseline order (PIDs 98732, 98816,
98929, 99148). An interrupted baseline failed a screenshot after the first
hold. Exclude that process and repeat without capture. Use process CPU time
and Go TotalAlloc deltas over wall time. Sample physical footprint every
250 ms during holds and after each interaction. Average each pair of run
medians for footprint and each pair of phase rates for CPU and allocation.
No forced GC. These short sessions cannot predict the footprint of the
91-minute development session.

| Phase | CPU (% of one core) | Allocation (MiB/s) | Footprint (MiB) |
| --- | ---: | ---: | ---: |
| Stationary results | 29.43 → 16.39 | 16.26 → 3.04 | 92.31 → 92.53 |
| Arrow navigation | 33.28 → 27.72 | 22.25 → 10.76 | 93.42 → 95.91 |
| Query changes | 38.59 → 33.91 | 22.99 → 12.84 | 96.38 → 95.03 |
| Stationary after edits | 30.17 → 16.17 | 16.11 → 2.57 | 103.88 → 102.38 |
| Empty | 30.26 → 29.43 | 11.17 → 8.44 | 87.81 → 77.63 |

On the first hold, frame callbacks stayed at 61.81 → 61.86/s. Both
candidate runs skipped layout on 174 of the last 180 frames. The baseline
made 208 layout visits at the median and skipped none. Median native text
rasterizations fell from 24 to 1 and native encode time from 2.92 to
0.95 ms. Collections fell from 29 and 30 to 6 and 5. The two baseline
footprint medians were 94.21 and 90.40 MiB, the candidate 96.72 and 88.33
MiB. Highest samples were 95.42 and 99.74 MiB respectively.

The mean of run P95s rose from 2.61 to 4.49 ms for the two arrow key
RPCs and from 15.48 to 16.63 ms for a query through observed completion
(3 ms polling). These client times include scheduling and RPC overhead.
During the edits the renderer recorded 28 and 35 additional dropped frames
on the baseline and 35 and 42 on the candidate. Keep the GC schedule and
track input latency separately from idle playback.

### Debug playback and wake

Repeat with `-gcflags="all=-N -l"`, candidate first (99248) then baseline
(99379), holding for 15 and eight seconds. The first hold went from
30.12% to 17.19% of one core at about 62 callbacks/s. Allocation fell
from 16.42 to 3.03 MiB/s and median footprint went from 90.55 to 87.90
MiB. An earlier debug run with layout reuse alone (96507) used 20.26%
of a core and 2.99 MiB/s. The footer still forced native text work on
that run, which motivated the sampling margin check on macOS.

After clearing and hiding, sample at 10, 12 and 14 seconds. Both processes
stopped drawing. Hidden CPU was 0.54% → 0.45%, footprint 78.97 → 76.24
MiB and heap allocation at the last checkpoint 15.13 → 15.11 MiB.
Both returned all 23 rows on wake. This single pair cannot establish a
hidden memory saving.

### Longer interaction check

Run the optimized candidate (99831) then baseline (127) again, using
128 arrow key pairs at 93 ms intervals and 160 queries at 121 ms intervals.
Wait two seconds, hold the 23 rows for 30 seconds, then hide directly.
This pair checks whether the short runs depended on the input cadence.

| Metric | Baseline | Candidate |
| --- | ---: | ---: |
| Arrow pair RPC P50 / P95 (ms) | 1.81 / 3.04 | 2.13 / 3.71 |
| Query completion P50 / P95 (ms) | 12.25 / 14.92 | 12.21 / 15.66 |
| Additional dropped frames during queries | 150 | 167 |
| Stationary CPU (% of one core) | 29.45 | 14.91 |
| Stationary allocation (MiB/s) | 16.09 | 2.81 |
| Collections in 30 seconds | 66 | 11 |
| Stationary footprint (MiB) | 101.33 | 100.70 |
| Highest stationary sample (MiB) | 107.02 | 102.53 |
| Hidden at 10–14 s (MiB) | 67.74 | 68.11 |
| Hidden at 45–47 s (MiB) | 66.61 | 67.63 |

Both launchers stopped drawing after hide. The candidate used about
1 MiB more at the last checkpoint despite a smaller allocated Go heap
(13.03 vs 13.29 MiB). Treat footprint as unresolved. The lower allocation
rate reduces GC work without guaranteeing a smaller process. The higher
input P95 and dropped frame count persisted at the second cadence. The
counter includes coalesced frames, so a native input-to-present trace
would be needed to quantify the visible effect.

## Repaint highlights during playback

Enabling rainbow highlights previously turned off layout reuse, requested
a full native replay and recorded a changing outline in the commands being
compared. The outline's bounds then contributed to the damage. A stationary
list could show a border spanning the entire content area.

Compare the working tree above (PID 6665) with the presentation overlay
(6340), candidate first. Use the same Mac, optimized builds, theme, seed
and 23-row fixture. Wait six seconds after launch, show, complete a calculator
query, wait 350 ms, submit the list and wait 2.5 seconds. Enable rainbow
highlights, wait 1.5 seconds, then sample for eight seconds. Exclude an
earlier trial that lost the result list during warm-up. Check for 23 rows
after warm-up and verify the result count and 800 × 566 geometry at the
end of each measured phase.

| Rainbow enabled | Before | After |
| --- | ---: | ---: |
| CPU (% of one core) | 28.15 | 17.18 |
| Frame callbacks/s | 61.96 | 61.96 |
| Go allocation (MiB/s) | 15.91 | 2.83 |
| Median footprint (MiB) | 99.46 | 105.33 |
| Frames without layout in the last 180 | 0 | 175 |
| Median native text rasterizations | 24 | 0 |
| Median native encode (ms) | 2.84 | 0.88 |

In 175 of 180 frames the host requested 800 × 499 logical units before
the change and 788 × 64 after it. The macOS renderer narrows this further.
One 2× capture showed a 182 × 148 physical pixel outline around the moving
artwork. A second capture after moving down one row showed a 239 × 110
pixel outline at the new position. Captures request a synchronous frame,
so they are separate from the measured intervals.

Disable highlights, wait 1.5 seconds and sample for five seconds. Both
versions skipped layout on 174 of 180 frames. Footprint was 102.55 and
105.68 MiB respectively. This single pair does not isolate an overlay
memory cost. Keep highlights separate from raster commands and leave
boundary verification and count diagnostics on the layout path.
