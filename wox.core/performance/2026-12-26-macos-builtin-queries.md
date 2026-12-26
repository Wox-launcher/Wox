# macOS built-in query audit

**Decision** — Investigate shared per-job work before changing matching rules. No plugin, scheduler or SDK
behavior changed. On 383 local inputs, 19 built-ins and a result-alias job were scheduled per ordinary
search. Of 7,277 built-in jobs, 5,846 (80.3%) delivered no rows. Matching all plugins in parallel makes
the last completion important. Summing their elapsed times overstates user-visible latency.

- **File Search** finished last 101 times in the development configuration and 97 times in production mode.
  In the development run it averaged 2.39 ms inside the plugin itself. **App** finished last 96 times
  in development and 23 in production mode. App averaged 1.00 ms matching and 1.40 ms finalizing results.
  Both return useful rows often. Preserve their recall.
- **WPM** finished last on 30 of 120 growing prefixes, rising to 34 in production mode. Check
  [store lookup and result creation](../plugin/system/wpm/wpm.go) separately from full-string searches.
- **Shell and Folder** seldom returned rows. Check the [saved-command lookup](../plugin/system/shell/shell.go)
  and [favorites lookup](../plugin/system/folder/folder.go) on misses. Converter returned zero rows on
  the first 339 samples and 24 on the additional 44. Keep unit expressions in the benchmark.
- Selection and Plugin Installer have very short method bodies on global text. Their [selection](../plugin/system/selection.go)
  and [package](../plugin/system/plugin_installer.go) routes need distinct coverage. Web Search and AI Chat
  provided fallback rows on 22 live requests. Browser results depend on foreground context.

## Live results and isolated job timings

The live debug Wox retained its normal permissions and active sessions. A hit means one or more exported
non-group rows from that plugin, including aliases or fallback. These are result appearances, not clicks.
The largest response contained 210 rows under a cap of 1,000. Live latencies are medians of seven recent-window
P50 and P95 readings from [Doctor](../plugin/query_metrics.go), each covering the latest 32 jobs.
Those windows may include intervening user activity. They are separate from pooled percentiles.

The isolated builds used the same settings and indexes with additional timing probes. Direct hits count
jobs delivering one or more rows before fallback. The task interval starts in the scheduled goroutine
and ends just before decrementing the completion counter. It includes preparation, plugin execution,
normalization and delivery, excluding time waiting for a debounce timer. Last counts use the exact final
counter decrement, development / production. Every global plugin below ran 383 times in each timed replay.
All time columns here are milliseconds. Rows are sorted by development mean.

