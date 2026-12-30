# Memory spikes while scrolling image-heavy lists on Windows

**Decision** — Coalesce ordinary paints when two WARP presents are still
outstanding. Use linear sampling for display-sized whole images on WARP.
In two optimized comparisons the peak private working set fell by about
182 MiB (71%). Both builds reported 7.2 MiB of renderer resources at the
end of the scroll blocks. Reducing the image cache would miss the queue.

## Live observation

WIN-155H-01, NUC14RVS-B, Core Ultra 7 155H, 32 GiB, Windows 11 build
26300, Go 1.27.3 windows/amd64. The desktop spanned 7040 × 2880 physical
pixels. The launcher occupied 800 × 566 logical units at 250%. No battery
was reported. Only the Wox process is included. Exclude helpers and DWM.

PID 21616 ran revision `4889ba39d`, `all=-N -l` with
`sqlite_fts5,wox_automation,wox_ghostty` and 512 KiB heap sampling.
Observe an existing session without restarting it. Sample private working
set and Go memory every 500 ms. In the last three samples before the
scroll burst, private working set was 164.1–164.8 MiB. It peaked at
305.7 MiB and settled near 227 MiB with the list still visible. Go
retained memory (Sys minus HeapReleased) was 95.0 MiB just before the
burst and 103.8 MiB at the process peak. The two slowest native encodes
took 565 and 654 ms, each with one texture upload and no bitmap creation.
After hide the working set returned to 114–115 MiB at 45–49 seconds.
No sustained leak was established. The live session included other work
and periodic heap captures. The queue depth below comes from the replay.

## Isolated replay

Use optimized Go tests at `376422cc4` with `-tags sqlite_fts5` and
`_NO_DEBUG_HEAP=1`. A temporary Go overlay exercised the production
renderer and theme painter on a hidden HWND with a waitable DirectComposition
swap chain. No plugin, service or user profile is needed. Use the same
Koi & Inkstone 1.15.0 drawing with PCG seeds 10 and 20 for each process.

1. Resize to 2000 × 1415 physical pixels, scale 2.5. Draw a synthetic list
   of 27 rows, 56 logical units tall, up to ten per frame. Use one 80 × 80
   raster at 28 × 28 logical units, two labels and four labeled image
   badges per row. Source widths are 228, 421, 168 and 140 physical pixels,
   height 55. Destination widths are 91, 168, 67 and 56 logical units,
   height 22. Include a blurred toolbar and an animated selection.
2. Warm 120 frames at 16 ms per request. Run two more 120-request blocks.
   In each block move 42 logical units per step down and back to zero
   across 48 steps, targeting 6 ms per moving frame, then 16 ms at rest.
   Advance the animation by 1/60 second per request. Repaint the list
   during movement and the selected strip at rest. On deferral, simulate
   the pending wake with the next request and repair both buffers.
3. Read private working set after each attempt and sample again 250 ms
   after each block. Poll the DXGI signal after submission. Measure wall
   time from the queue check through native render and presentation for
   submitted frames. This excludes widget construction and physical scanout.

| Order and PID | Warm MiB | Peaks MiB | After 250 ms MiB | Max pending | Submissions per block | P95 ms | Worst ms |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Final 28896 | 65.5 | 75.3 / 75.6 | 72.9 / 70.0 | 2 | 108 / 101 | 3.84 / 4.53 | 6.73 |
| Before 33512 | 67.1 | 248.5 / 255.0 | 151.6 / 171.5 | 32 | 120 / 120 | 49.47 / 52.25 | 1634 |
| Before 27136 | 73.0 | 253.6 / 257.4 | 153.9 / 167.5 | 32 | 120 / 120 | 49.60 / 45.81 | 1497 |
| Final 28000 | 60.8 | 70.5 / 72.5 | 68.7 / 69.4 | 2 | 108 / 100 | 4.33 / 4.69 | 5.95 |

Last sampled process CPU time went from 15.4–16.1 to 4.6–5.4 seconds
including startup. Peak private commit went from 362–367 to 146–160 MiB
at 20 ms polling. End-of-run Go retained memory was 41.6–41.7 versus
39.8–39.9 MiB. The native heap shrank from 95–101 to 18 MiB.

## Tradeoffs and controls

In exploratory runs, changing only exact-size images to nearest-neighbor
still reached 32 outstanding presents and a 1.1 s stall. Linear sampling
within one physical pixel alone reached 21 pending presents and 165 MiB.
A two-frame limit alone with a 2 ms recheck peaked at 84 MiB but submitted
only 79 of 120 requests per block. Combining the changes kept more frames.
The earlier [animation replay](2026-12-29-windows-woxview.md) had fewer
images and did not establish a benefit from nearest-neighbor sampling.

The [renderer](../ui/runtime/internal/window/renderer_windows.cpp) keeps
cubic sampling for larger resizes, rotations and atlas regions. A one-pixel
size discrepancy can slightly soften edges. The [queue check](../ui/runtime/internal/window/window_windows.go)
can defer an intermediate paint until a later tick. Keep the 50 ms escape
for missing signals. The hidden replay did not measure actual DWM wake
timing, interactive query latency or the first show after hidden cleanup.
Recheck those with a visible launcher on the next normal restart.
