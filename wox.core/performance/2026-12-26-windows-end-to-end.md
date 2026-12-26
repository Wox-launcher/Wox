# Windows end-to-end comparison on WIN-155H-01

## Findings

In both launch orders the largest improvement came when returning to the
homepage between searches. Each pair matched result counts for all 80 searches
and all 120 prefix edits. Matching counts cannot verify ranking. Windows
`GetLastInputInfo` indicated session input during A1's hidden interval. Neither
search block detected input in any run. Following the Mac replay's mixed-use
rule, keep the two comparisons separate and use only A2 and B2 for idle.

| Metric, change from A to B | A1 → B1 | A2 → B2 |
| --- | ---: | ---: |
| Search with clear, first result p50 | −58.3% | −56.8% |
| Search with clear, first result p95 | −3.4% | −16.2% |
| Search with clear, tree CPU time per input | −24.5% | −23.2% |
| Search with clear, launcher Go allocation per input | −48.5% | −49.1% |
| Prefix, first result p50 | −14.7% | −12.4% |
| Prefix, first result p95 | −7.1% | +5.6% |
| Prefix, completion p95 | −34.5% | −33.0% |
| Prefix, tree CPU time per input | −34.8% | −28.0% |
| Prefix, launcher Go allocation per input | −21.8% | −19.4% |

- The clear blocks recorded 20 and 30 WASM starts in A and zero in both B
  runs. This is consistent with the [widget refresh change](2026-12-26-macos-widget-reentry.md).
  Prefix edits also used less CPU despite zero WASM starts in all four runs.
  Both workloads submitted fewer frames in B. The counters reported zero drops
  throughout. They do not measure display smoothness.
- Warm wake through calculator result improved by 8.7 and 7.2 ms at p50.
  Wake alone had mixed results. Startup to verified input took 840 and 121 ms
  longer in B. Two launches per build are insufficient for a cold-start estimate.
- Settings took 202 and 231 ms longer to open the first time. All six B opens
  had one extra descendant gone at the closed sample. One second after the
  first close, tree private working set grew by 35–39 MiB less than in A,
  relative to the pre-open sample. This advantage narrowed after idle cleanup.
- At 135 seconds, tree private working set fell from 112.75 to 102.55 MiB
  in the quiet pair. Private commit fell from 257.35 to 244.15 MiB.
  Tree CPU rose from 4.24% to 4.76% of one core during that interval, with
  13 versus 19 widget provider calls. One pair cannot establish a long-term
  idle trend. Check Settings startup and longer hidden periods separately
  before setting budgets.

The [Windows follow-up](2026-12-26-windows-render-idle.md) compares native
renderers and isolates the periodic CPU peaks in the hidden launcher.

## Setup

- Compared `dfa7839a6` (A, before the Settings and onboarding helpers) with
  `fe73a9b2e` (B) in A1, B1, B2, A2 order on 2026-12-26. This is the same
  revision range as the [Mac comparison](2026-12-26-macos-end-to-end.md).
  It spans several changes and cannot isolate an individual commit.
- WIN-155H-01 ran Windows 11 Pro build 26300 on AC power with a Core Ultra 7
  155H (16 cores, 22 logical processors), 32 GiB RAM and one 1728 × 1085
  desktop at 96 DPI. The recorded configuration stayed constant. Both trees
  used Go 1.27.3 windows/amd64, CGO, the same staged dependencies, the default
  WARP renderer and optimized builds with `sqlite_fts5,wox_automation,wox_ghostty`
  and `-X wox/util.ProdEnv=true -H windowsgui`.
- Each normal bootstrap, supervisor and launcher used a separate copy of one
  local snapshot. Both executables were preflighted. The profile contained
  11 homepage and 2 desktop widgets with both surfaces enabled. Three chart
  widgets started 39 seconds old. All runs indexed 1,201 apps. The Windows
  file index service was running. The two current NTFS base generations
  contained 699,161 and 2,567,611 rows in the seed and all four copies.
  Those counts exclude journal changes. The generic SQLite restore logged
  zero rows, which does not measure the NTFS index.

## Reproduction and scope

Use [the same workload](macos/workload.py) and [measurement hooks](macos/prepare.py)
as the Mac replay. The local Windows driver used read-only SQLite backups,
copied both column directories and skipped filesystem junctions. In both
exported trees it also suppressed self-update, autostart writes, protocol and
browser registration and Windows crash-handler registration. Normal plugin
activity continued. The test used private named pipes and a separate Windows
job per launch. No search results were executed.

Each run included a first search, 40 warm-ups, a 10-second hide, 12 wakes with
calculator results, 80 searches with clears and 120 prefix edits. After five
seconds on the homepage, open and close Settings three times, sample one second
after each transition, hide for 135 seconds and wake once more. Preserve the
original query seeds, waits and 3 ms polling interval. Query timing measures
the first current result in retained UI state and includes RPC and scheduling.
A wake requires an input node and a submitted frame. A clear requires empty
text and a fresh submission. Neither establishes when pixels reached the screen.

