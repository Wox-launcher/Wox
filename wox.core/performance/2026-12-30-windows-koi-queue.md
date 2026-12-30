# Windows input latency and WARP with migrated Koi

**Decision** — Keep the expansion fence and the backdrop. Investigate the area repainted while typing and how early the first results surface can be prepared. Do not remove a synchronization point based solely on its inclusive time. This investigation changes no production code.

## Workload

WIN-155H-01, NUC14RVS-B, Core Ultra 7 155H, 32 GB, AC, Windows 11 build 26300, Go 1.27.3 windows/amd64 with CGO, optimized `sqlite_fts5,wox_automation`, revision `d6fb4c552`. One active 3456 × 2170 desktop at 200%, 750 logical units wide. The [earlier measurements](2026-12-30-windows-woxview-paths.md) used 250%. Compare only within this run.

The real launcher loaded unmodified Koi & Inkstone 1.14.0. Confirmed the selected ID and version, software rendering and a 1500-pixel main surface. Fresh offline data and user directories, no external plugins, no registration of startup hotkeys, tray, telemetry, updates, backup, file search, clipboard or browser bookmarks. Seeded theme choices. Windows reported client animations disabled. A temporary Go overlay allowed motion in the measured processes without changing Windows preferences. With the original preference, PID 10120 produced only 16 main frames per eight seconds in both empty and settled states. Exclude it from the animated comparison.

Hide for 12 seconds, show for four, prime with one edit, then discard four full cycles. Repeat `lkjadsf`, `woxzzqv`, `calczzz`, `abcxyzz` one character per call, sleeping 70 ms after each return. After another 210 ms, verify visibility and text, select all, clear, wait 310 ms and check again. Discard incomplete runs. Long runs include eight seconds empty, eight seconds after a query settled for 1.8 seconds and five hidden seconds after a 12-second cooldown.

Temporary high-resolution timers recorded UI callbacks, Win32 messages, frame building, native damage, Direct2D operations and submission. Times end at the first main render return after input handling begins. Expansion ends when the UI thread finishes changing the HWND bounds. Neither endpoint measures physical scanout. CPU is Wox process time per wall time with 100% per logical core, excluding DWM. The trace grows until hide and is written outside the timing window. Do not infer shipping memory use from these runs.

## Typing and redraws

PID 8852, 32 queries, 224 characters, 33.41 seconds. Automation entry to handler median / P95 was 0.34 / 3.26 ms. Entry to first submission took 4.56 / 7.77 ms, maximum 10.10 ms. The text handler itself took 0.09 / 0.20 ms. Mean typing CPU was 157% (median 161%, max 164% over four blocks), including 23% on the UI thread. Empty and settled main frame counts were 480 and 479 over eight seconds at 46.86% and 25.00% CPU. The top accessory drew another 482 and 84 frames respectively. Hidden CPU rounded to zero with zero frames.

In a second process (PID 5040), change only toolbar backdrop rendering every eight queries in ABBA order, twice. A keeps normal rendering. B skips the backdrop copy, effects and preceding flush but retains tint, outlines, geometry, animation and redraw policy. This diagnostic changes appearance. It is not a proposed visual change.

| Metric | A | B |
| --- | ---: | ---: |
| Characters | 224 | 224 |
| Main / accessory submissions | 2173 / 1908 | 2166 / 1923 |
| Main full frames | 1587 | 1560 |
| Mean process / UI CPU per block | 151.5% / 25.5% | 135.6% / 24.3% |
| First submission median / P95, ms | 4.72 / 10.10 | 4.23 / 9.59 |
| Total main native draw and present, ms | 3570 | 3132 |
| Total main backdrop Flush, ms | 1739 | 0 |
| Total main EndDraw, ms | 1090 | 2473 |

In A, all 224 immediate edit frames and **all 527 frames at 1500 × 1132** had full native damage. The latter alone accounted for 1.45 s of the 3.57 s native main render time. Summing final scissor areas over the typing window gives 93% of the equivalent full-frame area. This measures requested dirty area, not actual pixel writes. The settled result in PID 8852 had 479 partial main frames and no backdrop passes.

[Two-buffer history](../ui/runtime/internal/window/damage_history.go) carries full damage into the next buffer. The [retained comparison](../ui/runtime/internal/window/drawing_damage.go) cannot narrow a full repaint with a floating material or one that touches its sampling margin. A draw of the bottom 80 physical pixels with sigma 12 logical units [flushes pending work before reading the backdrop](../ui/runtime/internal/window/renderer_windows.cpp). The time includes earlier drawing commands.

| Mean per 1500 × 1132 frame, ms | A | B |
| --- | ---: | ---: |
| Build and record | 1.279 | 1.305 |
| Native rendering including present | 2.759 | 2.462 |
| Backdrop Flush | 1.809 | 0 |
| EndDraw | 0.511 | 2.078 |
| Present1 | 0.154 | 0.152 |

Most of the flush time moved to EndDraw. The native saving was 0.30 ms per tall frame. Of the 1.47 ms spent building the first frame after an edit in A, accessibility construction and publication took 0.66 ms, layout and preparation 0.35 ms, tree building 0.29 ms and drawing command recording 0.12 ms. In PID 8852, all transient texture refills timed inside CopyFromMemory totaled about 12 ms across 4082 submissions. Swap-chain ResizeBuffers took 67 ms across 120 calls.

