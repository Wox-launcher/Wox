# Selection CPU and retained memory with Victoria Harbour on macOS

**Decision** · Keep the authored fireworks, selection timelines and foreground
particles. Move a compatible static window drawing below an animated row
and retain paused particles at their final group opacity. Store solid dots
without a separate cubic path per circle. These are [general theme rules](../ui/launcher/theme_motion.md).
The JSON, animation cadence and cache limits stay unchanged.

## Replay

On 2026-12-28, MBP-M3Max-01, Mac15,11, M3 Max, 36 GiB, macOS 27.3
(26C62) arm64, built-in 2× display, AC. Build `c6f275102` before and
after the local launcher, runtime and WoxView changes, keeping the same
unrelated action panel edits. Use Go 1.26.5 and optimized
`go build -tags=sqlite_fts5,wox_automation,wox_ghostty` executables
without Delve. Use Victoria Harbour 1.2.2 (498,257 bytes) in fresh
temporary smoke profiles, with onboarding, telemetry and repaint debug
disabled. Use 800 logical units of width, 11 rows and a synthetic
500-result list. The main window was 800 × 739 and the top window 800 × 72.

Use the [scene replay](2026-12-28-woxview-scene-tiles.md#replay).
Warm for 8.5 s, observe for 3 s, press Down 24 times 75 ms apart,
then alternate `1+1` and `1+19` 20 times 130 ms apart. Check completion
and sample memory after each edit. Clear, wait 2.4 s and measure for
2.1 s. Cycle through five 130 ms hides with input 60 ms after show.
Hide again, wait 10.2 s, measure for 2 s, check visibility and submit
the first query after showing. Compare the two baseline processes
(54523 and 68917) with two final processes (74545 and 76118).

Use the mean of the two phase endpoints in MiB of macOS physical
footprint for the launcher, including its accessory window. For edits
use the mean of the two run medians and the largest sample across
both runs. These samples exclude startup. No forced GC or profiling
in the timed runs.

| Phase | Before | After | Saved MiB | Saved % |
| --- | ---: | ---: | ---: | ---: |
| Settled list | 133.2 | 117.7 | 15.5 | 11.6 |
| After Down | 142.2 | 124.7 | 17.5 | 12.3 |
| Completed edits, median | 122.3 | 103.3 | 19.0 | 15.5 |
| Completed edits, sampled maximum | 140.3 | 112.1 | 28.3 | 20.2 |
| Empty query | 120.6 | 105.3 | 15.3 | 12.7 |
| Hidden | 108.0 | 90.8 | 17.3 | 16.0 |

Post-navigation ranges were 141.9–142.4 and 121.7–127.7 MiB.
Go retained memory (`Sys - HeapReleased`) fell from 48.1 to 41.4 MiB
at that point. It overlaps the process footprint. CPU measures Wox process
time as a percentage of one core. WindowServer and GPU cost were not
measured. Drops are totals across the two runs for the primary window.

| Phase | CPU before | CPU after | Drops before | Drops after |
| --- | ---: | ---: | ---: | ---: |
| Settled list | 1.20% | 1.19% | 0 | 0 |
| Down | 48.09% | 13.76% | 6 | 0 |
| Edits | 34.09% | 20.63% | 21 | 1 |
| Empty | 1.63% | 0.87% | 0 | 0 |
| Hidden | 0.19% | 0.22% | 0 | 0 |

During navigation, main presentations fell from 77.8 to 19.7/s as
Core Animation handled intermediate frames. Both builds presented twice
per second on the settled list and stopped while hidden. Mean per-run
native encode p50/p95 fell from 8.05/9.75 to 2.66/4.77 ms on Down.
During edits the remaining frames had a higher median and lower tail,
0.53/6.00 to 2.09/3.70 ms. Median dispatch to the next presentation
fell from 10.61 to 6.52 ms on Down and 7.78 to 7.63 ms during edits.
That frame can include unrelated changes such as the caret.

Across ten warm shows per build, median first presentation was 2.20
and 2.56 ms and median input RPC at +60 ms was 6.33 and 6.16 ms.
First completed query after a long hide took 51.3/38.9 and 58.2/74.6 ms.
The median of 40 edit completion times **increased** from 30.08 to
32.66 ms, including an initial snapshot and 25 ms polling. A CPU
reduction does not establish faster query completion.

### Direct input

Check the same input pattern without snapshot polling.
After the same 8.5 s warm-up, settle on `1+19`
for 400 ms. Alternate 30 inputs per run at 130 ms intervals, checking
the text, visibility, completion and positive result count once at
+110 ms. Compare baseline 71282 and 73286 with final 75260 and
76827. All 60 checks passed on each build.

| Metric | Before | After |
| --- | ---: | ---: |
| Mean Wox CPU | 35.31% | 16.47% |
| Mean end footprint, MiB | 120.5 | 103.8 |
| Median input acknowledgement, ms | 0.60 | 0.88 |
| Median time to next main presentation, ms | 8.08 | 3.45 |
| Dropped main frames, total | 26 | 0 |

Input acknowledgement took longer while the next presentation arrived
sooner. The check at +110 ms gives an upper bound on observed query
completion. It cannot identify the first frame with matching results.

### First query after a long hide

Repeat six times in each process (baseline 78343, final 77545).
After the list warm-up and one completed arithmetic query, clear the
input, wait 200 ms and hide for 12.2 s. Check visibility and footprint.
Show, send `1+1` immediately after the show call returns, then read
query state with a 2 ms gap until visible matching results are complete.
Allow at least 160 ms from input before clearing again. This uses a
different observation method from the main replay.

| Median per six cycles | Before | After |
| --- | ---: | ---: |
| Hidden footprint, MiB | 106.1 | 87.0 |
| Show to first main presentation, ms | 4.90 | 5.67 |
| Show to completed query, ms | 35.79 | 39.48 |
| Input to acknowledgement, ms | 9.08 | 9.09 |
| Input to completed query, ms | 17.15 | 18.26 |

Each build recorded five dropped frames and one slow query on cycle
five (84.3 and 98.1 ms from input). Other queries took 16.1–18.7
and 13.2–20.0 ms. This leaves a small median wake cost and an
unexplained tail. Correlate the first matching result presentation
with UI scheduling and native uploads before increasing warm retention.

## Repeated queries and hidden footprint

Use the original and the intermediate build with packed circles and a
scratch path, one process each (61298 and 70361). After the same
list warm-up, rotate through `1+1`, the synthetic list, `1+19`, `1+3`
and `1+27` every 135 ms, shifting the first entry by one each block.
Warm twice with 20 queries and measure five blocks of ten. Clear and
hide after each block. Check that the window remains hidden at 10.25,
11.25 and 12.25 seconds. Report the median physical footprint and last
Go HeapAlloc in MiB. All hidden intervals had zero main presentations.

| Queries | Before | After | Heap before | Heap after |
| ---: | ---: | ---: | ---: | ---: |
| 20 | 102.2 | 82.5 | 17.1 | 13.8 |
| 40 | 103.3 | 83.3 | 17.2 | 13.8 |
| 50 | 104.6 | 92.7 | 17.2 | 13.8 |
| 60 | 104.8 | 94.3 | 17.4 | 13.8 |
| 70 | 104.7 | 94.8 | 17.2 | 13.9 |
| 80 | 105.2 | 94.7 | 17.1 | 13.7 |
| 90 | 105.6 | 94.8 | 17.1 | 13.7 |

The intermediate process stepped up after warm-up without comparable Go
heap growth. It settled over the final three blocks. At 90 queries
both processes had zero resident IOSurface bytes and 304 KiB of
resident Core Animation regions in `vmmap`. This short series shows
lower retained memory and no sustained leak signal. The early increase
remains unattributed. Settings windows were outside this launcher replay.

## Attribution and rejected changes

- In separate single runs with copies of the theme, removing the top
  illustration left Down at 45.57% CPU. Removing only the foreground
  particle field gave 31.45%. Removing only row timelines gave 28.40%
  and 20.28 main presentations/s, with median encoding still at 12.82 ms.
  In a 4 s native sample at 2 ms intervals during repeated navigation
  (55338), 379 samples passed through `CGContextEndTransparencyLayer`
  versus 78 through rounded fills. The paused 14% foreground still
  needed a transparency group whenever the row requested a frame.
- The first native version (59259) cut Down CPU to 15.91% but raised
  settled list encode p50 to 4.33 ms. Enable clip-aware retained damage
  for the single image underlay. The two revised idle medians were
  0.398 and 0.488 ms.
- Separate sampled Go profiles after warm-up, with
  `GODEBUG=memprofilerate=65536`, attributed about 5.04 MiB to
  `prepareThemeMotion` before (55338), including 1.88 MiB to ellipse
  paths. After packing solid circles the corresponding sample was
  1.15 MiB (63670). Sampling is approximate. Keep the validated work
  charge and transform the same cubics on demand.
- Keep the 64 KiB shared texture threshold. A 16 KiB trial (63021)
  cut dirty Core Animation regions from 3,904 to 1,152 KiB relative
  to 63670, but dirty IOSurfaces rose from 21.1 to 23.9 MiB and their
  region count rose from 26 to 88. Down footprint improved in two
  additional short runs (114.6 and 110.4 versus 123.0 and 117.5 MiB).
  In the first full pair it rose from 121.7 to 125.9 MiB and edit CPU
  rose from 19.46% to 21.35%. Check WindowServer allocations and input
  latency across other illustration sizes before lowering this threshold.

## Circle rasterization and verification

In two intermediate replays (68207 and 69633) navigation used 13.87%
CPU and 122.7 MiB, editing used 21.01% CPU and the hidden footprint
was 91.2 MiB. In two direct input trials (71945 and 72601), CPU was
16.80%, median acknowledgement took 0.98 ms and the next presentation
took 3.85 ms. These runs used a scratch path per raster. This added about
31 KiB and 408 allocations each time the top scene was recorded. The
final implementation transforms each cubic directly from an immutable
unit circle. Compare the original and final WoxView code in two rounds
each, in reverse order for the second round. Parse just the steady top
view, then separately record a fresh native scene at 2× from a parsed
document and close it on every iteration. Use 900 ms per benchmark.

| Operation | Before | Final |
| --- | ---: | ---: |
| Parse, allocations | 48,789–48,792 | 36,414–36,421 |
| Parse, bytes | 12,655,683–12,657,298 | 11,946,920–11,947,906 |
| Parse, ms | 15.34–16.11 | 14.79–15.77 |
| Scene, allocations | 8,727 | 8,727–8,728 |
| Scene, ms | 4.08–4.19 | 4.07–4.27 |

Parsing allocates less. Timing ranges overlap. Software rendering of
the steady top scene matched the original across 65 frames sampled at
60 Hz from time zero at each of 1×, 1.25×, 1.5× and 2×. Image budget
reservations returned to zero after close. Checked the main window and
action panel captures separately. The software comparison does not
cover native filtering or random trigger times. Native testing covered
macOS only.

The [synthetic circle benchmark](../ui/woxview/node_drawing_test.go)
separates parsing from a cold 2× raster of 512 dots. It runs without
any theme installation. From `wox.core` use
`go test -tags=sqlite_fts5 ./ui/woxview -run '^$' -bench '^BenchmarkDrawingCircleFills$' -benchmem`.

## Follow-up on scene lifetime, row damage and particle fades

The baseline here **already includes** the optimizations above. Use a
fresh pair of builds of the same working tree before and after the
following changes, with the same machine, Go flags and unmodified theme.
These percentages cannot be added to the previous comparison.

- An asynchronous frame holds its source scenes from acceptance until
  encoding or discard. Closing a scene stops new readers. This fixes a
  race between texture retirement and the worker reading layer items.
  Keep the references across a busy retry and release them on coalescing,
  hide or shutdown. Native presentations own their independent packets.
- Compare complete clipped raster streams even when an underlay moves
  or restarts. Ignore empty fill placeholders, preserve explicit clears
  and apply any missing IOSurface history before accepting an empty diff.
  Keep the full repaint fallback for plane changes and incomplete frames.
- Cache one frozen pose per plane and reuse the native batch and installed
  sprite geometry. Reattach the packet on each submission so a dropped
  presentation cannot lose a plane. Sample opacity on the host during a
  fade while the compositor continues translation. Freeze only when the
  fade finishes. Static fields and reduced motion use the initial pose.

### Paired replay

Repeat the list, edits and hide sequence above and the direct input
sequence in separate fresh processes. After direct input, clear and wait
600 ms. Alternate `1+1` and empty 12 times at 460 ms intervals. Check
the query at +420 ms, including completion and a visible row for nonempty
queries. Disable automatic hide on blur in both temporary profiles and
verify window visibility at the start and end of each phase. Keep the
explicit hide and show calls. Exclude a pilot hidden during navigation
and two aborted runs whose checks required a visible row for empty input.
The first valid baseline stayed visible with no caret frames during
the settled interval, so avoid comparing idle CPU.

Use arithmetic means of three runs per build, including the mean of
per-run medians and p95s. Drops are summed. CPU is Wox process CPU as a
percentage of one core. Encode covers presented main-window frames.
The first presentation after dispatch may be a caret update. Query
completion uses a snapshot and 25 ms polling in the edits phase.

| Sequence | Baseline processes | Updated processes |
| --- | --- | --- |
| List through hide | 84586, 90041, 93526 | 88609, 91475, 94927 |
| Direct input and fades | 87182, 90789, 94233 | 89317, 92166, 95646 |

| Phase | CPU | Encode p50 ms | Encode p95 ms | Next presentation p50 ms | Drops |
| --- | ---: | ---: | ---: | ---: | ---: |
| Down | 14.43% → 11.20% | 3.71 → 1.10 | 4.60 → 2.05 | 7.12 → 4.25 | 0 → 0 |
| Edits with polling | 18.89% → 18.64% | 2.04 → 1.12 | 3.75 → 2.16 | 7.23 → 6.69 | 0 → 0 |
| Direct input | 20.30% → 13.55% | 2.30 → 0.67 | 4.22 → 1.37 | 7.68 → 3.42 | 1 → 0 |
| Fades | 22.84% → 14.27% | 2.72 → 0.12 | 4.68 → 1.40 | 6.44 → 2.75 | 43 → 11 |

Down and fade phases had similar presentation rates across builds
(19.76 → 19.53/s and 41.22 → 41.81/s). All 90 direct input checks
and 36 fade checks passed on each build. The direct input RPC median
fell from 1.26 to 0.85 ms. With polling, median completion went from
32.87 to 34.01 ms. The evidence supports cheaper rendering and quicker
presentation during direct input. It gives no evidence of faster query
completion. First presentation on a short wake averaged 3.36 → 3.27 ms
across run medians. First completed query after a long hide ranged from
35.6–66.7 and 33.2–37.9 ms. Three samples per build are insufficient for
a wake-time conclusion.

### Memory and compositor cost

Wox process physical footprint in MiB at each phase end, with the range
across the three processes in parentheses.

| Phase | Before this follow-up | After this follow-up |
| --- | ---: | ---: |
| Settled list | 115.7 (107.1–124.9) | 118.4 (112.2–127.7) |
| Down | 122.9 (115.3–130.2) | 126.2 (120.1–135.1) |
| Edits with polling | 102.2 (95.1–108.8) | 105.5 (99.3–114.1) |
| Direct input | 106.2 (99.9–112.9) | 102.0 (98.8–107.4) |
| Fades | 112.7 (107.1–119.9) | 106.3 (104.4–109.5) |
| Empty | 104.9 (99.2–111.3) | 104.9 (98.4–113.8) |
| Hidden | 90.9 (85.5–94.3) | 89.9 (81.7–100.8) |

During polled edits, the mean per-run median rose from 102.3 to 105.5 MiB
and the largest sample rose from 111.0 to 118.4 MiB. After Down, Go
retained memory was 41.7 → 41.1 MiB. The physical footprint rose 3.3 MiB
there, with 2.7 MiB of that difference already present before navigation.
The fade endpoint fell by 6.4 MiB. All endpoint ranges overlap. Treat the
process memory result as inconclusive. The new per-plane caches trade a
bounded live set for less repeated work. Keep the existing hide policy.

The [128-particle benchmark](../ui/woxview/node_particles_test.go)
isolates the immutable placement slice. Generating it took 1,123–1,138 ns,
4,096 B and one allocation per sample. A cache hit took 4.2 ns and zero
allocations. This excludes atlas validation, native submission and
compositing. Run `go test -tags=sqlite_fts5 ./ui/woxview -run '^$' -bench '^BenchmarkParticlePose$' -benchmem -benchtime=500ms -count=3`.
During direct input, counted image cache hits fell from 247–260 to 3–6
per run with zero image creates or evictions in both builds. The renderer
can now bypass those lookups.

WindowServer CPU from process time deltas covers the whole desktop.
Mean Down, direct input and fade readings were 47.2 → 45.6%,
44.3 → 53.5% and 44.2 → 46.2% of one core. Even while Wox was hidden
WindowServer averaged 8.7 → 13.2%. No isolated compositor or GPU saving
can be inferred. Hidden Wox submitted zero frames in both builds.

The [retained bitmap test](../ui/runtime/internal/window/damage_darwin_test.go)
compared two distant selection rows and a layer-only restart with a full
render at 1×, 1.5× and 2×, including a missed update. The [queue tests](../ui/runtime/internal/window/layer_underlay_darwin_test.go)
exercise close, replacement, retry and hide under the race detector.
Reviewed list and action panel captures separately. Native checks cover
macOS only.

## Synchronized hide on macOS

On the same MBP-M3Max-01 setup, compare `4394aff09` with the local
window visibility change using the same build flags and Victoria Harbour
1.2.2. Alternate explicit hide and Escape over 24 shows per build. On
each show, request the 500-result list, wait 320 ms, check completion,
dismiss, wait 150 ms and verify that the launcher is hidden.

Sample WindowServer's on-screen window list from a separate process,
filtering by the test PID, window bounds and positive alpha. Sleep 300 µs
between calls. On the original build, the top panel alone remained visible
in 24 of 24 hides for a median of 43.3 ms (31.8–59.6 ms). The owner
cleared its alpha and flushed its backing surfaces while the attached
panel still had its own nonzero alpha.

Conceal both in the same Core Animation transaction before that flush.
Restore each alpha after AppKit orders the group out. All 24 hides and
six additional hides triggered by another test window taking focus went
directly from both windows visible to both hidden in the sampled states.
Sampling cannot resolve sub-poll differences. Keep the 50 ms wake grace
period. The median observed lead of the main window was 49.2 ms over 23
complete openings before and 49.5 ms over 24 after. The first baseline
opening was already visible at the first sample.

The [native regression test](../ui/runtime/internal/window/window_visibility_darwin_test.go)
checks the state during the cleanup flush, alpha restoration on reuse
and independence after detachment without requiring an installed theme.
