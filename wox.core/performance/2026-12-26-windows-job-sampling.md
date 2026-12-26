# Windows plugin resource sampling on WIN-155H-01

## Change

The [hidden CPU investigation](2026-12-26-windows-idle-breakdown.md)
found that collecting process names dominated the cost of the five-second
plugin resource check. [Job membership](../plugin/host/process_group_windows.go)
now uses the PIDs already supplied by Windows. Query the image and parent
of each accessible member on one handle, checking job membership again
in case the PID changed hands. No process cache, polling interval or
warning threshold change is needed.

The same build adjusts the [AppsFolder listener](../plugin/system/app/app_appsfolder_watch_windows.go).
A thread with a pre-existing COM apartment can keep it. Only successful
initialization calls are balanced with `CoUninitialize`. Registration and
message dispatch stay on one locked thread. The three-second coalescing
window and ten-minute fallback are unchanged.

## Setup

Compared `ce540d511` plus the local AppsFolder and directory retry changes
with the same tree plus the two changes above. Used Windows 11 build 26300,
Core Ultra 7 155H (22 logical processors), 32 GiB, AC power, one 1728 × 1085
display at 96 DPI, WARP and Go 1.27.3 amd64 with CGO. Used optimized isolated
builds with `sqlite_fts5,wox_automation,wox_ghostty` and the same
[replay counters and warm-up](2026-12-26-windows-appsfolder.md#method).
Each instance used a fresh copy of one snapshot with 699,161 and 2,567,611
NTFS rows. No debugger or profiler ran during replay.

After 40 seeded searches and 120 prefix edits, clear, wait three seconds,
hide and wait ten seconds. Sample Windows user and kernel CPU once per
second for 120 seconds. One logical core is 100%. Tree totals include the
supervisor and observed descendants. Short-lived processes may escape
sampling. Use the median of the last three one-second private working set
samples and final retained Go memory.

## Fresh-process replay

| Metric | Before | After |
| --- | ---: | ---: |
| Launcher / supervisor PID | 26300 / 31792 | 26784 / 20056 |
| Hidden tree and launcher CPU seconds | 2.734 | 2.734 |
| Tree CPU mean / median / max (%) | 2.28 / 0 / 28.13 | 2.28 / 0 / 23.42 |
| Tree CPU in successive 30 s windows (%) | 3.44, 2.60, 1.87, 1.20 | 3.02, 2.50, 2.29, 1.30 |
| Directory checks / AppsFolder refreshes | 8 / 0 | 12 / 0 |
| Widget calls / WASM starts | 16 / 4 | 17 / 5 |
| Private working set, launcher / tree (MiB) | 68.5 / 101.5 | 72.8 / 106.1 |
| Go retained / allocated (MiB) | 47.0 / 52.5 | 50.2 / 61.2 |

Both runs were quiet, indexed 1,201 apps, logged no Shell registration
error and returned calculator results after hiding. No sampled helper
accrued a measurable CPU delta. The extra directory pass and WASM start
confound both CPU and memory. No reduction in mean tree CPU was visible
in this pair. Neither window spans the ten-minute fallback.

All 120 prefix result counts matched. During prefix edits, mean / median /
maximum launcher CPU was 164 / 149 / 588% before and 167 / 166 / 491%
after. Two widget requests overlapped the second run and none overlapped
the first. These warm-ups do not establish an active-query change.

## Job lookup

In a temporary Windows Go test overlay, assign a live Node interpreter to
a job. An initial one-member assumption failed because Windows also included
`conhost.exe`. Compare **all** members, including names and parent PIDs,
on every call. Run 100 old lookups then 100 new ones in each of three
fresh jobs in PID 25552. Use QueryPerformanceCounter because the ordinary
timer returned zero for many fast calls. Both implementations returned
the same two records in every measured call.

| Run | Before median / p95 (ms) | After median / p95 (ms) | Allocated bytes per lookup, before / after |
| --- | ---: | ---: | ---: |
| 1 | 7.333 / 11.021 | 0.044 / 0.060 | 87,254 / 1,672 |
| 2 | 7.879 / 12.092 | 0.061 / 0.089 | 87,129 / 1,672 |
| 3 | 8.718 / 12.362 | 0.062 / 0.080 | 87,130 / 1,672 |

The median of the three medians fell by 99.2%. This measures only the
membership lookup. CPU and memory reads for each returned PID still run.

## Same-process comparison

In a separate temporary export, toggle only the job lookup in launcher
23940, supervisor 25508. Keep the COM fix and all regular schedules enabled.
After the same replay and ten-second wait, allow an additional 60 seconds
to pass the [early CPU burst](2026-12-26-windows-idle-breakdown.md#peak-after-the-search-replay).
Time four consecutive 60 s windows with no session input. Each window
included 12 lookups of two members. No AppsFolder refresh occurred.
Use QueryPerformanceCounter for elapsed time and QueryThreadCycleTime on
the pinned calling thread for direct cycles. Neither counter measures
whole-process CPU seconds.

| Lookup | Launcher / tree mean CPU (%) | Tree peak (%) | Total lookup ms / million cycles | Directory checks | Widget calls / WASM starts | Private MiB, launcher / tree | Go retained MiB |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Old | 2.14 / 2.14 | 21.89 | 177.31 / 512.84 | 4 | 9 / 3 | 65.3 / 98.2 | 46.5 |
| New | 1.90 / 1.93 | 15.63 | 2.33 / 6.95 | 8 | 8 / 2 | 66.8 / 99.8 | 47.7 |
| New | 1.28 / 1.38 | 21.89 | 2.46 / 7.45 | 4 | 8 / 2 | 67.6 / 100.7 | 48.0 |
| Old | 1.61 / 1.61 | 17.20 | 185.31 / 534.61 | 4 | 8 / 2 | 68.0 / 101.4 | 48.9 |

Keep the change. Over 24 lookups per implementation, mean elapsed time
fell from 15.11 to 0.20 ms and direct cycles fell 98.6%. Launcher CPU
fell from 1.87% to 1.59%. Tree CPU fell from 1.87% to 1.65% of one core
(0.22 percentage points, 11.8% relative). Median one-second CPU was zero
in each window. The last two minutes had equal task counts and differed
by 0.23 points. Memory trended up across both modes, including after
restoring the old lookup. The fresh-process working set difference did
not repeat with the mode switches. Keep tracking it in longer tests.

The short runs support a reduction in the cost of regular sampling.
Variation in file and widget activity limits the precision of the
whole-process estimate. No ETW trace or fresh Go CPU profile was used.

## Shell and lifecycle checks

The [watcher restart test](../plugin/system/app/app_appsfolder_windows_test.go)
ran twice per setup, on default threads and on threads explicitly initialized
as MTA. The listener delivered messages, released its window and preserved
the caller's apartment. A separate temporary test on this desktop sent
`SHCNE_UPDATEDIR` for the AppsFolder PIDL through `SHChangeNotify` after
registration on an MTA thread. The channel received the event in 5.45 ms
in one trial. This excludes the three-second debounce and enumeration.
No app was installed or removed.

The [host tests](../plugin/host/process_group_windows_test.go) checked
Node and Python helper names and parent PIDs, explicit breakaway, cleanup
and rejection of an unrelated PID. Resource warning and watchdog checks
passed. No threshold, helper lifetime or cleanup changes were required.
