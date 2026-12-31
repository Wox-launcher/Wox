# Memory during animated WoxView paths

Keep one raster per moving outline on the original sampling grid. A shared
[frame scratch buffer](../ui/woxview/decoration.go) and a stable crop around
all keyframes reduced allocations while painting a stack of 16 sparse paths
by 84%. The [path implementation](../ui/woxview/node_morph_path.go) stores
one value and slope per coordinate at each key. Adjacent cubic segments
share those samples. Passive scenes can release the original intermediate
outlines. Native two-pose playback still uses both originals.

[Motion clips](../ui/launcher/theme_sequence.go) are validated at installation.
Decode each selected clip on its first visible sample and keep it through
the session. A stopped session drops the sequence even when an older surface
callback remains reachable. This trades work on the first selected frame
for less work on every show. Playback timing, resolution, image budgets and
GC scheduling are unchanged.

These measurements describe the original experiment. The integrated renderer
also reuses layouts and batches compatible outlines. Direct App show and
active-row selection clips share immutable documents across mounts. Branches
chosen at runtime and delayed clips still use session-local decoding.

## Reproduction

MBP-M3Max-01 on 2026-12-29, Mac15,11, M3 Max, 36 GiB, macOS 27.3
(26C62), built-in 3456 × 2234 Retina display at 2× on AC. Go 1.26.5
arm64, c5a3f7e21 before and with the local changes. As in the
[theme switching replay](2026-12-29-dynamic-theme-switching.md), use optimized
development binaries with tags `sqlite_fts5,wox_automation,wox_ghostty`,
here with `GODEBUG=memprofilerate=131072`. Run directly without Delve
or a supervisor. Use fresh isolated profiles with Koi and Inkstone 1.13.0
as the active theme, holiday decorations, onboarding and telemetry off.
No personal profile or plugin checkout is needed.

Use the [macOS automation client](macos/workload.py). Wait three seconds,
show the launcher and sample home after two seconds. Warm up with two
20-query blocks, then measure five 10-query blocks. For each block use
Python `random.Random(seed).choices(["1+1","settings","wox","readme"], k=count)`
with seeds 1 through 7. Wait for query completion plus 140 ms, clear, wait
70 ms. Sample `perf.runtime_stats` about every 100 ms during each block.
After block two also hold each query in pool order for 700 ms after
completion and the empty launcher for three seconds. Take three readings
350 ms apart for each visible state. Hide after every block, verify hidden
state and use the median at 10, 12 and 14 seconds. Capture heap profiles
after sampling with no forced collection.

## Launcher physical footprint

MiB from `ri_phys_footprint`, launcher only. Active is the median of five
block medians. The observed maximum can miss short peaks. Baseline PID
89141, candidate PID 90646.

| Checkpoint | Before | After | Saved MiB | Saved |
| --- | ---: | ---: | ---: | ---: |
| Active | 134.60 | 109.55 | 25.05 | 18.6% |
| Highest active sample | 150.42 | 122.64 | 27.78 | 18.5% |
| 1+1 | 124.83 | 99.67 | 25.16 | 20.2% |
| settings | 139.77 | 116.66 | 23.11 | 16.5% |
| wox | 134.13 | 116.83 | 17.30 | 12.9% |
| readme | 133.77 | 116.27 | 17.50 | 13.1% |
| Empty, visible | 126.06 | 102.81 | 23.25 | 18.4% |
| Hidden after warm-up | 101.66 | 90.91 | 10.75 | 10.6% |
| Hidden after 50 measured queries | 106.74 | 91.66 | 15.08 | 14.1% |

| Measured queries since warm-up | 0 | 10 | 20 | 30 | 40 | 50 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Before, hidden MiB | 101.66 | 103.16 | 103.83 | 106.41 | 106.17 | 106.74 |
| After, hidden MiB | 90.91 | 92.03 | 91.70 | 92.00 | 91.92 | 91.66 |

The last hidden Go HeapAlloc reading went from 24.97 to 18.50 MiB.
The sampled heap attributed 5.59 MiB to clip mounting before the change.
Sampled path preparation fell from 3.82 to 0.74 MiB at the warm hidden
checkpoint. These owners overlap. The profile is statistical and HeapAlloc
includes uncollected objects. The candidate shows no sustained growth over
the five blocks. In the final profiles, cumulative allocations under
`ParseDecoration` for sequence clips were about 238 MiB at mount before
and 16 MiB on demand after. Different random clip choices can affect this
total. The remaining large sampled owners include raw theme JSON.

