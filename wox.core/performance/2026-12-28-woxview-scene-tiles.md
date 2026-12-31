# Repeating artwork and transient animation on macOS

**Decision** · Retain independently moving fields of repeated artwork.
Use a separate clock and a temporary native layer for compatible events
in a transparent top window. Drop that layer on completion, interruption
or unmount. [Theme motion](../ui/launcher/theme_motion.md) describes the
eligibility and fallback rules.

During a timed animation on a warmed 500-result list, process CPU fell
from 9.98–11.58% to 0.91–1.67% of one core across five scenes. In the
normal replay, the five scenes used 109.1–112.7 MiB after navigation versus
110.2 MiB for Moonwake. Navigation and warm first presentations were
faster. In the direct input check the scenes used 16.11–16.88% CPU
versus 18.84% for Moonwake. Query completion with automation polling
remained slower.

## Replay

On 2026-12-28 use MBP-M3Max-01, Mac15,11, M3 Max, 36 GiB, arm64,
macOS 27.3 (26C62), AC power and the built-in 2× display. Build
`5557c861e` with the local launcher, WoxView and runtime changes using
Go 1.26.5 and the `sqlite_fts5,wox_automation,wox_ghostty` tags.
Use the same optimized executable and a fresh temporary smoke profile
per run. Install just the JSON under test. Disable onboarding, telemetry
and repaint diagnostics. The five scenes are The Last Train (railway), Midnight Mart
(storefront), Beyond the Clouds (mountains), Cosmic Salvager (orbit)
and Terrarium (forest). They contain WoxView drawings and
timelines, including a 144-unit top decoration. Compare with the
[Moonwake fixture](../ui/launcher/testdata/moonwake.json). The designs
differ in geometry, effects and drawing density. The 500-result launcher
measured 800 × 693 logical units for the new scenes and 800 × 738 for
Moonwake, excluding the top window.

