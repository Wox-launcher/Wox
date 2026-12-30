# Animated theme memory after integration on macOS

Mixed queries showed no consistent regression. Across six launches the
active median went from 90.64 to 89.68 MiB. Within each process, subtract
the cleared warm baseline from the cleared footprint after 50 queries.
The median increase fell from 1.33 to 0.72 MiB. The highest sample rose by
2.81 MiB. That run already used 87.19 MiB before the timed blocks, about
5 MiB above the other two merged runs.

**Watch idle memory.** The merged launcher was higher after hiding in all
three pairs, by 0.27, 0.44 and 7.92 MiB. The median across launches rose
1.22 MiB. After 16 settings cycles the settled median rose from 74.56 to
77.39 MiB. Relative to the same PID's hidden baseline, settings added
3.27 and 6.05 MiB before integration and 5.59 and 1.20 MiB after.
The absolute gap warrants tracking. The incremental cost varied in both
directions. This short replay cannot establish a leak or identify a native
owner. If the gap persists, compare native allocator and image residency
at identical hidden checkpoints alongside Go heap profiles.

## Replay conditions

MBP-M3Max-01, Mac15,11, M3 Max, 36 GiB, macOS 27.3 (26C62), arm64,
3456 × 2234 built-in Retina display at 2× on AC. Both revisions include
the file preview change. Compare the local branch before integration
(`b26836688`) with `6607a5c48`, including the intervening upstream changes.
Use Go 1.26.5 with `sqlite_fts5,wox_automation,wox_ghostty`, optimized
development builds, `GODEBUG=memprofilerate=131072`, no debugger or
supervisor. Each run uses a fresh isolated profile with holiday effects,
onboarding and telemetry off. Copy one newly warmed cache to all runs.
All 240 application cache entries hit and 291 apps were indexed.

Reconstruct the [matched workload](2026-12-29-woxview-morph-memory.md#final-matched-replay)
using the [automation client](macos/workload.py). The previous temporary
driver and cache snapshot were unavailable. Use the same Koi and Inkstone
1.13.0 artwork and seed playback with 42 through temporary build overlays.
Keep real calculator and settings results. Replace completed Wox and
readme results with numbered rows sharing a subtitle and an SVG icon.
Check counts on each query and window bounds on held inputs.

After startup wait 5 s, show for 1.5 s and run two calculator playback
cycles. Warm up with 40 queries, hold the four inputs, then measure five
blocks of ten queries. Use seeds 1–7 and the original 140/70 ms pacing.
Sample the launcher's `ri_phys_footprint` every 80 ms during each block.
Use the median of block medians for active memory and the largest observed
sample for the peak. Sample visible checkpoints three times 200 ms apart
and hidden checkpoints at 10, 12 and 14 s. Use the median at each checkpoint
and then the median across processes. No forced GC or working set trims.

## Mixed queries

The table lists the six processes in execution order. The last pair repeated
the settings check in reverse order. All six contribute to the summary,
with 15 measured blocks per revision. Changes use unrounded samples.

| Launcher footprint (MiB) | Before | Merged | Change |
| --- | ---: | ---: | ---: |
| Before warm-up | 77.70 | 77.24 | -0.47 |
| Held 1 row | 86.14 | 85.85 | -0.30 |
| Held 31 rows | 99.74 | 99.83 | +0.09 |
| Held 63 rows | 99.64 | 99.50 | -0.14 |
| Held 6 rows | 96.42 | 95.64 | -0.78 |
| Cleared after warm-up | 83.25 | 82.14 | -1.11 |
| Active | 90.64 | 89.68 | -0.96 |
| Highest observed | 104.88 | 107.69 | +2.81 |
| Cleared after 50 | 85.30 | 82.25 | -3.05 |
| Hidden | 70.27 | 71.49 | +1.22 |

Cleared checkpoints start after warm-up and held inputs. Each row follows
one launcher PID. Active is the median of its five block medians in MiB.

| Revision | PID | Active | 0 | 10 | 20 | 30 | 40 | 50 | Hidden |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Before | 70033 | 90.64 | 83.25 | 85.75 | 87.03 | 86.36 | 84.14 | 85.50 | 71.22 |
| Merged | 70258 | 87.92 | 82.14 | 82.89 | 79.83 | 81.55 | 81.92 | 82.25 | 71.49 |
| Merged | 70439 | 87.05 | 80.97 | 80.06 | 80.47 | 81.42 | 81.42 | 81.69 | 70.70 |
| Before | 70529 | 85.13 | 80.13 | 80.38 | 80.52 | 80.61 | 81.31 | 81.45 | 70.27 |
| Merged | 70608 | 93.94 | 87.19 | 87.42 | 87.81 | 87.05 | 88.22 | 89.39 | 76.50 |
| Before | 70792 | 90.99 | 84.49 | 85.02 | 83.42 | 85.13 | 85.33 | 85.30 | 68.58 |

The sampler collected 439 active readings before and 448 after integration.
Active Go HeapAlloc moved from 22.32 to 21.39 MiB and Go retained
memory from 45.43 to 44.31 MiB. Hidden HeapAlloc moved from
15.18 to 15.33 MiB. The total footprint also includes native
memory and allocator effects.

## Settings lifecycle

After hidden sampling, verify a separate helper starts and exits on every
cycle. Sample the launcher 1.0, 1.2 and 1.4 seconds after each group, then
after another 10, 12 and 14 seconds. All 64 helper processes exited.

| Revision | PID | 1 close | 6 closes | 11 closes | 16 closes | Settled MiB |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Before | 70033 | 77.91 | 81.47 | 85.08 | 88.66 | 74.49 |
| Merged | 70258 | 73.42 | 83.56 | 83.67 | 86.39 | 77.08 |
| Merged | 70608 | 80.53 | 90.95 | 89.36 | 87.05 | 77.70 |
| Before | 70792 | 71.47 | 82.35 | 83.53 | 85.16 | 74.63 |

## Responsiveness

Block medians for query completion moved from 11.42 to 11.63 ms,
first input from 12.93 to 14.39 ms and CPU from 60.6% to
51.2% of one core. Median show to presentation was 32.48 vs
26.78 ms across six shows per revision. Median block p95 frame work
was 4.37 vs 4.68 ms. All 2,899 and 2,984 recorded frames stayed
within 16.67 ms. This replay sums snapshot, layout, drawing,
accessibility and native encoding, excluding presentation waits. Renderer
drop counters include coalescing and totaled 251 vs 242.