| Plugin | Live hits / 383 | Live P50 / P95 | Direct hits / 383 | Mean | P50 | P95 | Max | Last D / P |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| FileSearch | 316 (82.5%) | 19.4 / 30.5 | 316 | 4.30 | 3.23 | 6.13 | 75.81 | 101 / 97 |
| App | 250 (65.3%) | 19.2 / 29.7 | 250 | 3.46 | 2.84 | 7.41 | 14.82 | 96 / 23 |
| Converter | 24 (6.3%) | 12.7 / 21.6 | 24 | 2.58 | 2.24 | 5.63 | 7.63 | 16 / 19 |
| WPM | 182 (47.5%) | 13.8 / 25.5 | 182 | 2.58 | 2.24 | 5.21 | 9.11 | 24 / 38 |
| Indicator | 213 (55.6%) | 14.6 / 27.3 | 207 | 2.56 | 2.29 | 5.30 | 9.15 | 19 / 37 |
| WindowManager | 63 (16.4%) | 12.4 / 24.0 | 63 | 2.54 | 2.30 | 4.98 | 8.43 | 15 / 25 |
| Sys | 207 (54.0%) | 13.3 / 24.8 | 206 | 2.48 | 2.22 | 4.84 | 8.53 | 25 / 23 |
| Shell | 2 (0.5%) | 12.5 / 22.4 | 2 | 2.40 | 2.19 | 4.92 | 9.88 | 12 / 11 |
| URL | 21 (5.5%) | 12.8 / 23.3 | 21 | 2.35 | 1.91 | 4.92 | 22.10 | 13 / 14 |
| Menus | 48 (12.5%) | 10.4 / 24.4 | 141 | 2.34 | 1.85 | 3.98 | 107.61 | 8 / 0 |
| Folder | 1 (0.3%) | 11.8 / 20.2 | 1 | 2.30 | 1.94 | 5.08 | 7.96 | 10 / 9 |
| WebSearch | 22 (5.7%) | 10.9 / 21.5 | 0 | 2.25 | 1.97 | 5.46 | 8.56 | 10 / 16 |
| Calculator | 17 (4.4%) | 11.8 / 26.8 | 17 | 2.19 | 1.98 | 4.51 | 8.01 | 6 / 13 |
| Color | 0 (0.0%) | 11.6 / 23.5 | 0 | 2.19 | 1.88 | 4.90 | 7.62 | 6 / 15 |
| PluginInstaller | 0 (0.0%) | 10.1 / 24.7 | 0 | 2.17 | 1.83 | 5.06 | 7.94 | 5 / 13 |
| BrowserBookmark | 139 (36.3%) | 12.9 / 27.4 | 0 | 2.13 | 1.79 | 5.16 | 7.99 | 7 / 10 |
| MediaPlayer | 5 (1.3%) | 12.6 / 26.1 | 1 | 2.10 | 1.81 | 4.77 | 9.48 | 5 / 11 |
| Browser | 0 (0.0%) | 12.2 / 24.3 | 0 | 2.02 | 1.78 | 3.98 | 7.61 | 5 / 9 |
| Selection | 0 (0.0%) | 10.4 / 23.4 | 0 | 1.66 | 1.60 | 3.09 | 6.49 | 0 / 0 |

The isolated macOS process lacked permission to read the live browser bookmark source. The running
app had indexed 265 bookmarks. Use the live hit column for that plugin. The foreground app and browser
extension connection also affect Menus, Browser, Media Player and Window Manager. The live debug build
registers two additional smoke fixtures. Both were excluded from the isolated builds and the report.

## Where time and allocations went

The next table separates synchronous plugin calls (µs) from host result finalization (ms). The production
columns measure the entire job in ms. The last column gives hits and last finishes on the separate 120
growing prefixes. Allocation estimates cover Go stacks containing the plugin's own Query method (KiB per
invocation). They exclude separate workers, native memory and host processing. A dash means no sample.
Small values are noisy. These are allocation volumes, not retained memory.

| Plugin | Query mean µs | Query P95 µs | Finalize mean ms | Prod mean ms | Prod P95 ms | KiB | Prefix hits / last |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| FileSearch | 2392.32 | 4249.21 | 0.62 | 4.59 | 6.43 | 196.30 | 120 / 27 |
| App | 1003.19 | 1977.21 | 1.40 | 2.23 | 5.75 | 329.19 | 120 / 24 |
| Converter | 643.43 | 3075.92 | 0.79 | 3.09 | 6.20 | 44.22 | 0 / 0 |
| WPM | 185.69 | 506.21 | 1.14 | 2.10 | 5.97 | 74.31 | 113 / 30 |
| Indicator | 175.75 | 480.50 | 1.06 | 2.69 | 6.36 | 48.31 | 115 / 9 |
| WindowManager | 578.36 | 2892.88 | 0.73 | 3.03 | 6.25 | 39.26 | 70 / 3 |
| Sys | 326.05 | 1013.42 | 0.86 | 1.90 | 5.93 | 35.13 | 112 / 2 |
| Shell | 606.51 | 2770.46 | 0.57 | 2.92 | 5.84 | 10.68 | 0 / 0 |
| URL | 162.10 | 25.58 | 0.88 | 2.61 | 6.15 | 2.15 | 28 / 8 |
| Menus | 658.00 | 666.58 | 0.32 | 0.90 | 2.05 | 42.34 | 108 / 9 |
| Folder | 371.34 | 2155.00 | 0.64 | 2.61 | 6.14 | 5.54 | 6 / 3 |
| WebSearch | 10.67 | 10.42 | 0.91 | 2.64 | 6.18 | 1.78 | 0 / 1 |
| Calculator | 34.88 | 10.29 | 0.95 | 2.45 | 6.22 | 1.46 | 0 / 0 |
| Color | 0.72 | 1.12 | 0.82 | 2.34 | 6.20 | 0.02 | 0 / 0 |
| PluginInstaller | 0.37 | 0.62 | 0.94 | 2.42 | 6.18 | – | 0 / 1 |
| BrowserBookmark | 0.66 | 0.88 | 0.86 | 2.40 | 6.19 | – | 0 / 1 |
| MediaPlayer | 1.81 | 1.96 | 0.84 | 2.75 | 6.24 | 0.34 | 0 / 0 |
| Browser | 1.41 | 3.46 | 0.72 | 2.66 | 6.19 | <0.01 | 0 / 2 |
| Selection | 0.28 | 0.46 | 0.28 | 0.35 | 1.13 | – | 0 / 0 |

