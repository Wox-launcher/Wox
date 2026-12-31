# Dynamic theme performance on macOS

**2026-12-27 · Moonwake and Rain compared with Glass**

Wox can show the launcher before drawing decorations and keep the scene
moving between launcher repaints. In the last Moonwake replay, the main
window submitted two frames per second on the populated list. The system
delivered about 90 frames/s for that window in a separate capture.

## Results against Glass

These medians come from the last [refresh experiment](#windowserver-cpu).
Glass uses its bundled translucency with no WoxView layers or holiday
decoration. The comparison includes differences in geometry and materials.
The experiments below compare builds of the same theme to isolate changes.

| Measured on MBP-M3Max-01 | Moonwake | Glass |
| --- | ---: | ---: |
| Show request to first native presentation, median / p95 | 2.115 / 2.698 ms | 1.453 / 1.772 ms |
| List, Wox / WindowServer CPU | 0.97% / 23.47% | 1.98% / 11.32% |
| Editing, Wox / WindowServer CPU | 18.52% / 30.09% | 15.99% / 17.39% |
| Main presentations/s, list / editing / hidden | 2.00 / 14.63 / 0 | 2.00 / 14.49 / 0 |
| Physical footprint, list / editing / hidden | 104.62 / 92.50 / 80.41 MiB | 96.67 / 83.83 / 74.38 MiB |
| Edit completion, median / p95 | 34.13 / 40.09 ms | 30.18 / 34.64 ms |

WindowServer still accounts for the largest observed gap. The final refresh
change reduced its desktop CPU by 46% on the list and 32% during editing.
Wox edit CPU rose 2.28 percentage points. High-refresh displays delivered
fewer updates. The samples do not establish a change in total energy.

| Investigation | What changed in that experiment |
| --- | --- |
| [Launcher wake](#launcher-wake) | Deferring decoration and reusing parsed plans brought the first presentation from 46.239 to 1.978 ms. |
| [Painting and compositing](#painting-and-compositing) | Native backgrounds brought the list from 61.97 to 2.00 main presentations/s. |
| [Memory and repeated use](#memory-and-repeated-use) | Vector outlines reduced the warmed list footprint from 147.08 to 102.95 MiB. |
| [Editing and selection](#editing-and-selection) | Compositing the 175 ms reflection reduced main presentations from 75.60 to 13.86/s. |
| [WindowServer CPU](#windowserver-cpu) | One small recurring animation was enough to sustain most of the desktop CPU cost. |
| [Rain and particle motion](#rain-and-particle-motion) | Accounting for future arrivals kept large fields on the compositor. List CPU fell from 25.97% to 0.81%. |

## Measurement setup

- MBP-M3Max-01, Mac15,11, Apple M3 Max, 36 GiB, arm64, macOS 27.3
  (26C62), AC power, 2× display. The refresh replay used the built-in
  1728 × 1117 logical display with a 120 Hz maximum.
- Local builds on `5557c861e`. The matched Glass series used optimized
  Go 1.26.5 binaries. From `wox.core`, build with
  `go build -tags 'sqlite_fts5,wox_automation,wox_ghostty' -o "$OUT/wox" .`
  The drivers used temporary overlays of the isolated `setting/ui/011` smoke
  flow. Keep compilation, profiling and debugger attachment outside timed runs.
- The original builds embedded Moonwake. To replay with a current build,
  copy the [Moonwake fixture](../ui/launcher/testdata/moonwake.json) to
  `themes/<ThemeId>.json` in the isolated profile's user data directory
  before starting Wox. Use the file's `ThemeId` for the filename.
- Use a fresh profile per arm with repaint debugging off. Unless specified,
  show `wox-smoke list-500 ` including the trailing space, width 900 logical
  units and 11 rows. List heights were 738 for Moonwake, 737 for Glass and
  729 for Rain. Alternate `1+19` and `1+1` every 160 ms and wait for each
  query to complete. Random theme events can vary between samples.
- CPU is the process CPU time delta divided by wall time, with 100% equal to
  one core. Wox includes the accessory. WindowServer (PID 619) includes the
  whole desktop. Main presentations include caret and input updates. Native
  animations advance independently. Memory is endpoint physical footprint.
  Go retained is `Sys - HeapReleased`. These counters overlap.
- Each before/after pair belongs to its own run. The last hardware replay
  preceded the turtle brightness adjustment. Native timings cover macOS only.

## Launcher wake

The largest delay occurred before painting. In PID 31971, resolving
theme padding took 26.12 ms of the 26.78 ms spent on show options.
Resolving geometry from the platform and variant cache avoided asset
discovery. This alone still left 20.386 ms to first presentation.

Keep the active palette's parsed plan between shows. Give each session
fresh clocks and a painter, and release raster reservations on hide.
Present controls first. After that first presentation, wait the same
50 ms as holiday decorations before enabling WoxView and the accessory.
Hide or replacement cancels the pending activation. Opening events start
on the first decorated frame.

For each resident process, start on the empty query, wait 260 ms hidden,
reset metrics, timestamp immediately before `client.Show`, wait 260 ms
after its return, read metrics and hide. Take the first successful
`PresentedAtUnixMicroseconds` after the request. Exclude four of 24 cycles
as warm-ups. Use median and nearest-rank p95. This includes transport,
active-window capture and positioning. It excludes keyboard delivery,
cold start, theme application and physical scan-out.

| Build | Theme | PID | Median ms | p95 ms | Max ms | Median first-frame image draws |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| Previous | Moonwake | 29439 | 46.239 | 48.274 | 54.836 | 43 |
| Previous | Glass | 30194 | 2.352 | 2.443 | 3.681 | 1 |
| Previous | Rain | 30930 | 3.155 | 4.339 | 4.363 | 28 |
| Geometry lookup only | Moonwake | 33088 | 20.386 | 21.692 | 24.287 | 43 |
| Final | Moonwake | 35880 | 1.978 | 2.078 | 2.080 | 1 |
| Final | Rain | 36676 | 2.017 | 2.138 | 2.144 | 1 |
| Final | Glass | 37415 | 1.496 | 1.553 | 1.854 | 1 |

The first subsequent frame with at least ten image draws arrived a median
68.58 ms later for Moonwake and 55.39 ms later for Rain. All 20 shows of
each theme reached that threshold. This proxy only applies to those scenes.

<details>
<summary>Playback setup, immediate typing and rapid reopen outliers</summary>

The old visibility transition took 10.77 ms. The first frame spent
5.32 ms recording and 3.13 ms encoding. After the change native encoding
took 0.967 ms for Moonwake and 0.424 ms for Glass. Measure warm playback
creation separately, taking the median of three 350 ms samples.

| Theme | Previous µs | Final µs | Previous B/op | Final B/op | Previous allocs/op | Final allocs/op |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Moonwake | 10909 | 2.379 | 7286986 | 6056 | 34530 | 54 |
| Rain | 146.3 | 2.098 | 150695 | 5352 | 1000 | 49 |

```sh
go test -tags 'sqlite_fts5,wox_automation,wox_ghostty' ./ui/launcher -run '^$' -bench '^BenchmarkThemeWarmShow' -count=3 -benchtime=350ms -benchmem
```

Enter the synthetic query immediately after Show returns. Poll for matching
semantics every millisecond, verify 500 results at 260 ms, clear and hide.
Wait 120 ms before each cycle and insert an extra immediate show/hide on
alternate cycles. All 88 inputs completed within 50 ms of presentation.

| Theme | PIDs | Complete inputs | Median show to input reply ms | Median show to matching rows ms | Max show to first present ms |
| --- | --- | ---: | ---: | ---: | ---: |
| Moonwake | 39181, 41429 | 44/44 | 15.55 | 30.25 | 46.17 |
| Glass | 39895, 40689 | 44/44 | 16.18 | 33.29 | 46.35 |

Only immediate reopens exceeded 10 ms, twice for Moonwake and three
times for Glass. In 36 further immediate reopens without typing, seven
Moonwake (42399) and five Glass (43214) calls exceeded 30 ms. Each took
32–45 ms in the pre-focus snapshot. Five slow calls in PID 44143 spent
35.66–39.58 ms in `window.GetActiveWindowIdentity` and 0.10–0.16 ms
on the rest. Keep capture before focus transfer so a paste reaches the
correct window. Time the native identity operations separately if this recurs.

</details>

<details>
<summary>First presentation after each subsequent change</summary>

Each cell gives median / p95 / max in ms for 20 measured shows and the
process ID. The median first frame still drew one image.

| Change | Moonwake | Glass |
| --- | --- | --- |
| Top accessory | 2.046 / 2.187 / 2.698 (57312) | 1.454 / 1.702 / 2.212 (58049) |
| Interior underlays | 2.001 / 2.182 / 2.199 (74883) | 1.472 / 1.636 / 2.037 (75615) |

After vector paths, the same timing columns gave these readings.

| Theme | Median | p95 | Maximum |
| --- | ---: | ---: | ---: |
| Moonwake 96501 | 2.028 | 2.569 | 2.816 |
| Glass 97245 | 1.488 | 1.564 | 1.597 |

After moving the selected row to the compositor, the slowest Moonwake
sample took 5.730 ms despite one image and 0.996 ms of native encoding.
The cause of that outlier remains unknown.

| Theme and PID | Median | p95 | Maximum | Median image draws on first frame |
| --- | ---: | ---: | ---: | ---: |
| Moonwake 18101 | 2.014 | 2.634 | 5.730 | 1 |
| Glass 19000 | 1.469 | 1.542 | 1.550 | 1 |

</details>

The final refresh comparison ran both orders. The first Moonwake pair
went from 2.071 to 2.102 ms median and the reverse pair from 2.158 to
2.128 ms. Across 40 shows per build the changes were +0.025 ms median
and +0.094 ms p95. The two orders showed no consistent slowdown.

| Build and PIDs | Shows | Median ms | p95 ms | Max ms | Median first-frame image draws |
| --- | ---: | ---: | ---: | ---: | ---: |
| Previous 45259, 52852 | 40 | 2.090 | 2.604 | 2.651 | 1 |
| Final 49240, 52104 | 40 | 2.115 | 2.698 | 2.866 | 1 |
| Glass 46133 | 20 | 1.453 | 1.772 | 1.791 | 1 |

## Painting and compositing

The [theme clock](../ui/launcher/theme_motion.go) targets 60 fps for
continuous animation, transitions and triggers, including during input.
The early [Rain limits](#rain-and-particle-motion) are historical.
Authored pauses, clip rates, reduced motion and hidden-window shutdown
still apply. Raising the target made drawing the entire scene too costly.

| Moonwake list experiment | Wox CPU before → after | What justified the change |
| --- | ---: | --- |
| 60 fps target | 68.80% → 107.27% | Main presentations rose from 30.79 to 58.57/s. |
| Image conversion, shared deadlines and cached layouts | 121.88% → 68.26% | Native image draws dominated CPU samples. |
| Sparse damage and static path runs | 68.16% → 41.27% | Local repairs typically touched 2% of the main window. |
| Top accessory on Core Animation | 41.65% → 23.08% | The harbor reused the same images and fills between poses. |
| Interior backgrounds on Core Animation | 23.10% → 0.27% | The main window could sleep between caret and input updates. |

The four Glass comparisons below used a two-second list warm-up followed
by three four-second windows. Use per-column list medians. Prepare `1+1`,
then measure 30 edits, four seconds empty and three seconds hidden, each
after one second of warm-up. The empty, editing and hidden phases each
have one sample. The later [memory replay](#memory-and-repeated-use)
checks the surprising footprint changes over multiple cycles.

<details>
<summary>60 fps target and the first Glass comparison</summary>

The earlier clock comparison used Moonwake 1.4.2 (78169 then 79200).
After three seconds, sample the list three times for five seconds each,
then measure 30 edits and three seconds hidden with one-second warm-ups.
The 60 fps build recorded 112.05 main frames/s while editing but presented
only 53.32/s.

| Scene | Clock | Presented fps | CPU % | MiB |
| --- | --- | ---: | ---: | ---: |
| List | Previous | 30.79 (30.19–35.79) | 68.80 (66.41–73.23) | 153.75 (151.00–155.02) |
| List | 60 fps | 58.57 (58.38–58.58) | 107.27 (102.59–109.54) | 152.17 (150.47–152.70) |
| Editing | Previous | 23.74 | 62.17 | 139.95 |
| Editing | 60 fps | 53.32 | 149.73 | 138.02 |
| Hidden | Previous | 0 | 0.38 | 129.14 |
| Hidden | 60 fps | 0 | 0.37 | 127.70 |

The first Glass comparison used Glass 1.0.0, Moonwake 1.5.0 and Rain 1.0.0,
in that order before, then Moonwake, Rain, Glass. Exclude an unoptimized
build and Objective-C overlays that produced identical binaries.

| Scene | Theme | CPU % before | CPU % after | MiB before | MiB after | Built/s before | Built/s after | Presented/s before | Presented/s after |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| List | Glass | 0.85 | 0.85 | 94.05 | 89.02 | 2.00 | 2.00 | 2.00 | 2.00 |
| List | Moonwake | 121.88 | 68.26 | 166.63 | 147.58 | 58.73 | 62.22 | 58.73 | 61.98 |
| List | Rain | 0.91 | 0.94 | 98.31 | 98.33 | 2.00 | 2.00 | 2.00 | 2.00 |
| Edit | Glass | 18.38 | 13.91 | 86.78 | 82.86 | 14.22 | 14.28 | 14.01 | 14.28 |
| Edit | Moonwake | 146.42 | 81.80 | 147.17 | 126.20 | 129.24 | 74.57 | 50.12 | 68.15 |
| Edit | Rain | 14.19 | 12.89 | 86.60 | 89.14 | 14.28 | 14.28 | 14.28 | 14.28 |
| Empty | Glass | 0.55 | 0.78 | 81.19 | 77.39 | 2.00 | 2.00 | 2.00 | 2.00 |
| Empty | Moonwake | 127.27 | 57.78 | 142.86 | 122.50 | 58.74 | 61.97 | 58.99 | 61.97 |
| Empty | Rain | 0.91 | 1.32 | 82.13 | 84.19 | 2.00 | 2.00 | 2.00 | 2.00 |
| Hidden | Glass | 0.20 | 0.30 | 79.77 | 75.91 | 0.00 | 0.00 | 0.00 | 0.00 |
| Hidden | Moonwake | 0.30 | 0.32 | 133.49 | 110.91 | 0.00 | 0.00 | 0.00 | 0.00 |
| Hidden | Rain | 0.26 | 0.29 | 79.31 | 80.78 | 0.00 | 0.00 | 0.00 | 0.00 |

- A nine-second Go profile attributed 74% of samples to native image draws.
  A separate three-second native sample at 2 ms intervals found repeated
  Quartz channel conversion. Converting owned premultiplied images to BGRA
  during the [existing copy](../ui/runtime/internal/window/native_darwin.m)
  alone brought list CPU to 90.04%. Borrowed images keep their format.
- Raising native cache slots from 64 to 512 gave list/edit CPU of
  64.66%/71.69%, but empty CPU reached 66.90% and list memory reached
  148.99 MiB. Keep the original budget and slot count.
- Shared deadlines cut built frames during edits from 128.02 to 72.08/s
  after conversion. Keep each layer's time origin, carry small delays to
  the next tick and rebase after a stall. Sprite and final samples stay independent.
- [Passive layouts](../ui/woxview/decoration.go) reuse geometry under
  [changing transforms and opacity](../ui/widget/stateless_scene.go).
  Size, theme, scale, image sweeps and disposal invalidate it. Recording
  the harbor fell from 266 µs and 2,317 allocations to 32 µs and 45,
  excluding native drawing.

```sh
go test -tags 'sqlite_fts5,wox_automation' ./ui/launcher -run '^$' -bench '^BenchmarkMoonwakeHarbor$' -benchmem -count=3 -benchtime=700ms
```

Batching dense fixed outlines took the 900 × 738 background from 41 image
draws to 24 and from 15,912,352 reserved bytes to 6,537,312. Grouping narrow
highlights increased the peak 2× channel error from 7 to 57, so preserve
their individual minimum sample sizes. Replay on a solid base at 900 × 738,
760 × 367 and 450 × 155 at 1×, 1.25× and 2×. Mean absolute channel errors
ranged from 0.044 to 0.293 out of 255. Peaks reached 9 at 2× and 45 at
lower scales.

</details>

<details>
<summary>Sparse redraws, visual error and retained memory</summary>

Order before was Glass 15500, Rain 16221, Moonwake 16962. Order after
was Moonwake 24683, Rain 25475, Glass 26270.

| Scene | Theme | CPU % before | CPU % after | MiB before | MiB after | Presented/s before | Presented/s after |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| List | Glass | 0.88 | 0.88 | 98.75 | 93.31 | 2.00 | 2.00 |
| List | Moonwake | 68.16 | 41.27 | 147.27 | 153.10 | 61.98 | 61.98 |
| List | Rain | 0.93 | 0.43 | 97.41 | 96.86 | 2.00 | 2.00 |
| Edit | Glass | 18.87 | 18.06 | 88.02 | 84.25 | 14.29 | 14.08 |
| Edit | Moonwake | 80.62 | 61.03 | 127.56 | 129.99 | 69.37 | 71.86 |
| Edit | Rain | 14.56 | 12.30 | 88.02 | 88.08 | 14.49 | 14.07 |
| Empty | Glass | 0.67 | 0.61 | 82.44 | 78.83 | 2.00 | 2.00 |
| Empty | Moonwake | 57.35 | 48.22 | 122.11 | 125.67 | 61.97 | 61.97 |
| Empty | Rain | 1.05 | 0.89 | 83.47 | 83.44 | 2.00 | 2.00 |
| Hidden | Glass | 0.35 | 0.40 | 80.42 | 76.81 | 0.00 | 0.00 |
| Hidden | Moonwake | 0.37 | 0.29 | 110.16 | 113.95 | 0.00 | 0.00 |
| Hidden | Rain | 0.31 | 0.57 | 80.05 | 79.78 | 0.00 | 0.00 |

[Damage tracking](../ui/runtime/internal/window/animation_damage.go) alone
gave list/edit/empty CPU of 42.33%/70.65%/53.39%. Of 875 main frames,
841 used local repairs. Top repairs typically covered 44% with 104 image
draws. Keep one prior submission of up to 4,096 commands and a macOS
history of 64 records with up to 16 rectangles per record. Merge damage
for the acquired IOSurface. Release the submission on hide, close or
leaving this path. Uncertain dependencies keep ordinary damage.

Three compressed outlines used about half the main image drawing time at
heights 78 and 178. [Static path batching](../ui/woxview/decoration_paths.go)
resumes after animations or thin details. Grouping every dense run reduced
list/edit/empty CPU to 38.35%/57.96%/43.67%, but shifted seams. Keeping
solid outlines on separate sample grids reduced peak 2× channel error
from 79 to 38 and 1× error from 119 to 70. Across heights 78, 136, 178,
367 and 738 at 1×, 1.25× and 2×, mean absolute error stayed at or below
0.058/255. The app background matched exactly at 900 × 738 and 2×.
Native damage tests compare full and partial draws through a missed
submission at 1×, 1.25×, 1.5×, 2× and 2.5×.

A single list measurement rose 5.83 MiB. Repeat list and hide three times
per build with the same warm-ups, four seconds visible and three hidden
without forced GC. Values are chronological MiB samples.

| Build and PID | Scene | Physical footprint | Go retained | HeapAlloc |
| --- | --- | --- | --- | --- |
| Before 26991 | List | 144.50 / 153.28 / 147.61 | 53.82 / 61.01 / 61.50 | 31.37 / 31.16 / 30.47 |
| After 27794 | List | 147.19 / 150.70 / 147.92 | 54.24 / 61.69 / 60.58 | 30.08 / 41.58 / 41.72 |
| Before 26991 | Hidden | 105.24 / 114.02 / 108.06 | 53.82 / 61.01 / 61.50 | 32.69 / 32.50 / 32.29 |
| After 27794 | Hidden | 107.88 / 111.36 / 108.78 | 54.24 / 61.69 / 60.58 | 31.41 / 42.92 / 43.08 |

Median changes were +0.31 MiB visible, +0.72 MiB hidden and −0.43 MiB Go
retained. Last hidden HeapAlloc rose 10.79 MiB including objects awaiting
collection. Hidden CPU mean/median/peak moved from 0.18/0.20/0.25% to
0.19/0.25/0.25%. Reopened list CPU ranged from 71.37–75.53% before and
41.42–51.30% after.

</details>

<details>
<summary>Top accessory and the remaining native image draws</summary>

At widths 540, 700, 900 and 1280 the harbor had 30 animated groups,
132 keys, 92 image draws, 38 fills and 3,669,568 source bytes. Record
the [ordered layer tree](../ui/runtime/internal/window/layer_scene.go)
once. Core Animation advances position, rotation, uniform scale and
opacity under short foreground events. Source rasters share the 64 MiB
budget. The [native packet](../ui/runtime/internal/window/README.md#composited-backdrops)
has a separate 16 MiB source pixel limit. Hide and close release both.
Previews, unsupported commands and dynamic geometry retain normal drawing.

The baseline includes the wake work. Run previous Moonwake 52468, previous
Glass 53464, updated Glass 54953 and updated Moonwake 55788.

| Theme and phase | CPU before % | CPU after % | MiB before | MiB after | Presents/s before | Presents/s after |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Moonwake list | 41.65 | 23.08 | 147.49 | 147.35 | 61.96 | 61.96 |
| Glass list | 0.89 | 0.85 | 93.42 | 94.00 | 2.00 | 2.00 |
| Moonwake edit | 59.70 | 43.85 | 124.77 | 121.28 | 71.95 | 71.12 |
| Glass edit | 18.35 | 16.75 | 82.77 | 88.16 | 13.99 | 14.20 |
| Moonwake empty | 43.41 | 26.90 | 119.99 | 117.44 | 62.20 | 62.19 |
| Glass empty | 0.69 | 0.71 | 77.28 | 82.42 | 2.00 | 2.00 |
| Moonwake hidden | 0.30 | 0.33 | 108.19 | 103.72 | 0 | 0 |
| Glass hidden | 0.29 | 0.29 | 75.60 | 80.41 | 0 | 0 |

Moonwake list CPU mean/median/peak moved from 41.67/41.65/41.92% to
23.23/23.08/24.49%. Retained Go memory changed from 53.97 to 54.50 MiB.
WindowServer list/edit/empty CPU changed from 47.72/46.38/48.46% to
47.97/50.30/49.20%. Glass list samples ranged from 12.24% to 30.23%.

Repeat three list/hide cycles with the same timing as the damage check.

| Build and PID | Phase | CPU % | Footprint MiB | Go retained MiB | HeapAlloc MiB |
| --- | --- | --- | --- | --- | --- |
| Before 51506 | List | 40.80 / 50.84 / 59.49 | 147.33 / 152.61 / 155.24 | 54.98 / 63.08 / 61.66 | 34.80 / 36.48 / 30.91 |
| Final 56538 | List | 21.80 / 27.91 / 35.66 | 145.45 / 155.67 / 154.31 | 53.23 / 59.74 / 59.87 | 29.12 / 39.44 / 40.65 |
| Before 51506 | Hidden | 0.08 / 0.22 / 0.26 | 108.00 / 113.28 / 115.89 | 54.98 / 63.08 / 61.66 | 35.64 / 37.30 / 32.25 |
| Final 56538 | Hidden | 0.07 / 0.21 / 0.28 | 107.17 / 115.88 / 114.45 | 53.23 / 59.74 / 59.87 | 29.95 / 40.79 / 41.99 |

Median footprint rose 1.70 MiB visible and 1.17 MiB hidden. Go retained
fell 1.92 MiB. Last hidden HeapAlloc rose 9.74 MiB. Hidden CPU
mean/median/peak went from 0.19/0.22/0.26% to 0.19/0.21/0.28%.
Both builds had higher visible CPU in later cycles. Three accessory
captures 900 ms apart at 900 × 136 (50637, 49819) checked shoreline
order, sailboat, beam and stars.

A separate 16 s run (60069) collected 1.81 s in a 9.13 s Go profile.
`runtime.cgocall` was 77.90% flat and 85.64% cumulative. The frame
encoder was 72.93% cumulative, including 40.33% image draws, 16.02%
end frame and 10.50% starting opacity groups. These overlap. A subsequent
three-second native sample at 2 ms intervals showed Quartz resampling
under `CGContextDrawImage`. The main window still presented 61.96 frames/s.

</details>

<details>
<summary>Interior underlays and fallback conditions</summary>

Skipping App, QueryBox or Toolbar individually for five seconds left CPU
at 9.64%, 10.31% and 12.47% (64475, 65184, 65888). These effects overlap.
The header rejected inset strokes. Adding that support took prototypes
from 8.94% at 61.98/s (67421) to 0.26% at 2.00/s (69916).

The [underlay recorder](../ui/runtime/internal/window/layer_underlay.go)
moves a surface fill and its decoration together, preserving text clearance
and decoration opacity. Only clear an opaque footer's covered raster pixels
at aligned physical edges. Keep ambiguous clips, overlapping translucency,
sampled materials, state fades and pauses in normal paint.

Run previous Moonwake 61765, previous Glass 62538, updated Glass 72463 and
updated Moonwake 73301.

| Phase | CPU before % | CPU after % | MiB before | MiB after | Presents/s before | Presents/s after |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Moonwake list | 23.10 | 0.27 | 141.02 | 138.10 | 61.97 | 2.00 |
| Glass list | 0.88 | 0.72 | 94.47 | 92.92 | 2.00 | 2.00 |
| Moonwake edit | 45.17 | 23.74 | 115.56 | 124.60 | 72.27 | 73.71 |
| Glass edit | 18.00 | 16.98 | 89.55 | 81.31 | 14.01 | 14.20 |
| Moonwake empty | 20.52 | 0.81 | 111.39 | 121.33 | 62.22 | 2.00 |
| Glass empty | 0.72 | 0.68 | 83.83 | 75.85 | 2.00 | 2.00 |
| Moonwake hidden | 0.25 | 0.31 | 97.38 | 109.30 | 0 | 0 |
| Glass hidden | 0.21 | 0.29 | 81.94 | 74.35 | 0 | 0 |

Moonwake list CPU mean/median/peak went from 23.02/23.10/23.65% to
0.45/0.27/0.84%. Glass went from 1.03/0.88/1.51% to 0.98/0.72/1.50%.
Moonwake retained Go memory fell from 53.53 to 51.82 MiB but physical
footprint remained 45.18 MiB above Glass. WindowServer list/edit/empty CPU
went from 45.73/48.25/49.98% to 43.48/49.07/45.71%. Glass list medians
were 12.99% and 17.99%.

The same three-cycle list/hide check produced zero hidden presentations.

| Build and PID | Phase | CPU % | Footprint MiB | Go retained MiB |
| --- | --- | --- | --- | --- |
| Before 63298 | List | 21.97 / 29.10 / 35.30 | 143.20 / 152.38 / 151.78 | 54.67 / 60.08 / 59.43 |
| Final 74135 | List | 0.46 / 1.04 / 0.76 | 135.86 / 146.25 / 150.89 | 50.80 / 60.24 / 58.23 |
| Before 63298 | Hidden | 0.07 / 0.30 / 0.34 | 103.38 / 112.42 / 112.02 | 54.67 / 60.08 / 59.43 |
| Final 74135 | Hidden | 0.06 / 0.19 / 0.89 | 99.17 / 109.47 / 114.17 | 50.80 / 60.24 / 58.29 |

Median footprint fell 5.53 MiB visible and 2.55 MiB hidden. Hidden CPU
mean/median/peak went from 0.24/0.30/0.34% to 0.38/0.19/0.89%.
The single post-edit hidden reading had risen 11.92 MiB, prompting
the [longer replay](#memory-and-repeated-use).

In PID 77649, three captures 900 ms apart showed a moving turtle, shoal
and kelp with a stable middle strip. After opening and dismissing Actions,
adding 74 wide letters hid the turtle until the query shortened. The
other regions kept moving. PID 76756 collected 20 ms in a 9.09 s Go profile,
split between condition wait and signal. A three-second native sample at
2 ms intervals found no image draw stack. The 16 s run averaged 3.87 main
presentations/s including transients.

</details>

## Memory and repeated use

The [layer recorder](../ui/woxview/decoration_layers.go) sends
[normalized paths](../ui/runtime/internal/window/layer_path.go) to
`CAShapeLayer` on macOS. Static paths keep a single outline. Two poses
can use linear interpolation. More poses require the cubic sampler.
On capacity overflow, release the first attempt's image reservations,
retry with budgeted bitmap batches, then fall back to ordinary painting.
[Tests](../ui/woxview/decoration_layers_test.go) cover 270 overlapping
tiles and zero raster reservations on the vector surfaces.

In the 90-edit replay, warm twice with 20 edits each, then measure five
blocks of ten. Each block shows the list for 850 ms, samples each edit
at 130 ms, clears for 900 ms and hides for 10 s. Verify invisibility,
then sample three times 250 ms apart. Use the median of each hidden
triple. No forced GC. Post-warm medians in MiB follow.

| Phase | Moonwake before 86252 | Moonwake after 90568 | Reduction | Glass 93863 |
| --- | ---: | ---: | ---: | ---: |
| List | 147.08 | 102.95 | 44.13 (30.00%) | 99.81 |
| Edits | 117.96 | 89.63 | 28.33 (24.02%) | 87.31 |
| Empty | 117.20 | 86.78 | 30.42 (25.96%) | 81.00 |
| Hidden | 98.69 | 79.08 | 19.61 (19.87%) | 77.05 |

The warmed list was 3.14 MiB above Glass. A fresh-process CPU replay
showed an 8.86 MiB gap. This difference depends on the workload.
The last three optimized hidden checkpoints were within 0.03 MiB.

<details>
<summary>Path sampling, cache sizing and attribution</summary>

[Independent axis sampling](../ui/woxview/node_morph_path.go) replaces
square textures for elongated paths. Keep twice the requested size
bounded to 32–1024 pixels on each axis. Include both dimensions in the
key. The original `TestMoonwakePlayback` replay used a fresh painter at
2×, widths 720, 440, 920 and 720, and sampled `ImageBudget.Used()`
after both effects. A temporary overlay restored square sizing.

| Texture sizing | First run (bytes) | Second run (bytes) |
| --- | ---: | ---: |
| Square | 26,921,264 | 26,921,264 |
| Independent axes | 3,801,824 | 3,801,824 |

Both cases released reservations on disposal. This measures cached RGBA
bytes only. Inspect thin edges under magnification. Moonwake 1.4.2 used
224 duplicated pose pairs. The 1.5.0 conversion to 222 static paths and
two animated kelp paths reduced the document from 530,184 to 310,220 bytes
including formatting. The [meter test](../ui/woxview/path_timeline_test.go)
checks that one 200 × 200 raster suffices for a 100 × 100 looping path.

Initial list footprints were 149.56 MiB (84818) and 101.88 MiB for Glass
(85501). For attribution only, use a 32 KiB memory sampling rate, 6.85 s
on the list and one GC before comparing `inuse_space` with `vmmap -summary`.

| Diagnostic | Glass 84159 | Previous 83500 | Vector trial 88281 |
| --- | ---: | ---: | ---: |
| Live Go heap MiB | 13.78 | 40.53 | 17.32 |
| Core Animation dirty | 272 KiB | 11.8 MiB | 288 KiB |
| IOSurface dirty MiB | 20.5 | 22.5 | 22.5 |
| Footprint MiB | 93.78 | 151.06 | 106.80 |

Retained backdrop images previously accounted for 10.50 MiB of Go heap.
Indexing and PNG encoder pools varied. The first vector trial (87559)
used 108.55 MiB on the list but a zero-height child forced software
drawing when empty (61.96/s, 24.02%). Skipping empty boxes restored
2.00/s and 0.78% CPU in PID 89439.

</details>

<details>
<summary>Underlay and vector checkpoints across 90 edits</summary>

The earlier underlay check used a direct isolated client with the historical
theme reset already applied. Discard one setup that selected the default
theme. Verify the stored ID and 900 × 738 bounds each block. The updated
build ran first (80674), then the previous build (81505). Both exceeded
450 MiB in startup warm-up. The post-warm edit maxima were 130.94 MiB
before and 129.64 MiB after. The earlier single hidden increase did not recur.

| Cumulative edits | 40 warm | 50 | 60 | 70 | 80 | 90 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Before hidden MiB | 98.16 | 101.67 | 102.38 | 99.13 | 103.77 | 99.02 |
| Final hidden MiB | 100.49 | 98.60 | 100.38 | 100.16 | 99.38 | 101.13 |

| Phase | Footprint before → after MiB | Change | Go retained before → after MiB |
| --- | ---: | ---: | ---: |
| List | 149.41 → 147.49 | −1.29% | 53.30 → 54.22 |
| Edit | 126.65 → 121.74 | −3.87% | 52.28 → 45.75 |
| Empty | 120.41 → 118.95 | −1.21% | 46.14 → 48.32 |
| Hidden | 101.67 → 100.16 | −1.49% | 33.94 → 32.99 |

With vector paths the post-warm maxima were 129.80 MiB before and
91.47 MiB after, with Glass at 95.13 MiB. Median Go retained MiB changed
from 55.52 to 36.64 on the list, 45.80 to 35.95 while editing, 48.44 to
35.34 when empty and 34.87 to 31.43 when hidden.

| Cumulative calculator edits | 40 | 50 | 60 | 70 | 80 | 90 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Hidden before MiB | 94.89 | 97.63 | 98.63 | 98.69 | 100.61 | 99.19 |
| Hidden after MiB | 77.99 | 78.72 | 78.85 | 79.10 | 79.08 | 79.11 |
| Hidden Glass MiB | 77.24 | 77.05 | 76.85 | 76.94 | 77.85 | 80.14 |

For a CPU cross-check, use fresh processes with a 6.85 s warm-up, three
3 s list samples, 30 edits, 3 s empty after 1 s and 2 s hidden after 10 s.

| Phase | Launcher CPU % | Main frames/s | MiB | WindowServer CPU % |
| --- | ---: | ---: | ---: | ---: |
| Previous list 91623 | 0.82 | 2.00 | 150.17 | 45.29 |
| Glass list 92350 | 1.83 | 2.00 | 95.83 | 11.00 |
| Final list 93066 | 0.94 | 2.00 | 104.69 | 44.96 |
| Previous edits | 29.54 | 74.31 | 120.47 | 47.40 |
| Glass edits | 18.16 | 15.31 | 85.63 | 19.24 |
| Final edits | 26.68 | 74.97 | 88.24 | 46.18 |
| Previous empty | 6.46 | 2.00 | 119.94 | 45.62 |
| Glass empty | 0.68 | 2.00 | 79.91 | 13.65 |
| Final empty | 0.91 | 2.00 | 86.02 | 45.30 |
| Previous hidden | 0.23 | 0.00 | 97.78 | 17.48 |
| Glass hidden | 0.28 | 0.00 | 76.00 | 12.98 |
| Final hidden | 0.32 | 0.00 | 78.41 | 13.48 |

The 6.46% empty reading did not recur in calibration (0.86%). Separate
captures (95718, 94850), three per window at 600 ms intervals, showed
the accessory, turtle, shoal and kelp moving over a stable middle strip.
The unsynchronized mean channel differences were 0.105/255 on the main
window and 0.913/255 on the accessory.

</details>

<details>
<summary>First query after idle and Settings helper lifetime</summary>

Warm for 7 s, hide for 10 s, then time 15 completed calculator queries
starting after the Show reply. First completions took 68.01 ms before
and 71.01 ms after. The remaining medians were 29.47 and 28.03 ms.
A single first completion per build cannot establish a latency change.

Open Settings from the launcher, wait for semantics plus 1 s, measure both
processes with vmmap, close, verify the helper exit and launcher semantics,
then clear. After one warm-up and every five cycles sample three times
250 ms apart after 10 s hidden. All 32 helpers exited. Median visible
launcher/helper footprints went from 100.0/76.75 to 75.5/77.1 MiB.

| Total Settings cycles | 1 | 6 | 11 | 16 |
| --- | ---: | ---: | ---: | ---: |
| Previous 97960 closed MiB | 93.11 | 98.49 | 99.05 | 98.88 |
| Final 99851 closed MiB | 72.33 | 73.52 | 73.95 | 74.81 |

The rising checkpoints warranted a longer run (2090). All 21 helpers
exited. Visible medians were 94.5/77.0 MiB. Both 30 s checkpoints fell
below their 10 s readings. This replay found no sustained growth.

| Total cycles | 1 | 6 | 11 | 16 | 16 | 21 | 21 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Hidden seconds | 10 | 10 | 10 | 10 | 30 | 10 | 30 |
| Footprint MiB | 90.31 | 92.19 | 91.39 | 93.64 | 91.69 | 92.72 | 91.06 |
| Go retained MiB | 34.07 | 34.12 | 32.76 | 34.44 | 31.74 | 33.85 | 30.84 |
| Heap allocated MiB | 15.28 | 15.23 | 13.92 | 15.43 | 11.56 | 15.77 | 11.58 |

</details>

## Editing and selection

The memory check still recorded 74.97 main frames/s during edits.
The [selection identity](../ui/launcher/theme_motion.go) includes the
query ID. Each 160 ms edit could restart the 175 ms reflection.
Holding it at its final opacity removed 59.65 host frames/s. Moving
the intact effect to a fourth underlay yielded the following comparison.

| Variant and PID | Edit CPU % mean / median / max | Main frames/s | WindowServer CPU % | Footprint / Go retained MiB | Query ms | Hidden CPU % / MiB |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Previous Moonwake 12510 | 28.34 / 28.52 / 29.21 | 75.60 | 46.19 | 90.39 / 35.40 | 31.48 | 0.28 / 78.67 |
| Glass 13203 | 18.43 / 18.56 / 19.17 | 14.49 | 19.86 | 86.24 / 33.18 | 32.69 | 0.22 / 77.08 |
| Final Moonwake 13885 | 16.92 / 15.70 / 20.68 | 13.86 | 47.22 | 88.41 / 35.79 | 33.42 | 0.28 / 76.53 |

Keep the text, icons and selection marker above the fill. Reuse the scene
but restart playback when selection changes at identical bounds. Partly
clipped rows, panels and unsupported paints keep ordinary drawing.
WindowServer stayed high, motivating the [refresh tests](#windowserver-cpu).

<details>
<summary>Attribution and playback verification</summary>

Use separate processes with 6.85 s of list display, three 30-query blocks
and 1 s breaks, then 2 s hidden after a 10 s wait. Take medians across
blocks and across all 90 client-observed completions. Only the diagnostic
overlay removed the fade. Both calculator inputs kept the searching state.

| Variant | Edit CPU % mean / median / max | Main frames/s | WindowServer CPU % | Footprint MiB | Go retained MiB | Query ms | Hidden CPU % |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Moonwake 6621 | 27.40 / 29.04 / 29.37 | 74.76 | 46.18 | 91.22 | 35.21 | 31.10 | 0.27 |
| Fixed reflection 7413 | 17.74 / 17.83 / 17.85 | 15.11 | 45.76 | 85.16 | 36.13 | 32.99 | 0.27 |
| Glass 8110 | 17.94 / 18.03 / 18.16 | 14.69 | 18.62 | 88.50 | 33.08 | 32.70 | 0.29 |

The native build used the same workload. Its three edit CPU readings
were 15.70%, 14.39% and 20.68%. A preliminary run (10701) measured
17.76%, 14.90/s and 94.49 MiB. All three comparison processes presented
zero frames while hidden.

In separate 2× captures of the 900 × 738 launcher, press Down and check
the peak green difference in x = 1466–1769 and y + 41–55 against the fill
at (1400, y), in physical pixels. The marker moved from y = 208 to 320
without duplication. In PID 11507 the first six differences rose from
68 through 75, 82, 89 and 95 to 99 in 167 ms. After refresh tuning
(49986) these were 72, 77, 84, 89, 96 and 99. Samples 7, 8 and 31
remained at 99 in both runs. After 15 Down presses 70 ms apart, Actions,
Escape, Up and reopening, the bright indicators were at y = 1328,
absent, 1328, 1216 and 208 respectively.

</details>

## WindowServer CPU

A single 8 × 8 point opacity loop reproduced most of the desktop cost.
On macOS 12 and later, [native keyframes](../ui/runtime/internal/window/layer_scene_darwin.m)
suggest 60 Hz within a 60–120 Hz range for long loops and one-shot fades
without changes to geometry. Short loops under one second, translation
over one logical point per 60 Hz frame on any segment, and one-shot
motion keep system defaults. This heuristic does not estimate the speed
of every rotating or deforming edge. The system chooses the actual rate.

After 6.85 s on the list, measure three 3 s blocks. Alternate 30 completed
edits per block for three blocks with 1 s breaks. Hide for 10 s, then
sample three 2 s blocks. Check visibility at each checkpoint. Pool six
blocks per phase for previous Moonwake (38461, 42321) and updated Moonwake
(47035, 47796). Glass (39325) used three. The two previous processes ran
before the updated builds. The intervening trials and background activity
limit attribution of small differences.

| Build | Phase | WindowServer % | Wox CPU % mean / median / max | Main frames/s | Footprint / Go retained MiB |
| --- | --- | ---: | ---: | ---: | ---: |
| Previous | List | 43.46 | 1.85 / 1.02 / 3.88 | 2.00 | 103.21 / 40.15 |
| Final | List | 23.47 | 1.06 / 0.97 / 1.38 | 2.00 | 104.62 / 37.41 |
| Glass | List | 11.32 | 2.01 / 1.98 / 2.43 | 2.00 | 96.67 / 40.70 |
| Previous | Edit | 44.52 | 17.07 / 16.24 / 22.57 | 14.49 | 90.40 / 35.98 |
| Final | Edit | 30.09 | 18.89 / 18.52 / 21.32 | 14.63 | 92.50 / 35.88 |
| Glass | Edit | 17.39 | 15.93 / 15.99 / 16.00 | 14.49 | 83.83 / 33.42 |
| Previous | Hidden | 7.24 | 0.21 / 0.23 / 0.26 | 0 | 78.12 / 33.13 |
| Final | Hidden | 4.99 | 0.25 / 0.24 / 0.28 | 0 | 80.41 / 32.59 |
| Glass | Hidden | 9.98 | 0.39 / 0.21 / 0.78 | 0 | 74.38 / 30.39 |

The two list medians for WindowServer went from 42.97% and 44.29% to
23.64% and 23.30%. Individual previous Wox edit medians were 14.51%
and 18.80%. Client-observed median/p95 completion across 180 edits went
from 32.68/38.18 ms to 34.13/40.09 ms. Glass measured 30.18/34.64 ms
across 90 edits. Hidden windows stopped presenting in all cases.

<details>
<summary>Layer removal, cache trials and the loop-only candidate</summary>

The top contained 177 items including 109 paths. Vary native installation
in separate diagnostic builds. Screen for large differences with three
2.2 s windows after 2.35 s of warm-up. These include startup work, so use
only median WindowServer CPU for this comparison.

| Diagnostic and Wox PID | CPU % |
| --- | ---: |
| Full scene 21410 | 44.49 |
| Remove all keyframe animations 22081 | 12.26 |
| Remove top scene 22757 | 44.06 |
| Remove interior scenes 23419 | 44.51 |
| Remove path interpolation 24088 | 44.49 |
| Raster cache on each fixed shape 24759 | 57.68 |
| Only an 8 × 8 point opacity loop 26987 | 45.84 |
| Disable group opacity for single-child groups 28329 | 44.04 |
| Cache adjacent fixed children as a group 31275 | 43.58 |
| Single small loop with a 60 Hz preference 31949 | 30.86 |
| Full scene requesting 120 Hz on loops 35072 | 44.97 |

The first grouping attempt mutated a live sublayer array and failed.
Retrying with a copy gave the result above. Discard both cache strategies.
Hinting only loops (41591, 43063) brought list CPU to 29.81% but left
edits at 46.47%. Hinting every channel (44485) yielded 28.17% while
editing. The final policy also covers the opacity-only selection fade
and leaves one-shot motion unchanged.

An incomplete candidate run (40607) had input-method and window-move
warnings and timed out during block three. The cause is unknown. Its
first two blocks averaged 60.11% WindowServer CPU and are excluded.

</details>

### Frame delivery

In separate processes, capture each Wox window with an independent
ScreenCaptureKit stream requesting up to 240 Hz for 4.5 s. Ignore the
first ten complete samples. Use subsequent presentation timestamps.
Capture can affect scheduling. These rates describe delivered samples.

| Wox PID | Window | Samples | Frames/s | Median / p95 / max interval ms |
| --- | --- | ---: | ---: | ---: |
| Previous 32670 | Top | 566 | 119.85 | 8.32 / 8.77 / 16.18 |
| Final 48542 | Top | 398 | 84.64 | 8.55 / 16.94 / 18.44 |
| Previous 32670 | Main | 555 | 117.87 | 8.34 / 8.97 / 16.37 |
| Final 48542 | Main | 423 | 90.16 | 8.44 / 16.81 / 18.38 |

The average stayed above 60 frames/s. Some intervals exceeded 16.67 ms.
Neither updated stream had a gap over 20 ms in this sample. Physical
scan-out and perceived smoothness on other monitors remain unmeasured.

## Rain and particle motion

The two fields advanced about 21 and 39 logical units per host repaint,
longer than their 8 and 15 unit strokes. Use native translation for
eligible uniform motion. Each 750 ms batch compensates for presentation
delay. Ordinary repaints share a 550 ms renewal deadline with the caret.
Keep triggers and fades independent and release planes when hidden.
Ensure the base fill matches in sRGB. Generic RGB lightened the window.
Snapshots, nested or styled trees, blur, floating controls and overflow
can require raster playback.

At 750 × 561, wait 1.3 s, then measure three consecutive five-second
windows in isolated smoke processes. Discard a run hidden during sampling.

| Build | Process CPU trials (%) | Median host frames/s | Median physical footprint (MiB) |
| --- | --- | ---: | ---: |
| Original | 9.36, 9.78, 8.62 | 9.8 | 96.4 |
| Compositor with independent periodic refresh | 7.36, 7.39, 6.14 | 4.0 | 94.0 |
| Compositor sharing ordinary repaints | 2.24, 1.20, 2.22 | 2.0 | 92.1 |

Across 45 independent window samples over 2.05 s, all 44 displacements
were downward. Strokes advanced 686 physical pixels (334 px/s against
330 expected) with four host frames. This checks continuity only.
A separate 800 × 367 live check after 2 s, three 5 s samples, gave
28.24/29.62/28.55% before and 12.94/6.79/7.42% after. Hidden presentations
stayed at zero for 5 s. Use isolated results for comparisons.

<details>
<summary>Large windows, arrivals and saturated fields</summary>

Counting future arrivals as simultaneously visible forced large windows
back to 60 fps raster painting. Keep `maxCount` for simultaneous visibility,
allow arrivals as slots free up and cap each native plane at 256 placements.
At 2×, sample 200 batches per plane from time zero in 550 ms steps with
750 ms travel. The table counts rejected batches.

| Logical size | Background before → after | Foreground before → after |
| --- | --- | --- |
| 750 × 561 | 0 → 0 | 0 → 0 |
| 900 × 700 | 195 → 0 | 0 → 0 |
| 1200 × 900 | 200 → 0 | 197 → 0 |

At 900 × 729, wait 2 s and sample three 5 s windows, one process per build.
Open Actions, clear, hide, wait 1 s and measure 3 s.

| Sample | Wox CPU (% of one core) | End physical footprint (MiB) | Host presentations/s |
| --- | --- | --- | --- |
| Visible before | 25.89 / 25.97 / 33.32 | 110.16 / 110.61 / 114.13 | 58.18 / 57.98 / 57.38 |
| Visible after | 0.76 / 0.81 / 2.15 | 97.92 / 97.92 / 103.33 | 2.00 / 1.80 / 2.00 |
| Hidden before | 0.28 | 83.31 | 0 |
| Hidden after | 0.25 | 81.22 | 0 |

A synthetic batch resized through 256, 1, 192 and 10 sprites with a
one-point inset. Over a 60-point segment the presentation layer traveled
10.16, 20.47 and 30.83 points at 127, 256 and 385 ms.

At saturation, a 600 × 180 field with seed 926, maxCount 1, thickness 6
and horizontal speed 100 missed a visible particle at 500 ms. Use seeded
periodic slots including the next wrapped copy. Dense fields may redistribute
on resize. Sparse fields keep world cells and fall back on skipped arrivals.
[Compare positions](../ui/woxview/node_particles_test.go) every 25 ms.
All six combinations still accepted 200/200 batches. The repeat measured
0.75/0.86/2.12% CPU at 2.00/2.00/1.80 presentations/s and 0.24% hidden
with zero presentations.

</details>

<details>
<summary>Historical particle costs and superseded frame limits</summary>

Software renderer on M3 Max, 800 × 400 at 1× with a 20-unit radius.
Compare one opaque flattened frame and two four-cell particle atlases.
Repaint the entire surface including clear. Medians of three 500 ms runs
describe source raster storage and Go allocation traffic.

| Scene | Raster storage | Time per repaint | Go bytes allocated per repaint |
| --- | ---: | ---: | ---: |
| Flattened image | 1,280,000 B | 3.797 ms | 496 B |
| Frozen particles | 2,368 B | 1.225 ms | 58,640 B |
| Moving particles | 2,368 B | 1.222 ms | 58,640 B |

Warm ten renders and take three 30 s CPU samples. Static waits while the
30/15 fps loops request 900/450 full repaints. Some trials overlapped
development work. This excludes native materials, text and the accessory.

| Requested rate | Run 1 | Run 2 | Run 3 | Median |
| --- | ---: | ---: | ---: | ---: |
| Static | 0.000% | 0.000% | 0.000% | 0.000% |
| 30 fps | 11.060% | 9.059% | 9.844% | 9.844% |
| 15 fps | 5.346% | 5.840% | 4.508% | 5.346% |

```sh
go test ./ui/launcher -run '^$' -bench '^BenchmarkRainScene$' -benchmem -benchtime=500ms -count=3
WOX_RAIN_CPU=1 go test ./ui/launcher -run '^TestRainPacedCPU$' -count=1 -v
WOX_RAIN_CPU=15 go test ./ui/launcher -run '^TestRainPacedCPU$' -count=1 -v
```

The first 750 × 561 native comparison at 2× used one isolated process.
Six-second trials gave 31.36% CPU moving at 30 fps against 4.53% frozen
with an opaque toolbar, and 25.61% at 15 fps against 4.93% with blur.
First-result p95 rose from 11.16 to 24.65 ms and 8.79 to 18.53 ms.
Applying opacity to the atlas avoided a full-size offscreen composite.
At 10 fps the opaque delta still reached 10.21 points. At 6 fps with blur
it reached 7.50 points. The following trials temporarily capped fields
of at least one million physical pixels at 8 fps opaque and 6 with blur.
The [60 fps target](#painting-and-compositing) superseded those limits.

Test frozen opaque, moving opaque, moving blur, frozen blur. Frozen copies
pause every field and disable transitions. Blur uses `#152D40B0` and sigma
12. Press Backspace at the end of `1+19`. Match the first observed `1+1`
and result `2` snapshots to native presentations at or after their IDs.
Discard ten warm-ups. Use the 95th sorted value of 100 edits. All p95
increases stayed below the larger of 2 ms and 10% of the frozen value.

| Toolbar | Input frozen → moving | First result frozen → moving |
| --- | ---: | ---: |
| Opaque | 4.801 → 5.060 ms | 9.458 → 9.753 ms |
| Blur | 6.331 → 6.272 ms | 11.789 → 11.073 ms |

Settle the list for 1 s and take three 30 s samples. Record median visible
footprint and a hidden reading after 1.2 s. No launcher frames appeared
in the second starting 200 ms after hide. Animated CPU rose 8.47 and 7.41
points. The extra 8.67 and 6.73 MiB visible include process caches.

| Scene | Process CPU as % of one core, three trials | Host fps median | Visible MiB | Hidden MiB |
| --- | --- | ---: | ---: | ---: |
| Opaque frozen | 2.392, 2.650, 2.630 | 2.00 | 90.33 | 76.63 |
| Opaque moving | 10.642, 11.120, 11.154 | 9.77 | 99.00 | 78.61 |
| Blur frozen | 2.868, 3.127, 3.174 | 2.00 | 92.33 | 78.58 |
| Blur moving | 10.275, 10.581, 10.375 | 7.87 | 99.06 | 78.47 |

</details>

## Dense illustrations and input latency

On MBP-M3Max-01 with AC power and 2× scaling, run the optimized automation
build from the working tree at `5557c861e`. Use a fresh isolated profile per
case, 800 logical units wide, 11 results and repaint debugging off. Warm
the synthetic 500-row list for 5.5 s. Send 16 Down keys 75 ms apart, then
alternate two calculator queries 12 times at 130 ms intervals. Reopen the
empty launcher five times and issue an input value change 60 ms after each
show request. Each row summarizes one short replay.

| Theme or variant | First present (ms) | Input request duration at +60 ms (ms) | Selection encode (ms) | Edit encode (ms) |
| --- | ---: | ---: | ---: | ---: |
| Glass | 3.59 | 0.56 | 2.59 | 3.17 |
| Moonwake 1.5.0 | 2.31 | 2.38 | 1.69 | 0.90 |
| Illustrated, image assets | 4.44 | 5.47 | 6.15 | 2.69 |
| Illustrated, paths | 3.17 | 122.14 | 70.22 | 32.90 |
| Paths without selected-row layers | 3.54 | 128.36 | 50.40 | 7.53 |
| Paths without paper or selected-row layers | 2.70 | 111.41 | 3.00 | 2.20 |

All columns are medians. Input duration measures the automation call through
its acknowledgement. Encode measures native work per presented main-window
frame. Neither measures key-to-photon latency.

**Moonwake control.** The earlier immediate-input replay sent the query
before the deferred decoration usually started. Replaying at +60 ms also
gave short acknowledgements. A separate probe recorded the 800 × 136
harbor (109 paths, 1,571 commands in the steady view) on its first vector
pass in 0.37–0.85 ms across five reopens. The opaque toolbar allows native
underlays. The selected-row reflection uses two local paths in a 151 × 6
group. Keep both early and delayed input probes when testing denser scenes.

**Wake.** The launcher schedules decorations 50 ms after first presentation.
Each mount gets a fresh painter. A separate timing probe in
`DecorationPainter.backdropFor` saw the 800 × 156 top scene (1,261 paths,
27,760 commands) hit the vector capacity limit. The first pass took
2–4 ms. The successful raster batching retry took 109–115 ms on the five
reopens. In a shorter removal trial, omitting the top reduced the median
input request to 10 ms while selection remained slow. Investigate reuse of
prepared static artwork across shows with bounded memory and invalidation
on scale, geometry or theme changes.

**Interaction.** The 12 full-window paper paths and 21 selected-row paths
use stretching constraints that exclude them from `staticPathPrefix`.
The raster fallback draws separate scaled images. A separate native sample
showed Core Graphics resampling in `CGContextDrawImage`. A diagnostic build
raised the regular image cache from 64 to 256 slot units and 8 to 32 MiB.
Image creations and evictions each fell from 1,207 to zero across 17
selection frames. Median encode barely changed from 70.22 to 70.09 ms.
Keep the current limits. Test compositing static layers together before
scaling, with visual checks for translucent edges.

**Idle.** Removing the animated toolbar in separate short trials brought
both variants to about two main presentations per second. The original
image variant ran at about 60. Isolate continuous motion from the main
surface where the toolbar material permits it. Removing the toolbar alone
still left expensive selection frames in the path variant.

**Debug build.** Repeating the workload with the local `-N -l` executable
gave 342.29 ms median input acknowledgement at +60 ms with the path scene.
Selection encode stayed at 70.43 ms. The image variant had a different
spike when changing from the long list to a short result. Removing only
the tiled app background reduced maximum draw recording during edits from
56.17 to 0.26 ms and the maximum over the five reopens from 60.08 to
0.10 ms. `SurfaceImage.tiled` caches one exact size and resamples tiles
when the launcher height changes. Test a reusable tile at display scale
before retaining multiple full-window rasters.

### After batching and independent animation

Use the same machine, geometry, fixtures, query sequence and +60 ms input
probe as above. Compare separate optimized executables, first in the order
paths, image assets, Moonwake, then in reverse order after the changes.
The debug pair uses `-gcflags='all=-N -l'` without a debugger attached.
Each process gets a fresh profile and an 8.5 s warm-up. Record a 3 s list,
24 Down inputs at 75 ms, 20 edits at 130 ms, five reopens and 1 s hidden.
Do not compare these runs directly to the shorter removal trials above.

| Variant | First present ms | Input at +60 ms, duration ms | Selection encode median / p95 ms | Edit encode median / p95 ms | Selection drops | Edit drops |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Paths, before | 1.96 | 128.99 | 70.83 / 72.55 | 32.64 / 33.89 | 118 | 109 |
| Paths, after | 2.21 | 2.40 | 9.34 / 13.82 | 5.34 / 8.43 | 0 | 2 |
| Image, before | 2.90 | 4.63 | 5.99 / 10.37 | 1.83 / 3.19 | 3 | 1 |
| Image, after | 4.22 | 5.91 | 10.18 / 13.58 | 4.01 / 6.81 | 0 | 1 |
| Moonwake, before | 2.42 | 3.65 | 1.10 / 2.05 | 0.45 / 1.17 | 1 | 3 |
| Moonwake, after | 3.40 | 4.65 | 1.40 / 2.20 | 0.48 / 1.43 | 0 | 2 |
| Paths (debug), before | 2.29 | 362.43 | 68.83 / 71.41 | 32.52 / 34.09 | 116 | 108 |
| Paths (debug), after | 2.25 | 2.31 | 10.86 / 13.82 | 7.00 / 8.74 | 0 | 1 |

First present and input are five-show medians. Encode uses the middle
and 95th percentile samples by index among recent presented frames.
The drop counter includes coalesced work. Counts cover each whole phase,
and the number of submissions changes with animation placement.

| Variant | List presents/s | List CPU % | Selection CPU % | Edit CPU % | List MiB | Hidden MiB | Edit completion ms | Max edit draw recording ms |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Paths, before | 41.65 | 97.60 | 106.64 | 108.42 | 183.4 | 145.5 | 27.44 | 0.27 |
| Paths, after | 2.00 | 3.33 | 24.88 | 21.83 | 132.8 | 110.8 | 28.95 | 0.16 |
| Image, before | 61.63 | 23.37 | 51.80 | 26.98 | 161.4 | 126.5 | 27.52 | 17.78 |
| Image, after | 2.00 | 3.64 | 24.09 | 21.05 | 163.8 | 120.0 | 30.81 | 0.55 |
| Moonwake, before | 2.00 | 0.93 | 10.06 | 12.37 | 98.1 | 82.1 | 28.04 | 4.75 |
| Moonwake, after | 1.67 | 0.64 | 7.03 | 16.58 | 103.2 | 84.4 | 28.88 | 0.63 |
| Paths (debug), before | 41.98 | 98.58 | 108.32 | 110.62 | 189.8 | 150.6 | 27.67 | 0.35 |
| Paths (debug), after | 2.00 | 4.40 | 26.49 | 32.09 | 134.9 | 113.0 | 30.93 | 0.38 |

The largest improvement was the path variant's warm input request, down
from 128.99 to 2.40 ms. The image variant's peak edit recording fell from
17.78 to 0.55 ms, but its median selection encode rose from 5.99 to
10.18 ms. The two builds submit different sets of frames. There were
fewer main submissions after moving continuous motion to the compositor.
Moonwake remained inexpensive to draw, although edit CPU rose by 4.21
percentage points and median selection encode rose by 0.30 ms in this
pair. One run per variant cannot establish a repeatable change of this
size. Median query completion did not improve for any theme.

CPU covers the Wox process only. The main window can sleep while Core
Animation animates the toolbar. WindowServer and total energy were not
measured. All runs reached zero hidden presentations. Edit completion
includes automation polling and can precede presentation.

The new path combines adjacent stretched outlines on one source grid,
copies periodic rows when resizing image backgrounds and moves animation
in an unobstructed toolbar gap above its blurred material. The theme plan
keeps up to 4 MiB of already charged batched textures, prioritizing the
accessory scene. No animation timer survives a hide. A cold show, a new
palette or a changed top geometry or scale still requires preparation.

Compare six matched offscreen raster frames with the same animation phase
at 1×, 1.25×, 1.5× and 2×, including long input and an action panel. The
top strip matched exactly. The main body's mean absolute channel error
was at most 0.073 out of 255, with a peak of 33. Up to 0.302% of its pixels
differed by more than five levels on any channel. These checks cover
bitmap resampling and edge differences. Native layer tests check clipping,
display-scale replacement and discrete atlas timing separately.

### Tiled background memory

Use the optimized build after batching on MBP-M3Max-01 at 2×. Give each
process a fresh automation profile without home widgets. Warm the empty
launcher for 10 s, show 11 rows from a synthetic list of 500, press Down
20 times at 75 ms intervals, enter ten arithmetic queries 160 ms apart,
clear and hide. Take the median of three macOS physical footprint samples
350 ms apart at each checkpoint. Allow 2.4 s for the list, 1.2 s after
scrolling, 1.6 s for the short result and 10.5 s after hiding. All memory
values below are MiB. The control removes only the app background paint
from the image theme and keeps the other artwork and assets.

| Run | Empty | List | Scrolled | Short | Hidden | Selection encode median / p95 ms |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Image, continuous | 111.27 | 147.72 | 157.84 | 139.69 | 115.55 | 6.81 / 14.04 |
| Paths, before | 116.06 | 130.27 | 138.91 | 116.63 | 103.70 | 7.51 / 9.02 |
| Image, no paper | 115.17 | 132.30 | 128.59 | 116.38 | 94.80 | 2.89 / 6.50 |
| Image, grid | 109.22 | 127.75 | 127.92 | 114.83 | 93.03 | 5.77 / 8.43 |
| Image, grid repeat | 113.95 | 132.24 | 128.14 | 116.72 | 97.95 | 5.35 / 10.76 |
| Moonwake, final build | 81.50 | 110.22 | 110.36 | 95.81 | 86.30 | 3.37 / 3.80 |
| Paths, final build | 111.95 | 133.11 | 131.91 | 113.84 | 100.86 | 11.63 / 15.03 |

Both image grid runs and both final controls reported zero selection
drops. Moonwake uses its own heights of 78, 738 and 178 logical units.
The controls do not exercise the paper grid. Variation between the two
path runs illustrates the uncertainty in small timing differences.

The 576 × 576 source covers 192 × 192 logical units. At 800 × 734 the
continuous raster occupied 1600 × 1469 pixels (8.97 MiB). The grid reuses
one 384 × 384 texture (0.56 MiB) across window heights. Go heap allocation
after scrolling fell from 51.91 to 28.51 MiB in the first pair. GC timing
and native surfaces also affect process footprint. The difference cannot
be attributed solely to one cached raster.

Use the grid on pixel-aligned surfaces when a full raster costs at least
1 MiB and covers at least two tile areas. Cap it at 64 draws. Keep the
continuous path for fractional edges, upscaling and smaller savings.
Inside the 800 × 174 window the sampled paper matched exactly. At 800 ×
734 the old texture had one extra row from rounding. Native captures
showed mean absolute channel error of 1.14 out of 255 in the paper sample
and 1.04 near a vertical join, with a peak of 28 in the paper sample.

Repeat five query and hide cycles in the second grid process. Hidden
footprints were 97.95, 94.74, 97.17, 97.34 and 100.36 MiB. Hidden Go heap
rose from 22.11 to 22.38 MiB. Median active footprint rose from 119.17 to
125.27 MiB. Longer runs would be needed to establish a trend.

### Drawing canvases and local path bounds

Use the same MBP-M3Max-01, power source and 2× display. Prepare the parsed
800-unit top scene in nine fresh painters per variant. Time the first
`backdropFor` including layout, layer recording and any raster retry.
Exclude JSON parsing, GPU submission and time until the launcher appears.
Release each painter and check its shared budget returns to zero.

| Scene | Median cold preparation (ms) | Retained Go image charge (bytes) |
| --- | ---: | ---: |
| Original paths, full rectangles | 110.47 | 2,954,624 |
| Same paths, local bounds | 17.35 | 2,954,624 |
| Drawing variant, local bounds | 13.52 | 2,781,232 |
| Moonwake, local bounds | 0.26 | 0 |

Paths in a stretched stack shared a view box. A tiny stroke could clear
and blend the entire grid for each layer. Preserve the grid and restrict
large static paths to the control hull plus a pixel. Keep morphs at full
extent because intermediate poses change their bounds. On six matched
macOS frames at 1×, 1.25×, 1.5× and 2×, the original theme's worst mean
absolute channel difference was 0.0067/255. One frame peaked at 6/255.
Translating curve coordinates can change edge rounding.

For the separate artwork experiment, convert eleven top groups into
drawings with stroked paths and repeating hatch fills. The top contains
11,895 authored commands instead of 27,760. Geometry, line joins and grain
are visually different. This is a comparison of authoring strategies.
Only the first two rows isolate the engine change. Moonwake fits native
vector recording and has no Go raster charge for this scene.

Changing only the top did little for selection. In a first pass before
local cropping, the new top with the old stretched background took
10.97 ms median selection encode. Repeating a 192-unit vector paper
tile took 7.76 ms. The repeated version submitted up to 38 images per
selection frame versus 19, trading draw count for less resampling.
Batch small motifs into integral blocks and keep a single final texture
per cached drawing. Scratch masks and symbol rasters expire after painting.

The final optimized executable ran the new drawing and tile variant,
the unmodified paths and Moonwake in that order using fresh profiles.
Use the 8.5 s warm-up, 24 selections, 20 edits and five reopens described
above. The table uses milliseconds for timings and MiB for the process
footprint immediately after selection. Encode measures presented frames
on the main window. The input column times a request sent 60 ms after show.

| Theme | First present | Input | Selection median / p95 | Edit median / p95 | Footprint |
| --- | ---: | ---: | ---: | ---: | ---: |
| Drawing and tiled grain | 2.10 | 1.64 | 5.96 / 13.02 | 4.40 / 9.31 | 135.1 |
| Original paths | 2.13 | 0.70 | 13.02 / 14.84 | 7.01 / 11.29 | 143.2 |
| Moonwake | 2.38 | 3.16 | 2.04 / 4.37 | 0.68 / 1.97 | 110.3 |

Selection recorded zero drops. Each illustrated variant recorded one
dropped edit frame and Moonwake recorded none. All three stopped main
presentations while hidden. The new variant improved median encode, with
a smaller change at p95. The input probe was slower than the original
paths in this run. One pass per theme cannot establish a consistent wake
or memory advantage. No home widgets were loaded.

For a repository-only check, run `go test ./ui/woxview -run '^TestDrawing'
-bench '^BenchmarkDrawing$' -benchtime=300ms -count=3`. On this host
512 aligned instances in a 384 × 128 canvas at 2× took 343–351 µs per
cold build (14 allocations, including the 768 KiB output). A warm build
took 364–365 ns and 224 bytes. This measures widget construction and
raster reuse only, excluding presentation and parsing.

### Procedural paper and retained row damage

On MBP-M3Max-01 use the same optimized automation build, 2× display,
800-unit launcher, eleven rows, synthetic 500-result search, 8.5 s warm-up,
24 selection changes 75 ms apart and 20 edits 130 ms apart. Record native
encoding on presented frames only. Use a fresh profile per run. The final
order was revised drawing, Moonwake, previous drawing, bitmap, Moonwake,
revised drawing. Reopen five times per run. First presentation excludes
deferred illustration work. The +60 ms input probe measures request time,
not keyboard-to-pixel latency. The memory sample is process footprint after
selection, not peak memory or texture bytes. Home widgets were absent.

| Build and theme | First (ms) | +60 ms (ms) | Selection p50 / p95 (ms) | Edit p50 / p95 (ms) | MiB |
| --- | ---: | ---: | ---: | ---: | ---: |
| Before, previous drawing | 1.98 | 1.19 | 6.79 / 9.82 | 5.96 / 8.76 | 133.3 |
| Before, Moonwake | 2.52 | 2.39 | 1.73 / 4.30 | 0.69 / 2.03 | 110.9 |
| Before, bitmap | 3.23 | 4.00 | 5.46 / 10.99 | 3.60 / 5.16 | 142.1 |
| After, previous drawing | 1.98 | 0.62 | 7.27 / 12.66 | 6.16 / 10.22 | 129.2 |
| After, bitmap | 3.20 | 3.12 | 7.41 / 12.32 | 4.00 / 8.14 | 143.1 |
| After, revised drawing 1 | 2.09* | 0.49* | 3.11 / 6.43 | 1.23 / 4.04 | 129.8 |
| After, revised drawing 2 | | | 2.23 / 5.66 | 1.14 / 3.34 | 136.2 |
| After, Moonwake 1 | 2.33* | 0.90* | 1.42 / 4.36 | 0.81 / 2.47 | 107.5 |
| After, Moonwake 2 | | | 1.66 / 3.70 | 0.42 / 1.74 | 112.1 |

The asterisks indicate medians over ten reopens across both runs. The
revised drawing recorded no drops in either interaction. One Moonwake
edit and one previous drawing edit dropped on the new build. Revised
selection used 9.96–12.61% process CPU and edits used 17.07–17.94%.
Both revised runs recorded two main presentations per second while idle,
zero while hidden and 104.7–105.7 MiB after one second hidden. The hidden
sample precedes the ten-second trim. Memory remained above Moonwake.
The previous drawing and bitmap were slower on this round. Single samples
and different animation phases cannot establish a general regression or
speedup. The large improvement requires a compatible surface configuration.

Repeat with only the toolbar background color exchanged. On the previous
drawing, an opaque toolbar gave 3.35 / 6.13 ms selection and 1.24 / 3.64 ms
edit p50 / p95. On the revised drawing, restoring the translucent toolbar
gave 8.64 / 13.18 ms and 6.20 / 10.85 ms with one dropped edit frame.
The latter submitted up to 38 images instead of 18. This switch activates
the backdrop sampling path and prevents the independent tiled plane and
fine damage comparison. The test does not isolate the blur kernel alone.
Preserve requested blur for other themes. Use opaque paper in this design.

The revised document contains no packaged images. Its 192-unit background
uses seven seeded grain fields. Repeat a single tile instead of rasterizing
the window. A plain edge-pinned stack can use two nested Core Animation
replicators on integral device periods. Elsewhere the renderer snaps each
tile boundary. Compare complete command streams using clip state, text and
old and new row footprints. Retain the caller's damage on uncertain groups,
filters or plane transitions. Preserve swap-chain history on Windows and
let Linux invalidate its retained target on GL generation changes. Native
measurements here cover macOS only.

Time eleven new painters after parsing at 800 logical units and 2×. Median
synchronous top recording was 15.06 ms. The separate top prefetch took
6.73 ms including worker scheduling. Recording once its textures were
ready took 0.087 ms on the host. The 384 × 384 paper tile separately took
8.56 ms in software. The measurements exclude window presentation and do
not guarantee a speculative hit. Limit pending output to 4 MiB and at
most half the unused budget. Drop warm artwork under memory pressure,
on theme replacement, or after the existing hidden image trim.

A separate helper rendered the same 384-pixel paper tile through built-in
GLSL vector capsules and instanced triangle strips. First invocation took
1,137 ms, followed by 70–77 ms including process startup and readback.
Keep this opt-in with `WOX_EXPERIMENTAL_GPU_GRAIN=1`. Never block the UI
for it. The default precompiler uses the portable CPU routine. A synthetic
two-field GPU comparison at 1×, 1.25×, 1.5× and 2× measured mean absolute
premultiplied channel errors of 0.48, 0.39, 0.32 and 0.25 out of 255.
Reproduce on a host with a graphics context using
`WOX_EXPERIMENTAL_GPU_GRAIN=1 go test ./ui/woxview -run '^TestDrawingGrainGPU$' -count=1 -v`.
The helper uses CGL, EGL or WGL. Only the macOS backend has been measured.

### Animated pixel art and background redraws

Use the same MBP-M3Max-01 setup and isolated automation workload as
[the paper replay](#procedural-paper-and-retained-row-damage). At 2×
and 800 logical units wide, the list was 734 units tall for paper, 738
for Moonwake and 714 for both pixel art variants. Run paper, Moonwake,
packed rectangles, image assets, packed rectangles, Moonwake and paper.
There were 24 down keys and 20 alternating arithmetic edits per process.
The image reference used 23 files. Its replacement used 113 drawing
nodes, eight cart poses and stepped timelines. Rare glow colors were
quantized and the toolbar was split into a background and foreground.
These are complete theme comparisons, including layout and motion changes.

Times in ms are main-window native encode times across presented frames.
The first column after each theme is the median first presentation over
five reopens per run, pooled across runs. It excludes deferred artwork.
Footprint is process physical memory in MiB after selection. Drops cover
selection and editing in that order.

| Theme and run | First | Selection p50 / p95 | Edit p50 / p95 | Drops | MiB |
| --- | ---: | ---: | ---: | ---: | ---: |
| Image reference | 3.86 | 10.35 / 12.78 | 8.49 / 10.56 | 1 / 5 | 137.3 |
| Packed rectangles 1 | 1.83 | 1.21 / 3.06 | 0.75 / 2.47 | 0 / 0 | 147.9 |
| Packed rectangles 2 | | 0.65 / 3.34 | 0.57 / 2.60 | 0 / 0 | 144.9 |
| Paper 1 | 1.95 | 3.51 / 6.24 | 0.94 / 3.97 | 0 / 0 | 131.4 |
| Paper 2 | | 2.68 / 6.29 | 1.44 / 3.89 | 0 / 0 | 131.3 |
| Moonwake 1 | 2.25 | 1.68 / 4.49 | 0.40 / 1.98 | 0 / 1 | 114.8 |
| Moonwake 2 | | 2.05 / 5.02 | 0.61 / 1.70 | 0 / 0 | 108.4 |

Idle image CPU was 15.07% of one core at 11.99 presentations/s. Packed
rectangles used 1.21–1.47% at two presentations/s. Selection CPU fell
from 34.09% to 9.92–12.47%. Edit CPU fell from 35.87% to 16.57–20.30%.
The input request sent 60 ms after show took 2.26 ms for images and
2.52 ms for drawings. Automation observed completed queries in 29.87 ms
versus 30.11–32.24 ms including polling. Faster painting did not establish
faster query execution. Both paper and Moonwake reached two main
presentations/s and all variants stopped presenting while hidden.

Trying the toolbar overlay first drove both paper and Moonwake to about
61.6 presentations/s at rest. The front plane cannot coexist with an
existing underlay. Keep the opaque underlay path first, then try the
unobstructed gap. The software fallback sleeps across held poses while
preserving any earlier deadline. Unclaimed speculative textures expire
after two seconds even if nothing else requests an image. This bounds
retention by time as well as the 4 MiB queue budget. Only macOS ran the
native replay. The software clock and rectangle rasterizer are shared.

### Retained drawing memory and fitted selection

On 2026-12-28 repeat the [pixel art replay](#animated-pixel-art-and-background-redraws)
on MBP-M3Max-01. Use a fresh isolated process per theme, warm the
500-result list for 8.5 s, idle for 3 s, navigate 24 rows at 75 ms
intervals and alternate two arithmetic queries 20 times at 130 ms
intervals. The same selection phase originally ended at 109.3 MiB
for Moonwake, 136.2 for paper and 142.6 for the pixel drawing.

- Limit reuse of asset-free plans to the owning launcher. Sharing them
  globally broke the independent budget and unmount checks for Rain.
  Skipping whole-document conversions and redundant validation reduced
  cumulative sampled allocations under theme asset discovery from
  about 166 to 10 MiB for paper and 183 to 8 MiB for pixel drawings.
  These figures describe allocation traffic, not resident savings.
- All 43,646 marks in the pixel example fit a signed half-unit grid.
  Compact them only after validation in immutable decorations. On macOS,
  share large immutable layer images through one BGRA IOSurface. With
  these changes the first selection ended at 118.6 MiB for paper and
  123.3 for pixels. In a separate populated-list snapshot, dirty Core
  Animation storage fell from 3,744 to 432 KiB and 5,008 to 2,032 KiB
  respectively. Some storage moved to IOSurface. Use total physical
  footprint to judge the improvement.
- With the selected-row drawing removed, paper selection encode fell
  from 2.79–3.92 ms to 1.17 ms. Instead keep the design and filter
  eligible pinned drawings once at their physical destination. Limit
  the result to 1 MiB per fitted image and one size per node and density.
  In offscreen comparisons the village stayed identical at 1×, 1.25×,
  1.5× and 2×. The mean absolute RGBA difference below it was at most
  0.19 on a 0–255 scale. The 750-unit pixel drawing preview was unchanged.
  Moving the deferred layout closure off the regular path cut a warm
  synthetic rectangle build from 608 B to 224 B.

Run image, pixel drawing, paper, Moonwake, Moonwake, paper and pixel
drawing. Repeat in a verification build with Moonwake, pixel drawing,
paper and image after skipping redundant prefetch for retained fitted
slots and removing the closure allocation. Pool five warm first presents
per run, excluding deferred artwork. Other columns are medians of the
per-run statistics. Times are ms. The memory column is process physical
footprint at the end of selection, including the launcher and results.
Frame encoding excludes search and input handling.

| Theme | First | Selection p50 / p95 | Edit p50 / p95 | Selection CPU | MiB |
| --- | ---: | ---: | ---: | ---: | ---: |
| Moonwake | 2.19 | 2.49 / 4.54 | 0.42 / 1.67 | 13.63% | 109.8 |
| Paper | 2.07 | 0.88 / 2.48 | 0.84 / 2.09 | 7.25% | 119.3 |
| Pixel drawing | 1.75 | 1.34 / 2.91 | 0.74 / 2.33 | 10.49% | 126.1 |
| Image reference | 3.82 | 10.68 / 12.66 | 8.01 / 10.14 | 34.12% | 136.7 |

The pixel drawing and paper finished 16.3 and 9.5 MiB above Moonwake.
Their median list-idle CPU was 0.90% and 0.71% versus 0.91% for
Moonwake and 16.15% for the image reference. Across three drawing
runs each, navigation dropped no frames. Edits dropped one frame for
Moonwake, one for paper and zero for the pixel drawing. The image
reference dropped one and eight respectively across two runs.
Median query completion including automation polling was 29.85 ms
for Moonwake, 33.25 for paper, 33.29 for the pixel drawing and 29.46
for the image reference. Faster native encoding alone does not imply a
faster search. The scenes have different idle schedules and geometry.

A separate software test forced the full 800-unit top decoration through
the shared Go renderer, skipping the first five frames and timing the
next 60. This deliberately bypasses held-pose sleeps and native layers.
The desktop used macOS. These measurements exercise portable rendering,
not Windows or Linux native drivers.

| Software paint and render, median ms | 1× | 1.25× | 1.5× | 2× |
| --- | ---: | ---: | ---: | ---: |
| Moonwake | 3.66 | 5.46 | 7.82 | 13.82 |
| Paper | 2.48 | 3.92 | 5.64 | 9.82 |
| Pixel drawing | 1.61 | 2.45 | 3.49 | 6.21 |

Cold 2× software frames took 17.93, 25.89 and 7.65 ms respectively
in one sample each. The village can still miss the first 60 Hz interval
on this path. Preserve background preparation and density-aware reuse.

## Open questions

- Compare Windows DirectComposition and Linux hardware OpenGL against
  their raster fallbacks using the same particle and input checks.
- Measure GPU cost and energy under controlled desktop activity. The
  WindowServer samples include other applications.
- Recheck input latency, trigger overlap and frame intervals on other
  displays. Time active-window identity capture separately during rapid
  reopens before changing the focus sequence.
