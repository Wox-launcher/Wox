# Windows hidden CPU after directory retries on WIN-155H-01

## Setup

Repeated the [AppsFolder replay](2026-12-26-windows-appsfolder.md#method)
after the [directory retry change](2026-12-26-windows-app-retries.md).
Used `ce540d511` plus both local app changes on AC power, Windows 11 build
26300, Core Ultra 7 155H (22 logical processors), 32 GiB, 1728 × 1085 at
96 DPI, WARP and Go 1.27.3 amd64. The optimized isolated builds used CGO,
`sqlite_fts5,wox_automation,wox_ghostty` and the replay counters. Each launch
used a fresh copy of one snapshot with two NTFS indexes (699,161 and
2,567,611 rows). No changes to the live profile or plugin settings.

After the same warm-up and prefix edits, hide the launcher, wait ten
seconds and ensure the app change feed has started. Use Windows user
plus kernel time sampled every second. One logical processor is 100%.
The tree includes the supervisor and observed child processes. Short-lived
helpers can escape sampling. Mark windows with any session input as mixed.
The launcher remained hidden throughout each window.

## Replay without per-task timing

Windows reported no input in either quiet run. All three runs indexed
1,201 apps, reported no Shell registration error and performed zero
AppsFolder refreshes while hidden. They cover the interval between
ten-minute fallbacks. Each returned a calculator result after the test.

| 120 s hidden | Prior notification build | Current, mixed | Current, quiet |
| --- | ---: | ---: | ---: |
| Launcher / supervisor PID | 15140 / 1188 | 14304 / 31016 | 33852 / 21548 |
| Launcher / tree CPU seconds | 2.141 / 2.172 | 4.500 / 4.531 | 2.672 / 2.688 |
| Launcher / tree CPU mean (%) | 1.78 / 1.81 | 3.75 / 3.78 | 2.23 / 2.24 |
| Tree CPU median / maximum over 1 s intervals (%) | 0 / 32.77 | 1.56 / 32.77 | 0 / 28.05 |
| Successive 30 s tree means (%) | 1.82, 2.71, 1.25, 1.46 | 2.87, 7.65, 3.18, 1.41 | 2.08, 3.23, 1.61, 2.03 |
| Widget calls / WASM starts | 16 / 4 | 16 / 4 | 17 / 5 |
| Go allocation (MiB) / GC cycles | 48.7 / 10 | 76.3 / 17 | 54.5 / 11 |

In the current quiet run the launcher accounted for 99.4% of tree CPU.
The observed Node process used 16 ms. Windows recorded no CPU delta in
68 of 120 one-second buckets. Seven seconds above 10% accounted for 46%
of tree CPU. Both quiet runs peaked in second 48. The two sets of four
ordinary directory checks fell in seconds 58 and 118 in the current run.
The 0.43-point difference from the earlier result includes different
plugin schedules and background activity. This comparison cannot establish
a regression from the retry change.

## Diagnostic method

A separate export added switches, frame and call counts, process cycle
counts and thread cycle counts on pinned calls. Switches affect only the
diagnostic process. Keep the directory change feed running. Restore all
switches and allow seven seconds for overdue work before timing again.
The runs are sequential. Plugin deadlines, file activity and input can
vary. Differences between successive windows are approximate.

The diagnostic launch logged `0x80010106` (COM apartment mismatch) in
[WatchExtraApps](../plugin/system/app/app_appsfolder_watch_windows.go).
This instance fell back to the ten-minute timer. The timer did not fire
during the measurements. Check for this startup failure separately when
testing notification delivery.

### Consecutive windows in launcher 30636, supervisor 25556

Each pause includes the previous ones. Only the first window had input.

| Window | Launcher / tree CPU (%) | Directory checks | Resource samples | Periodic batches | Widget calls / WASM starts | Go allocation (MiB) |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| All tasks, 120 s, mixed | 3.09 / 3.12 | 8 | 24 | 19 | 17 / 5 | 71.1 |
| Pause directory fallback, 60 s | 1.41 / 1.48 | 0 | 12 | 9 | 8 / 2 | 21.3 |
| Also pause plugin resource samples, 60 s | 1.17 / 1.22 | 0 | 0 | 9 | 8 / 2 | 16.0 |
| Also pause remaining host checks, 60 s | 1.22 / 1.25 | 0 | 0 | 9 | 8 / 2 | 17.5 |
| Also pause periodic batches, 60 s | 0.65 / 0.70 | 0 | 0 | 0 | 0 / 0 | 5.8 |
| Restore all tasks, 60 s | 1.93 / 1.98 | 4 | 12 | 9 | 8 / 2 | 26.2 |

No launcher frames were submitted. Each quiet minute had two desktop
frames. The restored minute used 2.34% then 1.51% launcher CPU in its
two halves. A single window cannot resolve small differences.

- Pausing [periodic batches](../plugin/periodic.go) reduced tree CPU by
  0.55 percentage points. In the restored minute the process used 313 ms
  of CPU during nine batches. Eight [homepage refreshes](../plugin/widgets.go)
  included one chart widget group (109 ms of process CPU during the group),
  six now-playing groups (78 ms total) and one world clock. WASM loading
  and scheduled work can run outside the group callback.
- Pausing [resource sampling](../plugin/process_resources.go) reduced
  tree CPU by 0.26 points. Pausing the remaining watchdog work gave no
  further improvement. After restoration, 12 samples in 60 s consumed
  16.0% of launcher cycles on the sampling thread. The nested
  [job member lookup](../plugin/host/process_group_windows.go) took a
  [system process snapshot](../util/processmemory/process_memory_windows.go)
  every time. Those snapshots used 15.2% of launcher cycles, about 95%
  of the direct sampling cost.
- Four [directory checks](../plugin/system/app/app.go) in the restored
  minute took 158 ms wall time in total. Direct thread cycles were 11.7%
  of the launcher total. The process used 156 ms of CPU across those
  windows, equivalent to 0.26 points for a minute. The first 120 s
  included mixed use, so the first two rows overstate the apparent saving.

Thread cycle shares are estimates. Process CPU during a callback can
include unrelated threads. Nested and concurrent intervals overlap.
Do not add these figures or equate elapsed time with CPU.

### Profile cross-check

In a separate 35 s window the launcher used 2.03 CPU seconds. Windows
Go pprof recorded 127.62 s of samples including blocked message and
directory waits. Use the profile for paths only. These included WASM
module loading, widget refresh, host sampling and File Search's dirty
queue, subtree reads and column updates. The allocation profile difference
was empty, so allocation totals above use Go runtime counters.

### File Search follow-up

Repeated with a fresh copy and extra probes in launcher 30336, supervisor
11072. Shell registration logged no error. The first minute with all
tasks had input and used 2.97% tree CPU. It included eight directory
checks, 12 host samples, nine periodic batches and 14 incremental runs.

With the four pauses above in effect, a quiet minute used 0.495% tree
CPU (0.443% launcher) with 12 [dirty queue](../util/filesearch/scanner.go)
flushes that ran incremental jobs. The scanner thread spent 114 ms in
those calls, accounting for 13.6% of launcher cycles directly. Pausing
the dirty timer while leaving change collection active gave 0.208% tree
CPU in the next quiet minute. Go allocation fell from 3.14 to 0.51 MiB.
The 0.29-point difference includes workers and other variation. It
depends on actual filesystem activity. Pausing this work delays search
updates and is only suitable for a disposable profile.

In the next quiet minute tree CPU was 0.36%. Additional probes to pause
USN polling and NTFS replay saw no callbacks in either of the preceding
minutes. The difference gives a sense of noise at low CPU. Neither path
can be credited with a saving. The system appearance check ran 60 times
and used about 2% of remaining launcher cycles in this last window.

### Peak after the search replay

Repeated the warm-up in launcher 21632, supervisor 17732. With all tasks
enabled and no input, started pprof after 42 seconds of hidden sampling
and stopped it 11 seconds later. Second 48 again stood out at 37.5% in
the profiled run. The full 11 seconds used 625 ms of launcher CPU with
no WASM starts, GC cycles, frames, directory checks or AppsFolder calls.
One now-playing refresh, three host samples and one incremental job
overlapped only a small part of that CPU time. The profiler attributed
almost all samples to native calls, including long waits.

In a separate launch (25552, supervisor 29972) paused periodic work,
host checks, directory fallback and the dirty timer immediately before
sampling. Used Windows thread time deltas without pprof. This 54 s run
had session input and averaged 1.24% tree CPU. Seconds 48 and 49 still
used 328 ms of launcher CPU. About 203 ms ran on the initial thread
(`WinMainCRTStartup`), 109 ms on a thread starting in `ntdll` and 16 ms
on a Go worker. No launcher frames were submitted. Thread entry points
do not identify the active native function. The source of this burst
remains open. It did not recur at second 108 in the quiet 120 s replay.

## Decision

Keep the production schedules unchanged. The clearest targeted experiment
is to sample the host job's PIDs without enumerating the whole system for
names on every tick. Check PID reuse, child attribution and warning
latency. Also measure the benefit and freshness cost of deferring expensive
homepage refreshes while hidden. To identify the burst, capture native
on-CPU stacks around seconds 45–51 of the replay. No system-wide trace
was collected. Verify the intermittent Shell registration failure
separately from CPU work.

The [job sampling follow-up](2026-12-26-windows-job-sampling.md) measures
direct job member queries and checks Shell delivery on an existing MTA.
