# Windows accessory presentation during text entry

On WIN-155H-01 the long waits at the end of an accessory paint occurred
inside DXGI Present1. In two 250% WARP control runs, 28 of 3,826 accessory
presents lasted at least 10 ms. Direct2D EndDraw never reached 5 ms on
that window. A smaller main repaint and a nonblocking attempt for partial
accessory animation reduced those counts to zero across 4,042 attempts.
Main-window work and dispatch delays remain possible.

## Reproduction

Use Windows 11 build 26300, Core Ultra 7 155H, Go 1.27.3 windows/amd64
with CGO and optimized `sqlite_fts5,wox_automation` binaries. Compare
`d6fb4c552` with the two changes below. Use the [previous launcher workload](2026-12-30-windows-warp.md#real-launcher-replay)
with unmodified Koi & Inkstone 1.14.0. Verify the loaded ID and version.
Use isolated offline directories, seeded motion, no external plugins or
personal data and the same exclusions for both builds. Measure Wox only,
excluding DWM. Power state was not logged for these runs.

Windows reported reduced motion. With the system preference intact,
PID 29260 produced zero main frames during six seconds empty and twelve
seconds on results. Use a temporary build overlay to enable theme
motion for all comparisons without changing Windows settings. At the
native 200% scale, a 750-unit launcher is 1,500 physical pixels wide.
Also reproduce the original pixel load by overriding the test process's
display and window scale to 250% on the same desktop. This gives a
1,875 × 1,415 expanded launcher and a 1,875 × 172 accessory. The desktop
itself stays at 200%. Exclude an incomplete scale override (PID 27328)
that left the launcher 600 logical units wide and clipped the accessory.

Start hidden for 12 s, show for 4 s, prime and clear the editor, then
discard four query cycles. Type four seven-character queries eight times
in fixed order at 100 ms per character, wait another 210 ms, verify the
window and exact query, select all, clear, wait 310 ms and check again.
Require all 224 text calls. After 1 s, sample the empty window for 6 s.
Hold one query for 1.8 s and measure the next 10 s. Hide for 12 s before
a final 5 s sample. Run the 250% pairs in opposite order. Use a separate
pair at native scale.

Temporary QueryPerformanceCounter probes on the same thread bracket
each EndDraw and Present1 call. They also record automation entry, entry
to the UI text callback and the first main render return after that
callback begins. The renderer counters confirmed WARP on both windows
and no secondary overlay swap chain in the measured input frames.
Use nearest-rank milliseconds. These intervals exclude hardware, IME
and scanout. They describe elapsed time inside the calls. No stack
profiler or ETW capture was active during timing.

## Cause and experiments

In the first 250% control, 19 of the 21 accessory presents at or above
10 ms immediately followed a main render at the largest height. Seven
edits waited for dispatch during an accessory present of at least 5 ms.
The longest edit also encountered substantial work outside the two calls.
The sequence suggests pressure on the shared device. It does not establish
how much time the driver, WARP or DWM spent individually.

A full invalidation after an edit previously kept the entire repaint
when the display list included a blur anywhere. In the 200% control all
691 paints of the 1,500 × 1,132 main surface were full. In a 16-query
250% pilot (PID 30884), allowing a complete positional comparison reduced
185 of 357 large paints to partial repairs. The remaining 172 still
needed full rendering. Keep the original update for incomplete recordings,
changes to clip structure or material, or damage near a sampling halo.
Also check the union with damage missed by the other swap-chain buffer.

A second 16-query pilot (PID 11792) tried
[DXGI_PRESENT_DO_NOT_WAIT](https://learn.microsoft.com/en-us/windows/win32/direct3ddxgi/dxgi-present)
and retried synchronously when DXGI reported a busy queue. This happened
on 57 of 989 accessory attempts and 50 of 1,116 main attempts. Of the 57,
54 were partial repaints. With the immediate retry, 20 took at least
5 ms and three took at least 10 ms. The other 932 accessory calls took at
most 1.07 ms. Both pilots also performed extra command comparisons.

Only a visible top accessory with a partial animation may yield when the
WARP swap chain is busy. Do not advance damage history or acknowledge
presentation for that attempt. Schedule a fresh pose through the existing
DWM wake. Discard the invalid history and repair both buffers. A new paint
can arrive first. Main input, initial frames, prepared resizes, full
repairs, hit masks, overlays and compositor plane updates retain ordinary
submission. A busy partial frame is not guaranteed to be displayed.

## Text and presentation

A main full frame has no native damage rectangle. The busy column counts
deferred attempts in the optimized builds. The controls always submit
normally. Overlap means that the UI callback had yet to begin for at
least part of a long Present1 call.

| Scale | Build | PID | Dispatch P95 | Submit P50 / P95 / P99 / max | Over 16.67 ms | Main full / total | Accessory busy / attempts |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 200% | Control | 22344 | 3.43 | 4.58 / 9.21 / 13.49 / 15.50 | 0 | 1572 / 2183 | 0 / 1956 |
| 200% | Optimized | 25492 | 1.96 | 4.05 / 7.79 / 8.53 / 10.04 | 0 | 1081 / 2198 | 3 / 1969 |
| 250% | 1 control | 30168 | 25.48 | 4.97 / 37.71 / 61.66 / 94.17 | 21 | 1533 / 2130 | 0 / 1878 |
| 250% | 1 optimized | 26608 | 2.17 | 4.22 / 7.90 / 12.55 / 13.16 | 0 | 1130 / 2258 | 56 / 2018 |
| 250% | 2 optimized | 25968 | 1.71 | 4.35 / 7.88 / 10.14 / 16.84 | 1 | 1129 / 2265 | 67 / 2024 |
| 250% | 2 control | 2720 | 3.83 | 5.29 / 10.66 / 12.95 / 16.53 | 0 | 1567 / 2167 | 0 / 1948 |

| Scale | Build | Window | EndDraw P95 / P99 / max | Present1 P95 / P99 / max | Present1 ≥5 / ≥10 ms | Edits waiting during a ≥5 ms Present1 |
| --- | --- | --- | ---: | ---: | ---: | ---: |
| 200% | Control | Main | 0.98 / 1.29 / 2.76 | 0.32 / 0.53 / 1.62 | 0 / 0 | 0 |
| 200% | Control | Accessory | 0.75 / 1.06 / 2.39 | 0.31 / 0.54 / 3.70 | 0 / 0 | 0 |
| 200% | Optimized | Main | 0.88 / 1.13 / 1.79 | 0.23 / 0.43 / 3.78 | 0 / 0 | 0 |
| 200% | Optimized | Accessory | 0.58 / 0.79 / 2.17 | 0.21 / 0.31 / 0.59 | 0 / 0 | 0 |
| 250% | 1 control | Main | 1.10 / 1.71 / 12.71 | 1.10 / 5.62 / 27.70 | 26 / 10 | 2 |
| 250% | 1 control | Accessory | 0.82 / 1.24 / 4.21 | 1.95 / 11.14 / 21.29 | 57 / 21 | 7 |
| 250% | 1 optimized | Main | 1.07 / 1.39 / 2.09 | 0.32 / 4.19 / 13.69 | 14 / 1 | 0 |
| 250% | 1 optimized | Accessory | 0.61 / 0.78 / 1.90 | 0.24 / 1.31 / 7.10 | 5 / 0 | 0 |
| 250% | 2 optimized | Main | 1.07 / 1.55 / 3.43 | 0.34 / 4.44 / 12.01 | 17 / 1 | 1 |
| 250% | 2 optimized | Accessory | 0.66 / 0.96 / 1.87 | 0.28 / 2.78 / 9.98 | 13 / 0 | 0 |
| 250% | 2 control | Main | 1.07 / 1.40 / 2.34 | 0.43 / 4.52 / 13.56 | 16 / 1 | 0 |
| 250% | 2 control | Accessory | 0.71 / 0.95 / 2.59 | 0.69 / 5.70 / 14.96 | 34 / 7 | 0 |

## Process cost

CPU is cumulative process CPU time divided by elapsed time with 100%
per logical core. Memory figures are MiB. Go allocation and GC are
changes in TotalAlloc and NumGC. Retained is Sys minus HeapReleased at
the end. Sample private working set after each edit and clear and every
250 ms while idle. Trace arrays are present in both processes.

| Scale | Build | State | Seconds | Main frames | CPU | Go allocated | GC | PWS median / peak | Retained |
| --- | --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 200% | Control | Typing | 40.33 | 2183 | 145.52% | 848.50 | 100 | 98.73 / 103.53 | 50.48 |
| 200% | Control | Empty | 6.03 | 362 | 46.67% | 22.35 | 2 | 95.76 / 98.19 | 50.66 |
| 200% | Control | Result | 10.05 | 603 | 29.55% | 98.90 | 11 | 98.68 / 98.83 | 51.01 |
| 200% | Control | Hidden | 5.02 | 0 | 0.93% | 0.19 | 0 | 85.35 / 85.35 | 41.15 |
| 200% | Optimized | Typing | 40.21 | 2198 | 120.74% | 851.71 | 103 | 98.33 / 103.34 | 50.28 |
| 200% | Optimized | Empty | 6.02 | 361 | 61.76% | 22.34 | 3 | 95.74 / 97.29 | 50.10 |
| 200% | Optimized | Result | 10.04 | 601 | 23.97% | 96.42 | 10 | 97.71 / 99.21 | 50.11 |
| 200% | Optimized | Hidden | 5.02 | 0 | 0.31% | 0.19 | 0 | 87.34 / 87.34 | 40.16 |
| 250% | 1 control | Typing | 42.23 | 2130 | 150.70% | 827.08 | 86 | 113.87 / 118.52 | 53.26 |
| 250% | 1 control | Empty | 6.03 | 362 | 56.24% | 22.70 | 3 | 108.41 / 112.61 | 52.70 |
| 250% | 1 control | Result | 10.04 | 610 | 30.50% | 101.66 | 10 | 108.71 / 111.74 | 54.75 |
| 250% | 1 control | Hidden | 5.02 | 0 | 0.62% | 0.17 | 0 | 92.91 / 92.91 | 42.94 |
| 250% | 1 optimized | Typing | 40.27 | 2258 | 150.74% | 865.28 | 95 | 120.23 / 125.73 | 52.18 |
| 250% | 1 optimized | Empty | 6.02 | 362 | 64.86% | 22.44 | 3 | 111.36 / 117.65 | 50.99 |
| 250% | 1 optimized | Result | 10.04 | 602 | 30.19% | 99.71 | 10 | 106.63 / 111.52 | 52.05 |
| 250% | 1 optimized | Hidden | 5.02 | 0 | 1.24% | 0.18 | 0 | 93.43 / 93.43 | 41.92 |
| 250% | 2 optimized | Typing | 40.26 | 2265 | 155.39% | 869.90 | 95 | 112.30 / 119.41 | 53.54 |
| 250% | 2 optimized | Empty | 6.02 | 362 | 61.21% | 22.34 | 3 | 105.67 / 111.02 | 53.00 |
| 250% | 2 optimized | Result | 10.05 | 602 | 33.29% | 99.82 | 10 | 105.85 / 108.69 | 53.87 |
| 250% | 2 optimized | Hidden | 5.02 | 0 | 0.31% | 0.17 | 0 | 92.44 / 92.44 | 43.77 |
| 250% | 2 control | Typing | 40.38 | 2167 | 200.07% | 847.03 | 90 | 119.77 / 126.30 | 52.21 |
| 250% | 2 control | Empty | 6.03 | 362 | 66.89% | 22.45 | 3 | 105.30 / 113.90 | 51.99 |
| 250% | 2 control | Result | 10.04 | 602 | 35.47% | 97.82 | 9 | 108.31 / 108.75 | 52.98 |
| 250% | 2 control | Hidden | 5.02 | 0 | 0.62% | 0.19 | 0 | 95.32 / 95.32 | 42.67 |

| Scale | Build | Typing PWS median by eight-query block |
| --- | --- | ---: |
| 200% | Control | 96.13 / 98.73 / 99.55 / 100.12 |
| 200% | Optimized | 96.32 / 98.31 / 99.72 / 99.56 |
| 250% | 1 control | 113.11 / 113.67 / 115.11 / 115.57 |
| 250% | 1 optimized | 117.70 / 119.86 / 121.20 / 122.09 |
| 250% | 2 optimized | 110.19 / 112.45 / 111.85 / 115.07 |
| 250% | 2 control | 116.41 / 119.37 / 121.61 / 121.98 |

## Interpretation

In the 250% runs, 448 edits per build gave a pooled submission P95 of
16.46 → 7.90 ms and a dispatch P95 of 9.26 → 2.00 ms. Accessory Present1
P99 fell from 8.72 to 2.14 ms. EndDraw P99 moved from 1.10 to 0.86 ms.
The 123 deferred attempts returned within 0.18 ms. Each was followed
by a full accessory paint. The median interval to that return was
16.13 and 15.59 ms respectively, up to 27.19 ms. The remaining long
accessory presents were ordinary full repaints.

The main full-paint ratio fell from 72.1% to 49.9%. At the largest
size it fell from 1,381/1,399 to 831/1,507. Fewer full surfaces and
less time in Present1 coincided with shorter input waits. These runs
do not separate the two changes' individual contributions.

The first control was unusually slow. Seventeen of its 21 edits over
16.67 ms occurred in the first eight measured queries. No edit in the
second control exceeded that threshold. Keep both pairs visible. In
the reverse pair P95 fell from 10.66 to 7.88 ms, while the maximum
rose from 16.53 to 16.84 ms. That optimized edit spent 12.46 ms waiting
for dispatch, overlapping a main-window Present1 for 9.92 ms.

At 250%, time-weighted typing CPU moved from 174.83% to 153.06%. The
first pair was essentially flat. Input peak PWS rose 7.21 MiB in pair 1
and fell 6.89 MiB in pair 2. Across both pairs, main submissions rose
from 4,297 to 4,523 and Go allocation from 1,674 to 1,735 MiB, with
176 → 190 collections. Go allocation per main frame moved from 399 to
393 KiB. Treat this as a latency optimization. The evidence does not
show a consistent reduction in memory or GC.

At native 200%, typing CPU in the single pair fell from 145.52% to
120.74%, with a 0.19 MiB lower peak PWS. Only three attempts needed
deferral. Empty-window CPU rose from 46.67% to 61.76% at similar frame
counts. Settled result CPU fell from 29.55% to 23.97%. All hidden samples
had zero main and auxiliary renders. These short runs do not test a
long-term memory trend.

## Final check

After the pairs, explicitly mark both buffers for repair if a partial
paint arrives immediately after a history reset. A separate 250% run
of the final build with the same temporary probes (PID 32480) is
excluded from the paired totals. All 224 edits reached a main submission
within 13.44 ms. Dispatch P95 was 1.68 ms and submission P95 was 7.21 ms.
Accessory EndDraw peaked at 1.97 ms and Present1 at 7.22 ms. All 64
busy returns in 2,026 accessory attempts were followed by a successful
full paint within 23.65 ms. Main Present1 peaked at 12.13 ms.

During 40.23 s of typing, Wox used 162.65% CPU and submitted 2,272 main
frames. Private working set was 114.39 MiB at the median and 120.45 MiB
at peak. Go allocated 866.50 MiB with 92 collections. Neither window
rendered in the final hidden sample.

Follow up on main-window presentation during the first few characters
before extending the nonblocking policy to any input-bearing surface.
