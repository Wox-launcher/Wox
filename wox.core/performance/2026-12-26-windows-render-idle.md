# Windows renderer and periodic CPU on WIN-155H-01

The [end-to-end comparison](2026-12-26-windows-end-to-end.md) showed roughly
5% of one core while hidden. The B2 launcher alone consumed 6.39 CPU seconds
over 135 seconds. Its median one-second sample was zero. Peaks at seconds
14, 29, 44, 59 and 74 suggested a timer. The old build showed the same cadence.

## Setup

On 2026-12-26, replayed `ce540d511` on the same Windows 11 build 26300 laptop
(Core Ultra 7 155H, 16 cores / 22 logical processors, 32 GiB, AC power,
1728 × 1085 at 96 DPI). Used Go 1.27.3 amd64, CGO, optimized production-mode
builds with `sqlite_fts5,wox_automation,wox_ghostty` and the isolation described
in the linked comparison. Used fresh copies of one new snapshot. No changes
to the installed launcher, registry, driver settings or live profile.

Added temporary timers in exported copies only. Counted frames for every
window role, timed Direct2D commands and the final EndDraw / Present call,
and sampled process user plus kernel CPU outside the app. One core is 100%.
Command timers measure wall time on the submission path. They include waits
and do not measure individual GPU operations or asynchronous worker CPU.
The timings include the probes. Use comparisons within this experiment.

## Active renderer