The external sampler read Windows process counters for job members after each
edit and once per hidden second. CPU sums user and kernel time, with one logical
processor equal to 100%. CPU time per input includes concurrent work across
cores. Short-lived processes between samples can be missed. The tree includes
the launcher, supervisor and observed descendants. It excludes the system file
index service. Go allocations cover the launcher only.

## Per-run results

Pairs show launcher / process tree unless labeled otherwise. Memory here is
private working set in MiB. Idle checkpoints use the last three one-second
samples through each deadline. Percentiles use nearest rank. A search with
clear measures response latency from entering the query. Its CPU window also
includes clearing and the wait before the next input.

| Metric | A1 | B1 | B2 | A2 |
| --- | ---: | ---: | ---: | ---: |
| Supervisor / launcher PID | 30184 / 13844 | 12568 / 22052 | 13100 / 16240 | 17328 / 23564 |
| Session input during run / hidden | yes / yes | no / no | no / no | no / no |
| Launch to automation ready (ms) | 2645.0 | 3091.0 | 3008.5 | 3156.0 |
| Launch to verified input (ms) | 2810.4 | 3650.1 | 3753.1 | 3632.3 |
| At startup (MiB) | 128.7 / 141.2 | 159.8 / 216.9 | 157.2 / 214.3 | 163.0 / 222.1 |
| First search, first / complete (ms) | 182.0 / 485.3 | 118.7 / 357.8 | 219.3 / 335.0 | 216.1 / 490.0 |
| Wake p50 / p95 (ms) | 79.69 / 92.29 | 74.88 / 94.64 | 79.58 / 101.97 | 79.35 / 86.12 |
| Wake through calculator result p50 / p95 (ms) | 100.67 / 126.65 | 91.97 / 109.41 | 92.68 / 121.29 | 99.84 / 113.36 |
| Clear to empty input and submission p50 / p95 (ms) | 34.57 / 49.82 | 46.32 / 58.31 | 35.23 / 57.01 | 35.34 / 49.41 |
| Warm homepage (MiB) | 100.9 / 268.3 | 110.7 / 276.0 | 104.5 / 266.8 | 109.8 / 262.4 |
| Search with clear first result p50 / p95 (ms) | 44.87 / 51.60 | 18.73 / 49.86 | 19.58 / 50.12 | 45.31 / 59.80 |
| Search with clear complete p50 / p95 (ms) | 45.64 / 52.63 | 18.73 / 49.86 | 19.58 / 50.12 | 45.31 / 59.80 |
| Search with clear nonempty / total rows | 80 / 2261 | 80 / 2261 | 80 / 2261 | 80 / 2261 |
| Search with clear submitted / dropped frames | 519 / 0 | 431 / 0 | 428 / 0 | 518 / 0 |
| Search with clear CPU (%) | 326.94 / 328.07 | 289.92 / 290.86 | 274.73 / 275.67 | 304.88 / 306.00 |
| Search with clear CPU per input (ms) | 396.68 / 398.05 | 299.41 / 300.39 | 286.13 / 287.11 | 372.27 / 373.63 |
| Search with clear launcher KiB per input / GC | 8327 / 97 | 4289 / 57 | 4291 / 58 | 8430 / 99 |
| Search with clear median (MiB) | 108.5 / 150.1 | 109.8 / 146.9 | 105.2 / 142.9 | 114.8 / 155.8 |
| Search with clear sampled peak (MiB) | 112.7 / 268.0 | 114.2 / 276.5 | 107.8 / 269.4 | 119.4 / 270.1 |
| Prefix first result p50 / p95 (ms) | 27.33 / 34.78 | 23.30 / 32.30 | 23.51 / 33.53 | 26.85 / 31.77 |
| Prefix complete p50 / p95 (ms) | 30.01 / 106.21 | 23.30 / 69.59 | 23.51 / 70.87 | 30.50 / 105.78 |
| Prefix nonempty / total rows | 120 / 10685 | 120 / 10685 | 120 / 10685 | 120 / 10685 |
| Prefix submitted / dropped frames | 648 / 0 | 472 / 0 | 472 / 0 | 633 / 0 |
| Prefix CPU (%) | 271.65 / 271.92 | 201.49 / 201.49 | 200.73 / 200.73 | 249.57 / 249.84 |
| Prefix CPU per input (ms) | 264.58 / 264.84 | 172.66 / 172.66 | 172.14 / 172.14 | 238.93 / 239.19 |
| Prefix launcher KiB per input / GC | 9107 / 126 | 7122 / 103 | 7163 / 106 | 8884 / 122 |
| Prefix median (MiB) | 113.5 / 151.4 | 117.2 / 150.1 | 111.9 / 144.4 | 118.1 / 156.4 |
| Prefix sampled peak (MiB) | 121.3 / 159.2 | 126.2 / 159.1 | 118.8 / 151.3 | 127.1 / 165.3 |
| Search with clear provider calls / WASM starts | 18 / 20 | 0 / 0 | 0 / 0 | 27 / 30 |
| Prefix provider calls / WASM starts | 1 / 0 | 2 / 0 | 1 / 0 | 1 / 0 |
| Homepage provider calls / WASM starts | 2 / 1 | 3 / 1 | 4 / 2 | 2 / 1 |
| Hidden provider calls / WASM starts | 14 / 5 | 19 / 6 | 19 / 5 | 13 / 4 |
| Homepage after five seconds (MiB) | 100.6 / 265.5 | 106.7 / 265.6 | 99.8 / 259.4 | 102.6 / 259.0 |
| Settings opens (ms) | 159.4, 73.5, 66.3 | 361.1, 282.2, 301.0 | 412.2, 298.0, 317.5 | 181.3, 72.1, 70.1 |
| First close, tree change (MiB) | +51.16 | +11.80 | +13.64 | +48.92 |
| Settings before (MiB) | 151.8 / 189.7 | 109.1 / 142.0 | 108.5 / 141.0 | 152.0 / 190.2 |
| Settings active (MiB) | 158.8 / 196.7 | 113.2 / 186.9 | 109.4 / 182.0 | 161.9 / 200.2 |
| Settings closed (MiB) | 156.3 / 194.2 | 110.3 / 143.2 | 109.4 / 141.9 | 161.0 / 199.3 |
| Settings close 1, 2, 3 tree (MiB) | 189.7, 195.8, 194.2 | 151.4, 142.0, 143.2 | 146.0, 141.0, 141.9 | 190.2, 199.3, 199.4 |
| Transient descendants per Settings cycle | 0, 0, 0 | 1, 1, 1 | 1, 1, 1 | 0, 0, 0 |
| Hidden through 10 s (MiB) | 117.7 / 155.7 | 102.1 / 135.0 | 91.3 / 124.0 | 119.2 / 157.2 |
| Hidden through 30 s (MiB) | 75.0 / 113.0 | 75.5 / 108.6 | 70.0 / 102.7 | 73.5 / 111.4 |
| Hidden through 45 s (MiB) | 74.8 / 112.8 | 77.1 / 110.2 | 72.9 / 105.7 | 73.8 / 111.7 |
| Hidden through 135 s (MiB) | 83.9 / 121.3 | 73.7 / 106.9 | 69.3 / 102.5 | 75.4 / 112.8 |
| At hidden tree peak (MiB) | 156.3 / 194.2 | 114.1 / 147.0 | 110.3 / 143.0 | 168.5 / 206.4 |
| Processes at hidden tree peak | 4 | 4 | 4 | 4 |
| Hidden CPU (%) | 5.15 / 5.39 | 5.51 / 5.53 | 4.73 / 4.76 | 4.09 / 4.24 |
| Hidden CPU after 45 s (%) | 4.93 / 5.17 | 4.72 / 4.76 | 4.22 / 4.24 | 3.85 / 3.96 |
| Hidden launcher allocations (MiB) / GC | 111.7 / 19 | 83.8 / 19 | 65.5 / 16 | 91.7 / 14 |
| First wake after idle (ms) | 90.81 | 96.06 | 101.57 | 95.88 |
| Calculator after idle (ms) | 26.26 | 23.99 | 15.55 | 34.49 |

