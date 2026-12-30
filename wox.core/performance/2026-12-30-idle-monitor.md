# Refreshes without input on macOS

**Decision** — Keep [sampled image layers](#higher-cpu-after-clearing-a-search)
for the rotating artwork in a transparent macOS window. In a Koi replay
with a settled list before clearing, Wox CPU fell from 27.44% to 22.85%
of one core. The decoration continued at about 60 frames/s. An earlier
clear without a list sample showed only a small difference.

The [earlier result-list investigation](2026-12-30-macos-visible-results.md)
separated layout from theme animation. To check what still runs, start
`doctor idle`, press Enter, select the workload and leave Wox untouched.
Return to the command for the last report. The same measurement is
available to authenticated automation builds via `perf.idle_monitor`
with no parameters. It waits two quiet seconds and measures the next five.
Allow up to one minute for retries on input or focus changes.

For a local macOS development build launched with `make run`, run this
from `wox.core` to sample the current view without opening Doctor.

```sh
PYTHONPATH=performance/macos python3 -B - <<'PY'
import json
from pathlib import Path
from workload import Client

client = Client(json.loads(Path(".wox-automation.json").read_text()))
print(json.dumps(client.call("perf.idle_monitor"), indent=2))
PY
```

## Conditions

MBP-M3Max-01, Mac15,11, M3 Max, 36 GiB, macOS 27.3 (26C62), arm64,
built-in 3456 × 2234 Retina display, AC power. Working tree on
`9588f8ea9`, Go 1.26.5 with default optimizations and
`sqlite_fts5,wox_automation,wox_ghostty`. Reuse the isolated replay's
temporary build overlays for motion seed 42 and a 23-row
`wox-smoke list-500` fixture. Start a new process on a fresh copy of the
same warmed test profile for each run. Use Koi 1.15.0 at 2×, normal
density, 800 logical units wide, eight visible rows, no homepage results.

1. Wait five seconds after startup, show Wox, query `1+1`, then send
   the fixture query with a trailing space 350 ms after completion.
   Verify 23 results and wait 2.5 seconds before calling the monitor.
   The list window measured 800 × 566 logical units.
2. Clear the query and wait two seconds before calling the monitor.
   Repeat twice without further input to sample different animation phases.
3. To measure hidden activity, hide Wox after the interactive Doctor
   checks, wait ten seconds and call the monitor.

## Observations

Each sample spans five seconds. Main area is the mean union of macOS
raster clips per successful submission as a fraction of that window.
CPU and physical footprint cover the Wox process including decoration
work, excluding other processes and WindowServer. The footprint column
shows the range of **end** readings across samples.

| View | Samples | Main frames | Frames with layout | Main area | Full main redraws | Decoration frames | CPU, one core | Footprint, MiB | Go allocated, MiB/s |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Results | 4 | 308–310 | 10–11 | 3.48–3.50% | 0 | 0–84 | 15.9–17.7% | 90.1–106.8 | 2.62–3.20 |
| Cleared | 7 | 308–310 | 10–11 | 15.0–60.2% | 31–179 | 300–303 | 26.3–30.3% | 77.4–85.8 | 2.01–2.25 |
| Hidden | 1 | 0 | 0 | — | 0 | 0 | 0.71% | 72.2 | 0.00 |

The visible main window had 299–301 requests from `theme_motion.go`
and ten from the blinking caret in `host.go`. With results, the mean
host request covered 13.9–14.2% of the window. Frames preceded by one
theme request averaged 3.30–3.44% in raster clips. Caret-only requests
preceded frames averaging 5.27–8.54%. These are associations. A frame
can repair damage left on an older surface. Merged and unmatched frames
contribute to window totals only.

After clearing, the main host request averaged over 98% of the smaller
window. The separate decoration window updated 48–50% of its own area
on average. Do not add these percentages. Both windows animate and the
main window changes size. The [follow-up](#attribution) isolated each animation before
changing the renderer. Short footprint changes cannot
establish a leak.

Two additional hidden samples on the same machine used the live
development build with optimizations disabled and its usual profile.
Both measured about 1% CPU and ended near 105 MiB. One widget request
reached the window in the first interval, none in the second. Neither
produced a frame or submission. Keep these readings separate from the
isolated profile above.

## Observer overhead

Run the list in off/on then on/off order. For the off runs replace the
monitor call with a two-second wait and two `perf.soak_stats` reads
five seconds apart. The pairs measured 17.64% off vs 17.68% on and
15.92% on vs 16.48% off. Animation phases differ between processes.
These pairs show no consistent increase and cannot bound small costs.
Keep call stacks opt-in and bounded to 32 distinct stacks per window.
Resolve symbols and update Doctor only after stopping the measurement.

## Higher CPU after clearing a search

The list and empty input use different playback states. In Koi 1.15.0,
search pauses the exterior timeline and hides one of its targets.
Clearing resumes the timeline in the separate 800 × 68 logical-unit
window. The 800 × 73 main window continues its own animation.
The same number of main-window frames can cover very different fractions
of these two main-window sizes.

### Attribution

In the isolated setup above, PID 19277 measured 20.70% with the list and
28.43% after clearing. In that empty sample the main and decoration
windows submitted 300 and 301 frames with zero layouts in either window.
A separate eight-second native sample at 1 ms intervals found 493 leaf
samples in `argb32_sample_argb32` and 150 in `argb32_image_mark`.
Timing image calls every tenth frame in a diagnostic build (21007)
showed repeated sampling of the same 380 × 136 and 376 × 136 pixel
rasters with slightly changing rotations. Caching the CGImage already
avoided decoding it again.

In separate diagnostic runs suppress just the indicated invalidations.
Suppressing the exterior clock left 300 main frames and 14.70% CPU
(19650). Suppressing the main theme left 10 main and 301 exterior frames
and 27.98% CPU (19987). Suppressing both left nine main frames, no
exterior frames and 0.97% CPU (20310). These probes used different
animation phases and focus states. Their costs cannot be added.

Lowering Quartz interpolation quality (21887, 29.58%), dropping the
full-image clip (22258, 28.13%) and clipping out transparent tiles
(22850, 29.82–32.48%) gave no convincing improvement. The tile probe
included the cost of scanning alpha each frame. Discard all three.
An early split used drawing damage for all remaining commands, which
fell back to a full raster on every frame of one opacity transition
(24369). Preserve the original animation comparison for the remaining
commands so matching opacity groups can update locally.

### Drawing change

The [macOS encoder](../ui/runtime/internal/window/window_darwin.go)
moves eligible full images at the start of the transparent display list
into [Core Animation layers](../ui/runtime/internal/window/layer_scene_darwin.m).
The host still samples every transform. Petals that change shape stay
in the raster plane. The [eligibility and repair rules](../ui/runtime/internal/window/README.md#composited-backdrops)
keep rotation, clipping and draw order together. Neither the theme nor
the target frame interval changes.

Check the actual accessory window in a separate capture build with the
exterior and routed clocks held at 2,170 ms. At 2×, compare the raster
fallback (25098) with the new path (25406). The leaves, flower and
waterline lined up. Across 44,368 pixels with nonzero alpha in either
capture, the mean absolute premultiplied RGBA channel difference was
1.81/255. The largest difference was 82/255 and 263 pixels differed
by more than 32 on at least one channel. The compositor samples edges
differently. The two captures per path 700 ms apart gave the same result.

### Alternating runs

Use the same conditions and steps above. Start a fresh process for
each arm in order, baseline 26324, changed 26708, changed 27114,
baseline 27608. Reject any query that does not finish with 23 rows.
The builds include the earlier layout reuse and Idle Monitor changes.
The controls for seed and fixture size were identical. The final build
also checks for nonfinite geometry and forces ownership of layer images
even if the native cache threshold changes.

Each row shows means of five-second intervals. CPU ranges refer to Wox
alone, in percent of one core. Memory is physical footprint at the end of
each interval. Raster area is per window and excludes compositor work.

| View | Build | Samples | CPU (range) | Footprint MiB (range) | Go retained MiB | Go alloc MiB/s | Main area | Exterior area |
| --- | --- | ---: | --- | --- | ---: | ---: | ---: | ---: |
| Results | Baseline | 2 | 17.38 (16.98–17.78) | 102.23 (99.94–104.52) | 44.44 | 3.17 | 3.49% | 15.19% |
| Results | Changed | 2 | 15.11 (13.78–16.44) | 99.49 (97.33–101.66) | 45.24 | 2.90 | 3.61% | 17.84% in the active sample |
| Cleared | Baseline | 6 | 27.44 (26.52–28.28) | 86.80 (84.99–88.27) | 46.50 | 2.20 | 41.77% | 48.73% |
| Cleared | Changed | 6 | 22.85 (18.52–26.56) | 85.69 (83.52–89.53) | 46.51 | 2.36 | 47.93% | 28.16% |

After clearing, CPU fell 4.59 percentage points (16.7%). Each process
contributed three consecutive samples, so the six samples per build
are correlated. Both had about 300 main theme requests, ten caret
requests and 300–302 exterior requests per interval. The main window
submitted 308–310 frames with 10–11 layouts. The exterior submitted
299–302 with no layouts. With results, the main window submitted 307–310
frames with 10–11 layouts. The exterior submitted 84 frames in both
baseline runs and zero or 84 in the changed runs. Do not attribute the
list difference solely to this change.

Mean exterior raster coverage fell 42.2% relative. Full exterior
redraws rose from 0–7 to 1–63 per interval. The split can change as
animation groups appear and disappear, forcing a full repair. Main
coverage varied from 6.46% to 91.40% in the changed build. Animation
phase also affects allocation. One interval reached 4.23 MiB/s.
The footprint ranges overlap and Go retained memory barely changed.

### Other costs

For the last three processes only, read WindowServer PID 619 cumulative
CPU every 500 ms and use the first and last readings inside each cleared
sample. The baseline averaged 45.22% (40.08–47.87%, three samples) and
the changed runs averaged 44.49% (36.00–51.66%, six samples). This
counter covers the entire desktop. Other windows contribute to it.

After the third empty sample on 27114 and 27608, query the fixture
12 times, waiting 120 ms after completion and 200 ms after each clear.
The first observation of current results also reported completion
for every query. Baseline to changed nearest-rank P50/P95 went from
11.99/14.41 to 13.36/17.40 ms. Hide for ten seconds, then run Idle
Monitor. Both samples had zero main requests and submissions with no
active accessory. CPU was 0.42% and 0.70%, footprint 71.83 and 84.83 MiB,
and Go retained memory 37.60 and 36.96 MiB. The first show took 37.43
and 30.63 ms, then the first query took 12.60 and 13.14 ms.

### Repeated hide and query checks

Check the hidden footprint difference on fresh processes, final 29166
then baseline 29573. Use the same warm-up through the 2.5-second list
hold. Clear, wait two seconds and run three blocks of 40 fixture queries.
Allow 55 ms after completion, clear and wait at least 90 ms for empty
query text. After each block hide for 12 seconds, verify the window
is hidden, read `perf.soak_stats`, show, issue a first query and clear it.
Discard the first 40 query timings. The next 80 per process all returned
23 results. First observed results and completion coincided.

| Metric | Baseline | Final |
| --- | ---: | ---: |
| Query P50 / P95, ms | 9.54 / 11.33 | 9.27 / 12.66 |
| Hidden footprint by block, MiB | 80.74 / 72.11 / 71.81 | 75.53 / 74.00 / 71.75 |
| Go retained after hiding, MiB | 39.06 / 39.20 / 39.22 | 37.20 / 37.24 / 37.17 |
| Show to input and presented frame, ms | 30.48 / 18.77 / 28.34 | 20.01 / 41.56 / 38.83 |
| First query after show, ms | 8.42 / 9.48 / 9.61 | 7.97 / 9.51 / 9.39 |

The earlier 13 MiB hidden gap did not persist in this check. Query P95
rose 1.33 ms, with a small reduction at the median. Wake timings varied
and two final-build shows took longer than the baseline range. These
samples cannot resolve a small latency change. The query timer includes
RPC polling and excludes later native presentation.

### Independent CPU check

Repeat without Idle Monitor using the change in `perf.soak_stats`
process CPU time divided by elapsed time. Read WindowServer CPU time
at both endpoints. Each process contributed three five-second empty
samples with two seconds of settling each. First omit the seven-second
list sample, clearing as soon as the 2.5-second hold ends. Then reverse
the build order and restore the list sample. Keep the two protocols
separate because clearing at different times changes the animation phase.

| Clear after | Build (PID) | Wox CPU mean (range) | WindowServer CPU mean | Footprint MiB | Go retained MiB |
| --- | --- | --- | ---: | ---: | ---: |
| 2.5 s | Baseline (28461) | 30.09% (28.99–31.22%) | 23.98% | 85.93 | 45.29 |
| 2.5 s | Final (28806) | 29.48% (27.68–32.74%) | 24.91% | 81.42 | 46.25 |
| 9.5 s | Final (30549) | 22.28% (18.40–26.40%) | 42.02% | 82.73 | 46.28 |
| 9.5 s | Baseline (30897) | 29.68% (28.37–30.90%) | 45.41% | 90.49 | 46.52 |

The matched list hold reproduced the direction of the gain without
tracing (7.40 points, 24.9%). Its list sample itself went from 13.60%
to 15.86%, the opposite direction from the monitored runs. Clearing
earlier yielded just 0.61 points (2.0%) with overlapping ranges. Main
frame counts stayed between 308 and 311 per five seconds. Desktop
activity differed between pairs. The data does not isolate timing as
the sole cause of the difference or establish total energy savings.

For a further reduction, measure which opacity and clip changes
interrupt the layer sequence across a full animation cycle. Check both
raster coverage and desktop CPU before extending the set of eligible
commands. Keep the [native layer and damage tests](../ui/runtime/internal/window/image_layers_darwin_test.go)
and fixed-time capture comparison when changing the split.