Median block CPU fell from 72.3% to 56.9% of one core. Median block query
completion rose from 10.43 to 11.50 ms, and the median first completion
after show rose from 13.42 to 15.58 ms, including one 165 ms candidate
outlier. Timing includes RPC polling. The live index returned 63 vs 103
results for `wox`, 5 vs 7 for `readme`, and identical counts for the other
two queries. Builds and tests overlapped parts of the replay. Use this
run to assess footprint, with a separate fixed-query check for wake time.

## Settings and wake checks

Use the automation client's Settings open and close calls, wait for the
search field and then the launcher input to return. After one warm-up
cycle and each subsequent five cycles, sample the hidden launcher at
10, 12 and 14 seconds.

| Settings cycles since warm-up | 0 | 5 | 10 | 15 |
| --- | ---: | ---: | ---: | ---: |
| Before, parent MiB | 110.74 | 110.56 | 109.52 | 111.36 |
| After, parent MiB | 90.66 | 100.72 | 101.95 | 98.22 |

There was no sustained leak signal in either series. The initial increase
after the candidate's first five cycles partly reversed. These parent
samples rely on UI closure and do not verify every helper exit.

In a reverse-order control run (candidate PID 91811 then baseline 92577),
warm up with one show and `1+1`, then repeat eight times. Hide for ten
seconds before repetitions 1 and 5 and 350 ms otherwise. Wait for the
first presentation before entering the query. Sample frame metrics 160 ms
after completion and clear for 240 ms before hiding.

| Median of eight wakes | Before | After |
| --- | ---: | ---: |
| Show request to presented launcher, ms | 92.48 | 37.74 |
| Show request to first visible result, ms | 102.02 | 52.21 |
| Query input to completion, ms | 6.66 | 11.04 |
| Active physical footprint, MiB | 128.39 | 102.24 |

The full wake improved while the query phase slowed. The frame counters
reported five drops before and nine after across the eight windows. Those
windows include resizing and do not isolate clip decode. Check first-use
draw time on larger clips before adding more work to the visible sample.
Final visible and hidden readings were 129.19 and 105.91 MiB before,
96.35 and 89.47 MiB after. Hidden `vmmap` summaries showed zero resident
IOSurface and 1,328 KiB of resident IOAccelerator graphics in both builds.
At 800 ms after Settings opened, parent and helper used 115.47 and 115.7
MiB before (helper 93318), 95.19 and 115.6 MiB after (helper 92564).
Both helpers had exited by the 1.5 second check after closing.

## Rendering checks

Run `go test -tags sqlite_fts5 ./ui/woxview -run '^$' -bench BenchmarkDecorationMorphStack -benchmem -benchtime=350ms -count=3`
with the [same benchmark](../ui/woxview/path_timeline_test.go) on both
revisions. Median bytes per frame fell from 1,905,657 to 312,410 and
median time from 835 to 259 µs. The benchmark builds the display list
without native presentation.

In a separate probe, paint each theme layer into a fresh display list at
750 × 68 logical units, scale 2, 60 Hz timestamps, 20 warm-up then 300
measured frames with one painter per layer. The exterior went from
4,957,188 to 912,311 bytes/frame, and the background from 1,488,420 to
474,879. Raster reservations went from 3.64 to 1.59 MiB and 0.96 to
0.38 MiB respectively. These are layer probes, separate from the live
window measurements.

Compare seeded previews (42, width 800) for idle, search and actions at
0, 2850, 11675, 25250, 36650 and 47650 ms with scales 1, 1.5, 2, 1.5,
2 and 2. The first unaligned crop changed up to 1,520 pixels by more than
four channel levels per frame. Aligning to four source pixels reduced this
to 1,152. Native filtering still differs on some transformed edges. The
synthetic stripe matches the uncropped software reference at all three
scales, including the widest intermediate pose.

## Second pass on the same day

Compare against the first pass above with the same build settings. Pack
only the coordinates used by each command. A passive morph can interpolate
style and progress without copying the builder or cloning props. Use its
compiled identity, ink and raster dimensions for cache lookup. Each painter
keeps up to 64 KiB of fixed-point coverage scratch and releases it on close.
Larger and floating-point rasters share temporary storage for one pass.

