# Memory diagnosis

Use the [controlled setup and memory warm-up](controlled-runs.md) for replay. The examples use the variables defined there. Keep two conclusions separate. Repeated growth after warm-up supports a leak diagnosis. A stable footprint can still contain avoidable allocations.

## Sample the right counter

On macOS use `PhysicalFootprintMB`. On Windows use `PrivateWorkingSetMB`. Both samplers accept an explicit process ID. Record private commit and total working set separately when evaluating Windows page release. Check Go heap allocation and retained memory (`Sys - HeapReleased`) alongside the process metric.

```bash
"$scripts/memory/sample-wox-memory-macos.sh" --pid "$woxPid" --samples 3 --interval 2
```

```powershell
& "$scripts\memory\sample-wox-memory.ps1" -Pids $woxPid -Samples 3 -IntervalSeconds 2
```

For a settled checkpoint, take the median of three readings two seconds apart after the [platform wait](controlled-runs.md#warm-the-selected-workload). Allow a further 30–60 seconds if a trend remains ambiguous.

| State | What to measure |
| --- | --- |
| Active queries | Sample throughout the block at a fixed cadence. Report query count, median and highest observed reading. Brief peaks can fall between polls. |
| Settled visible results | Hold representative calculator, settings, application or file queries until results settle. Sample three times before clearing. |
| Visible idle | Clear the input and hold the empty view for a recorded interval before three readings. |
| Hidden idle | Clear and hide. Use the settled checkpoint above. |

## Test for cumulative growth

### Queries

After the two warm-up blocks, run five blocks of 10 or 20 queries, keeping the block size fixed and using a distinct deterministic seed per block. For example, start with seed 11.

```bash
"$memory" -info "$info" -mode queries -count 20 -seed 11
```

The driver records visible results and semantics generation after a fixed wait, clears each query and hides after the block. Record cumulative query count, settled hidden median and change from the warm baseline after each block. Extend only ambiguous series.

### Settings and onboarding

Use a separate closed-settings baseline after the warm-up cycle. Run at least three blocks of five cycles. After each block verify helper exit and record the settled launcher median against cumulative cycles.

```bash
"$memory" -info "$info" -mode settings -count 5
```

The driver opens the real Settings result, waits for `settings-search-field`, closes Settings and waits for `launcher.query.input` to return without the settings node. It briefly shows the launcher to clear the opening query and hides again. Check `opened_generation` and `closed_generation` for every cycle.

For both Settings and onboarding, measure the helper and launcher separately while visible. Verify process exit independently, including after the onboarding animation. A semantics handoff establishes UI closure only. Label parent-only results when helper exit cannot be verified. First use can retain shared fonts, icons and renderer caches. Look for resources accumulating on later cycles.

### Classify each series

| Classification | Evidence |
| --- | --- |
| No leak signal | Growth during warm-up followed by a plateau, bounded variation or a decline at idle. |
| Possible leak | Settled medians rise across at least three consecutive measured blocks by more than sampler jitter. |
| Strong leak signal | Retained growth scales with cumulative queries or cycles, repeats under the same workload and persists through an extended idle wait. |

Report the query and settings series independently. Go may retain heap arenas after objects become unreachable. A single large process reading cannot establish a leak.

## Attribute growth and stable footprint

For hidden Windows checkpoints prefer `perf.memory_snapshot` with a distinct `profilePath` for each capture. It reads Go statistics and native resident-page ownership without showing Wox or forcing GC. For visible investigations use the driver's `profile` mode to invoke `doctor memory profile`. This briefly opens the launcher and recreates renderer resources.

Capture after warm-up, repeat the measured workload and capture again. Verify each file is fresh and complete before copying it, since the next capture overwrites it. Use the actual Wox data directory. The defaults are `~/.wox` or `%USERPROFILE%\.wox`.

```bash
profile="${WOX_TEST_DATA_DIR:-$HOME/.wox}/memory.prof"
"$memory" -info "$info" -mode profile
cp "$profile" "$runDir/before.prof"
```

Replay the measured workload and return to the same checkpoint before taking the second capture.

```bash
"$memory" -info "$info" -mode profile
cp "$profile" "$runDir/after.prof"
go tool pprof -top "$runDir/after.prof"
go tool pprof -top -base "$runDir/before.prof" "$runDir/after.prof"
```

- Inspect large absolute retained owners and profile deltas. Check duplicate query data, result and action closures, decoded images, cache lifetimes, eager settings or plugin loading, SQLite and thread ownership.
- When the process grows with little Go heap growth, inspect GPU textures, image caches, previews, native windows and renderer destruction. On macOS compare `vmmap "$woxPid" -summary` readings for `IOAccelerator` and `IOSurface`. For identical queries check lazy-image identity, per-draw Metal texture creation and drawable churn.
- For settings-only growth check `settingsView`, `settingsHost`, settings editors, form state, wallpaper and model catalogs, in-flight reloads, and helper exit.

## Evaluate savings

Prefer avoiding duplicate ownership, decoding images at the needed size, loading data on demand and releasing bounded resources at their lifecycle boundary. Distinguish live data from reusable capacity, fragmentation and file-backed residency. Avoid forced GC, manual working-set eviction or disabled features to manufacture savings.

Include active maxima, settled medians, cumulative queries and settings cycles, trend classification, Go and native owners, and the cost of rebuilding released caches on first use after idle. Revisit changes that materially regress CPU, responsiveness or rendering. If reducing footprint is in scope, investigate stable owners even when there is no leak signal.

## macOS Debug Reference

The August 10, 2026 macOS arm64 run predates the Settings helper. Use its trend to understand cleanup, and measure a fresh baseline for the current architecture. The run used macOS 26.5.2, Go 1.26.2, Delve 1.26.2, the `sqlite_fts5,wox_automation` build tags, real Wox data, one PID, a 10-second hidden/closed wait, and three `PhysicalFootprintMB` samples at two-second intervals.

The query baseline was recorded after two 20-query warm-up blocks. The settings baseline was recorded after one complete warm-up open/close cycle:

| Checkpoint | Median PhysicalFootprintMB | Change from closed-settings baseline |
| --- | ---: | ---: |
| Hidden after 40 warm-up queries | 89.1 MB | N/A |
| Settings closed warm baseline | 99.5 MB | 0.0 MB |
| 5 measured settings cycles | 100.9 MB | +1.4 MB |
| 10 measured settings cycles | 101.4 MB | +1.9 MB |
| 15 measured settings cycles | 101.7 MB | +2.2 MB |
| 30-second idle confirmation | 102.3 MB | +2.8 MB |

Classify this series as `no leak signal`: the closed-settings checkpoints remained around 100-102 MB, and the 30-second confirmation stayed within observed sampler and allocator variation. `vmmap` reported no resident IOSurface memory after close; CoreGraphics and IOAccelerator residency was negligible. A Go heap comparison captured during the investigation showed only about 15 KB of retained delta, which redirected attribution to native window ownership rather than Go settings state.

Preserve these cleanup contracts when investigating a regression:

- Keep at most one live `wox.settings` window, while still treating each close/reopen as a new native lifetime.
- Release settings-only plugin catalogs, search indexes, forms, and application candidates on close, and invalidate in-flight loads so they cannot refill released caches.
- Load the plugin store and application candidates only when their UI needs them.
- Release the macOS `NSWindow`, view, and delegate hierarchy synchronously on close. Do not defer them to the application-lifetime autorelease pool.

Before the native close fix, a separate same-shape debug run rose from 104.8 MB after the warm settings close to 112.8 MB after 15 measured cycles. Treat a return of that cumulative, window-count-scaled shape as a regression even when the absolute starting footprint differs.

## Windows Debug Reference

Use the September 22, 2026 Windows run as a comparison point for hidden idle memory, not as a budget. The run used a dev build with `sqlite_fts5,wox_automation`, real Wox data, two 20-query warm-up blocks, and three `PrivateWorkingSetMB` samples 45 seconds after hide, when both the 10-second and 30-second release stages had run:

| Checkpoint | Median PrivateWorkingSetMB | Live Go heap |
| --- | ---: | ---: |
| Staged trims plus prepared search text and pinyin release | 63.8 MB | 17.2 MB |
| Shared plugin logger and shared fsnotify watcher | 60.8 MB | 15.2 MB |
| Live-object reductions (`wox.core/ui/README.md`, "Hidden-state ownership rules") | 55.4 MB | 11.0 MB |

Hidden memory drops in two steps: about 2-4 MB at 10 seconds and about 40 MB at 30 seconds, so sampling before 45 seconds compares different lifecycle states. When attributing what remains, use Delve `goroutines -group userloc` for goroutine ownership and the `doctor memory go` / `doctor memory native` commands for the Go-versus-native split; the largest native owners are NT heap fragmentation from show/hide churn and renderer objects that survive hide.
