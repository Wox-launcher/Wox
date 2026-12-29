# Windows WoxView animation on WIN-155H-01

**Decision** — Run eligible artwork in DirectComposition. For host painting,
change WARP sampling for supersampled decoration paths and reuse the
Windows two-buffer damage history for small animations. Keep full repaints
for widely separated motion. [Reuse host layouts](#routed-morphs-and-windows-clip-restoration)
while poses and subtree clocks change and skip unused native clips.
[Reuse coverage and animation factors](#reusing-morph-coverage-and-animation-factors)
to reduce allocation traffic. Keep the existing theme image budget.

## Moonwake header

On Windows 11 build 26300, Core Ultra 7 155H, Go 1.27.3 windows/amd64,
CGO, optimized test build with `sqlite_fts5,wox_automation`, compared
`131874632` with the changes here. Both included the same local launcher
motion edits. Display scale was simulated on offscreen targets. Power state
was not recorded.

Use the [Moonwake harbor workload](../ui/launcher/theme_moonwake_test.go)
with width 800 and height 136 logical units, no ambient events. A temporary
Go test overlay reset the list, set its compositor size and raster scale,
advanced the clock by 1/60 s and called `exterior.paintAt` and the production
Windows encoder on one retained offscreen WARP target. The new arm also ran
the complete-frame comparison and two-buffer damage accumulation. Warm up
60 frames and time the next 180 without pacing or readback in fresh processes.
The first timed frame had 204 commands including 92 images. The header
remained a full repaint throughout. Alternate launch order across pairs.

| Scale | Wall ms/frame | Process CPU ms/frame | Working set MiB | Go retained MiB |
| --- | ---: | ---: | ---: | ---: |
| 100% | 7.33 → 2.75 | 50.35 → 14.06 | 204 → 195 | 21.0 → 23.1 |
| 150% | 17.31 → 1.34 | 123.61 → 5.82 | 400 → 155 | 23.7 → 24.2 |
| 200% | 5.63 → 1.51 | 33.94 → 6.08 | 196 → 173 | 25.2 → 25.7 |

150% shows the median of three run means. Wall times ranged from
17.09–17.62 to 1.29–1.38 ms/frame. The other scales have one pair each.
Process CPU sums kernel and user time across all workers with `GetProcessTimes`.
Memory samples are end-of-block total working set and Go Sys minus HeapReleased.
Tracked renderer resources stayed at 3.5 MiB. These timings end at EndDraw
and exclude Present, DWM, input, plugins, other windows and hidden idle.
Working set can include transient WARP allocations and shared pages.
After aligning the clear and culling boundaries, a separate 150% replay
measured 18.78 → 1.38 ms/frame and 143.84 → 6.94 CPU ms/frame.

Only prefiltered vector artwork opts in. WARP uses multisample linear
filtering when either destination dimension is at most half the source
in physical pixels, linear otherwise. At 100%, always using linear filtering
changed 2.27% of channel samples by more than 8/255 versus 0.66% with
multisampling. Ordinary cubic and anisotropic probes ran during other work
and were excluded from timings. Hardware and ordinary images retain
high-quality cubic filtering.

Compare the first four timed frames separately with readback enabled.
The final filter changed premultiplied RGBA channels by a mean absolute
0.34, 0.33 and 0.13 out of 255 at 100%, 150% and 200%. Differences above
8/255 affected 0.66%, 0.81% and 0.33% of samples respectively. Peak
differences reached 57, 92 and 72. Fine edges can look different, and
these numbers cannot rule out shimmer during playback.

## Small moving elements

A preliminary 300-frame comparison using a single clip for all Moonwake
motion covered about 85% of the header and slowed drawing from 25.33 to
26.87 ms/frame at 150%. Keep the existing 65% area guard for the merged
animation bounds too. Different absolute timings between launches make
the paired comparisons more useful than a single frame budget.

For a localized control, draw an 800 × 480 logical background image at
150%, eight fixed text lines and a 38 × 36 translucent rounded mark moving
over 80 positions. With the same renderer build and image filter, toggle
only damage refinement in full/partial/partial/full order, 60 warm-up and
1,200 timed frames per block. The final clip including the preceding frame
averaged 0.5% of the area. Full frames averaged 2.18–2.24 ms versus
0.027 ms with refinement. This synthetic case isolates the benefit of
skipping background work. The real launcher can already request a small
dirty rectangle and backdrop materials still prevent refinement.
The final build with a one-physical-pixel culling margin measured
2.09–3.34 ms for full frames and 0.060–0.064 ms for partial frames.

The [two-target WARP test](../ui/runtime/internal/window/animation_damage_windows_test.go)
initially found residual translucent pixels at fractional damage edges.
Clear the same whole pixels as the Present1 dirty rectangle. Compare
against full repaints at 100%, 125%, 150%, 200% and back to 100%.

## Visible launcher and independent DirectComposition playback

Use an optimized Wox executable with the real launcher, WARP, the repository
Moonwake fixture and the automation driver. Run on WIN-155H-01 at 250%
scale. The main window measured 750 × 570 logical units and the captured
image measured 1875 × 1425 pixels. No battery status was reported.
The graphics adapter reported 59 Hz. These measurements cover a warmed
search with the particle field paused. Cold startup and empty queries remain unmeasured.

Build with `sqlite_fts5,wox_automation` and the Windows GUI subsystem. A
temporary build overlay selected the fixture, counted successful window
submissions and toggled just the two Windows layer capabilities in the same
executable. Both arms use the WARP sampling and damage changes above. Each
launch used fresh test directories, no third-party plugins, offline mode and
no onboarding, tray, telemetry, hotkey or startup registration. Exclude file
search, bookmarks and clipboard from both builds to avoid background work.
The comparison isolates the launcher from personal configuration.

1. Show Wox and enter `wox-smoke list-500 ` with the trailing space. Verify
   all 500 synthetic results. Warm up with 20 alternating arrow keys at
   150 ms intervals and wait six seconds.
2. Measure 12 seconds without input, then 50 arrow presses in ten seconds,
   alternating five down and five up. Check that the list stays visible.
3. Hide, wait 45 seconds and measure another five seconds. No child process
   remained at the boundaries of the measured intervals.

CPU is the change in process kernel plus user time divided by wall time,
with one logical processor at 100% and 22 logical processors on this host.
Memory is the upper median of one-second samples in MiB. PWS is the private
working set and commit is private committed memory. Frames include the main
window and separate decoration window. They count Wox submissions.
The compositor can refresh independently.

The final short pair ran with composition disabled first. A test build
overlapped part of the enabled run, so use the longer repeat below for
visible CPU comparisons. The five-second hidden samples are too short to
infer a change in background CPU or long-term memory usage.

| Interval | Playback | Wox CPU | PWS | Commit | Go heap | Frames | Header frames |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Visible | Host | 674.14% | 184.0 | 254.8 | 31.1 | 1356 | 679 |
| Visible | Independent | 34.89% | 129.1 | 187.5 | 35.2 | 110 | 55 |
| Selection | Host | 706.00% | 196.5 | 265.6 | 28.8 | 1131 | 536 |
| Selection | Independent | 56.55% | 129.9 | 193.8 | 32.0 | 227 | 146 |
| Hidden | Host | 0.00% | 52.3 | 103.3 | 12.2 | 0 | 0 |
| Hidden | Independent | 0.31% | 53.4 | 104.0 | 13.2 | 0 | 0 |

### Longer repeat

Run independent playback first, wait 18 seconds after the warm-up and
measure the visible list for 24 seconds followed by the same 50 keys.
No builds or tests ran during this pair. Sample the desktop-wide DWM
process separately using raw Windows performance counters at roughly
one-second intervals. Discard one second from either edge of each interval.
DWM also renders other applications. Its CPU and memory cannot be attributed
to Wox alone, and process measurements exclude GPU residency.

| Interval | Playback | Wox CPU | PWS | Commit | Go heap | Frames | Header frames | DWM CPU | DWM PWS |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Visible | Host | 707.78% | 183.8 | 249.3 | 30.0 | 2613 | 1319 | 41.39% | 430.0 |
| Visible | Independent | 15.04% | 138.4 | 201.0 | 28.1 | 242 | 109 | 28.47% | 422.1 |
| Selection | Host | 633.65% | 185.1 | 249.0 | 31.9 | 856 | 448 | 44.73% | 424.7 |
| Selection | Independent | 55.77% | 140.5 | 204.4 | 31.2 | 143 | 92 | 32.64% | 414.3 |

Wox used 97.9% less CPU while visible and 91.2% less during selection.
PWS fell by 45.4 and 44.6 MiB. Go heap moved much less. DWM CPU did
not rise in this pair. These are single paired observations. Ambient
events, unrelated desktop activity and startup work vary across runs.

### What changed the result

The initial host-only run spent 623.74% of a core with a 178.2 MiB PWS.
Promoting the header and a subset of surfaces reduced header submissions
from 703 to 83 but raised CPU to 827.72% and PWS to 201.7 MiB. A first
morph strip with quarter-pixel pose rounding still used 766.94% CPU.
The 250% scale made both outlines exceed the strip bounds. The entire
background fell back and kept the main window on the host clock.

Keep the 2 MiB per-strip and 16 MiB per-scene bounds. Rounding to half a
source pixel allowed the background, query, active row and toolbar to
compose together. The first successful run measured 9.24% at rest but
a window capture showed a scrolling row through the toolbar. Implement
the missing rectangular clear in the raster plane. Verify that it respects
partial damage at 100%, 125%, 150% and 250%.

After the repair, compare seven launcher captures in a separate run.
Between three adjacent pairs with unchanged Wox frame counts, 8659, 8784
and 9172 pixels changed respectively across the query area, list and
toolbar. The launcher continued to animate independently. This check
does not establish pixel parity, frame pacing or quality for other themes.
Random exterior events still cause occasional host paints.

## Repeated typing and clearing

Koi and Inkstone 1.13.0 uses branching playback and long multi-key
outlines. The independent animation path above cannot take over the
whole scene. Clearing the query restarts ripple and leaf motion. The
next characters arrive while the main and exterior windows are busy.

### Diagnosis

A separate eight-cycle allocation profile of the baseline sampled
1,198 MiB of allocations, including 388 MiB in vector coverage storage
and 379 MiB in RGBA allocation. Live Go heap was about 39 MiB. The Go
CPU profile included blocking native calls, so use process CPU time
and frame measurements for the comparison. A trace of a slow request
showed a 44 ms wait across UI dispatches including window painting.
The edit itself took 0.54 ms. Repeated draws also displaced native
bitmaps even though the Go cache kept only the latest pose.

Deferring rasterization until paint and sharing one coverage buffer
between sibling paths reduced allocations to 569 MB over eight measured
cycles, but a 12-cycle pilot still had a 49 ms input P95. Switching
non-repeating antialiased drawings at or above authored density to
the WARP filter above gave 8.7 ms in a short run. Longer runs showed
more variability. Keep cubic filtering on hardware, ordinary images,
repeated tiles and drawings below authored density.

For animated paths, keep the original grid and a single padded crop
covering all poses when this saves at least a third of the area.
Monotone interpolation bounds each coordinate between adjacent
keyframes. Hidden or clipped shapes still advance their timelines.
The crop reduces both Go allocations and native bitmap storage. At
the end of cycle 40 the main and exterior renderers tracked 4.4 and
2.5 MiB respectively, down from 8.7 and 7.8 MiB. These figures cover
tracked resources only. Fractional pixel snapping and filtering can
change antialiased edges. The renderer trim delay remains 30 seconds.

### Live replay

Use the same WIN-155H-01 machine, 250% display scale, 750 logical
units wide, mains power, WARP and optimized automation build as above.
Both arms include the preceding DirectComposition changes. Use fresh
isolated data directories with the same public theme, offline mode,
no third-party plugins, no debugger and `_NO_DEBUG_HEAP=1`. A temporary
Go build overlay selected the theme, suppressed startup integration
and omitted file search, clipboard and browser bookmarks. It added
identical frame, allocation and renderer counters to both builds.

Show Wox for 10 seconds. Cycle through `lkjadsf`, `woxzzqv`, `calczzz`
and `abcxyzz`, committing one character every 100 ms through the
automation driver. Sample memory after each 100 ms interval. Wait
another 210 ms, check visibility and exact query, select all, delete
and wait 310 ms. Discard four warmup cycles. Measure CPU and allocation
deltas from the first timed key sample through the last clear. CPU is
Wox process time divided by elapsed time, with one logical core at 100%.
Memory columns are MiB. PWS is the Windows private working set, the
same counter used by the Doctor memory glance. Go allocated is cumulative
allocation traffic across the timed interval. Input
is the wall time of EnterText including focus and UI dispatch. It does
not measure physical key-to-display latency.

| Cycles | Build | Wox CPU | PWS median / peak | Median commit | Go allocated | Input P95 / max (ms) | Requests >50 ms |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 20 | Baseline | 481.5% | 162.4 / 167.4 | 236.3 | 1,879 | 59.2 / 79.1 | 13/112 |
| 20 | Optimized | 266.9% | 136.4 / 140.9 | 204.9 | 987 | 41.6 / 48.6 | 0/112 |
| 40 | Optimized | 255.9% | 136.2 / 139.9 | 204.2 | 2,333 | 20.7 / 37.0 | 0/252 |
| 40 | Baseline | 446.9% | 164.0 / 171.6 | 237.2 | 5,003 | 59.8 / 83.1 | 30/252 |
| 20 | Final rerun | 266.6% | 135.9 / 140.0 | 206.6 | 981 | 41.3 / 51.7 | 1/112 |

The final rerun followed consolidation of the cropped and full-grid
rasterization code. One request still exceeded 50 ms. Longer runs
sample different animation phases and query result heights.

In the longer pair, main-window native presentation P95 went from
11.74 to 4.21 ms and clear P95 from 50.04 to 24.91 ms. Median active
Go heap went from 40.0 to 36.9 MiB. Optimized four-cycle PWS medians
including clear samples stayed between 135.0 and 138.3 MiB from cycle
9 onward. Six seconds after the last clear, PWS was 155.4 vs 123.0 MiB.
Type one character, wait a second and hide. After 36 seconds the
samples were 80.4 vs 70.0 MiB. This isolated run does not establish
an upper bound with a full plugin set, longer sessions or different DPI.

## Routed morphs and Windows clip restoration

**Decision** — A changing outline needs new pixels, but its layout box
stays fixed. Retain the host layout for morphs and transient poses.
Update transform, opacity, path progress and independent clock deadlines
before paint. Rebuild when the set of targets or clock bindings changes.
Keep the existing size, DPI, appearance and one-second sweep boundaries.
This iteration cleared frame inputs and vector scratch after painting. Sprite and particle
trees keep their immediate builders.

On Windows, skip a clip immediately superseded by another clip, a group
boundary or the end of the frame. Direct2D otherwise creates a masked
layer initialized from the backdrop even when no ink uses it. During a
20-cycle probe, 1,751 of 2,619 main-window polygon clips met that test.
The [WARP pixel test](../ui/runtime/internal/window/transform_windows_test.go)
forces every clip to install in a reference pass and compares opacity and
fade groups at 100%, 125%, 150%, 250% and back to 100%.

**Setup** — Repeat the [typing workload](#repeated-typing-and-clearing)
on WIN-155H-01 with `db5844437` as baseline. This already includes the
earlier changes on this page. Use the same optimized automation build,
theme, scale, isolated directories, sampling points and channel counters.
The exploratory builds also counted clip types. Use fresh Wox processes
and keep each alive through warm-up, input and hide. Exclude compilation
and profilers from the timed windows. Attribute CPU to Wox using process
times. No child was present at the pre-input or pre-hide checks. The
earlier blocking-call limitation still applies to Go CPU profiles.
No new CPU profile or ETW stack sample was used for these comparisons.

**Twenty-cycle pilots** — Exclude four warm-up cycles, leaving 112 input
requests over about 20 seconds. Private working set and cumulative Go
allocation traffic use MiB. The exterior column measures mean time in
the top window's frame callback before native encoding.

| Build | PID | Wox CPU | PWS median / peak | Go allocated | GC cycles | Exterior µs/frame | Input P95 (ms) |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Baseline | 13460 | 252.2% | 138.2 / 143.1 | 1,035 | 87 | 787 | 22.1 |
| Skip unused clips | 16068 | 236.4% | 131.0 / 134.0 | 1,036 | 85 | 715 | 11.2 |
| Also retain layouts | 2840 | 242.5% | 131.1 / 135.0 | 629 | 53 | 280 | 25.1 |
| Also change 1:1 sampling | 2072 | 234.2% | 132.9 / 135.5 | 618 | 51 | 454 | 39.5 |

The retained layout cut allocation traffic by 39% with similar main and
exterior frame counts. Response times varied. A separate nearest-neighbor
experiment on pixel-aligned WARP images gave inconsistent results and
one 61 ms input request. Leave the image filters unchanged in this round.

**Forty-cycle comparison** — Run the final build first, then the baseline
with identical counters. The table covers cycles 5–40. CPU shows aggregate,
median and maximum cycle values as percentages of one logical core.
The first interval begins at the first timed key sample. Subsequent intervals
connect consecutive clear samples. Input times cover 252 requests per arm.

| Build | PID | Seconds | CPU | PWS median / peak (MiB) | Go allocated (MiB) | GC cycles | Input P95 / max (ms) |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Optimized | 18196 | 45.06 | 209 / 216 / 254 | 131.7 / 136.2 | 1,031 | 88 | 5.3 / 15.6 |
| Baseline | 1256 | 45.28 | 259 / 258 / 371 | 139.7 / 146.5 | 2,124 | 177 | 39.8 / 56.5 |

The baseline submitted 3,523 main-window frames versus 2,429 optimized.
Its frame rate changed near cycle 17 for an undetermined reason. The
full difference in CPU or latency cannot be attributed to this patch.
As a sensitivity check, cycles 5–16 had 783 vs 804 main frames and
698 vs 688 exterior frames. Over those 84 requests per build, baseline
to optimized, allocation traffic fell from 618.5 to 346.9 MiB, GC cycles
from 52 to 30 and mean exterior callback time from 971 to 404 µs.
CPU was 216% vs 199%, median PWS 135.2 vs 129.7 MiB and input P95
11.9 vs 6.2 ms. The separate 20-cycle pair had 2,034 vs 2,014 main
frames and a higher optimized input P95. Allocation and exterior work
are the most repeatable improvements.

Median active private commit was 209.0 vs 205.4 MiB, Go retained
memory 63.5 vs 62.9 MiB and heap allocation 36.1 vs 37.2 MiB. At
45 seconds hidden, PWS was **higher** in the optimized run, 70.0
vs 72.7 MiB, with Go retained at 47.7 vs 50.7 MiB. Both processes
used 0.31% CPU in the final five seconds (median 0%, maximum 1.56%
over one-second intervals). No hidden saving is established. The
launcher closes the old painter on hide. The existing warm artwork
transfer excludes layouts and clocks.

**Controlled check** — Hold a meter's outline while moving its parent.
From `wox.core` run the two paths in the same binary.

```powershell
go test -tags 'sqlite_fts5,wox_automation' ./ui/woxview -run '^$' -bench '^BenchmarkDecorationRoutedMorph$' -benchmem -benchtime=400ms -count=3
```

Immediate layout took 7.15–7.89 µs, 6,901 bytes and 34 allocations
per iteration. Retained layout took 1.93–2.17 µs, 701 bytes and four
allocations. This measures host recording only. The [replay test](../ui/woxview/path_timeline_test.go)
also varies cubic progress, opacity, clock targets and the caller's
pose map and compares rendered pixels and both deadlines.

**Next check** — Correlate the main window's extra paints with
invalidation sources during identical searches before attributing a
change in input tail latency to the renderer. Repeat hidden measurements
over multiple hide/show cycles to check the retained heap variation.

## Reusing morph coverage and animation factors

**Change** — Keep one coverage rasterizer per decoration painter, shared
by sequential layers and routed clocks. Each changed pose still owns an
immutable image. Drop scratch on close or at a paint-driven sweep after
a full unused sweep interval. With no further paints, the painter can
hold that capacity until close. Keep the one-second layout sweep.
Use stack storage for scale and opacity during retained sampling. The
first version added an allocation to immediate translation-only poses,
so allocate owned storage only when factors need it. Skip polygon
intersection for disjoint bounds or containment by a rectangle, and
pass the existing vertex slice to the synchronous Windows clip sink.

**Setup** — Compare `851d75dac` and the four changes on WIN-155H-01
(Windows 11 build 26300, Core Ultra 7 155H, 32 GiB, Go 1.27.3
windows/amd64, CGO, optimized `sqlite_fts5,wox_automation` builds).
Power state was not recorded. Use the [typing replay](#live-replay)
with the same theme version, WARP, 750 logical units and 250% scale.
Start a fresh offline process per arm with isolated data and no third-party
plugins. Supply identical automation counters with a temporary Go overlay.
Also omit smoke automation plugin registration. Wait 25 seconds hidden
for initial application indexing before the 10-second visible warm-up.
A discarded pilot overlapped icon extraction and incorrectly required
visible result rows after clearing. Check primary window visibility and
the exact query separately, then verify the empty query after clearing.
Measure cycles 5–40, with 252 EnterText calls and 288 memory samples per
process. Count main and header frame callbacks separately. Compare within
these pairs since frame callbacks and the earlier submission counters
have different endpoints.

**Controlled checks** — Build the same benchmarks in both arms with
`go test -c` and the tags above. Run each from its package directory,
with `-test.run=^$`, `-test.benchmem` and a fixed iteration count.
Use fresh test processes and alternate the launch order for five pairs.
Medians below include recording and exclude native presentation.

| Benchmark | Iterations per run | µs/op | Bytes/op | Allocations/op |
| --- | ---: | ---: | ---: | ---: |
| [DecorationChangingMorph](../ui/woxview/path_timeline_test.go) | 2,000 | 277.52 → 280.42 | 328,672 → 164,819 | 11 → 9 |
| [ContainedRoundedClip](../ui/runtime/internal/window/transform_test.go) | 350,000 | 1.641 → 0.712 | 1,056 → 160 | 7 → 1 |
| [MoonwakeHarbor](../ui/launcher/theme_moonwake_test.go) | 5,500 | 55.67 → 65.85 | 98,706 → 98,586 | 45 → 15 |
| DecorationRoutedMorph/retained | 40,000 | 1.820 → 1.832 | 708 → 704 | 4 → 3 |
| DecorationRoutedMorph/immediate | 40,000 | 7.257 → 7.184 | 6,904 → 6,919 | 34 → 34 |

The 100 × 100 meter changes progress every frame. Its 200 × 200 raster
still needs a fresh RGBA destination. The rounded row took 1.529–1.771
vs 0.700–0.771 µs. Moonwake saved 30 small objects but only 120 bytes,
with overlapping time ranges of 48.42–71.34 vs 46.82–70.89 µs. The
translation-only ArtworkCurve cases remained allocation-free. The
[factor test](../ui/woxview/relative_transform_test.go) covers simultaneous
scale and opacity changes from both timelines. The Windows clip pointer
change was covered by pixel tests and the combined replay only.

**Timing sensitivity** — Repeat six alternating pairs on logical CPU 2
with GOMAXPROCS=1. Use 13,000 iterations for Moonwake, 550,000 for each
curve and the same counts for the meter and clip. Median clip time went
from 2.162 to 1.061 µs, Moonwake from 87.26 to 76.79 µs and the meter
from 414.47 to 481.30 µs. Linear interpolation alone went from 243 to
309 ns. Repeat the latter two on logical CPU 6 with the same concurrency,
six pairs, 2,500 meter iterations and 2.1 million linear samples. Meter
medians were 408.65 vs 368.32 µs and linear 242 vs 265 ns. Process CPU
per iteration including startup moved in the same directions on CPU 6.
The linear-only path costs more even though neither build allocates there.
Keep the shared interpolation for the retained allocation savings. Only
the clip consistently took less time across configurations.

**Live results** — Each pair reverses the launch order of the other.
One additional baseline failed the exact query check during warm-up
and was replaced in full. Each row uses one Wox process. CPU is a
percentage of one logical core. PWS and cumulative Go allocation are
in MiB. Input measures the automation request through UI dispatch.

| Pair and build | PID | Seconds | Main / header | CPU | Go allocated | GC cycles | PWS median / peak | Input P50 / P95 / max (ms) |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 baseline | 10288 | 47.43 | 4,451 / 2,063 | 250.0% | 1,537.6 | 125 | 134.0 / 136.9 | 1.48 / 39.37 / 51.08 |
| 1 optimized | 27016 | 45.74 | 4,701 / 2,134 | 242.9% | 1,346.9 | 111 | 139.6 / 145.7 | 1.06 / 19.06 / 42.92 |
| 2 optimized | 29260 | 45.58 | 4,711 / 2,143 | 235.6% | 1,343.5 | 107 | 134.3 / 137.7 | 1.07 / 12.49 / 48.89 |
| 2 baseline | 17132 | 47.56 | 4,393 / 2,053 | 242.1% | 1,426.8 | 114 | 144.8 / 152.5 | 2.12 / 39.66 / 70.34 |

Allocation per replay fell 12.4% and 5.8%. The shorter requests also
shortened the timed windows. Allocation rates went from 32.42 to 29.44
and 30.00 to 29.48 MiB/s. Wox CPU fell 7.1 and 6.5 percentage points
of one core. Main callbacks increased 5.6% and 7.2%. Both runs had lower
input P95, but timings include message scheduling and do not measure
key-to-display latency. The different frame counts still warrant tracing
invalidation sources before attributing that change to one optimization.

**Memory** — Median active PWS rose 5.6 MiB in pair 1 and fell 10.4 MiB
in pair 2. Across successive 12-cycle blocks the optimized medians were
139.2, 139.1, 140.5 MiB and 133.1, 134.6, 135.1 MiB. Median Go retained
memory changed from 64.3 to 64.0 MiB and 65.3 to 67.1 MiB. At 45 seconds
hidden, PWS changed from 69.0 to 70.6 MiB and 75.2 to 70.2 MiB. Go retained
changed from 46.2 to 46.9 MiB and 50.5 to 49.2 MiB. The second baseline
used 4.06% CPU during the last five seconds. The other runs measured 0%.
There is no consistent resident memory saving or hidden CPU result.

## Synchronized morph layers and motion paths

**Scope** — Compare `4605871f7` with automatic morph batching and the
new timeline path channel on WIN-155H-01. Keep the published Koi and
Inkstone 1.13.0 JSON unchanged for live measurements. The new motion
path is opt-in and uses host playback. Neither arm moves the whole
branching scene into DirectComposition.

**Drawing cost** — Run `go test -tags=sqlite_fts5,wox_automation ./ui/woxview -run '^$' -bench '^BenchmarkMorphStack$' -benchmem -benchtime=1000x -count=3`.
Both cases retain the same six animated 60 × 40 fills. Giving each
child a key forces independent sampling and raster output. Unkeyed
siblings can share a progress sample and a single premultiplied image.
Median time changed from 525 to 407 µs, allocation from 250,234 to
41,872 bytes/op, and allocations from 42 to 7 per frame. These numbers
exclude the native renderer. The six synthetic layers occupy identical
bounds, which favors batching.

As a separate local check, take the six public jump layers with 18
outlines each. Resolve the colors and replay 1,000 frames at 16 ms
steps, once per order with and without individual keys. Image draws
fell from 6 to 1, image budget from 147,580 to 55,936 bytes, and Go
allocations from about 161,090 to 58,208 bytes/frame. Elapsed time
was inconclusive at 303 and 296 µs separate versus 296 and 364 µs
combined. The detail layers still rasterize within individual control
hulls. A combined raster can filter overlapping edges differently.
Avoid merging independently positioned or keyed children, sparse groups
that would increase backing size, and animations beyond shared progress.

**Authoring check** — In temporary copies, fit the 205-position home
route to 17 closed waypoints with 18 timed progress keys and bank
correction. Sample the 220-key butterfly flight in Sunlit Ginger Cat
at 56 open waypoints. Render both originals and both trials using the
launcher preview at 560 and 800 logical units, search at 750, scale
1.25, seed 42, reduced motion and a 22.4 s seek. No image-budget warning
occurred. The sparse paths changed intermediate positions. The trials
verify the new API and leave the original choreography intact on disk.

**Live replay** — Use the [typing replay](#live-replay) with fresh
isolated offline data, Go 1.27.3, CGO, WARP, 750 logical units and
optimized `sqlite_fts5,wox_automation` builds. Use a temporary overlay
to apply the same theme, omit startup hotkeys, protocol registration,
tray, bookmarks, clipboard, file search and smoke plugin registration,
and report cumulative allocation/GC counters. No debugger or profiler.
Wait 25 seconds hidden and 10 visible. Discard four warm-up cycles
then time 20 cycles per process in the first two pairs with 140
EnterText calls and 160 memory samples. Pair 3 extends each run to
36 cycles with 252 calls and 288 samples. Check exact query, primary
window visibility and successful clear. CPU is process time relative to one logical core.
Frames are the automation frame counter. PWS is private working set in
MiB. Input P95 covers automation dispatch. Sample hidden PWS at 20 s.

| Pair and build | PID | Seconds | Frames | CPU | Go allocated (MiB) | GC | PWS median / peak | Input P50 / P95 / max (ms) | Hidden PWS |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 baseline | 28444 | 26.34 | 2,451 | 233.00% | 733.04 | 58 | 131.81 / 136.80 | 1.66 / 39.62 / 48.94 | 115.01 |
| 1 combined | 2956 | 26.35 | 2,475 | 218.38% | 680.09 | 57 | 141.10 / 144.89 | 1.66 / 41.97 / 56.29 | 128.61 |
| 2 combined | 12436 | 25.42 | 2,612 | 211.98% | 701.57 | 58 | 132.22 / 135.89 | 1.07 / 13.43 / 33.08 | 112.60 |
| 2 baseline | 22872 | 25.33 | 2,621 | 231.62% | 757.68 | 60 | 137.87 / 141.59 | 1.10 / 8.56 / 32.50 | 117.09 |
| 3 baseline | 19272 | 45.66 | 4,725 | 228.19% | 1,375.69 | 110 | 132.28 / 135.74 | 1.06 / 14.73 / 33.87 | 115.59 |
| 3 combined | 20796 | 45.19 | 2,478 | 176.79% | 939.85 | 75 | 134.71 / 144.46 | 0.56 / 1.67 / 5.33 | 124.09 |

**Decision** — Keep the bounded shared output for fewer draws and lower
allocation traffic. In the two pairs with frame counts within 1%, CPU
fell 6.3% and 8.5% relative and allocation fell 7.2% and 7.4%. Active
and hidden PWS moved in opposite directions between pairs. Input P95
rose 2.35 and 4.87 ms. In the longer run the combined build counted
48% fewer frames at similar elapsed time. The cause is unknown. Its much
lower input times and CPU cannot be attributed to batching. No consistent
resident memory or latency improvement was established. Hidden CPU in
the last five seconds was 0.62/0.31%, 0.31/0.00% and 0.31/2.81%
(baseline/combined). Trace UI queue waits alongside frame invalidation
and presentation rate before making claims about typing smoothness.

## Bending one spine across multiple fills

Generate two temporary 76 × 46 WoxView drawings from the same six jump
layers. Keep the 18 poses and their original timing. Compare synchronized
`morph-path` nodes with a single `path-deform` node using 18 equally spaced
spine knots per pose and six flat outlines. Clamp the longitudinal handles
to [0, 1] and keep the fins in the initial pose. Both versions use the same
fixed test colors. The compact JSON drops from 155,520 bytes to 18,504.
The new version does not reproduce independent fin movement. Leave the
original theme unchanged.

On WIN-155H-01, warm each retained painter at five positions. With a
2× display list, advance 17 ms per frame for 2,000 frames per sample.
Alternate the two painters in three pairs. Time host painting through
display-list construction including CPU rasterization. Exclude decoding,
GPU upload, window resizing and presentation.

| Implementation | Mean µs per frame in three samples | Go bytes per frame | Draws |
| --- | --- | --- | ---: |
| Synchronized outlines | 216.6 / 224.0 / 224.0 | 58,208–58,210 | 1 |
| Shared spine | 182.6 / 175.4 / 178.6 | 58,273 | 1 |

After sharing the coefficient builder with the existing morph implementation,
a second run measured 250.2 / 258.5 / 242.9 and 197.0 / 212.0 / 180.4 µs.
The five software-rendered comparisons were unchanged by that refactor.
Keep the bounded deformation path for simpler assets and less CPU work in
this example. The main allocation is still the immutable output image.
Do not assume the same speedup for sparse outlines or other sizes.

## Windows typing and shared animation deadlines

On WIN-155H-01, use the isolated [live replay](#live-replay) with the existing
Koi theme, WARP, 750 logical units and 250% scaling. Both optimized builds
include the new shape parser and identical temporary Go overlays logging
timestamps and invalidation callers in memory. Only the Windows main-window
scheduler changes between builds. No input handlers change in production.
Power state was not recorded.

Alternate the automation text API and a posted ASCII `WM_CHAR` to the verified
launcher HWND, with each pair typing the same seven characters. The automation
API can dispatch to the UI thread multiple times to resolve focus. Post directly
for the native measurement and wait for the commit handler to return. Discard
four warm-up cycles, then check 24 queries and clears per run, waiting 100 ms
after each character, 210 ms before clear and 310 ms after. This gives 84
characters per input path per run. The first two rows and last two rows are
in launch order.

| Pair and clocks | PID | Seconds | Main frames | CPU, one core | Allocated MiB | GC | PWS median / peak MiB | Hidden PWS MiB |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 separate | 8184 | 30.33 | 3,123 | 229.48% | 830.42 | 54 | 141.97 / 145.29 | 123.95 |
| 1 shared | 964 | 30.15 | 2,292 | 191.76% | 732.73 | 49 | 144.47 / 149.95 | 127.32 |
| 2 shared | 33948 | 30.16 | 2,267 | 192.49% | 722.49 | 49 | 143.40 / 146.93 | 122.47 |
| 2 separate | 29656 | 30.29 | 2,833 | 219.48% | 807.55 | 53 | 148.75 / 155.66 | 134.79 |

Queue time ends at entry to the text handler. Frame time runs from posting
the character or entering the automation method to the first main-window
`EndFrame` return after the edit. This includes rendering and presentation
submission. It excludes physical keyboard events, IME composition and display
scanout. Individual short intervals are quantized around 0.5 ms.

| Pair and clocks | Native queue P95 | Native edit P95 | Native frame P50 / P95 / max | Automation queue P95 | Automation frame P95 | Main frame gap P95 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 separate | 2.43 | 0.53 | 3.28 / 9.60 / 15.96 | 10.74 | 21.71 | 17.89 |
| 1 shared | 1.60 | 0.55 | 3.18 / 5.90 / 8.27 | 1.80 | 6.03 | 17.61 |
| 2 shared | 1.08 | 0.54 | 3.33 / 5.48 / 14.48 | 2.72 | 6.99 | 17.65 |
| 2 separate | 2.67 | 0.54 | 3.46 / 11.64 / 24.13 | 7.37 | 14.06 | 17.93 |

All times above are milliseconds. In pair 1, 1,691 bounded widget redraws
and 1,120 theme redraws became 1,789 shared redraws. In pair 2, 1,351 and
1,137 became 1,782. Sharing a deadline cut main frames by 20–27%, CPU by
12–16% relative and Go allocation by 10–12%. Both input paths had shorter
tail waits. Sampled PWS moved in opposite directions. The second baseline
also had nine gaps over 50 ms with no partial invalidation, so activity
varied even with the same input. Compare the two launch orders separately.
Keep independent elapsed times, the union of logical damage, full-window
vsync and the timer fallback when the theme cannot accept a request.

### Rapid character bursts during expansion

In pair 2 with a shared clock, four gaps exceeded 33 ms. Each had about
29 ms between presenting a larger frame and resizing the HWND. Time the
synchronous `DwmFlush` inside `prepareWindowForResize` in a separate
overlay. Keep the same shared clock and 24 cycles but send characters
24 ms after the preceding handler returns. Omit memory polling between
characters. Do not compare these numbers to the 100 ms workload.

PID 13856 made 30 main-window flush calls. The median was 11.99 ms, P95
25.35 ms and max 28.26 ms. Of 84 native characters, 12 waited across
a flush. Their median wait to start editing was 14.80 ms. The longest
queue wait was 23.66 ms, of which 21.39 ms overlapped a flush. Eight of
nine waits over 10 ms overlapped one. Native edit P95 was 0.63 ms.

A temporary control (PID 27844) skipped just this call. Native queue
P95 fell from 15.73 to 5.16 ms and native frame P95 from 21.25 to
14.80 ms. Automation frame P95 rose from 26.38 to 27.93 ms. Both runs
had 30 prepared expansions. This single pair and the overlap trace
identify one source of input delay. Neither run tests whether newly
exposed pixels briefly show the backdrop. This motivated the subsequent
[asynchronous expansion test](#asynchronous-window-expansion).

## Asynchronous window expansion

The launcher still presents a full target-size frame behind the original
HWND clip. An opt-in worker waits for DWM while the UI thread can accept
input. Only a matching completion can grow the window. A second target
can replace the first and require another wait. The change applies to
stationary downward expansion at the same scale and width.

**Decision.** Keep the asynchronous wait and coalesce paints until
completion or cancellation. The UI can dispatch the next message while
the old window still clips the prepared surface. Redrawing the old client
could clear the new rows. Redrawing the full target during the wait
increased expansion latency in the pilots below.

**Same-process crossover.** In the real launcher (PID 1584), use the
automation text API and the replay setup below. Run the same four queries
in synchronous, asynchronous, asynchronous and synchronous blocks. Repeat
this order four times without restarting. Verify 64 complete cycles and
448 edits. Post a timing callback to the UI thread immediately after each
prepared frame. All 39 synchronous and 40 asynchronous preparations had
a matching resize. The callback measures availability of the dispatcher.
The window still waits for composition before showing the enlarged area.

| P95, ms | Synchronous | Asynchronous | Reduction |
| --- | ---: | ---: | ---: |
| Prepared frame to UI callback | 35.95 | 0.57 | 98.4% |
| Prepared frame to native size notification | 31.92 | 26.81 | 16.0% |
| Automation entry to text handler | 47.03 | 31.28 | 33.5% |
| Automation entry to frame submission | 60.97 | 37.70 | 38.2% |

Submission P95 by 16-query group was 94.09 → 40.58, 51.70 → 34.65,
46.34 → 36.70 and 43.37 → 39.06 ms. The first group had an unusually
slow baseline. Excluding it gives 45.68 → 37.70 ms (17.5%) across the
remaining 168 edits per mode. Treat the magnitude as workload dependent.
During the combined 51.68 s, CPU averaged 224.01% of one core and private
working set had a median of 131.77 MiB and peak of 136.41 MiB. The
combined process counters cannot separate the two modes.

**Replay.** Use WIN-155H-01 at 250%, Go 1.27.3 windows/amd64 and the
optimized `sqlite_fts5,wox_automation` Windows GUI build. Use the same
offline setup as the live replay, Koi 1.13.0, WARP, a 750-unit launcher
and seeded animation choices. The temporary timing overlay records posting an ASCII
`WM_CHAR` to the verified launcher HWND, handler entry and the first main
frame submission after the edit. Wait 16 seconds hidden and four visible,
prime the query, then discard four typing cycles. Repeat `lkjadsf`,
`woxzzqv`, `calczzz` and `abcxyzz` six times each. Wait 24 ms after each
handler returns, 210 ms before clearing and 310 ms after. Check the full
query and empty editor every cycle. Each complete 24-cycle run provides 168 edits.
Hardware events, IME, scanout and the time to finish a search are outside
these timings. Power state was not recorded.

**Native input pilots.** Reject runs with incomplete text, including
pilots during another launcher replay. With full-size paints during the
wait, one pair (26172 synchronous, 32072 asynchronous, run in reverse
order) changed queue P95 from 12.73 to 8.40 ms and submission P95 from
22.41 to 21.99 ms. That pair overlapped another workload. The next pair
(20484 then 21820) changed queue P95 from 11.81 to 12.60 ms, submission
P95 from 22.53 to 25.75 ms and maximum submission from 56.28 to 32.25 ms.
The first launch overlapped the end of a test run. The direction of P95
was inconsistent. In both pairs the P95 from prepared frame to matching
`WM_SIZE` rose (33.95 to 40.08 and 27.24 to 38.00 ms, including warm-up).
This led to testing coalesced paints in the next comparison.

**Launch order comparison.** To avoid relying on focus during long
native replays, drive the same edits with the Wox automation text API.
Start the clock at API entry. Queue time includes resolving the active
editor and dispatching to the UI thread. Submission ends at the first
main-window render return after the edit. Expansion measures prepared
frame to matching `WM_SIZE`, including warm-up. All times are in ms.
The first comparison used separate builds of the same source with the
same instrumentation. The second toggled just the branch in one binary.

| Order and mode | PID | Queue P95 | Submit P50 / P95 / max | Expansions | Expand P50 / P95 | Seconds | CPU, one core | PWS median / peak MiB | Go retained MiB |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 coalesced | 29120 | 18.85 | 5.30 / 23.93 / 39.07 | 36 | 12.22 / 26.17 | 17.81 | 214.22% | 129.15 / 135.84 | 63.43 |
| 1 synchronous | 28788 | 31.78 | 7.75 / 39.44 / 78.81 | 37 | 12.19 / 27.44 | 19.14 | 203.39% | 136.78 / 139.10 | 64.46 |
| 1 paint during wait | 31468 | 22.73 | 5.29 / 30.91 / 42.67 | 36 | 14.34 / 34.87 | 18.14 | 228.75% | 138.56 / 142.91 | 64.10 |
| 2 synchronous | 32808 | 24.01 | 7.61 / 29.58 / 38.12 | 36 | 13.69 / 28.74 | 18.34 | 241.97% | 131.11 / 135.94 | 64.78 |
| 2 coalesced | 19952 | 38.45 | 11.52 / 46.96 / 89.48 | 37 | 16.99 / 28.77 | 19.33 | 201.32% | 128.02 / 132.57 | 65.51 |

The order reversal changed the direction of the typing result. CPU rate
also moved in both directions. Do not infer a stable input or CPU gain
from these launches. Private working set was 7.63 and 3.09 MiB lower
at the median. Retained Go memory differed by at most 1.03 MiB. Short
hidden checks (two seconds after a three-second delay) had zero frames
in every run. These checks do not characterize settled idle memory.

**Isolated native check.** Alternate synchronous, asynchronous,
asynchronous and synchronous growth twice on a solid 750-unit window
from 74 to 350 logical units. Discard four warm-ups and time 36 resizes
per block. Post a UI callback from the target frame builder. Callback
P95 fell from 22.08–25.00 to 0.88–1.36 ms. The window still waits for
composition. Median request to `WM_SIZE` was 21.87–23.22 ms synchronously
and 21.34–23.04 ms asynchronously. One async block overlapped compilation
and reached 65.90 ms at P95, including 31.64 ms before the call returned.
The other async blocks measured 29.13–30.71 ms at P95.

**Visibility check.** In a separate native experiment, put a solid blue
window over a red window and alternate heights of 88 and 240 logical units.
Invalidate again during growth. Wait for the capture surface to return the
red background before starting. A first attempt received two empty buffers
at capture startup. Sample a 20 × 205 physical pixel strip inside the newly
exposed area seven times on expansion and five on shrink, with 12 ms between
samples. Across two runs of 24 cycles, all 96 transitions were observed.
All 576 samples matched either the background or foreground over at least
98% of the strip. No white frame or unexpected intermediate color was seen.
Sampling one strip cannot rule out a transient between captures or elsewhere
on the display.

## Full Koi theme migration with independent fins

On WIN-155H-01, compare Koi & Inkstone 1.13.0 and 1.14.0 in the same
Windows WARP launcher built on `3d4d07377` with local path deformation
and shared redraw scheduling. The test uses the Windows runtime as it
stood at the start of the comparison. The temporary overlay excludes concurrent changes to the Windows
resize implementation. The source theme lives separately from the core. All six
sequences share flat geometry by canvas height. They keep the original
left and right pectoral outlines and their rays in a synchronized pair of
morphs behind the spine. The result list still mirrors the same three
routes. Home and exterior still use the same jump clock.

| UTF-8 representation | Before, bytes | After, bytes |
| --- | ---: | ---: |
| Windows working copy with CRLF | 1,987,610 | 910,126 |
| LF working copy | 1,971,080 | 900,440 |
| Deflated .wox-theme from the CRLF copy | 306,085 | 120,460 |
| Compact JSON with identical separators | 1,254,496 | 561,937 |

Expand all references and compare every non-fish node, route, event and
timeline, excluding version metadata. Compare both pectoral layers at all
18 keys of each of the ten expanded placements. Their commands and times
match. A fixed-seed Wox preview changed pixels in the fish region and
matched exactly on opening and with reduced motion. Small differences in
the tail and markings are expected from fitting a continuous spine.
The separate fin pair raises drawing count from one to two and needs a
second immutable image. Do not extrapolate the earlier single-raster
prototype to this workload.

### Live launcher comparison

Use optimized `sqlite_fts5,wox_automation` builds, Go 1.27.3, a 750-unit
window and 250% scaling. Power state was not recorded. Start each PID
with empty offline data, verify the loaded version, seed motion choices
and use the same exclusions as the earlier replay. The timing overlay
records automation entry, entry to the text handler and return from the
first main-window render after it. This measures application dispatch
and frame submission. It excludes hardware events, IME and scanout.
Direct WM_CHAR pilots lost characters during long runs. Discard those
runs and use the Wox automation text path for both themes.

Wait 16 seconds hidden and four visible, prime input and discard four
cycles. Repeat four synthetic seven-character queries four times, waiting
100 ms after each character, another 210 ms before Ctrl+A and Backspace
and 310 ms after. Verify the query, visibility and clearing on each
cycle. Sample private working set after each character and clear. After
one second, measure the empty launcher for eight seconds. Hold a fixed
query, wait 1.8 seconds and sample the result view for ten seconds. Hide
for 15 seconds, then sample five seconds. Use quarter-second samples
outside typing. CPU percent is relative to one logical core. PWS and
cumulative Go allocation are in MiB. Frame counts cover the main window.

| Order | PID | Seconds | Frames | CPU | Allocated | GC | PWS median / peak | PWS in blocks of eight | Dispatch P95 ms | Frame P50 / P95 / max ms |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 old | 27432 | 20.29 | 1510 | 206.31% | 492.43 | 40 | 129.02 / 131.59 | 128.67 / 129.23 | 8.55 | 4.81 / 17.32 / 56.44 |
| 1 new | 17064 | 20.30 | 1495 | 204.57% | 495.26 | 55 | 123.25 / 128.37 | 122.87 / 123.43 | 4.27 | 5.35 / 10.91 / 23.02 |
| 2 new | 15344 | 20.18 | 1508 | 182.92% | 497.42 | 54 | 116.64 / 120.30 | 116.15 / 117.14 | 3.39 | 3.75 / 9.88 / 21.05 |
| 2 old | 13884 | 20.23 | 1487 | 214.06% | 485.55 | 40 | 129.72 / 134.34 | 128.42 / 130.99 | 4.34 | 4.84 / 12.05 / 23.57 |

| Order | Empty frames / CPU / PWS | Empty allocated | Result frames / CPU / PWS | Result allocated | Hidden CPU / PWS | Hidden retained Go |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 old | 481 / 81.68% / 122.51 | 43.23 | 601 / 57.19% / 122.35 | 110.98 | 2.18% / 107.53 | 49.52 |
| 1 new | 464 / 87.53% / 111.05 | 51.83 | 587 / 58.15% / 110.62 | 121.77 | 0.00% / 96.60 | 41.06 |
| 2 new | 482 / 62.83% / 112.11 | 53.41 | 616 / 60.38% / 109.52 | 127.42 | 0.62% / 97.69 | 41.33 |
| 2 old | 482 / 74.93% / 123.75 | 42.94 | 601 / 60.85% / 125.89 | 112.09 | 0.62% / 107.42 | 48.89 |

All four runs submitted zero hidden frames. Typing PWS fell by 5.77
and 13.08 MiB at the median and 3.22 and 14.04 MiB at the peak. Hidden
PWS fell by 10.93 and 9.73 MiB, with retained Go memory down 8.46
and 7.56 MiB. Two eight-query blocks per run are too short to establish
a long-term retention trend. The smaller document coincided with lower
resident memory and fewer bytes retained by Go. This comparison cannot
assign that change to a single allocator or cache.

The P95 from automation entry to frame submission fell in both pairs.
Median latency rose in the first. Relative typing CPU fell 0.8% and
14.5%, empty-launcher CPU moved in opposite directions and settled
result CPU barely changed. GC rose from 40 to 55 and 54 collections in
the typing window. The new theme allocated more in all three visible
states. Keep the two animated pectoral layers to preserve articulation.
A future renderer change could combine sibling morph and deformation
layers that share a clock, provided their order and bounds permit it.

### Isolated drawing cost

Use the original and migrated local poses on a 2× grid, with palette
variables resolved, before applying the surrounding route transform.
For each pair, paint 1,200 frames at 17 ms increments modulo 3,200 ms
through a warmed retained decoration painter. Repeat three times,
original first. Report the median of three per-run means. This includes
CPU rasterization and display-list recording. It excludes GPU upload,
the rest of the launcher and presentation.

| Sequence | Before µs | After µs | Before bytes/frame | After bytes/frame |
| --- | ---: | ---: | ---: | ---: |
| Jump | 277 | 235 | 58,160 | 72,260 |
| Arch | 243 | 180 | 49,975 | 72,260 |
| Turn | 291 | 194 | 58,160 | 75,074 |

Time varied across repetitions. During an earlier overlapping run,
the third jump sample was slower after migration. The extra image
and allocation cost were consistent across runs.

## Mixed morph and deformation batches

On WIN-155H-01, replay the [live launcher comparison](#live-launcher-comparison)
using the same Koi & Inkstone 1.14.0 file in all four Wox processes.
Use the same local snapshot of the Windows resize code in both builds.
The separate build already groups the two fin outlines and draws the
spine in a second image. The mixed build lets all three draw into
one image, preserving drawing order, geometry, palette and timing.
Both builds use WARP at 250% scaling, a 750-unit window and the same
temporary measurement hooks. Use a fresh offline profile per launch,
seeded motion choices, four warm-up cycles and 16 measured cycles.
Verify the loaded version, every query, clear and all 112 timed edits.
Run separate then mixed, then reverse their order.

CPU is process CPU relative to one logical core. Memory figures use
MiB. PWS is the sampled private working set. Go allocated is the
increase in `TotalAlloc`, GC is the increase in `NumGC` and retained is
`Sys - HeapReleased` at the end of the interval. Count a new image on
a successful animated path raster cache miss across the whole scene.
Image bytes count the RGBA backing written over the interval and can
include images that have already been freed. They do not measure
resident memory or GPU allocation. Submit timings start at the Wox
automation text entry point and end at the first main-window render
return after the edit. They exclude keyboard, IME and display latency.

| Order | PID | State | Seconds | Frames | CPU | Go allocated | GC | PWS median / peak | Go retained at end | New images | Image MiB |
| --- | ---: | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 separate | 25644 | Typing | 20.39 | 1542 | 217.54% | 507.66 | 56 | 119.62 / 123.23 | 53.88 | 2358 | 40.77 |
| 1 separate | 25644 | Empty | 8.03 | 494 | 75.07% | 54.75 | 6 | 114.97 / 119.68 | 52.81 | 835 | 25.74 |
| 1 separate | 25644 | Result | 10.05 | 619 | 51.95% | 128.13 | 12 | 113.52 / 113.68 | 52.50 | 1248 | 40.67 |
| 1 separate | 25644 | Hidden | 5.10 | 0 | 0.00% | 0.20 | 0 | 98.34 / 98.34 | 40.58 | 0 | 0.00 |
| 1 mixed | 34268 | Typing | 20.12 | 1139 | 171.42% | 437.13 | 47 | 119.84 / 123.01 | 53.40 | 1898 | 35.28 |
| 1 mixed | 34268 | Empty | 8.03 | 498 | 62.43% | 52.87 | 5 | 119.21 / 122.74 | 54.31 | 473 | 21.93 |
| 1 mixed | 34268 | Result | 10.05 | 612 | 48.53% | 115.02 | 12 | 111.16 / 114.25 | 52.32 | 643 | 32.97 |
| 1 mixed | 34268 | Hidden | 5.02 | 0 | 0.00% | 0.19 | 0 | 98.53 / 98.53 | 41.76 | 0 | 0.00 |
| 2 mixed | 1256 | Typing | 20.23 | 1133 | 180.56% | 442.23 | 47 | 118.83 / 122.30 | 53.93 | 1914 | 35.55 |
| 2 mixed | 1256 | Empty | 8.03 | 482 | 73.90% | 46.39 | 5 | 113.33 / 120.58 | 52.15 | 461 | 21.29 |
| 2 mixed | 1256 | Result | 10.04 | 602 | 44.98% | 113.43 | 11 | 112.09 / 114.04 | 52.46 | 633 | 32.02 |
| 2 mixed | 1256 | Hidden | 5.02 | 0 | 0.00% | 0.19 | 0 | 96.87 / 96.87 | 40.71 | 0 | 0.00 |
| 2 separate | 14736 | Typing | 20.20 | 1126 | 177.52% | 442.01 | 47 | 126.80 / 130.18 | 52.76 | 2253 | 39.30 |
| 2 separate | 14736 | Empty | 8.03 | 481 | 75.65% | 56.02 | 6 | 114.16 / 123.97 | 52.17 | 823 | 25.36 |
| 2 separate | 14736 | Result | 10.04 | 602 | 46.84% | 121.32 | 12 | 115.49 / 115.89 | 51.29 | 1214 | 39.55 |
| 2 separate | 14736 | Hidden | 5.02 | 0 | 2.49% | 2.58 | 0 | 103.91 / 103.91 | 44.00 | 0 | 0.00 |

| Order | Typing PWS by eight-query block | Dispatch P50 / P95 / max ms | Submit P50 / P95 / max ms | Result images/frame | Result image KiB/frame | Result Go KiB/frame |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 separate | 118.62 / 120.36 | 0.54 / 14.44 / 37.56 | 4.45 / 21.57 / 54.75 | 2.02 | 67.28 | 211.96 |
| 1 mixed | 118.70 / 120.68 | 0.53 / 2.87 / 14.22 | 3.73 / 7.01 / 20.55 | 1.05 | 55.17 | 192.45 |
| 2 mixed | 118.37 / 119.20 | 0.54 / 6.21 / 15.53 | 4.80 / 12.29 / 20.83 | 1.05 | 54.47 | 192.94 |
| 2 separate | 124.71 / 128.14 | 0.53 / 7.99 / 23.38 | 4.36 / 14.81 / 33.27 | 2.02 | 67.27 | 206.36 |

Both result replays reduced new animated images per frame by 48% and
pixel bytes by 18–19%. Go allocation per frame fell 9.2% and 6.5%.
The result view used 6.6% and 4.0% less process CPU, with zero and
one fewer collection in ten seconds. The empty launcher also generated
fewer images, but CPU savings differed across launches. Each hidden
window submitted zero frames and generated zero animated images.
PID 14736 still did some background work.

Typing is sensitive to the number of frames submitted during resizing.
The first comparison had 403 fewer frames with batching. Do not
attribute the entire 21% CPU drop or nine fewer collections to drawing.
The reverse comparison was close in frame count (1,126 and 1,133).
There, animated pixel bytes fell 9.5% but overall allocation differed
by 0.22 MiB, CPU rose 1.7% and both runs collected 47 times. Typing PWS
medians moved by +0.22 and −7.97 MiB. P95 to submission improved in
both pairs, while the second median rose. This does not establish a
fix for typing stalls or long-term memory growth.

### One minute on the result view

Use the same builds and four warm-up cycles, then hold a fixed
seven-character query for three seconds before sampling. Check the
window and text after each block of 80 quarter-second samples. Use
reverse launch orders and measure each set of three blocks without
restarting. Exclude an interrupted launch that failed the first
visibility and query check (628 frames).

| Build | PID | Block | Seconds | Frames | CPU | Go allocated MiB | GC | PWS median / peak MiB | Go retained MiB | New images | Image MiB |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 separate | 17376 | 1 | 20.08 | 1204 | 45.67% | 242.45 | 24 | 107.23 / 109.30 | 51.47 | 2388 | 78.56 |
| 1 separate | 17376 | 2 | 20.08 | 1205 | 43.49% | 237.28 | 24 | 108.78 / 110.17 | 51.47 | 2417 | 78.43 |
| 1 separate | 17376 | 3 | 20.08 | 1205 | 50.27% | 237.24 | 24 | 110.19 / 111.85 | 51.70 | 2411 | 78.72 |
| 1 mixed | 10604 | 1 | 20.08 | 1254 | 46.92% | 236.06 | 24 | 110.86 / 116.45 | 51.76 | 1275 | 66.46 |
| 1 mixed | 10604 | 2 | 20.08 | 1288 | 61.55% | 247.27 | 24 | 114.66 / 117.51 | 52.85 | 1420 | 69.81 |
| 1 mixed | 10604 | 3 | 20.08 | 1221 | 53.78% | 228.10 | 23 | 115.67 / 118.03 | 52.60 | 1263 | 65.16 |
| 2 mixed | 26148 | 1 | 20.09 | 1241 | 51.73% | 233.54 | 23 | 109.23 / 112.03 | 52.13 | 1261 | 65.72 |
| 2 mixed | 26148 | 2 | 20.08 | 1204 | 48.48% | 221.40 | 22 | 111.02 / 111.96 | 52.13 | 1225 | 64.01 |
| 2 mixed | 26148 | 3 | 20.08 | 1205 | 46.93% | 221.63 | 22 | 113.00 / 113.55 | 52.13 | 1226 | 64.06 |
| 2 separate | 8764 | 1 | 20.07 | 1203 | 47.32% | 242.32 | 24 | 107.44 / 111.04 | 51.72 | 2387 | 78.51 |
| 2 separate | 8764 | 2 | 20.08 | 1216 | 54.40% | 239.52 | 23 | 107.98 / 110.11 | 51.78 | 2442 | 79.27 |
| 2 separate | 8764 | 3 | 20.08 | 1205 | 43.97% | 237.28 | 25 | 109.12 / 110.99 | 51.28 | 2411 | 78.72 |

| Pair | Build | Frames | CPU | CPU ms/frame | PWS peak MiB | Go allocated MiB | GC | Go KiB/frame | Images/frame | Image KiB/frame |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | Separate | 3,614 | 46.48% | 7.75 | 111.85 | 716.97 | 72 | 203.15 | 2.00 | 66.79 |
| 1 | Mixed | 3,763 | 54.08% | 8.66 | 118.03 | 711.43 | 71 | 193.60 | 1.05 | 54.81 |
| 2 | Separate | 3,624 | 48.56% | 8.07 | 111.04 | 719.12 | 72 | 203.20 | 2.00 | 66.83 |
| 2 | Mixed | 3,650 | 49.05% | 8.10 | 113.55 | 676.57 | 67 | 189.81 | 1.02 | 54.37 |

Across the two minutes per build, weighting by elapsed time or submitted
frames as appropriate, process CPU rose from 47.52% to 51.57% of a core.
The mixed build submitted 2.4% more frames and used 6.0% more CPU time
per frame. The increase was concentrated in pair 1. Peak sampled PWS
rose 6.18 and 2.51 MiB. Retained Go memory at the end of each minute
rose about 0.9 MiB. The short result samples alone would have given
the wrong direction for CPU and working set.

Keep the batching for its consistent reduction in raster traffic and
allocation. Per frame, new images fell 48.2%, their bytes fell 18.3%
and Go allocation fell 5.6%. Total collections fell from 144 to 138.
These runs show no sustained CPU or residency win. Before changing
the drawing policy again, separate the cost of WARP composition and
window submissions from Go path drawing, and compare matched frame
counts. The test does not identify the cause of the CPU increase.

### Layer fidelity and allocation

Extract the three local poses from 1.14.0 and resolve their shared
definitions and palette. Give the spine a target key in the reference
to keep it independent while the two fins still share a raster. A
retained painter emits one image instead of two at every sampled pose.
Compare software-rendered premultiplied RGBA on the 2× grid before the
route transform, every 16 ms from 0 to 3,184 ms. Across 600 frames,
31 of 33,075,200 channels differed by more than two levels, with a
maximum absolute difference of three. Separate images quantize before
compositing. Direct drawing blends coverage into the same destination.
This comparison excludes the final display filter.

For the same local poses, paint 1,200 frames at 17 ms steps modulo
3,200 ms, alternating which variant runs first across three passes.
Repeat the process twice. Use the median of six per-run means.
Wall times varied substantially, including delayed samples in the last
pass, so use allocation as the more reliable signal. This measurement
covers CPU rasterization and recording, before upload or presentation.

| Sequence | Separate µs | Mixed µs | Separate bytes/frame | Mixed bytes/frame |
| --- | ---: | ---: | ---: | ---: |
| Jump | 162.6 | 158.0 | 72,264 | 58,164 |
| Arch | 168.1 | 167.9 | 72,264 | 58,162 |
| Turn | 181.2 | 170.5 | 75,074 | 58,164 |

The repository benchmark uses two broad morphs and a synthetic bending
ribbon. In `wox.core`, run
`go test -tags=sqlite_fts5,wox_automation ./ui/woxview -run '^$' -bench '^BenchmarkMixedPathStack$' -benchmem -count=3 -benchtime=750ms`.
The median changed from 214 to 172 µs, 83,340 to 41,834 bytes and 12
to 7 allocations per paint. Broad outlines make this an upper-end
example. The local fins have a smaller cropped backing to eliminate.