| Identical inputs | First pass | Second pass |
| --- | ---: | ---: |
| Synthetic 16-path stack, bytes/frame | 312,410 | 250,794 |
| Synthetic 16-path stack, µs/frame | 259 | 242 |
| Exterior, bytes/frame | 912,200 | 732,731 |
| Background, bytes/frame | 474,789 | 339,734 |
| Large clip decode, bytes/clip | 4,938,236 | 4,630,263 |
| Compiled background and exterior, live bytes | 2,380,384 | 2,149,632 |
| Same layers with painter, live bytes | 4,565,936 | 4,376,368 |
| Additional six compiled clips, live bytes | 2,070,424 | 1,750,888 |
| Layers, painter and six clips, live bytes | 6,636,376 | 6,127,320 |

Reuse the benchmark and layer probe above. All 18 fixed preview PNGs
matched byte for byte between passes. Measure clip decoding over 60
iterations cycling through the six views larger than 100,000 bytes in
size order. Median decode time stayed near 7 ms. For live bytes, use a
separate process and subtract HeapAlloc with just the theme loaded.
Keep the two compiled layers alive, paint 20 frames with a shared painter,
then also hold the six decoded clips. Run two collections at each checkpoint
in this isolated probe only. Take medians over six runs after one warm-up.
The six-clip case measures potential residency if all choices have played.

### Real launcher

Use the same mixed workload, this time after a five-second startup wait,
1.5 seconds of empty input and 13 wake cycles. Hide for 350 ms, show,
wait 100 ms, query `1+1`, wait 260 ms, then clear for 220 ms. Instrument
clip preparation using a temporary Go build overlay on both sides.

| Mixed workload | First pass PID 95861 | Second pass PID 98981 |
| --- | ---: | ---: |
| Active median / highest sample, MiB | 110.46 / 124.75 | 117.81 / 132.97 |
| Hidden after warm-up / 50 queries, MiB | 95.77 / 97.16 | 104.78 / 105.11 |
| Final hidden HeapAlloc, MiB | 18.87 | 18.39 |
| Final hidden Go retained memory, MiB | 43.07 | 40.62 |
| Mixed completion / first completion in block, ms | 10.41 / 13.43 | 10.15 / 38.08 |
| Median CPU, percent of one core | 55.77 | 54.31 |
| Parent after 0 / 5 / 10 / 15 Settings cycles, MiB | 95.78 / 97.66 / 101.05 / 99.85 | 99.13 / 105.11 / 108.95 / 106.97 |

All Settings helpers exited after closing. Physical footprint increased
in this run despite lower retained Go memory. Search returned 63 vs 104
results for `wox` and 6 vs 7 for `readme`. The slowest first completion
was 102.88 ms in the second pass. Neither build exceeded 16.67 ms of
recorded frame work in the five measured blocks. Fast input usually
cancels the 1.1-second selection delay, so it cannot test playback onset.

### Controlling result count and measuring first playback

Use four isolated profiles in second, first, first, second pass order
(PIDs 281, 1438, 2170, 2890). For each process repeat six wake cycles as
above with the same single calculator result. Reset render metrics 800 ms
after query completion, wait another 700 ms and sample before clearing
for 150 ms. This captures the first large animation in each session.
Then run three ten-query blocks of the same input with the usual
140/70 ms pacing. Sample empty input after 1.5 seconds and hidden at
10, 12 and 14 seconds. Report medians over all six blocks per build and
both hidden checkpoints per build.

| Fixed calculator query | First pass | Second pass |
| --- | ---: | ---: |
| Active physical footprint, MiB | 110.22 | 104.60 |
| Highest active sample, MiB | 116.08 | 108.13 |
| Hidden footprint by run, MiB | 102.28, 93.94 | 90.92, 89.19 |
| Hidden HeapAlloc, MiB | 17.09 | 16.88 |
| Block query completion, ms | 9.53 | 8.89 |
| Show to first result excluding first wake, ms | 149.70 | 151.48 |
| Input to completion excluding first wake, ms | 8.17 | 8.58 |
| First playback frames above 16.67 ms / sampled | 12 / 319 | 0 / 343 |
| Worst recorded first playback frame, ms | 24.86 | 10.95 |
| Median of first playback frame p95s, ms | 4.98 | 6.55 |
| Fast query blocks, renderer drop counter | 86 | 92 |

