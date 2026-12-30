# Windows first-result expansion with Koi

**Decision** — Use the WARP swap chain's [DXGI frame latency handle](https://learn.microsoft.com/en-us/windows/win32/api/dxgi1_3/nf-dxgi1_3-idxgiswapchain2-getframelatencywaitableobject) for a prepared, single-plane height expansion. Keep the existing DWM barrier for any uncertainty. No extra swap-chain buffers, images or speculative result window.

## What changed

[The window](../ui/runtime/internal/window/window_windows.go) still prepares and presents a complete frame at the new size behind the old HWND clip. [The renderer](../ui/runtime/internal/window/renderer_windows.go) tracks the initial DXGI signal and each present. It consumes already available signals without blocking the UI thread. Only one outstanding present with no overlay or sprite transition is eligible. The worker owns a duplicate handle and the UI thread checks the exact request before changing bounds. This separates outstanding work on a retired device from its replacement. An unsupported chain, missing or ambiguous signal, multiple planes, wait failure or a 32 ms timeout uses DwmFlush. A timeout by itself never authorizes a resize. Hardware rendering, accessory windows, moves and interactive resizing keep their existing paths.

A counter probe on five resizes got DXGI_ERROR_FRAME_STATISTICS_DISJOINT first, then stale counts even after 30 one-millisecond sleeps. The counters caught up after DwmFlush. [GetFrameStatistics](https://learn.microsoft.com/en-us/windows/win32/api/dxgi/nf-dxgi-idxgiswapchain-getframestatistics) was unsuitable for an early readiness check here. In a second isolated 640-pixel-wide test, the waitable object signaled in 0.53–1.10 ms over eight expansions. That small-window result does not predict launcher timing.

## Reproduction

2026-12-30, WIN-155H-01, Core Ultra 7 155H, 32 GB, Windows 11 build 26300, 200%, Go 1.27.3 windows/amd64 CGO optimized builds with `sqlite_fts5,wox_automation`. Power state not recorded. Compare `b08fc7ed6` plus the [animated text change](2026-12-30-windows-animated-text.md) against the same tree with waitable expansion. Use the [isolated native replay](2026-12-30-windows-koi-queue.md#workload) with unmodified Koi & Inkstone 1.14.0, actual WARP launcher, 1500 × 146 collapsed and usually 1500 × 1132 expanded. Verify theme ID and version. Use fresh offline directories without external plugins, seeded motion and the same temporary process-local motion override because Windows disabled animation.

Hide 12 seconds, show four, prime the editor and discard four cycles. Post one WM_CHAR per query, rotating l, w, c and a. Sleep 70 ms, sample, wait 120 ms, verify visible text and sample, select all and clear, then wait 230 ms and verify empty text and sample. Alternate launch order over two pairs, 64 queries per process. Measure four seconds empty, four seconds on settled results and five seconds hidden after 12 seconds of cooldown. No profiler during timings. QueryPerformanceCounter intervals run from message post to completed native bounds change. Wait spans first prepared submission to UI callback entry, including scheduling and any replacement. Report median / nearest-rank P95 in milliseconds.

## Timing and process cost

| Build | PID | Wait | First input to expanded HWND | First text submission | CPU | Main frames | Go allocated MiB / GC |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Control | 13260 | 21.24 / 38.02 | 40.97 / 55.32 | 1.96 / 3.52 | 140.02% | 2140 | 723.5 / 93 |
| DXGI | 25988 | 7.97 / 9.53 | 26.46 / 29.64 | 2.22 / 3.76 | 125.48% | 2196 | 739.5 / 94 |
| DXGI | 29720 | 8.15 / 10.06 | 26.97 / 29.53 | 2.18 / 3.73 | 132.71% | 2198 | 742.1 / 94 |
| Control | 24376 | 24.57 / 40.93 | 44.70 / 60.02 | 1.99 / 3.65 | 138.71% | 2128 | 724.5 / 91 |

All 128 optimized expansions used a confirmed signal. One control query in PID 24376 replaced its pending 796-pixel frame with a 1132-pixel one before the first wait returned. Count that query once, through its actual final resize. Pooled wait fell from 22.74 / 40.01 to 8.09 / 9.89 ms. Input to expanded bounds fell from 42.51 / 58.24 to 26.59 / 29.64 ms. Median request delivery was 12.59 vs 12.92 ms and preparation took 4.32 vs 4.16 ms. First text submission increased from 1.96 / 3.65 to 2.18 / 3.76 ms.

CPU is Wox process time with 100% per logical core, excluding DWM and the driver process. Active CPU averaged 139.36% vs 129.09%. The optimized processes rendered 3.0% more frames and allocated 2.3% more Go bytes. Idle probes were short and some overlapped test compilation or startup of the next isolated process. Empty CPU averaged 30.11% vs 56.45%, settled 30.44% vs 33.78%, hidden 1.55% vs 0.31%. All four stopped drawing when hidden.

**Longer idle check.** Repeat with eight measured queries, 16 seconds empty and 16 seconds settled. Control PID 22248 vs DXGI PID 33264 gave empty CPU 44.00% vs 56.50% and settled CPU 23.19% vs 30.38%. Empty frames were 965 vs 966, including 341 vs 345 full paints. Both submitted 966 settled frames, all partial. Mean native time was 0.473 vs 0.501 ms empty and 0.686 vs 0.690 ms settled. Median private working set was 88.27 vs 87.91 MiB empty and 89.06 vs 88.02 MiB settled. The active memory increase did not persist in this check. Treat visible idle CPU as a potential regression. A longer reversed-order profile of WARP workers and idle frame pacing would help identify the cause.

## Memory

Private working set in MiB. Each eight-query block has 24 samples. Sample idle every 250 ms. Go retained is Sys minus HeapReleased at the end of the query block. Temporary event buffers are included in both arms.

| PID | Medians at queries 8, 16, 24, 32, 40, 48, 56, 64 | Active median / peak | Empty | Settled | Hidden | Go retained |
| ---: | --- | ---: | ---: | ---: | ---: | ---: |
| 13260 | 90.20, 91.76, 91.83, 92.14, 93.08, 93.57, 94.66, 95.03 | 92.80 / 96.28 | 90.21 | 92.12 | 83.63 | 48.74 |
| 25988 | 92.20, 93.83, 97.12, 96.74, 97.61, 97.98, 99.31, 98.55 | 97.23 / 101.34 | 93.06 | 89.73 | 84.50 | 50.62 |
| 29720 | 92.68, 95.77, 99.32, 100.72, 101.28, 100.58, 100.25, 100.78 | 99.86 / 104.21 | 96.92 | 95.92 | 83.23 | 49.28 |
| 24376 | 89.94, 91.73, 92.80, 93.32, 94.09, 94.78, 94.98, 95.91 | 93.70 / 97.54 | 90.58 | 91.37 | 85.81 | 48.07 |

Pooled active median increased 5.09 MiB (5.5%), and highest sample increased 6.67 MiB (6.8%). Empty median increased 4.37 MiB, settled fell 0.76 MiB and hidden fell 0.85 MiB. The implementation adds one handle per eligible renderer, one temporary duplicate per in-flight wait and small counters. The process increase includes renderer and allocator behavior and cannot be attributed to the handles alone. This short test does not establish a long-term memory trend.

### Follow-up on the 5.09 MiB difference

Repeat the same 64-query Koi replay in three fresh processes using one instrumented binary. Switch the swap-chain flag and the wait path independently. Record private working set three times per query. Take an additional in-process page census after every sixteenth result and clear. The census itself allocates memory and walks Windows heaps. Compare within this run only. Figures are MiB. The first numerical column is the median of 192 samples, and heap columns are means of eight page snapshots.

| Mode | PID | Active median | Resident Go heap | Resident native heap | Free within native heap | Native heap less free | Other native private allocations |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Original chain, DwmFlush | 24704 | 96.76 | 42.36 | 32.76 | 12.50 | 20.26 | 18.17 |
| Waitable chain, DXGI signal | 29996 | 97.18 | 41.59 | 33.87 | 13.67 | 20.19 | 18.11 |
| Waitable chain, DwmFlush | 8908 | 93.59 | 41.19 | 30.13 | 9.37 | 20.77 | 18.07 |

In all three processes the median tracked render resources were 1,924,976 bytes for the main window and 1,176,352 for the accessory. These counters exclude driver-owned swap-chain storage. The DXGI and original processes both had a median of 945 handles. Active median increased 0.41 MiB using unrounded samples. In the page snapshots additional resident native heap was accounted for by free blocks. Even before the timed queries, free heap ranged from 7.78 to 12.02 MiB across launches. This supports allocator and launch variability as contributors. The original runs lack the page snapshots needed to assign their entire difference. Do not budget a fixed extra surface or infer a leak from those working-set figures alone.

## Visible results and transition checks

In separate Koi replays (24 queries each), put a solid red test window behind the result area. Sample a 450 × 230 physical pixel rectangle 50 pixels from the launcher's left edge and 130 pixels below the collapsed bottom. Confirm the red background before each query. From immediately before the automation input call, capture for 210 ms with 3 ms sleeps between reads. Count the first sample with less than 98% red as the first visible result. The interval includes automation, composition and capture latency. It is separate from the native bounds timings above.

| Build | PID | First visible sample P50 / P95 ms | Total samples | Result samples | White / reverted / different |
| --- | ---: | ---: | ---: | ---: | ---: |
| Control | 23796 | 88.81 / 92.79 | 223 | 159 | 0 / 0 / 0 |
| DXGI | 27964 | 59.02 / 67.84 | 237 | 190 | 0 / 0 / 0 |

White means more than 98% of pixels had all three channels above 246. Reverted means red returned after the first result. Different means over 2% of pixels differed from that query's last sample by more than eight levels in any RGB channel. No images were saved.

A second test alternated blue and green foregrounds over red, forcing additional paints through 40 expansions and 40 shrinks per mode. Sample a 20 × 205 strip 120 physical pixels below the collapsed bottom, 15 times on expansion and ten on shrink. Both 1,000-sample runs saw all transitions with no white, unexpected colors or stale expanded poses. On the same waitable swap chain, forcing the worker back to DwmFlush gave 58.96 ms median request to first captured color vs 29.65 ms with the signal. Sampling cannot exclude transients between reads or outside the sampled region. The opt-in prepared resize test also covered cancellation, same-size replacement, display change, hide and close.