Repeat the [selection replay](2026-12-27-dynamic-themes.md#retained-drawing-memory-and-fitted-selection)
in table order and reverse order. Repeat the same protocol with the
revised storefront and orbit treatments described below. Substitute only
the matching final runs in the tables. Warm the synthetic 500-result list for
8.5 s, sample the stationary list for 3 s, press Down 24 times at 75 ms
intervals and alternate `1+1` and `1+19` 20 times at 130 ms intervals.
Clear the input, wait 2.4 s and measure the empty query for 2.1 s.
Perform five hide/show cycles with a 130 ms hidden gap and a query input
request at +60 ms. Hide for another 10.2 s, sample for 2 s, check that
the primary window is still hidden and time the first query after show.

CPU is the Wox process CPU time divided by elapsed time, expressed as
a percentage of one core. It includes the accessory window. It excludes
WindowServer and GPU work. Use the median of two per-run values unless
specified. Drops are totals across the two runs for the primary window.

| Scene | List % | Down % | Edits % | Empty % | Hidden % | Down drops | Edit drops |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Moonwake | 0.88 | 13.97 | 15.49 | 1.02 | 0.21 | 0 | 0 |
| Railway | 1.33 | 10.18 | 18.34 | 0.76 | 0.21 | 0 | 0 |
| Storefront | 0.93 | 11.08 | 18.39 | 0.82 | 0.21 | 0 | 0 |
| Mountains | 0.97 | 10.78 | 17.45 | 0.76 | 0.23 | 0 | 0 |
| Orbit | 0.90 | 10.37 | 18.66 | 0.73 | 0.23 | 0 | 0 |
| Forest | 0.82 | 10.24 | 18.20 | 0.76 | 0.22 | 0 | 1 |

Memory is macOS physical footprint in MiB at the end of each phase.
Sample after each of the 20 completed edits for the per-run median and
sampled maximum. Go retained is `Sys - HeapReleased` and Go heap is
`HeapAlloc` after navigation. Both overlap the physical footprint. HeapAlloc can include
uncollected objects. No forced GC was used.

| Scene | List | Down | Go retained | Go heap | Editing | Sampled max | Empty | Hidden |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Moonwake | 100.9 | 110.2 | 35.6 | 17.5 | 91.0 | 96.3 | 87.4 | 80.1 |
| Railway | 105.8 | 112.7 | 36.7 | 18.7 | 92.9 | 98.6 | 90.1 | 80.2 |
| Storefront | 102.8 | 109.8 | 35.9 | 17.5 | 90.6 | 99.8 | 87.9 | 78.8 |
| Mountains | 106.9 | 111.7 | 37.8 | 17.1 | 92.7 | 97.3 | 92.0 | 82.3 |
| Orbit | 102.2 | 109.1 | 36.0 | 19.2 | 89.7 | 91.6 | 89.3 | 79.7 |
| Forest | 105.5 | 110.8 | 38.8 | 18.9 | 90.2 | 96.7 | 87.5 | 76.8 |

Times in ms. Pool ten warm shows per scene for the median first primary
presentation and +60 ms input RPC duration. The first presentation
precedes deferred decoration work. Down and edit presentation measure
dispatch to the next primary presentation, which can include a caret
frame. Native encoding excludes query work. Query completion includes automation
polling. Return uses only one query per launch after the longer hide.

| Scene | Show | +60 RPC | Down | Down encode p50 | p95 | Edit encode p50 | p95 | Edit present | Query | Return |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Moonwake | 2.27 | 0.50 | 6.94 | 3.23 | 4.60 | 0.50 | 1.77 | 1.93 | 29.03 | 42.43 |
| Railway | 1.62 | 0.38 | 5.06 | 1.51 | 2.83 | 0.56 | 1.65 | 6.45 | 34.33 | 48.98 |
| Storefront | 1.88 | 0.43 | 4.91 | 1.57 | 2.97 | 0.74 | 1.93 | 6.44 | 34.28 | 43.08 |
| Mountains | 1.79 | 0.44 | 5.11 | 1.52 | 3.33 | 0.69 | 2.04 | 6.45 | 34.18 | 52.05 |
| Orbit | 1.67 | 0.49 | 5.20 | 1.66 | 3.10 | 0.81 | 2.30 | 6.59 | 34.82 | 52.22 |
| Forest | 1.82 | 0.43 | 4.90 | 1.49 | 2.58 | 0.71 | 2.03 | 6.61 | 34.70 | 46.93 |

All twelve runs stopped presenting primary frames while hidden.
During the two original reference runs, editing CPU was 14.58% and
16.40%. In a separate replay before native transient layers, it was
21.94% and 14.07%. This variability and random events limit conclusions
from small differences. Show excludes the deferred scene. A faster
primary presentation need not produce earlier results after a long hide.

## Selection and query variants

The first storefront applied 85% opacity to a group spanning the query
box while searching. Keep the group at full opacity and retain the
sleeping cat and the heart on clear. In two new runs, edit encode p50
fell from 2.80 to 0.74 ms and edit CPU from 21.47% to 18.39%.
Navigation CPU changed from 10.97% to 11.08%.

The first orbit selection rotated four independent corner drawings.
Pre-rotating the paths reduced edit encode p50 from 1.78 to 1.60 ms
and CPU from 21.60% to 21.38%. Fitting the corners into a single
drawing reduced that time to 1.42 ms with 20.98% CPU, but navigation
CPU rose from 9.96% to 11.06%. Keep the original independent corners.
The final revision changes only the radar state. It scans while idle and
pauses during search. The clear pulse still plays. Both selection
variants and the radar revision used two processes each.

## Direct input cross-check

Use a fresh test process for each scene. Run the five scenes between
two Moonwake runs, then repeat orbit with the revised radar state.
After the same 8.5 s list warm-up, submit one arithmetic query and wait
400 ms. Send 30 alternating arithmetic inputs directly at 130 ms intervals.
Read the matching query state once at +110 ms. Require complete visible
results for that query. There is no pre-input snapshot or completion
polling loop. Use the median per run for timing and the mean of the two
reference runs, summing drops. RPC measures acknowledgement. Next measures time to the
next presentation and can include an unrelated frame. Times are ms.

| Scene | CPU % | End MiB | RPC | Next | Encode | Frames/s | Drops |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Moonwake | 18.84 | 88.00 | 1.16 | 6.03 | 1.21 | 17.09 | 1 |
| Railway | 16.88 | 88.80 | 1.20 | 5.66 | 0.68 | 16.96 | 0 |
| Storefront | 16.19 | 90.00 | 1.27 | 5.34 | 0.65 | 16.98 | 0 |
| Mountains | 16.11 | 95.00 | 1.18 | 5.29 | 0.59 | 16.96 | 0 |
| Orbit | 16.58 | 90.50 | 1.16 | 5.75 | 0.72 | 16.97 | 0 |
| Forest | 16.20 | 94.40 | 1.44 | 5.93 | 0.69 | 17.22 | 0 |

Each run returned 30 matching, complete results. The earlier fitted
orbit variant used 19.72% CPU and took 7.64 ms to the next presentation,
with one dropped frame. The final five scenes had no drops in this test.
The reference used 17.23% and 20.46% CPU. The two input protocols
differ in warm-up, query transitions, observation and sample count.
Treat the two rankings separately. The direct check does not measure
when a matching result first became visible.

## What kept the launcher busy

- The first railway drawing consumed 31.24% and 29.41% CPU on a stationary
  list despite just two primary presentations/s. The top window could
  not compose a tiled strip inside a group. Keeping one texture, moving
  it with the group and clipping the last replicas brought a trial down
  to 2.50%. Process footprint after navigation changed from 123.5 and
  122.0 MiB to 115.1 MiB. One trial still encoded navigation at 7.52 ms
  p50. Improving the top window alone did not fix the main window.
- The storefront dropped from 33.65% to 16.50% CPU but still presented
  61.57 primary frames/s. A selected-row fade trial drove navigation to
  78–79 presentations/s and 37.61–38.60% CPU on the storefront and
  railway. Keep a static illustrated selection, an opaque toolbar and a
  reusable background tile. Preserve motion in the top and toolbar.
- The mixed-scene change left random bursts after clearing the input.
  Empty-query CPU in two railway runs reached 6.56% and 11.85% even
  with only 1.90 primary presentations/s. In separate, temporary copies,
  set only the first top interval's minimum and maximum to 5.3 s.
  Sample a stationary populated list at 3.3–4.7 s, 5.6–7.0 s and
  9.6–10.8 s. Use identical drawings and timings for both executables.

The early event overlapped startup activity. CPU in the preceding 1.4 s
ranged from 69.57% to 100.80%. Use this only as a diagnostic. Repeat with
a 9.3 s first interval and measure during the event from 9.6 to 10.8 s.
Use one run per cell, reversing the order of the five scenes for the
second build. The comparison changes only the handling of temporary
layers. Each column reports Wox CPU as a percentage of one core.

| Scene | Early before | Early after | Warm before | Warm after |
| --- | ---: | ---: | ---: | ---: |
| Railway | 30.82 | 18.01 | 10.01 | 1.67 |
| Storefront | 21.81 | 16.48 | 10.48 | 0.95 |
| Mountains | 21.46 | 15.21 | 10.91 | 0.91 |
| Orbit | 20.68 | 17.38 | 11.58 | 0.91 |
| Forest | 21.77 | 17.82 | 9.98 | 1.01 |

The primary window stayed at about 1.66 presentations/s for both builds
in the 1.2 s warm sample. Its rate alone missed the work in the accessory.
The earlier and later probes used the initial selection and query artwork,
which did not change the top window drawings or triggers.

## Full redraw check

Force a complete top-window paint and software render on macOS at 800
logical units wide. Advance time at 60 Hz, skip the first five frames and
take the median of the following 60. Measure the first paint separately
with a new painter. Verify that the composited variant can be recorded
and that closing each painter returns the image budget at every density.
The final column measures the software painter's image reservations,
not total process or GPU memory.

| Scene | 1× ms | 1.25× ms | 1.5× ms | 2× ms | First 2× ms | 2× MiB |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Moonwake | 3.61 | 5.50 | 7.87 | 13.50 | 18.21 | 3.49 |
| Railway | 3.26 | 5.05 | 7.18 | 12.50 | 14.78 | 2.80 |
| Storefront | 2.93 | 4.60 | 6.60 | 11.64 | 13.49 | 2.52 |
| Mountains | 2.57 | 4.02 | 5.80 | 9.97 | 26.69 | 3.05 |
| Orbit | 3.04 | 4.73 | 6.77 | 11.80 | 27.59 | 2.49 |
| Forest | 3.17 | 4.95 | 7.14 | 12.62 | 34.99 | 2.95 |

Before tightening the drawing bounds and reducing the resolution of
diffuse light behind the detailed foreground, railway, storefront, orbit
and forest took 14.38, 14.67, 15.99 and 14.56 ms at 2×. The cold forest
sample fell from 45.65 to 34.99 ms. Mountains, orbit and forest still
took longer than Moonwake on a single cold software paint. Keep the
preparation path and warm reuse. These checks bypass native scheduling.
Measure native Windows and Linux drivers separately, and compare
WindowServer CPU and GPU cost on a controlled desktop before drawing
conclusions about power use.