Recorded frame work sums build/layout, draw recording and native encode.
It excludes presentation waits. The counter for dropped frames is a
different metric. Both versions had zero recorded frames above 16.67 ms
during the fast blocks. The first completion on a fresh process ranged
from 94 to 118 ms across both builds.

Live delayed clips with a view of at least 64 KiB can use a single
[background decode](../ui/launcher/theme_sequence.go) per window, starting
five frame intervals ahead. A missed deadline skips to the current pose
without blocking the UI. The fixed run removed the large onset spikes
while typical onset frame costs rose. Immediate clips still decode
synchronously. The first-pass physical footprint varied by over 8 MiB
between the two hidden runs. The smaller compiled heap and lower
allocation rate are reproducible, while the full-process savings depend
on the workload.

## Third pass on mixed queries

The earlier 7.35 MiB increase cannot be assigned to one owner retrospectively.
The old samples cover two different workloads. On repeat runs, much of
the difference between processes was present before the mixed block.
An extra result can also resize a window even when its content is cheap.

### Separating startup from query cost

Use the machine, build tags, profile settings and theme above. The first
pass was reconstructed by undoing the second-pass changes in a temporary
build overlay. Use a second overlay to seed each playback as in the
[preview](../ui/launcher/theme_preview.go), with seed 42. For count
controls only, deliver synthetic rows at `App.applyResults` on completion
of four test inputs. Use consecutive IDs, numbered labels, the same
subtitle and embedded icon, with no preview. The search pipeline still
runs. These rows measure the list and window costs separately from the
content of live results. No fixture or seed override ships in Wox.

Start a new isolated process per arm. Wait 5 seconds, show empty input
for 1.5 seconds and run two cycles of hide for 350 ms, show, wait 100 ms,
query the one-row input, record frames from 800 to 1500 ms after
completion, clear and wait 150 ms. Sample the empty launcher. Warm up
with 20 inputs and seed 1. Hold each input once, sampling the footprint
and logical window bounds after 300 ms. Clear and measure three 10-input
blocks with seeds 3 to 5, the same 140/70 ms pacing and an 80 ms sampler.
Take a median of three readings at 10, 12 and 14 seconds hidden.
Use `vmmap -summary` and heap profiles after the checkpoints.

All four cold processes indexed 291 apps with 240 cache misses. The
750-unit window at 2× had heights 73 when empty, 174 for one row, 454
for six, 510 for seven and 566 for 31, 63 or 104. The low counts were
1/31/63/6 and high counts were 1/31/104/7. Values below are MiB.

| Build, count, PID | Empty before mixed | Active | Active minus empty | Hidden | Hidden HeapAlloc | Hidden default malloc allocated / fragmentation |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| First, low, 6050 | 98.64 | 106.24 | 7.60 | 92.02 | 17.27 | 14.5 / 22.5 |
| Second, low, 6788 | 100.66 | 108.60 | 7.94 | 92.75 | 17.07 | 14.5 / 24.2 |
| Second, high, 7557 | 106.13 | 112.16 | 6.03 | 93.49 | 17.10 | 14.5 / 22.2 |
| First, high, 8302 | 98.08 | 105.47 | 7.39 | 89.19 | 17.29 | 14.5 / 23.9 |

For the high-count pair, the empty gap was 8.05 MiB and the active gap
was 6.69 MiB. The second pass had 4 MiB of dirty `Malloc Large (empty)`
already at the empty checkpoint. The first pass had none. Hidden
IOSurface dirty bytes were zero throughout. VM categories overlap with
other counters and should not be added to Go retained memory.

### Varying row counts in the same process

Clone the first run's application and icon cache into each fresh profile
for all further arms. All 240 entries hit and all 291 apps were indexed.
The warmed startup materially changes the baseline. Compare within a
series only. After warm-up and held inputs, use four 12-input blocks,
always seed 5. Alternate low/high/high/low and high/low/low/high. The
native trial bypasses persistent image slots on moving poses. Each row
is a separate comparison of two low and two high block medians.

| Build, PID | Low MiB | High MiB | Difference MiB |
| --- | ---: | ---: | ---: |
| Second, 9547 | 89.36 | 91.04 | +1.68 |
| Native trial, 9654 | 88.94 | 90.83 | +1.89 |
| Native trial, 9789 | 87.75 | 89.26 | +1.52 |
| Second, 9890 | 101.03 | 103.41 | +2.38 |

