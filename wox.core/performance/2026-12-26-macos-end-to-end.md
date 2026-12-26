# macOS end-to-end baseline on MBP-M3Max-01

**Question** — What changed for a real profile across the entire optimization
series, starting immediately before Settings and onboarding moved out of process?

## Scope

- Compare `dfa7839a6` with `fe73a9b2e` on **MBP-M3Max-01**. The alias refers to
  one physical MacBook Pro, model Mac15,11, Apple M3 Max (10 performance and
  4 efficiency cores), 36 GiB RAM. macOS 27.3 (26C62), arm64, 3456 × 2234
  built-in Retina display, AC power, Go 1.26.5. Earlier measurements without
  a machine label do not enter this comparison.
- Follow the [same-machine replay](macos/README.md) with a single frozen
  snapshot, 43,447 restored file entries, 290 applications, 12 homepage and
  5 desktop widget instances, both surfaces enabled. Each process received a
  new private copy. The existing development launcher ran outside the measured
  trees. Its developer API port was occupied and Safari bookmarks were
  unavailable. Ordinary network and scheduled plugin activity could vary.
- Both programs used the normal bootstrap and supervisor, identical optimized
  automation builds and measurement counters. They ran sequentially after a
  preflight of each executable. Startup here measures a new process with warm
  system caches. The timings include local RPC and polling. They differ from
  the [in-process first submission timings](2026-12-26-macos-input-submission.md).
- The launcher is included in the tree totals. CPU is in units of one core.
  Memory is physical footprint in MiB. Observed maxima can miss short-lived
  spikes. A sampled tree CPU delta can miss helpers that start or exit between
  observations. Go allocations are cumulative bytes allocated by the launcher
  over the stated interval.

## What changed

- The measured trip from a warm show request through a calculator result fell
  from **76.29 to 59.08 ms** at p50 and from 89.52 to 70.66 ms at p95. Each
  build contributed 24 wakes. Both launch orders favored the newer build.
  Startup also improved in these samples, but two launches per version do
  not establish a cold-start distribution.
- During 160 searches with clears per build, first result p50 dropped from
  12.83 to 8.24 ms. Tree CPU per cycle went from 81.49 to 47.36 ms. The
  launcher's allocations fell from 5,567 to 4,231 KiB per cycle. The comparisons
  matched row counts on every input within each pair. Totals varied across
  pairs, so keep both orders in the record.
- Continuous input improved less, especially at the tail. For 240 prefix
  edits per build the first result p95 went from 20.54 to 18.18 ms and
  completion p95 from 30.22 to 28.80 ms. B2 reported **261 dropped frames**
  versus 186 in A2 while the first pair moved the other way (154 to 23).
  Reduced drawing can contribute to lower CPU. This series cannot establish
  smoother presentation or equate a dropped frame to a lost query.
- Time to the Settings search field on first open increased from 80.7 to
  261.8 ms on average. The first close left an extra **37.39 and 32.13 MiB** in the old
  trees versus **1.50 and 0.73 MiB** in the new trees one second later.
  All six opens in B had an additional descendant gone at the closed sample.
  The new launcher also started this phase smaller. Use the within-cycle
  delta to evaluate isolation, separate from the total difference between
  revisions.
- At 135 seconds hidden the mean launcher footprint fell from 111.5 to 96.5 MiB,
  and the tree fell from 162.8 to 142.8 MiB. At that checkpoint the supervisor
  averaged 13.7 MiB in A and 8.6 MiB in B. The difference between paired tree
  checkpoints ranged from 9.9 to 30.1 MiB. Keep this spread alongside the mean.
- No WASM initialization began in either measured search block in any run.
  This replay does not reproduce the [earlier cancellation storm](2026-12-26-macos-widget-reentry.md).
  Hidden widget provider calls rose from 12 to 16 per process. WASM starts
  stayed at 9–10. These counts cannot establish network traffic.
- The hidden tree averaged 1.39% and 1.57% CPU in A, 2.29% and 1.26% in B.
  Only B1 sampled additional descendants during the 135 seconds. Its
  tree reached 396.8 MiB with nine processes while the other three runs
  had three at every hidden sample. A single idle reading can miss bursts.
  The direction of the CPU change did not repeat.

## Six-minute background check under mixed use

A separate pair ran the same workload once per revision using the same
binaries and snapshot, with 360 seconds hidden. Keep the full measurements
below for context. **Exclude this pair from controlled idle comparisons.**
The computer was also in use. Screenshot activity in the regular Wox log
overlapped the extra process observed during the second run. A separate
instance's own descendants would normally be outside the measured tree.
A timing match does not identify the fourth process or establish causality.

| MBP-M3Max-01, 360 seconds | A | B |
| --- | ---: | ---: |
| Supervisor / launcher PID | 26658 / 26659 | 27310 / 27311 |
| CPU, launcher / tree (% of one core) | 1.19 / 1.24 | 1.41 / 4.69 |
| Footprint at 45 s, launcher / tree (MiB) | 119.2 / 172.5 | 87.5 / 132.6 |
| Footprint at 180 s, launcher / tree (MiB) | 103.9 / 154.6 | 87.5 / 133.7 |
| Footprint at 360 s, launcher / tree (MiB) | 104.3 / 155.1 | 101.5 / 146.6 |
| At peak tree footprint, launcher / tree (MiB) | 157.7 / 212.7 | 91.9 / 571.1 |
| Widget provider calls / WASM starts | 33 / 30 | 34 / 19 |
| Launcher Go allocation (MiB) / GC cycles | 332.7 / 58 | 193.1 / 46 |