PID 11476 repeated 32 queries in ABBA order. This time B kept the explicit flush at the same code location while omitting the subsequent backdrop operations. Tall-frame flush time stayed near the baseline (1.810 → 1.724 ms), and total native time went from 2.725 to 2.393 ms. The two experiments agree on the scale of savings available from the effect alone. They do not prove that per-pixel rendering is the only remaining cost.

## Where long input waits occur

The [automation entry](../ui/launcher/automation.go) crosses to the UI thread to resolve the target, check plugin and overlay focus, resolve the target again, fetch the host and finally dispatch text. Time from entry to handler includes those round trips. Native posted characters use one window message.

Five normal and three simplified edits in PID 5040 exceeded 16.67 ms to submission. All five normal outliers occurred in the last block. For the worst normal edit (query 62, character 5), 32.31 of 38.91 ms elapsed before the handler. During this interval 13.61 ms overlapped main paint, 1.93 ms accessory paint and 14.66 ms GetMessage. Of the 32.31 ms, 4.12 ms overlapped the material flush. The three longest dispatch waits (32.31, 19.29, 16.69 ms) totaled 68.30 ms, including 36.50 ms inside GetMessage. These intervals may include idle time, scheduling or sent messages. They cannot establish that one queued keystroke waited this long or that the renderer blocked the UI for the entire interval.

## First result expansion

The first query character expanded the surface from 1500 × 146 to 1500 × 1132 physical pixels. In the unmodified rendering run (PID 8852), the first character reached a submitted text frame in 2.37 / 4.37 ms median / P95, but the expanded bounds were applied in 45.66 / 61.84 ms. The combined worker and return wait took 27.14 / 43.24 ms. All 32 checks passed. No edit arrived during an outstanding expansion at the tested spacing.

PID 11476 separately measured the worker and UI callback in 32 expansions across both rendering modes. Each row is a duration in milliseconds. Percentiles do not add.

| Stage | Median | P95 |
| --- | ---: | ---: |
| Request to result delivery at the launcher | 11.07 | 12.49 |
| Converted result to UI callback | 0.06 | 1.17 |
| Prepare and submit the target-size frame | 4.83 | 7.33 |
| Worker start delay | 0.03 | 0.11 |
| Background DwmFlush | 22.73 | 40.87 |
| Flush return to UI callback | 0.06 | 0.28 |
| Apply expansion on UI thread | 1.18 | 1.99 |
| Input entry to completed expansion | 40.25 | 57.85 |

The DWM wait accounted for 53.9% of aggregate expansion time. It runs [on a worker](../ui/runtime/internal/window/window_windows.go). The synchronous show and resize barriers did not run during measured typing. Request delivery includes scheduling and batching. The [query scheduler](../plugin/query_scheduler.go) uses a 12–20 ms first-flush deadline, and queries may finish earlier. Do not attribute the entire interval to one plugin or a fixed timer.

## Native character check and profile limitations

PID 2956 posted one WM_CHAR to the isolated launcher's HWND per character. This bypasses target resolution, physical keyboard events and IME processing. All 16 cycles and 112 characters passed the text and visibility checks. Earlier attempts lost focus or failed text checks and were excluded. Analysis of the previous profile ran concurrently with part of this check, so avoid comparing absolute CPU across processes.

| Native message path | Median ms | P95 ms | Max ms |
| --- | ---: | ---: | ---: |
| Post to handler | 0.071 | 3.018 | 4.832 |
| Handler | 0.102 | 0.249 | 0.462 |
| Post to first main submission | 4.305 | 9.323 | 16.833 |
| First character to text submission | 1.878 | 4.284 | 4.284 |
| First character to expanded bounds | 46.191 | 62.192 | 62.192 |

The last two rows have only 16 samples each. Across all characters, 46.52 of 65.41 ms of dispatch delay overlapped main-window paint (71.1%), another 5.45 ms accessory paint (8.3%). The worst dispatch delay fell inside a main paint. Only one edit exceeded a 16.67 ms frame interval to submission. One arrived during a pending expansion. Median worker DwmFlush and callback delay were 23.27 and 0.062 ms respectively. This corroborates the split between text and results without the automation target lookups.

PID 14648 profiled 16 separate queries. Wox process CPU was 168.1% on average (two blocks, 167.0% and 169.3%). Go pprof recorded 42.63 sample seconds in 16.72 seconds, including 39.59 flat seconds in runtime.cgocall and 11.83 cumulative seconds in GetMessage. Other cumulative stacks included plugin queries (3.75 s), Windows native rendering (2.17 s), display-list construction (1.33 s) and decoration painting (0.45 s). These overlap. An eight-second thread census of PID 8852 found most work on generic Windows worker threads whose entry module was ntdll. No ETW stacks were collected. Blocked Win32 calls inflate the profile, so use the timed controls rather than pprof percentages to attribute WARP costs.

## Next check

1. For perceived expansion latency, test preparing the first results surface earlier. Keep the old HWND clip until the presented surface is ready. Compare input-to-bounds times and sample the newly exposed strip for white frames before adopting a change.
2. For sustained typing, check whether a complete retained recording can prove that changed rows and both buffers' repair regions miss the toolbar sampling halo. Measure tall full-frame counts, render time and native input tails. Check pixel parity at mixed DPI before narrowing any damage.
3. Keep the native message check alongside the automation workload. A test-only single UI dispatch would isolate the cost of focus lookups. The 32 ms outlier alone does not justify a product change to input scheduling.