[Finalization](../plugin/manager.go) prepares default actions before iterating the rows. A second
instrumented replay recorded 6,511 [homepage hash reads](../setting/homepage.go) during initial batch
preparation on 383 inputs, exactly 17 per input. 5,221 were for empty batches. In production mode
5,234 of 6,511 initial reads belonged to empty batches. App made another 26 and 21 reads respectively
after its job ended. Both runs had zero read errors.
For empty jobs in the second development run, the median plugin body took 4.8 µs, the median job 1.93 ms
and the median homepage read 0.18 ms when present. The latter includes SQLite waits.

The Go allocation profile attributed approximately 278 KiB and 4,035 allocated objects per global input
to that lookup across all jobs. The CPU profile sampled 17.80 s over 25.10 s. Top flat owners were
runtime.cgocall (11.13 s), memclrNoHeapPointers (1.34 s) and rawsyscalln (0.81 s). Cumulative time was
3.93 s in queryForPlugin, 1.98 s in finalization, 1.55 s preparing default actions and 1.54 s under
GetHomepageVisibleHashes. Nested times overlap. No native CPU attribution is implied.

**First-batch timing.** 369 of 383 development searches delivered their first nonempty batch at completion.
154 last jobs returned no rows. Of these, 149 coincided with first delivery at completion, including
21 fallback cases. For the other 128, the gap between the final nonempty job ending and all jobs ending
was 0.38 / 3.08 ms (P50 / P95). In production mode, 163 of 354 completion-first searches with direct
rows had this empty tail, with a gap of 1.10 / 4.49 ms. These are observed intervals, not predicted savings.

**Next experiment.** Skip default-action preparation for an empty result slice while preserving the layout,
empty state, context and lifecycle. Then compare one immutable homepage snapshot per query with the existing
per-job reads. Check pinned status, homepage membership, action ordering, user settings and query cancellation.
Measure before considering plugin-specific prefilters or earlier partial delivery.

The [follow-up comparison](2026-12-26-macos-search-actions.md) covers both changes, including
separate measurements for continuous input and repeated returns to the homepage.

## Dedicated trigger queries

31 built-ins expose a non-wildcard text trigger. Each had ten empty and ten `wo` queries in shuffled
order, except Shell used `echo` in place of empty input. Only typing was exercised. Commands were never
run. The 20 observations per plugin count rows from the plugin itself. Command hints, empty states and
views such as Glance can work correctly with zero direct rows. Time columns are milliseconds.