PID 9890 jumped from 79.60 MiB empty to 90.22 MiB cleared after warm-up.
HeapAlloc fell from 22.72 to 19.20 MiB. Dirty `Malloc Large (empty)`
increased from 0 to 6.5 MiB, then returned to zero after hide. The
default malloc zone's allocated bytes went from 10.8 to 10.4 MiB.
This identifies freed native pages as a contributor to this spike.
The snapshot cannot identify the allocating call site. Keep the existing
idle cleanup schedule.

The original inputs still gave 1/31/98/7 rows on PID 10840 and 1/31/63/5
on PIDs 10936, 11081 and 11199 with the same warm cache. The first and
last were a trial including packed source sections. The middle two used
the second pass. Active medians were 92.63, 87.67, 90.86 and 90.52 MiB
respectively. Do not combine the unmatched runs to claim savings.

### Retained owners and changes

- The [macOS encoder](../ui/runtime/internal/window/native_darwin.m)
  cached a native copy even for images superseded on the next tick.
  During first playback the main window held about 0.875 MiB and evicted
  about 5.5 entries per frame. The native trial held 0.105 MiB and
  evicted zero. The final version allows a held pose to enter the cache
  on reuse, sharing pixels and preserving existing display lists.
- Heap profiles showed several MiB in `parseThemeV3`. The
  [source document](../common/theme_schema_v3.go) now stores compressible
  sections of at least 64 KiB as lossless S2 blocks. Playback still uses
  the resolved views. Export and retargeting restore the relevant bytes.
  No on-disk format or image resolution changes.
- In a separate probe, load the same theme once to warm up, then five
  times. Subtract HeapAlloc with only the file bytes held from HeapAlloc
  with the parsed theme held. Collect twice at both endpoints only in
  this probe. Median live bytes fell from 3,254,064 to 2,484,336 (23.7%).
  Parse medians were 311.41 and 295.09 ms, export 10.03 and 10.38 ms.
  Builds and tests overlapped this separate probe, so the timing does
  not establish a loading speedup. Export and all 18 seeded PNGs matched
  by SHA-256.

### Final matched replay

Run the second pass, third pass, third pass and second pass in order,
one new PID per run. Keep real calculation and settings queries. Use
fixed rows for the two variable lists. Verify counts and bounds on held
inputs and the sequence of counts on every timed block. Use the warm
index cache above. Keep the two playback windows, then warm up with
two 20-query blocks using seeds 1 and 2. Hold each result for sampling,
then run five 10-query blocks using seeds 3 through 7. Each block uses
Python `random.Random(seed).choices` over the same four inputs. Wait
140 ms after completion and 70 ms after clearing. The visible checkpoints
use three readings 200 ms apart. Sample hidden at 10, 12 and 14 seconds.
No forced collections or working set trims in the replay.

Use medians across processes for checkpoints and held results. Active
is the median of ten block medians per build. The maximum is the
largest observed sample, subject to the 80 ms sampling interval.

| Footprint in MiB | Second | Third | Difference | Change |
| --- | ---: | ---: | ---: | ---: |
| Before warm-up | 80.64 | 77.48 | -3.15 | -3.9% |
| Held 1 | 90.92 | 83.08 | -7.84 | -8.6% |
| Held 31 | 104.15 | 98.28 | -5.88 | -5.6% |
| Held 63 | 104.60 | 99.42 | -5.19 | -5.0% |
| Held 6 | 100.26 | 94.08 | -6.17 | -6.2% |
| Cleared after warm-up | 87.35 | 81.94 | -5.40 | -6.2% |
| Active | 94.87 | 88.37 | -6.50 | -6.9% |
| Highest sample | 108.99 | 101.36 | -7.63 | -7.0% |
| Cleared after 50 | 88.56 | 83.12 | -5.44 | -6.1% |
| Hidden | 77.06 | 69.89 | -7.18 | -9.3% |

The four active medians in execution order were 95.80, 88.22, 88.52
and 92.47 MiB. Already 5.40 MiB of the 6.50 MiB gap appeared before
the measured queries. The increase over that cleared state was 7.52
versus 6.43 MiB. Active HeapAlloc went from 22.71 to 21.66 MiB and Go
retained from 46.14 to 43.71 MiB. Hidden HeapAlloc went from 15.61 to
14.85 MiB. At the warm visible checkpoint default malloc fragmentation
was 14.0 and 14.6 MiB before, 10.7 and 12.1 MiB after. The difference
in process memory includes allocator variation. Do not project a fixed
6.50 MiB saving to other runs.