After the first query, 40 warm-ups and a ten-second hide, ran the same
[80 searches with clears and 120 prefix edits](macos/workload.py) in each
process. All 200 per-edit row counts matched across these three launches.
No session input or dropped frames were reported in the search blocks.
These are single runs per variant, in the order shown. The renderer log
confirmed Intel hardware for PID 9832. The serial experiment used the
[D3D11 flag that prevents WARP worker creation](https://learn.microsoft.com/en-us/windows/win32/api/d3d11/ne-d3d11-d3d11_create_device_flag).

| Launcher metric | Serial WARP | Intel GPU | Default WARP |
| --- | ---: | ---: | ---: |
| Supervisor / launcher PID | 34744 / 20144 | 10188 / 9832 | 21692 / 23204 |
| Search with clear, seconds | 9.87 | 7.98 | 7.90 |
| First result p50 / p95 (ms) | 32.21 / 47.11 | 19.15 / 48.19 | 19.08 / 49.88 |
| CPU ms per search including clear | 85.9 | 62.1 | 253.1 |
| CPU mean / median / max (%) | 69.7 / 62.7 / 209.1 | 62.3 / 50.4 / 168.5 | 256.4 / 219.5 / 716.2 |
| Frames submitted / full | 494 / 480 | 493 / 483 | 487 / 480 |
| Mean native time per frame (ms) | 8.66 | 3.13 | 3.52 |
| Private working set / commit (MiB) | 89.7 / 151.3 | 163.8 / 231.2 | 102.9 / 171.1 |
| Go retained after block (MiB) | 53.0 | 54.2 | 53.2 |
| Prefix, seconds | 11.18 | 9.94 | 10.32 |
| First result p50 / p95 (ms) | 32.38 / 41.51 | 22.17 / 30.60 | 24.98 / 34.13 |
| Complete p50 / p95 (ms) | 34.23 / 74.73 | 22.24 / 68.13 | 25.10 / 69.17 |
| CPU ms per edit | 121.2 | 101.8 | 152.6 |
| CPU mean / median / max (%) | 130.2 / 127.1 / 345.8 | 122.9 / 130.4 / 278.6 | 177.5 / 171.2 / 605.9 |
| Frames submitted / full | 452 / 448 | 473 / 463 | 471 / 462 |
| Mean native time per frame (ms) | 7.28 | 1.49 | 2.54 |
| Private working set / commit (MiB) | 100.6 / 164.0 | 175.6 / 245.1 | 112.2 / 182.6 |
| Go retained after block (MiB) | 54.7 | 57.5 | 54.8 |
| Hidden 46 s, private working set / commit (MiB) | 65.3 / 119.9 | 149.7 / 218.0 | 71.0 / 127.3 |
| Hidden 46 s, Go retained (MiB) | 46.0 | 46.1 | 46.5 |
| Hidden CPU mean / median / max (%) | 5.4 / 0.0 / 62.6 | 4.8 / 1.6 / 42.3 | 5.8 / 1.6 / 71.9 |

Means weight elapsed time. Median and peak CPU use intervals between edits or
hidden seconds, so short samples can be noisy. Active memory uses block medians.
Hidden memory uses the final three one-second samples. GPU memory outside the
process counters was not measured.

Keep WARP as the default for now. Hardware saved 75% of launcher CPU time
per search with clear and 33% per prefix edit, but cost another 79 MiB of
private working set and 91 MiB of commit after hiding. Serial WARP increased
median first-result latency by 13 ms on searches with clear. Neither change
removed the periodic idle peaks.

Two places to investigate independently in the [native renderer](../ui/runtime/internal/window/renderer_windows.cpp):

- With clears, 125,333 convex polygon calls occupied 861 of 1,712 ms of
  native time. There were zero such calls in the prefix block. Each call
  builds a Direct2D path. [Widget line charts](../ui/widgetview/series.go)
  emit a quadrilateral per segment. Check reuse or batching with pixel tests
  for gaps, joins, translucency and fractional scale before changing geometry.
- During prefix edits, 470 floating material calls occupied 662 of 1,198 ms.
  The material path flushes earlier draws before reading the backdrop.
  Separate the flush from the blur effect before attributing all that time to
  blur. Check whether full repaints can be avoided when the backdrop is stable.

## Hidden CPU

PID 31864 (supervisor 31952) ran the search blocks, then three Settings
cycles followed by consecutive hidden windows. The diagnostic switch skipped
only the 15-second [AppsFolder tick](../plugin/system/app/app.go) and left
initial indexing and the ordinary app-directory watcher running. Windows
detected session input in the first 90 seconds. Keep that period as context.
The next two windows had no detected input.

| Period | Launcher CPU mean / median / max (%) | Tree mean (%) | AppsFolder calls | Desktop frames | Widget calls / WASM starts |
| --- | ---: | ---: | ---: | ---: | ---: |
| Normal, 90 s, mixed use | 5.21 / 1.56 / 34.4 | 5.26 | 6 | 5 | 11 / 3 |
| Skip AppsFolder, 60 s | 2.47 / 0.0 / 40.5 | 2.50 | 0 | 2 | 8 / 2 |
| Resume AppsFolder, 45 s | 5.03 / 1.56 / 40.7 | 5.03 | 3 | 1 | 8 / 3 |

The three consecutive 30-second launcher means in the first block were
4.53%, 6.25% and 4.84%. No launcher frame was submitted in any hidden
window. Eight desktop frames occupied 11.9 ms of native wall time in 195 s.
The [Shell enumeration](../plugin/system/app/app_appsfolder_windows.go)
held its caller for 2.30 seconds across the three resumed calls. The calling
thread accrued just 0.14 CPU seconds. A separate probe in PID 23204 measured
1.20 seconds of **process** CPU during three enumerations over 46 seconds,
including 0.92 seconds through obtaining the collection count. That interval
can include other threads. Treat the skip / resume difference as the better
estimate of avoidable CPU. The log showed no AppsFolder inventory changes.

### Restoring only AppsFolder

In a fresh WARP process (launcher 10308, supervisor 11836), replayed 40
warm-ups, cleared the query, waited three seconds, hid the launcher, disabled
AppsFolder polling and waited another 40 seconds. Each step below kept the
previous switches in effect. Directory change events remained enabled. Only
the first window had session input.

| Period | Launcher CPU mean / median / max (%) | Tree mean (%) | Shell calls | Directory fallback ticks | [Periodic batches](../plugin/periodic.go) | Widget calls / WASM starts |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Skip AppsFolder, 60 s, mixed use | 2.40 / 0.00 / 31.2 | 2.45 | 0 | 2 | 9 | 8 / 2 |
| Also skip directory fallback, 60 s | 1.12 / 0.00 / 14.1 | 1.12 | 0 | 0 | 9 | 8 / 2 |
| Also skip scheduled plugin and widget batches, 60 s | 0.99 / 0.78 / 4.7 | 1.02 | 0 | 0 | 0 | 0 / 0 |
| Restore only AppsFolder, 45 s | 3.54 / 0.00 / 42.2 | 3.61 | 3 | 0 | 0 | 0 / 0 |

Restoring polling added 2.59 percentage points of one core across the tree,
close to the 2.53 points in the first experiment. Launcher peaks at seconds
4, 19 and 34 coincided with the polling cadence. The process used 1.28 CPU
seconds during the three Shell calls, of which 0.94 s had already elapsed
by the time the collection count was available. No launcher frames were
submitted. Each window had two desktop frames.

The two 30-second directory ticks spanned only 0.17 s of process CPU in
the first minute. Input and variation in scheduled work confound that
comparison. Skipping periodic batches changed the tree mean by just 0.10
points in one pair of minutes. The residual 1.02% remains unattributed.

Prioritize testing coalesced Shell change notifications with a slower safety
poll. Keep initial enumeration and verify installation and removal of Store
apps and PWAs without shortcuts, including recovery from missed events.
The 15-second poll predates this optimization series. These switches were
diagnostic only. Keep the directory fallback and periodic scheduler until
longer quiet runs isolate their individual costs.

The [notification follow-up](2026-12-26-windows-appsfolder.md) measures
the production change and checks delivery during directory reconciliation.

### Profile checks

Windows pprof charged blocked GetMessage, WaitForSingleObject and completion
port calls to `runtime.cgocall`. Use the OS deltas above for magnitude.
These separate runs identify call paths only. No system-wide ETW trace was taken.

- Hidden PID 31864 with polling produced 118.90 s of samples over 36.03 s
  versus 2.58 s of process CPU. AppsFolder appeared under the app watcher
  with 2.44 s cumulative.
- Hidden PID 30332 with polling paused produced 215.58 s of samples over
  60.03 s versus 2.38 s of process CPU. Session input was detected.
  Remaining paths included widget refresh, plugin host resource sampling
  and fallback directory checks.
- Prefix PID 4300 produced 39.80 s of samples in 10.32 s versus 20.81 s
  of process CPU. Flat samples included 33.83 s in `runtime.cgocall` and
  0.51 s in `runtime.tryDeferToSpanScan`. Cumulative paths included query
  finalization (3.31 s), plugin icon conversion (2.43 s), native rendering
  (1.33 s) and file-name scanning (0.92 s). The paths overlap.
