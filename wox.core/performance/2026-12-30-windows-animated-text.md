# Redrawing edited text with an animated Windows theme

**Decision** — Let Windows include a replaced text run in the existing positional comparison for full invalidations. The [Direct2D encoder](../ui/runtime/internal/window/renderer_windows.cpp) uses `D2D1_DRAW_TEXT_OPTIONS_CLIP`. The old and new layout rectangles therefore bound the ink, even if the text moves or shrinks. Reuse the existing transform, two physical pixels of padding, bounded region array, 65% cutoff, material checks and two-buffer repair. Changes to command count, clip or material still keep the original repaint. A partial request with changed text also keeps its original extent. The expansion fence and resize path are unchanged.

## Setup

2026-12-30, WIN-155H-01, Core Ultra 7 155H, 32 GB, Windows 11 build 26300, 200% scale, 1,500 physical pixels wide. Power was not recorded for this run. Compare `b08fc7ed6` with the [text change](../ui/runtime/internal/window/animation_damage.go) using Go 1.27.3 windows/amd64 CGO, optimized `sqlite_fts5,wox_automation` builds. Both windows reported WARP. Use the [isolated native character workload](2026-12-30-windows-koi-queue.md#workload) with unmodified Koi & Inkstone 1.14.0, seeded motion, no external plugins and fresh offline directories. Confirm the loaded ID and version. A temporary build overlay enabled animation in the test process because Windows disabled client animation. No system preferences were changed.

After warm-up, post WM_CHAR to the main HWND for 32 seven-character queries per process. Sleep 70 ms after each character. Check visibility and exact text before and after each clear. Measure six seconds empty, six seconds on settled results and five seconds hidden. Compare in both launch orders. Temporary QueryPerformanceCounter probes record main renderer calls, final damage and handler entry. Submission ends at the first main render return after handling begins. Expansion ends at the first completed height expansion within 300 ms of the first character. These exclude hardware input, IME and scanout. Use nearest-rank P95. Wox CPU excludes DWM, with one logical core equal to 100%. No profiler ran during timing.

## Why the first attempt failed

An initial fallback to the clip-aware drawing comparison (PID 3648) still repainted the whole window for 223 of 224 edit responses. It also relaxed a clip fallback in the existing partial-animation test. A temporary command trace (PID 33856) showed that the text, caret, moving images and opacity group bounds changed together. The drawing comparison rejects changed groups. The positional animation comparison already handles matching groups but rejected text. Keep the single positional pass and its original structural checks.

## Typing results

Times are milliseconds. The first edit column counts full first responses out of 224. Area sums the requested physical rectangle areas over all main frames and divides by the sum of their full areas. The timing probe truncates fractional sizes before native rounding.

| Pair | Build | PID | Full edit frames | All full / total | Area | Mean edit render | Submit P50 / P95 | CPU |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | Control | 23832 | 224 | 1142 / 2187 | 67.10% | 2.296 | 3.923 / 6.181 | 161.61% |
| 1 | Text | 21492 | 101 | 925 / 2235 | 54.40% | 1.460 | 2.941 / 5.709 | 139.79% |
| 2 | Text | 13364 | 74 | 880 / 2184 | 49.84% | 1.214 | 2.623 / 4.293 | 133.18% |
| 2 | Control | 32124 | 224 | 1144 / 2194 | 66.91% | 2.339 | 4.033 / 6.416 | 148.16% |

Across 448 inputs per build, median submission fell from 3.986 to 2.761 ms and P95 from 6.297 to 5.168 ms. Mean native render time for the first response fell from 2.317 to 1.337 ms. The maximum submission rose from 10.59 to 11.58 ms. P95 dispatch was 0.587 and 0.636 ms. First-character submission medians were 1.966 and 2.001 ms. Expansion medians were 42.52 and 42.30 ms over 64 queries per build. The gain is in subsequent edits.

At 1500 × 1132, full paints fell from 708/1046 to 468/1103 and mean native time from 2.079 to 1.697 ms. Across all typing frames, the full fraction fell from 52.18% to 40.85%, requested area from 67.01% to 52.18% and mean native time from 1.280 to 1.160 ms. CPU averaged 154.9% and 136.5% over eight near-equal blocks each. Some test compilation overlapped the first optimized run's warm-up and initial typing block, and some idle periods overlapped compilation. The reverse pair confirmed the direction for typing. Empty CPU varied from 31.58% to 67.82% on the same optimized binary. No idle CPU improvement is established.

## Memory

Sample private working set in MiB after each character and clear and every 250 ms while idle. Each typing checkpoint is the median for its preceding eight queries. The peak is the highest sample. Go allocation and collections cover typing only.

| PID | 8 / 16 / 24 / 32 queries | Typing median / peak | Empty | Settled | Hidden | Go allocated / GC |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 23832 | 98.29 / 99.70 / 103.07 / 103.64 | 101.50 / 105.86 | 97.52 | 99.29 | 85.50 | 849.9 / 102 |
| 21492 | 100.73 / 106.74 / 108.06 / 109.68 | 106.77 / 112.00 | 95.95 | 98.69 | 86.27 | 865.7 / 102 |
| 13364 | 97.48 / 98.84 / 99.54 / 99.74 | 98.94 / 102.65 | 95.23 | 95.55 | 87.06 | 846.2 / 102 |
| 32124 | 100.58 / 102.10 / 102.80 / 103.64 | 102.05 / 105.89 | 97.43 | 95.65 | 85.07 | 853.7 / 103 |

Pooled typing median fell 1.20 MiB (1.2%). Peak rose 6.13 MiB in pair one and fell 3.24 MiB in pair two. Pooled empty and settled medians fell 1.95 and 0.29 MiB. Hidden median increased 1.38 MiB (1.6%). All four windows stopped drawing while hidden. No new retained images or command snapshots. A temporary `testing.AllocsPerRun` check alternating two warmed recordings with text and material measured zero heap allocations per comparison and remember over 1,000 runs. The short series and variable process footprint do not establish a memory saving or long-term leak behavior.

## Correctness checks

The [two-buffer regression](../ui/runtime/internal/window/animation_damage_windows_test.go) compared 48 frames byte for byte against full WARP renders across 100%, 125%, 150%, 200%, 250% and back to 100%. It covers moving clipped text, a changing row, caret visibility, translucent fills, opacity groups and a stationary material. The window package and the opt-in prepared height expansion test passed.

A separate diagnostic replay (PID 10644) rendered real launcher commands to alternating WARP targets. For partial repaints with a complete command stream, compare against a fresh full replay of those commands. Of 491 comparisons including 24 first responses, 474 were byte-identical. On 17, at most 110 channel values per frame differed, each by one level out of 255. No larger mismatches or visible trails were detected. This checks the raster, excluding DWM. The three diagnostic surfaces and pixel readbacks were absent from the timing builds and shipping code.

In a separate native test, alternate a blue window between 88 and 304 logical units high over a red window. Replace a text counter and request new paints during each transition. The first calibration 32 physical pixels below the collapsed edge included darkened red pixels in the shadow. Sample a 20 × 205 physical pixel strip starting 120 pixels below that edge after the background is visible. Sample seven times on expansion and five on shrink with 12 ms sleeps. All 48 transitions were observed. Each of 288 samples matched red or blue over at least 98% of the strip. No white flash was detected. This cannot exclude a transient elsewhere or between samples.