Main-window image residency during first playback fell from 0.875 to
0.105 MiB in both pairs. Later mixed blocks can still retain reusable
poses. One third-pass process reached 1.483 MiB versus 1.064 MiB in
both second-pass processes. Keep that reuse instead of flushing the
cache and rebuilding the same images on subsequent draws.

### Cleared and closed checkpoints

The count starts after warm-up and held inputs. Each cell shows
physical footprint in MiB after clearing the input.

| Build, PID | 0 | 10 | 20 | 30 | 40 | 50 | Hidden |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Second, 12297 | 89.17 | 90.02 | 89.83 | 89.89 | 91.08 | 90.80 | 79.25 |
| Third, 12627 | 81.70 | 82.45 | 80.69 | 81.67 | 82.28 | 82.41 | 70.14 |
| Third, 12842 | 82.19 | 83.53 | 81.20 | 82.02 | 82.80 | 83.83 | 69.64 |
| Second, 12971 | 85.53 | 86.13 | 84.74 | 85.99 | 86.22 | 86.31 | 74.88 |

After the hidden checkpoint in the first pair, verify that the settings
helper starts and exits on each cycle. Sample the launcher three times
at 1.0, 1.2 and 1.4 seconds after each group, then again after a further
10, 12 and 14 seconds.

| Build, PID | 1 close | 6 closes | 11 closes | 16 closes | Settled MiB |
| --- | ---: | ---: | ---: | ---: | ---: |
| Second, 12297 | 86.47 | 87.64 | 92.47 | 91.92 | 87.11 |
| Third, 12627 | 77.38 | 78.94 | 86.17 | 81.85 | 74.35 |

Cleared values fluctuate within a few MiB. Settings spikes subside
after idle. Neither series showed sustained growth warranting a longer
leak confirmation. This short workload cannot rule out slow leaks.

### Responsiveness

| Metric | Second | Third |
| --- | ---: | ---: |
| Median block completion time per input, ms | 9.58 | 9.54 |
| First input per block, ms | 10.77 | 11.08 |
| Median CPU, percent of one core | 56.05 | 54.69 |
| Median block frame p95, ms | 3.95 | 3.94 |
| Worst block frame, ms | 7.59 | 8.95 |
| Block frames over 16.67 ms / sampled | 0 / 2116 | 0 / 2086 |
| Block renderer drop counter | 158 | 148 |
| Worst playback onset frame, ms | 9.21 | 9.18 |
| Playback onset frames over 16.67 ms / sampled | 0 / 115 | 0 / 116 |
| Show to presented launcher, ms | 28.98 | 33.96 |

Frame work still excludes presentation waits. The drop counter includes
coalescing. The worst mixed sample increased even though the typical
frame cost was stable. The four shows per build merit a separate check.

Repeat in reverse build order using four more fresh processes (third
13579, second 13614, second 13673, third 13752). Each process uses one
warm-up and 12 measured cycles. Hide for 350 ms, show until the first
presented frame with the input visible, wait 100 ms, query the calculator,
wait 140 ms after completion, clear and wait 150 ms. The first-result
time includes the deliberate wait. The final candidate also preserves
the existing borrowed-pixel path for uncached images over 1 MiB. That
large-image adjustment followed the mixed run and is covered separately
by an offscreen replay test.

| 24 warm wakes per build | Second median / p95 ms | Third median / p95 ms |
| --- | ---: | ---: |
| Show to presented launcher | 31.41 / 36.95 | 31.76 / 34.98 |
| Show to first visible result | 146.44 / 169.40 | 147.74 / 151.76 |
| Input to completion | 7.98 / 27.45 | 8.02 / 10.20 |

The earlier 5 ms gap did not reproduce. The second pass included two
slow completions in one process, so this does not establish a tail latency
improvement. No recorded frame work exceeded 16.67 ms in 466 and 479
samples. The renderer counted 32 and 25 drops. These checks cover short
hides on this display, not every refresh rate or a cold system wake.
Keep the current idle cleanup and animation cadence. The remaining
native allocator slack is variable, and more aggressive trimming could
add work to subsequent queries.
