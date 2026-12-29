# Motion paths and deformation on Windows

## Playback and memory

Use the shared WoxView layer recorder for eligible motion paths and short
deformations. Windows DirectComposition and macOS Core Animation read the
same sampled transforms and atlas cells. The image budget covers all cells
and padding, with a further 2 MiB limit for deformation pixels per recorded
scene. The cap excludes native texture copies and animation metadata.
Rebuilding at a different size or scale releases the previous reservation.
An oversized or unsupported scene takes the normal host path.

On WIN-155H-01, a synthetic 40 × 24 ribbon traveled along a curved path
and bent on a one-second loop. In a 220 × 100 logical Windows test window
at 250%, both initial frame callbacks submitted a layer scene. During 22
subsequent HWND captures, the ribbon was present every time. Its left edge
ranged from 57 to 379 physical pixels and its vertical extent from 12 to 28.
There were zero additional host frame callbacks and 1,056,000 bytes of
reserved image data. Desktop-region captures had missed the background
as well as the ribbon, so only the direct window samples are used here.
The sample demonstrates independent playback. It does not measure frame
pacing or macOS performance.

## Migrated Koi 1.14.0

The unmodified theme uses authored transform keys instead of the
`motionPath` property. Routed playback, independent fin outlines and
mirroring prevent moving the fish to a single linear compositor clock.
A 76 × 46 logical drawing at 250% would require about 5 MiB for just
one second at 60 distinct poses per second. Keep the last immutable
image for a synchronized group. Reuse it only while all bent vertices
and fin controls remain within half a source pixel of the retained pose.
Only the raster can lag by this tolerance. The animation clock, parent
transforms and routing continue to advance.

**Isolated drawing cost** | Reference | Reuse
--- | ---: | ---:
Median µs per paint | 146.79 | 78.93
New rasters per run | 2,842 | 1,196
Allocated bytes per paint | 47,343 | 20,392
GC cycles per run | 44–45 | 19–20
Image budget in use at the end, bytes | 277,248 | 277,248

A temporary replay expanded theme references and colors, kept the five
three-child fin and body groups and removed parent placement and routing.
It painted each group's full authored duration at identical 60 Hz timestamps,
3,514 paints per run, twice in ABBA order. The median fell 46.2%. This is
CPU-side drawing time and excludes window rendering, search and presentation.

## Whole launcher

WIN-155H-01, Windows 11 build 26300, Core Ultra 7 155H, WARP, 250%,
750 logical units wide, optimized Go 1.27.3 amd64 with CGO and
`sqlite_fts5,wox_automation`. Temporary instrumentation switched only pose
reuse within one executable. Both arms included the same concurrent renderer
changes. Each launch used fresh offline test directories and seeded motion,
without external plugins or personal settings. Four warm-up queries preceded
repeated seven-character searches, 70 ms between automation calls, 210 ms
before clearing and 310 ms after. CPU uses 100% per logical core. PWS is
sampled private working set. Allocation measures cumulative Go allocation,
including reclaimed objects.

Two 20-second blocks with a settled result per launch, after 12 seconds
with an empty search box. Pair 1 ran reference first. Pair 2 ran reuse first.

| Pair | Mode | Frames | CPU | New rasters | Image KiB/frame | Go KiB/frame | GC | Peak PWS MiB | End Go retained MiB |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | Reference | 2,440 | 39.32% | 2,490 | 54.25 | 190.67 | 46 | 109.45 | 50.95 |
| 1 | Reuse | 2,462 | 37.97% | 1,385 | 29.46 | 164.90 | 40 | 107.16 | 52.03 |
| 2 | Reference | 2,361 | 40.45% | 2,434 | 54.47 | 190.42 | 45 | 112.61 | 51.96 |
| 2 | Reuse | 2,409 | 42.47% | 1,394 | 30.12 | 164.94 | 41 | 109.70 | 52.34 |

New rasters per frame fell 43.9–44.9%, Go allocation per frame fell
13.4–13.5% and peak PWS fell 2.29–2.91 MiB. End Go retained grew by
0.38–1.08 MiB. Process CPU moved in opposite directions. All four hidden
five-second samples recorded zero frames and zero animated rasters.

### Typing

P95 runs from automation entry to the first render return after the text
callback. It excludes hardware input, IME processing and scanout.

| Pair | Mode | Characters | CPU | Go allocated MiB | GC | Median / peak PWS MiB | P95 ms |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | Reference | 56 | 190.63% | 218.31 | 24 | 121.43 / 125.27 | 23.03 |
| 1 | Reuse | 56 | 212.66% | 751.83 | 84 | 109.07 / 115.08 | 54.00 |
| 2 | Reference | 112 | 206.80% | 425.82 | 49 | 125.13 / 130.25 | 14.99 |
| 2 | Reuse | 112 | 188.13% | 414.49 | 47 | 113.03 / 117.05 | 16.15 |
| 3 | Reference | 112 | 180.09% | 428.17 | 47 | 114.80 / 117.90 | 10.27 |
| 3 | Reuse | 112 | 192.34% | 413.50 | 47 | 113.52 / 117.70 | 16.77 |

Pair 3 repeated just typing and empty search in the original launch order.
P95 increased in every separate-launch comparison. The first reuse run
also had a large allocation and GC spike, even though it generated fewer
rasters. The cause was not isolated. The allocation spike did not repeat
in either longer run. Keep the anomalous pair visible. In particular, the
peak PWS comparison alone would miss the input latency risk.

### Crossover checks

Two ABBA cycles in one process switched modes every eight queries.
Each mode received 224 measured characters. The reference and reuse
blocks generated 2,777 and 1,472 new images, allocated 830 and 804 MiB
and reached 126.69 and 125.12 MiB peak PWS respectively. Different
blocks covered different parts of the routed animation. Frame counts
varied from 475 to 551 per block, so use the fixed-timestamp replay
above to attribute drawing savings.

| Eight-query blocks | Reference | Reuse |
| --- | ---: | ---: |
| Entry to callback P95, ms | 18.69 | 41.95 |
| Callback to render return P95, ms | 15.93 | 16.00 |
| Entry to render return median, ms | 5.39 | 5.91 |
| Entry to render return P95, ms | 36.23 | 59.81 |

P95 values for different stages need not come from the same keystroke.
The largest difference arose before dispatch. Reuse blocks in the first
cycle had P95 of 51.30 and 67.20 ms, compared with 23.94 and 16.57 ms in
the second. Interleave shorter intervals to reduce the effect of launch
age and time-varying load.

A second 64-query run switched at the start of each query in an
ABBABAAB sequence repeated eight times (A is reference). Each of the
four query strings appeared eight times under each mode. Every eight-query
block took 8.35–8.62 seconds. The process counters span mixed blocks and
cannot be attributed to one mode. The 224 per-character timings per mode
can be separated.

| Interleaved queries | Reference | Reuse |
| --- | ---: | ---: |
| Entry to callback P95, ms | 4.89 | 3.67 |
| Callback to render return P95, ms | 7.04 | 6.70 |
| Entry to render return median, ms | 4.29 | 4.09 |
| Entry to render return P95, ms | 13.62 | 9.95 |

Keep bounded pose reuse for the repeatable reductions in drawing work
and allocation. The reversal with shorter intervals makes typing latency
inconclusive. Investigate UI queue delays separately before promising
faster input or lower whole-process CPU.