In B, 30 samples between seconds 188 and 219 included four processes instead
of three. The peak occurred at second 198. Intervals with four processes at
both ends covered 28 seconds and accounted for 71% of observed tree CPU time.
The last sample of a process can precede its actual exit. No interval has
been subtracted or reclassified as a clean idle control. Neither six-minute
run establishes hours-long stability.

The original probe preserved process counts and totals only. Subsequent
runs retain per-PID names, parentage, CPU and physical bytes in local JSON.
The driver also flags hardware input and suppresses the combined summary
for mixed use. No such signal was captured retroactively for this series.

## Four primary runs

Treat these as observations on the named machine. Use the same inputs on an
unattended Mac before turning any of these numbers into a regression threshold.
The rows labeled clear cover search with homepage return, and prefix covers
continuous typing. Memory and CPU pairs show launcher / process tree. Every
individual first result and completion refers to the retained UI state.

| Combined metric | A | B |
| --- | ---: | ---: |
| Startup to verified input, mean (ms) | 1263.7 | 1151.9 |
| Wake p50 / p95 (ms) | 61.65 / 73.70 | 47.41 / 57.81 |
| Wake through result p50 / p95 (ms) | 76.29 / 89.52 | 59.08 / 70.66 |
| Clear p50 / p95 (ms) | 22.92 / 31.26 | 16.17 / 19.52 |
| clear first result p50 / p95 (ms) | 12.83 / 20.46 | 8.24 / 12.47 |
| clear median (MiB) | 172.5 / 229.4 | 116.3 / 167.7 |
| clear CPU (%) | 91.25 / 91.26 | 56.18 / 56.19 |
| clear launcher KiB per input | 5567 | 4231 |
| prefix first result p50 / p95 (ms) | 10.56 / 20.54 | 8.99 / 18.18 |
| prefix median (MiB) | 176.8 / 233.4 | 122.9 / 174.2 |
| prefix CPU (%) | 120.28 / 120.30 | 62.54 / 62.55 |
| prefix launcher KiB per input | 7358 | 5935 |
| First Settings open, mean (ms) | 80.7 | 261.8 |
| First close, mean tree change (MiB) | +34.8 | +1.1 |
| End of idle, mean checkpoint (MiB) | 111.5 / 162.8 | 96.5 / 142.8 |

