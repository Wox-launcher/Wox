# Windows CPU while the Koi launcher is idle

**Finding** — [Two dirty rectangles](#two-dirty-rectangles-on-the-top-accessory) reduced estimated outer repaint area by 47.5% with similar private working set. CPU savings varied by run. The earlier empty-box jump was concentrated on Windows workers. The expansion waiter stays idle. The smaller increase while results are visible repeated in all three initial comparisons and remains unexplained.

## Setup

Follow-up to the [first-result experiment](2026-12-30-windows-expansion-signal.md#reproduction) on 2026-12-30, WIN-155H-01, Core Ultra 7 155H, 32 GB, Windows 11 build 26300, 200% scaling, AC online. Use the same working tree on `b08fc7ed6` including animated text damage and waitable WARP expansion. The optimized Go 1.27.3 windows/amd64 CGO build used `sqlite_fts5,wox_automation` and temporary diagnostic overlays. No other build, profiling session or screen capture ran during the measurements.

Use the [isolated launcher replay](2026-12-30-windows-koi-queue.md#workload) with fresh offline profiles, no external plugins, unmodified migrated Koi & Inkstone 1.14.0, seeded playback and a process-local motion override because Windows client animations were disabled. Verify the ID, version, software renderer, visibility and editor contents. Count only Wox process time from GetProcessTimes, with 100% for one logical CPU. DWM and the driver are separate processes. Also sample QueryProcessCycleTime, UI thread time and cycles, Go allocation and GC at one-second intervals. Read thread counters at each end of a block. Classify the UI thread by ID, then the remaining threads by their start module. An ntdll entry identifies a pool of Windows workers here, without identifying the code running on each worker. Cycle counts provide a separate measure of work and cannot be converted to wall time at an assumed constant frequency.

## Three configurations

- **A** uses the previous swap chain and DwmFlush for expansion.
- **B** enables the [waitable chain](../ui/runtime/internal/window/renderer_windows.cpp), maximum frame latency 1 and normal nonblocking signal checks. Expansion still waits for DwmFlush.
- **C** also uses the [per-chain signal for expansion](../ui/runtime/internal/window/window_windows.go) when eligible, as in the working tree.

Run each configuration once per process. Rotate the order ABC, CAB, BCA. Start hidden for seven seconds and show for two. Between arms, clear any previous query, hide for 650 ms with renderer trim shortened to 180 ms in the probe, then recreate on show. Verify queue presence per frame. After 1.2 seconds, prime with `warm`, clear, then post `l`, `w`, `c`, `a` individually, clearing after 190 ms and waiting 230 ms before the next. Wait one second, measure ten seconds empty, enter `lkjadsf`, wait 1.8 seconds and measure ten seconds settled. After the last arm, hide for 2.3 seconds and measure five seconds hidden. This tests animation with no input, separate from first-result latency or long-term hidden memory.

## What changed at idle

One CPU sample per ten-second interval, in percent of one logical CPU. The last two columns give means across the three processes.

| State | Order ABC, PID 11540 | Order CAB, PID 8884 | Order BCA, PID 25656 | Mean CPU | Million cycles/s |
| --- | ---: | ---: | ---: | ---: | ---: |
| Empty A | 54.43 | 41.65 | 59.89 | 51.99 | 1730 |
| Empty B | 61.92 | 57.89 | 58.97 | 59.59 | 1736 |
| Empty C | 59.61 | 60.07 | 49.13 | 56.27 | 1704 |
| Settled A | 22.77 | 24.02 | 22.46 | 23.08 | 773 |
| Settled B | 19.19 | 24.65 | 19.49 | 21.11 | 766 |
| Settled C | 25.89 | 25.59 | 25.11 | 25.53 | 764 |

- Empty C minus A was +5.18, +18.42 and −10.76 percentage points. The mean increase of 4.28 points includes 3.91 points on Windows workers (33.38% to 37.29%). In the largest increase, worker CPU rose from 22.15% to 38.38% while worker cycles fell from 1117 to 1066 million/s. In the reversed result those workers fell from 43.2% to 33.1%. UI thread CPU averaged 14.56% vs 15.24%. The large earlier jump from 30.11% to 56.45% did not repeat consistently.
- Settled C exceeded A in all three blocks by 1.57–3.12 points. This smaller difference remains open. UI thread time averaged 9.93% vs 10.24%, Windows workers 10.19% vs 11.18%. Process cycles fell 1.1%. Three short pairs cannot distinguish a persistent scheduling effect from variation between samples.
- There were zero new expansion waits inside the visible idle intervals. The per-frame [queue check](../ui/runtime/internal/window/renderer_windows.go) in C took a total of 0.167 ms/s empty and 0.174 ms/s settled, under 0.02 percentage points even if CPU occupied the whole interval. All three C processes had used the fast signal before both idle blocks. The separate DwmFlush animation clock remained enabled across all arms.
- Frame count and allocation were similar across configurations. A vs C averaged 8.10 vs 8.09 MiB/s of Go allocations empty, 9.49 vs 9.52 settled. Native time per main submission averaged 0.517 vs 0.505 ms empty and 0.688 vs 0.672 ms settled. Hidden CPU was 1.56%, 2.81% and 1.25% immediately after trim, with zero frames on either window. These are short post-hide samples, not a long-term baseline.

## Why empty costs more

In C the 1500 × 146 main window submitted 60.01 frames/s including 24.60 full redraws/s. The 1500 × 138 [outer decoration](../ui/launcher/theme_outer.go) submitted another 60.71 frames/s. Every one of its submissions used full native damage. Estimated repaint area was 6.02 plus 12.57 million pixels/s, compared with 6.05 plus 12.57 in A. The estimate uses the native scissor or the full surface, before clipping and overdraw.

Koi's `OuterDecoration.States.Searching.Paused` pauses the exterior scene during search. With the synthetic query held, only the 1500 × 460 main window painted, 59.96 times/s in C, all partial, about 4.28 million pixels/s. The expanded window did less raster work despite its greater height.

## WARP and submission controls

A diagnostic run (PID 11132, C then A, nine seconds per state) set `D3D11_CREATE_DEVICE_PREVENT_INTERNAL_THREADING_OPTIMIZATIONS` on the shared WARP device. Windows workers exceeding one million cycles/s dropped from 16–20 to one for empty C. Compared with the standard three-process means, empty C fell from 56.27% to 45.93% and 1704 to 1448 million cycles/s. Settled C fell from 25.53% to 18.37% and 764 to 597 million cycles/s. With the same diagnostic flag A also fell to 47.66% empty and 16.29% settled. Both configurations maintained about 60 frames/s per active surface.

That saving came with longer synchronous native submissions on the UI thread. In C, P95 rose from 0.96 to 5.95 ms for the outer strip, 0.84 to 1.26 ms for the empty main window, and 1.13 to 2.63 ms for settled results. The outer strip averaged 4.66 ms instead of 0.62 ms. The intervention implicates parallel WARP work in the absolute cost of both configurations. It does not prove that all ntdll time belongs to WARP or that queue signaling caused the differences between runs.

To separate window costs, keep the clocks, theme and Go display lists running and bypass selected native submissions in a test overlay. PID 27852 used C in successive five-second blocks, waiting 420 ms after each change. Normal → skip queue drain → skip outer submission → skip main submission → skip both → normal produced empty CPU of 63.02%, 63.65%, 18.41%, 51.48%, 11.23%, 58.01%. Skipping both reduced Windows worker cycles to nearly zero. The same sequence during search yielded 23.71%, 21.85%, 22.15%, 16.23%, 10.92%, 23.72%. Some later query blocks had brief activity on the outer strip. Skipping a drain can leave the next expansion ineligible for the fast path. These probes are only for idle attribution.

Playback changes the cost over time. In the first two empty blocks the main window went from 49 full frames/s to zero, and allocations from 10.15 to 5.57 MiB/s. The strip continued full repaints at about 60 Hz in both. The separate controls below restart playback to compare the same segment.

## Matched outer-window replay

PID 16952 repeated the C warm-up and four edits before each eight-second empty interval. Switch the outer submission 580 ms after the last edit cycle and start measuring 420 ms later. Run normal/skip, skip/normal, normal/skip. Both windows still built display lists. The skip arm intentionally froze the outer image, so the difference estimates the cost of native submission and its downstream work. It cannot be claimed as a saving with animation preserved.

| Outer native submission | CPU by pair | Mean CPU | Windows worker CPU | Million cycles/s | Go MiB/s |
| --- | --- | ---: | ---: | ---: | ---: |
| Normal | 50.69%, 52.86%, 60.83% | 54.79% | 34.32% | 1746 | 8.54 |
| Skipped | 19.50%, 19.89%, 22.42% | 20.61% | 3.77% | 691 | 8.48 |

Both arms averaged 60.03 main frames/s, 30.74 full main frames/s and 7.17 million main damage pixels/s. Outer lists were built at 60.86 vs 60.99 Hz. Windows workers accounted for 30.55 of the 34.18 percentage points removed. This isolates the largest empty-state cost. Both old and new chains carried that workload.

**Next check** — Trace which [damage comparison](../ui/runtime/internal/window/drawing_damage.go) rejects the top strip and measure a smaller repaint that covers both old and new artwork on both buffers. Verify pixel parity, input latency and memory before considering a change. For the smaller settled difference, capture on-CPU stacks and scheduling events over longer, matched playback segments. Thread entry modules alone cannot distinguish actual extra work from changes in scheduling and CPU time accounting.

## Two dirty rectangles on the top accessory

**Cause** — The [shared comparison](../ui/runtime/internal/window/drawing_damage.go) found separate animated marks on the left and right. For example, their widths were 192 and 190 logical units in a 750 × 69 strip. Merging them enclosed nearly the entire window, above the 65% limit for one clip. The two footprints together covered about 51%.

**Change** — Keep the normal single clip when it fits. For two horizontally separated footprints in complete Windows accessory recordings, [retain both ends](../ui/runtime/internal/window/window_windows.go) across a second flip. Repair each end from its current and previous dirty bounds. Reject a closing gap or excessive combined area, and preserve the whole union for the next ordinary repaint. A reset or a busy flip forces full repair. Each [Direct2D clip](../ui/runtime/internal/window/renderer_windows.cpp) clears exactly the pixels sent to the one Present1 call. A failed encode ends drawing and discards the frame. Storage adds two logical rectangles to each buffer history and one physical rectangle to the renderer's dirty list. There is no new bitmap or retained list.

**Replay** — Repeat the setup above with waitable expansion enabled throughout. Compare the previous wide-union fallback (A) against two-region rendering (B) by changing only eligibility in the temporary probe. Reset playback and the renderer before every block. Repeat the four one-letter edits, wait one second and sample the empty box every 250 ms for 12 seconds. Alternate AB, BA, AB in PID 27172. Reverse to BA, AB, BA in fresh PID 4232. The second run includes cleanup of failed encodes and skips a redundant backdrop scan in the split path. No profiling, capture or compilation during either timing run. Report Wox process CPU, private working set and elapsed native submission time including Present1. Estimated dirty pixels use the two logical rectangles scaled to the display before final outward rounding.

| PID and order | CPU A → B | Million cycles/s A → B | Outer native mean, ms A → B | Private working set median / peak, MiB A → B |
| --- | ---: | ---: | ---: | ---: |
| 27172 AB BA AB | 56.75% → 45.25% | 1729 → 1740 | 0.621 → 0.681 | 94.48 / 99.08 → 93.74 / 97.92 |
| 4232 BA AB BA | 53.49% → 54.09% | 1718 → 1726 | 0.610 → 0.676 | 94.83 / 104.23 → 94.59 / 100.06 |

Across the six pairs, A submitted 4,398 full outer frames. B submitted 105 full and 4,288 split frames, with zero failed or busy attempts in either measured arm. The strip maintained 60.63 vs 60.58 frames/s. Full repaints fell from 60.63 to 1.45/s and estimated dirty area from 12.55 to 6.59 million pixels/s (−47.5%). Pooled private working set median was 94.58 vs 94.24 MiB. Mean Go allocation was 7.91 vs 7.92 MiB/s and mean block median Go retained was 54.08 vs 53.72 MiB. This short comparison tests incremental footprint, not long-term growth.

**Tradeoff** — Keep the narrower damage for separated animated ends. Wox CPU averaged 55.12% vs 49.67% but the decrease did not repeat in the second process. Cycles rose 0.6%, and native P95 rose from 0.918 to 1.008 ms. The saved area is mostly a quiet gap. Both ends still draw their moving images and the encoder traverses the list twice. No stable CPU or latency gain is established. Future work should measure the cost of sampling and blending the moving images separately from the clear and Present1.

**Correctness** — [Alternating WARP targets](../ui/runtime/internal/window/animation_damage_windows_test.go) checked translucent edges and undisturbed center pixels against full repaints at 100%, 125%, 150%, 200% and 250% scaling. Transition tests cover a dropped history, changing region order, a narrowing gap, excessive area and a switch back to a single repaint. Two existing invalid-transform tests initially exposed a failure to balance BeginDraw after an encode error. Discarding the failed frame after native cleanup fixed both.

In a separate check, mirror successful Koi accessory submissions to two alternating retained WARP bitmaps and one full-reference bitmap. Compare all RGBA bytes after every submission, including show, eight single-character queries, clears and idle animation. PID 21600 matched all 1,385 frames. On the final build PID 31080 matched all 1,450 frames, including 1,298 split repaints. The readback instrumentation was disabled for the performance comparison.

A separate visible synthetic accessory moved two colored rectangles over a contrasting background through 60 synchronized reversals. Read seven points from one screen row in each of 720 captures. All samples matched a complete pose and all 60 final samples showed the current pose. This covers the sampled row and times. It cannot exclude transients between captures, other GPUs or other display configurations.