## Windows memory counters

Values in MiB show launcher / tree. Total working set includes shared pages
which can appear in multiple processes. Private commit includes nonresident
allocations. Active blocks use medians. Each Settings sample is one second
after closing.

| Metric | A1 | B1 | B2 | A2 |
| --- | ---: | ---: | ---: | ---: |
| Search with clear, total working set | 257.1 / 360.1 | 258.1 / 355.6 | 253.9 / 351.7 | 262.9 / 365.4 |
| Search with clear, private commit | 179.0 / 308.8 | 179.0 / 300.5 | 173.1 / 294.9 | 186.8 / 316.7 |
| Prefix, total working set | 265.5 / 365.0 | 268.3 / 361.8 | 262.7 / 356.0 | 268.7 / 368.5 |
| Prefix, private commit | 185.9 / 310.5 | 193.1 / 309.3 | 181.8 / 296.9 | 192.2 / 317.7 |
| Settings close 1, private commit | 213.7 / 338.4 | 183.5 / 299.7 | 186.4 / 301.5 | 214.8 / 340.2 |
| Settings close 2, private commit | 236.3 / 360.9 | 173.8 / 290.0 | 181.5 / 296.6 | 240.8 / 366.3 |
| Settings close 3, private commit | 236.2 / 360.8 | 175.0 / 291.2 | 182.4 / 297.5 | 240.8 / 366.2 |
| Hidden 45 s, total working set | 188.3 / 287.8 | 189.2 / 283.0 | 185.2 / 278.7 | 187.0 / 286.4 |
| Hidden 45 s, private commit | 130.5 / 255.2 | 132.6 / 248.9 | 128.3 / 243.8 | 129.3 / 254.7 |
| Hidden 135 s, total working set | 198.3 / 297.3 | 186.4 / 280.3 | 181.9 / 275.9 | 189.2 / 288.1 |
| Hidden 135 s, private commit | 141.9 / 265.7 | 131.6 / 248.3 | 127.7 / 244.1 | 132.3 / 257.3 |
| Supervisor private working set at 135 s | 11.2 | 7.2 | 7.2 | 11.4 |