| Metric | A1 | B1 | B2 | A2 |
| --- | ---: | ---: | ---: | ---: |
| Supervisor / launcher PID | 24685 / 24686 | 25396 / 25397 | 25843 / 25844 | 26121 / 26122 |
| Hardware input during run / hidden | unknown / unknown | unknown / unknown | unknown / unknown | unknown / unknown |
| Launch to automation ready (ms) | 1165.5 | 1132.8 | 1008.5 | 1165.2 |
| Launch to verified input (ms) | 1260.8 | 1215.5 | 1088.3 | 1266.6 |
| At startup (MiB) | 145.0 / 242.9 | 105.9 / 466.5 | 106.8 / 180.1 | 147.4 / 534.7 |
| First search, first / complete (ms) | 36.5 / 111.1 | 36.9 / 127.3 | 33.5 / 57.6 | 41.6 / 75.0 |
| Wake p50 / p95 (ms) | 61.22 / 67.30 | 47.75 / 60.32 | 46.12 / 52.24 | 61.65 / 81.79 |
| Wake through calculator result p50 / p95 (ms) | 74.20 / 80.91 | 59.59 / 84.04 | 55.60 / 66.28 | 76.67 / 96.46 |
| Clear to empty input and submission p50 / p95 (ms) | 22.22 / 23.46 | 15.60 / 19.48 | 16.36 / 22.94 | 26.55 / 36.13 |
| Warm homepage (MiB) | 140.5 / 435.5 | 102.4 / 394.9 | 101.7 / 395.2 | 150.9 / 450.8 |
| clear first result p50 / p95 (ms) | 11.67 / 15.28 | 7.99 / 10.83 | 8.39 / 13.48 | 15.17 / 21.77 |
| clear complete p50 / p95 (ms) | 11.67 / 15.28 | 7.99 / 10.83 | 8.39 / 13.48 | 15.17 / 21.77 |
| clear nonempty / total rows | 80 / 2521 | 80 / 2521 | 80 / 1879 | 80 / 1879 |
| clear submitted / dropped frames | 341 / 81 | 338 / 3 | 479 / 12 | 498 / 72 |
| clear CPU (%) | 87.65 / 87.67 | 56.57 / 56.58 | 55.80 / 55.81 | 94.72 / 94.73 |
| clear CPU per input (ms) | 76.90 / 76.91 | 47.68 / 47.69 | 47.02 / 47.03 | 86.07 / 86.07 |
| clear launcher KiB per input / GC | 5016 / 58 | 3800 / 48 | 4663 / 57 | 6117 / 69 |
| clear median (MiB) | 162.5 / 219.4 | 113.0 / 164.5 | 117.5 / 169.0 | 178.8 / 235.4 |
| clear sampled peak (MiB) | 181.7 / 435.6 | 125.0 / 394.9 | 124.7 / 395.2 | 207.1 / 450.8 |
| prefix first result p50 / p95 (ms) | 10.94 / 21.58 | 9.35 / 18.20 | 8.57 / 17.77 | 10.02 / 19.77 |
| prefix complete p50 / p95 (ms) | 10.94 / 30.22 | 9.35 / 28.80 | 8.57 / 27.31 | 10.02 / 29.16 |
| prefix nonempty / total rows | 120 / 14275 | 120 / 14275 | 120 / 12349 | 120 / 12349 |
| prefix submitted / dropped frames | 370 / 154 | 317 / 23 | 183 / 261 | 433 / 186 |
| prefix CPU (%) | 130.11 / 130.13 | 70.44 / 70.46 | 54.61 / 54.63 | 110.22 / 110.23 |
| prefix CPU per input (ms) | 84.77 / 84.78 | 43.69 / 43.69 | 33.78 / 33.79 | 70.09 / 70.10 |
| prefix launcher KiB per input / GC | 7399 / 91 | 5959 / 72 | 5910 / 78 | 7317 / 90 |
| prefix median (MiB) | 167.7 / 224.2 | 122.9 / 174.1 | 123.0 / 174.4 | 184.5 / 241.1 |
| prefix sampled peak (MiB) | 183.4 / 239.9 | 133.9 / 185.1 | 138.5 / 190.0 | 208.6 / 265.2 |
| clear provider calls / WASM starts | 0 / 0 | 0 / 0 | 0 / 0 | 0 / 0 |
| prefix provider calls / WASM starts | 0 / 0 | 1 / 0 | 1 / 0 | 0 / 0 |
| widgets provider calls / WASM starts | 1 / 0 | 2 / 1 | 1 / 0 | 1 / 0 |
| idle provider calls / WASM starts | 12 / 9 | 16 / 9 | 16 / 9 | 12 / 10 |
| Homepage after five seconds (MiB) | 149.2 / 205.8 | 106.1 / 321.2 | 105.9 / 321.7 | 158.3 / 382.1 |
| Settings opens (ms) | 80.6, 46.6, 48.5 | 264.0, 266.2, 271.4 | 259.7, 241.6, 278.3 | 80.8, 31.3, 47.4 |
| First close, tree change (MiB) | +37.39 | +1.50 | +0.73 | +32.13 |
| Settings before (MiB) | 157.8 / 214.4 | 98.4 / 149.6 | 96.8 / 148.2 | 167.3 / 224.0 |
| Settings active (MiB) | 214.7 / 271.2 | 98.6 / 221.9 | 96.5 / 220.7 | 223.9 / 280.5 |
| Settings closed (MiB) | 159.0 / 215.6 | 98.6 / 149.9 | 96.5 / 147.9 | 168.0 / 224.6 |
| Settings close 1, 2, 3 tree (MiB) | 215.6, 214.4, 217.3 | 149.9, 149.6, 150.2 | 149.0, 147.7, 147.9 | 224.0, 224.6, 225.2 |
| Transient descendants per Settings cycle | 0, 0, 0 | 1, 1, 1 | 1, 1, 1 | 0, 0, 0 |
| Hidden through 10 s (MiB) | 110.3 / 166.8 | 94.7 / 145.9 | 92.2 / 143.6 | 122.4 / 179.0 |
| Hidden through 30 s (MiB) | 110.5 / 163.4 | 93.6 / 141.4 | 91.4 / 139.2 | 119.5 / 172.7 |
| Hidden through 45 s (MiB) | 98.4 / 151.4 | 95.0 / 142.9 | 93.5 / 141.4 | 125.9 / 179.1 |
| Hidden through 135 s (MiB) | 101.8 / 153.1 | 96.7 / 143.2 | 96.4 / 142.4 | 121.2 / 172.5 |
| At hidden tree peak (MiB) | 160.8 / 217.3 | 106.0 / 396.8 | 108.1 / 155.9 | 168.7 / 225.3 |
| Processes at hidden tree peak | 3 | 9 | 3 | 3 |
| Hidden CPU (%) | 1.35 / 1.39 | 2.04 / 2.29 | 1.22 / 1.26 | 1.53 / 1.57 |
| Hidden CPU after 45 s (%) | 1.10 / 1.15 | 2.23 / 2.58 | 1.03 / 1.08 | 1.22 / 1.27 |
| Hidden launcher allocations (MiB) / GC | 122.5 / 19 | 127.6 / 25 | 83.4 / 16 | 145.9 / 23 |
| First wake after idle (ms) | 80.55 | 46.11 | 59.92 | 82.51 |
| Calculator after idle (ms) | 19.15 | 18.18 | 17.57 | 19.84 |