| Plugin | Trigger | Hits / 20 | Mean | P50 | P95 | Max | Query mean | Finalize mean | KiB / call |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Update | `update` | 20 | 280.31 | 264.30 | 289.07 | 565.93 | 278.84 | 0.69 | 280.15 |
| FileSearch | `f` | 20 | 31.77 | 5.89 | 61.20 | 61.69 | 29.27 | 2.23 | 1067.61 |
| Doctor | `doctor` | 20 | 22.76 | 29.42 | 31.54 | 31.91 | 22.29 | 0.23 | 37.69 |
| CloudSync | `cloudsync` | 20 | 22.55 | 22.82 | 26.37 | 26.55 | 22.02 | 0.25 | 155.16 |
| Screenshot | `screenshot` | 20 | 15.26 | 13.26 | 16.73 | 52.53 | 7.74 | 7.17 | 2291.91 |
| Emoji | `emoji` | 20 | 9.88 | 8.74 | 15.35 | 22.61 | 5.92 | 3.61 | 5342.32 |
| Clipboard | `cb` | 20 | 9.74 | 6.72 | 15.93 | 19.02 | 6.89 | 2.58 | 2257.85 |
| Menus | `menus` | 20 | 8.70 | 4.64 | 6.55 | 112.90 | 5.83 | 2.61 | 205.92 |
| App | `app` | 20 | 5.56 | 2.23 | 10.03 | 10.52 | 1.39 | 3.61 | 1817.82 |
| QuickJump | `jump` | 20 | 2.49 | 1.43 | 3.87 | 3.89 | 1.49 | 0.80 | 381.21 |
| WindowManager | `window` | 20 | 1.81 | 1.82 | 2.74 | 3.55 | 0.21 | 1.42 | 63.65 |
| Calculator | `calculator` | 10 | 1.55 | 0.81 | 2.95 | 3.69 | 0.23 | 1.13 | 161.05 |
| Theme | `theme` | 20 | 1.21 | 1.13 | 1.56 | 2.00 | 0.25 | 0.79 | 210.95 |
| Color | `color` | 10 | 0.94 | 0.73 | 0.99 | 4.91 | 0.14 | 0.45 | 38.21 |
| Shell | `>` | 20 | 0.84 | 0.83 | 0.97 | 0.99 | 0.28 | 0.41 | 54.82 |
| AIChat | `chat` | 20 | 0.76 | 0.77 | 0.86 | 0.90 | 0.21 | 0.39 | 96.22 |
| AICommand | `ai` | 20 | 0.74 | 0.72 | 0.86 | 1.08 | 0.14 | 0.44 | 26.26 |
| WebSearch | `g` | 20 | 0.67 | 0.68 | 0.77 | 0.78 | 0.04 | 0.47 | 42.62 |
| Backup | `restore` | 20 | 0.60 | 0.47 | 0.92 | 2.39 | 0.18 | 0.24 | 23.92 |
| WPM | `wpm` | 10 | 0.59 | 0.56 | 0.73 | 0.90 | 0.01 | 0.44 | 3.78 |
| MediaPlayer | `media` | 0 | 0.56 | 0.52 | 0.66 | 0.69 | 0.07 | 0.36 | 5.18 |
| Folder | `cd` | 0 | 0.55 | 0.52 | 0.68 | 0.82 | 0.04 | 0.36 | 3.10 |
| QueryHistory | `h` | 20 | 0.55 | 0.54 | 0.68 | 0.70 | 0.05 | 0.34 | 76.22 |
| Browser | `browser` | 0 | 0.51 | 0.51 | 0.59 | 0.62 | <0.01 | 0.38 | – |
| BrowserBookmark | `b` | 0 | 0.49 | 0.48 | 0.58 | 0.59 | <0.01 | 0.36 | 0.10 |
| Attention | `attention` | 10 | 0.39 | 0.38 | 0.50 | 0.53 | 0.17 | 0.09 | 25.29 |
| Feedback | `feedback` | 20 | 0.34 | 0.34 | 0.40 | 0.40 | 0.01 | 0.16 | 5.73 |
| Snippets | `snip` | 10 | 0.32 | 0.31 | 0.39 | 0.52 | 0.10 | 0.08 | 15.69 |
| HotkeyOverview | `hotkeys` | 20 | 0.29 | 0.29 | 0.37 | 0.47 | <0.01 | 0.11 | 1.19 |
| Selection | `selection` | 0 | 0.18 | 0.17 | 0.23 | 0.23 | <0.01 | 0.05 | – |
| Glance | `glance` | 0 | 0.17 | 0.16 | 0.20 | 0.22 | <0.01 | 0.05 | – |

[Update](../plugin/system/update.go) requests a channel preview with a two-second context. Its timing
depends on manifest availability. [File Search](../plugin/system/file_search/file_search.go) lists OS
recent files on empty dedicated input, with a 59.56 ms median versus 3.44 ms for `f wo`.
[Doctor](../plugin/system/doctor/doctor.go) runs diagnostic checks. Cloud Sync used an isolated endpoint.
These costs do not apply to every keystroke. Emoji, Screenshot and Clipboard merit separate allocation
checks under broad explicit searches.

Six built-ins also received ten synthetic text selections and ten selections of the repository Go
module file. Selection and AI Chat returned rows on all 20. AI Command and Web Search returned rows
only for the ten text selections, Shell only for the ten file selections. Plugin Installer correctly
ignored both payloads. No plugin package was installed. Third-party selection handlers were excluded
from attribution.

## Reproduction and limits

2026-12-26, macOS 27.3 arm64, Go 1.26.5, revision `f749cef31`. The user’s live Wox was left running.
All collected data stayed local. No query text, plugin results, personal paths or profiles are checked in.

1. Use a read-only SQLite backup of the current user database and copies of plugin data, settings,
   themes, plugins, caches and the file index. Startup restored 43,418 indexed entries. Copy backup
   manifests and screenshot history for those dedicated tests. Keep sync disconnected and disable
   telemetry. Use temporary Go overlays and optimized CGO builds with `sqlite_fts5,wox_automation,wox_ghostty`.
   Omit the two smoke-only fixtures. Retain registered third-party plugins. None had a global wildcard.
2. The local [history store](../setting/manager.go) deduplicates by query identity and caps at 1,000.
   From 987 typed records, remove scoped inputs, refinements and context-bearing queries. Replay 339
   distinct short letter/CJK strings or arithmetic expressions, then 44 additional short phrases,
   numbers and mixed expressions. Exclude paths, long numeric strings, URLs and command prefixes.
   This intentionally favors short global inputs. It cannot estimate how often the user chooses an action.
3. For live verification, shuffle the same 383 inputs. Request only the running app's local
   [query API](../developerapi/query.go) without invoking actions. Take a Doctor snapshot after the first
   90, then every 50 and at the end. Treat this as a separate headless route with its own session state.
4. For the isolated timings warm with 40 completed searches, hide for ten seconds, then set the launcher
   input with automation. Correlate query ID with the first nonempty flush and current result, waiting for
   completion. Hold for 35 ms, clear and wait 30 ms. Count only real plugin jobs, excluding alias restoration.
   Add 120 increasing prefixes of 30 words without intermediate clears, 120 mixed calculator/settings/Wox
   controls and 128 counterexamples including conversions, colors and URLs. Color returned rows on 12
   synthetic inputs. Client-observed P50 / P95 for the 383 historical inputs were 11.18 / 17.07 ms in development and
   12.26 / 15.59 ms in production mode with 3 ms polling. Use nearest-rank percentiles.
5. Attach job probes to [scheduling](../plugin/query_scheduler.go), Query entry and return, finalization,
   delivery and [flush](../ui/query_run.go). Use backend completion for dedicated modes because chat
   replaces the normal input. Discard the interrupted pilot. The timing process was 81585 with a repeat
   for Screenshot and Backup on 85385. PID 84136 measured additional phases and then a separate CPU window.
   PID 86938 used `-X wox/util.ProdEnv=true`, disabling the development time tracker. The low-rate
   live verification ran concurrently with the production cross-check. Compare rankings across runs. The workloads differ too much for a build speed comparison.
6. PID 85485 used `GODEBUG=memprofilerate=2048` in a separate replay. Difference cumulative Go allocation
   profiles after warm-up, global and triggered workloads. Use stacks containing the corresponding
   plugin Query frame, dividing by calls. The sample rate, debug instrumentation and background work
   affect precision. These profiles were excluded from latency calculations.
