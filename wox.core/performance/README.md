# Wox performance investigations

Start with the symptom. Each entry records what changed, what the measurements support and what to try next.
The numbers describe particular workloads. The [UI smoke baselines](../test/smoke/perf/README.md) have their own calibration process.

For a full macOS comparison use the [same-machine replay](macos/README.md).
Give each physical machine a stable public alias. Record hardware, OS build,
display configuration and power source. Only compare runs from the same machine,
profile snapshot and workload. An older entry without a machine label can
explain a decision but cannot serve as a numerical baseline for a new run.

## Investigations

| Date | Symptom | Finding and decision |
| --- | --- | --- |
| 2026-12-29 | [Windows screenshot shortcut delay](2026-12-29-windows-screenshot.md) | On WIN-155H-01 with a 1.25 MB illustrated theme, passing resolved overlay colors cut the median from shortcut injection to selector show from 1,886 to 465 ms across five captures per debug build. |
| 2026-12-29 | [Windows WoxView typing and clearing](2026-12-29-windows-woxview.md#reusing-morph-coverage-and-animation-factors) | On WIN-155H-01 at 250%, after [cropping and filtering](2026-12-29-windows-woxview.md#repeated-typing-and-clearing) and [layout reuse](2026-12-29-windows-woxview.md#routed-morphs-and-windows-clip-restoration), reusing morph coverage and animation factors and simplifying clips cut Go allocations by 12.4% and 5.8% in two pairs. CPU fell about 2.7% relative. Input P95 fell with more main frame callbacks. Resident memory varied. |
| 2026-12-29 | [Windows WoxView animation](2026-12-29-windows-woxview.md) | On WIN-155H-01 at 250%, DirectComposition cut visible Moonwake CPU from 707.78% to 15.04% of one core and private working set from 183.8 to 138.4 MiB. Keep bounded morph strips and WARP fallback. At 150%, WARP filtering cut offscreen header drawing from 17.31 to 1.34 ms/frame. |
| 2026-12-29 | WoxView curve interpolation | On Apple M3 Max (darwin/arm64), three 300 ms runs of `go test ./ui/woxview -run '^$' -bench BenchmarkArtworkCurve -benchmem -benchtime=300ms -count=3` measured 191–199 ns/op linear, 191–193 ns/op easeInOut and 192–196 ns/op step for one translated node, all with zero heap allocations. Keep native cubic timing and skip held poses. The benchmark excludes layout, raster and presentation. A held step costs one extra key on the compositor. |
| 2026-12-29 | [Header performance after unifying exterior artwork](2026-12-29-woxview-exterior.md#single-exterior-field-and-installed-header-replay) | On MBP-M3Max-01, retain direct painting for top-only scenes. Two 24-switch runs ended with 18.65 and 18.08 MiB live Go heap. Paper Town switch calls took 9–13 ms longer. |
| 2026-12-29 | [Four-sided WoxView artwork](2026-12-29-woxview-exterior.md) | On MBP-M3Max-01, static four-sided artwork used a median 102.44 MiB versus 100.90 MiB for the old top strip. Checking both ink bounds reduced edge callbacks from 604 to 151 for a top-only animation over 2.5 s. Keep one clock and only the visible strips. |
| 2026-12-29 | [Memory after switching WoxView themes](2026-12-29-woxview-switching.md) | On MBP-M3Max-01, keeping compact v3 source sections and reusing resolved drawings reduced live heap after 24 switches from 42.5 to 18.5 MiB and the highest sampled footprint from 180.2 to 136.4 MiB. Keep normal GC scheduling. |
| 2026-12-29 | Hidden theme motion kept requesting frames | [Launcher regression tests](../ui/launcher/theme_revision_test.go) exercise 120 simulated hidden frames with a repeating parallel sequence. No timer is armed until the preview is painted. Visible playback requests only its target rectangle. Unchanged editor frames retain their drawing and effect caches. |
| 2026-12-28 | [Top decoration lingering after hide](2026-12-28-woxview-fireworks.md#synchronized-hide-on-macos) | On MBP-M3Max-01, the top panel stayed visible alone for a median 43.3 ms. Concealing attached panels with their owner eliminated the observed gap across 24 dismissals and six focus changes. Keep the 50 ms wake grace period. |
| 2026-12-28 | [Selection CPU and memory with fireworks](2026-12-28-woxview-fireworks.md) | On MBP-M3Max-01, independent compositing and compact circles cut selection CPU from 48.1% to 13.8% of one core and footprint from 142.2 to 124.7 MiB. Keep the existing texture sharing threshold. In a [separate replay](2026-12-28-woxview-fireworks.md#follow-up-on-scene-lifetime-row-damage-and-particle-fades), clipped row damage and sprite reuse cut selection encode p50 from 3.71 to 1.10 ms and fade drops from 43 to 11. Process memory ranges overlapped. |
| 2026-12-28 | [macOS footprint after large Settings images](2026-12-28-macos-image-pages.md) | Moving URL decoding and resizing to Settings reduced the launcher's median peak increase from 30.49 to 0.06 MiB in a three-image probe. Helper peak rose and launcher footprints converged by 32 seconds after close. Keep the existing GC schedule. |
| 2026-12-28 | [URL matching allocations in the clipboard link filter](2026-12-28-url-matching.md) | Matching the whole string and slicing the host removed two allocations per regexp match. A short bare domain went from 393 to 283 ns per call. Long bare suffixes still require a public suffix lookup. |
| 2026-12-28 | [CPU bursts during illustrated theme animations](2026-12-28-woxview-scene-tiles.md) | On MBP-M3Max-01, retaining a clipped repeat avoided repainting a moving strip. Playing a timed effect in its own native layer reduced Wox CPU during five warmed effects from 9.98–11.58% to 0.91–1.67% of a core. |
| 2026-12-28 | [Retained drawing memory and fitted selection](2026-12-27-woxview-themes.md#retained-drawing-memory-and-fitted-selection) | On MBP-M3Max-01 the paper and pixel drawings used 119.3 and 126.1 MiB after navigation versus 109.8 for Moonwake. Fit pinned drawings once per size and share large immutable layers on macOS. |
| 2026-12-27 | [Animated pixel art and background redraws](2026-12-27-woxview-themes.md#animated-pixel-art-and-background-redraws) | On MBP-M3Max-01 a packed drawing variant cut median selection encode from 10.35 ms to 0.65–1.21 ms. Its process footprint after selection increased by 7.6–10.6 MiB. Prefer an eligible underlay before a toolbar overlay. |
| 2026-12-27 | [Paper texture, blur and selection damage](2026-12-27-woxview-themes.md#procedural-paper-and-retained-row-damage) | On MBP-M3Max-01, the revised drawing with an opaque toolbar encoded selection in 2.23–3.11 ms and edits in 1.14–1.23 ms at p50. Restoring toolbar translucency raised those to 8.64 and 6.20 ms. Keep the isolated GPU compiler opt-in due to startup cost. |
| 2026-12-27 | [Slow first raster of detailed illustrations](2026-12-27-woxview-themes.md#drawing-canvases-and-local-path-bounds) | On MBP-M3Max-01, cropping static raster work to each control hull reduced median cold scene preparation from 110.5 to 17.4 ms with the same artwork. A drawing variant with centerline strokes and patterned fills took 13.5 ms. |
| 2026-12-27 | [High memory use with tiled backgrounds](2026-12-27-woxview-themes.md#tiled-background-memory) | On MBP-M3Max-01, reusing one display-density tile reduced the illustrated bitmap theme's footprint after scrolling from 157.8 to 127.9 MiB. Limit the grid to 64 draws and keep continuous sampling for fractional edges. |
| 2026-12-27 | [Delayed typing after show and slow selection in a dense illustrated theme](2026-12-27-woxview-themes.md#after-batching-and-independent-animation) | On MBP-M3Max-01, reusing batched artwork cut the warm +60 ms input request from 129 to 2.4 ms. Selection encode fell from 70.8 to 9.3 ms for paths and rose from 6.0 to 10.2 ms for image assets. Both reached two main presentations/s at rest. |
| 2026-12-27 | [WoxView themes, Moonwake and Rain](2026-12-27-woxview-themes.md) | On MBP-M3Max-01, Moonwake reached a 2.115 ms median first presentation and two main repaints/s on the list. Refresh preferences reduced WindowServer CPU by 46% on the list and 32% during edits. Wox edit CPU rose 2.28 points. |
| 2026-12-27 | Slow extension lists on macOS | A standalone replay with 408 concurrent application lookups and 409 cache notifications took 81.7 s to return 136 rows. CPU samples concentrated in lock-file operations on cache reads. Share the pending catalog request and skip the writer lock for misses and most-recent hits. The replay made one catalog request and took 3.8 s. Both runs supplied an empty catalog. These single runs include external process time and do not isolate either change. Keep serialized re-reads for LRU promotion and check actual window behavior separately. |
| 2026-12-26 | [Windows plugin job sampling and COM conflict on WIN-155H-01](2026-12-26-windows-job-sampling.md) | Direct job member queries cut lookup cycles by 98.6%. Settled tree CPU fell from 1.87% to 1.65% of one core. Fresh launches tied at 2.28%. The Shell listener also received notifications on a pre-existing MTA. |
| 2026-12-26 | [Windows hidden CPU breakdown on WIN-155H-01](2026-12-26-windows-idle-breakdown.md) | Quiet tree CPU averaged 2.24% of one core. Pausing scheduled batches saved 0.55 points and pausing host sampling saved 0.26 in separate steps. Investigate repeated system process snapshots and widget starts. |
| 2026-12-26 | [Windows directory retries and AppsFolder latency](2026-12-26-windows-app-retries.md) | Share failed file fingerprints across scans and schedule retries outside the parser. The first menu check fell from 24.114 s to 24 ms median. Overlapping Shell notifications triggered enumeration in 3.006 s. |
| 2026-12-26 | [Windows AppsFolder notifications on WIN-155H-01](2026-12-26-windows-appsfolder.md) | Shell notifications and a ten-minute fallback reduced hidden tree CPU from 4.37% to 1.81% of one core over 120 s per build. Directory metadata stalls can delay refreshes. |
| 2026-12-26 | [Windows renderer and periodic CPU on WIN-155H-01](2026-12-26-windows-render-idle.md) | Pausing AppsFolder polling roughly halved hidden CPU. Investigate change notifications. Hardware rendering reduced active CPU but added 79 MiB of hidden private working set. Keep WARP for now. |
| 2026-12-26 | [Windows end-to-end comparison on WIN-155H-01](2026-12-26-windows-end-to-end.md) | Both launch orders showed faster median results and less CPU per edit. Settings opened more slowly and retained less memory after closing. One hidden interval had input. |
| 2026-12-26 | [Concurrent plugin HTTP response reads](2026-12-26-macos-http-body.md) | Build text and Base64 from bounded blocks. The first quiet pair allocated 5.22 → 2.75 MiB during reads. Other plugin activity can overlap reads and dominate the launcher peak. |
| 2026-12-26 | [WASM batch HTTP response allocations](2026-12-26-macos-wasm-http-batch.md) | Chunking large bodies cut mean Go allocations for a 1.34 MiB response from 8.12 to 1.46 MiB. All four hidden-window peaks preceded encoding. |
| 2026-12-26 | [URL history misses the first batch on macOS](2026-12-26-macos-url-history.md) | A stale favicon path triggered an automount lookup on every match. Using the existing local cache reduced median query time from 12.00 ms to 0.039 ms in an isolated probe. |
| 2026-12-26 | [End-to-end comparison on MBP-M3Max-01](2026-12-26-macos-end-to-end.md) | Compare the pre-helper and current revisions on the same Mac. Wakes, searches and post-close memory improved. Settings took longer to open. Keep background CPU and frame drops visible in the baseline. |
| 2026-12-26 | [macOS input to first result frame](2026-12-26-macos-input-submission.md) | Time native submission separately from UI polling. Skip unchanged completion redraws and reduce the time large rounded paths hold the renderer. |
| 2026-12-26 | [Repeated WASM starts on homepage return](2026-12-26-macos-widget-reentry.md) | A canceled refresh left the same cards overdue. Keep fully authorized batches alive and defer automatic opens during rapid input. |
| 2026-12-26 | [macOS search response and homepage actions](2026-12-26-macos-search-actions.md) | Skip empty action batches and share homepage membership per execution. Continuous input used less CPU and allocated less. The homepage return workload also exposed repeated WASM starts. |
| 2026-12-26 | [macOS built-in query audit](2026-12-26-macos-builtin-queries.md) | Compare live result appearances with per-job timings. File Search frequently finished last. Measure the cost of preparing actions and reading homepage hashes for empty jobs before changing plugin routing. |
| 2026-12-26 | [macOS repeated searches and text input](2026-12-26-macos-search-input.md) | Time native typing separately from clearing and expanding results. Skip pre-focus candidate coordinate refreshes and run small backdrop convolutions without tiling. |
| 2026-12-26 | [macOS activation and keyboard focus](2026-12-26-macos-launcher-focus.md) | Make the nonactivating launcher panel key before requesting normal app activation. This lets workspace observers recognize Wox and avoids a delayed input context update on the wake path. |
| 2026-12-26 | [macOS launcher wake and first edit](2026-12-26-macos-wake-frames.md) | Reset counters before show. The initial submission succeeded. Later edits could find all three surfaces busy. Retry the unencoded list briefly and let newer updates supersede it. |
| 2026-12-26 | [macOS heap release and search latency](2026-12-26-macos-heap-search.md) | Go released pages while physical footprint barely moved. Keep the existing GC schedule. Defer redundant permission probes and reuse short text layouts. Native frame times improved across four pairs. |
| 2026-12-26 | [macOS Untagged memory and allocation churn](2026-12-26-macos-untagged.md) | Most sampled dirty pages traced to Go mappings. Keep direct icon resizing and bounded display list reuse for lower allocations. Switching to `posix_spawn` did not reduce Untagged in Wox. |

## Earlier work

These links point to existing measurements or implementation decisions. The commit references identify changes where no matching benchmark series was recovered.

| Symptom | What to check first | Source |
| --- | --- | --- |
| Settings or onboarding memory survives close | Track the parent and helper separately. Finishing onboarding can leave the outgoing helper alive for confetti. Verify exit before measuring the idle parent. | [Helper lifetimes](../ui/README.md#helper-processes) · `37c4dd36d` |
| macOS animation spikes | Check whether Quartz resamples a full atlas for one sprite. Check preview, blur and surface lifetimes before shrinking the surface pool. | [Native caches](../ui/runtime/internal/window/README.md) · [Renderer measurements](../ui/README.md#macos-memory-baseline-and-renderer-invariants) · `80cae2171` |
| Periodic plugin wakeups | Count plugin activations, per-surface callbacks and network requests separately. One activation can serve several callbacks. | [Periodic work](../plugin/README.md#periodic-plugin-work) · `f681b2d34` |
| macOS WASM memory growth | Separate reserved address space, logical guest size and resident pages. Check mapping lifetime through the last guest call. | [Embedded WASM](../plugin/host/README.md#embedded-wasm-host) · `c9bd93182` |
| Windows hidden memory | Compare the same cleanup stage and distinguish private commit from working set. | [Windows lifecycle](../ui/README.md#windows-hidden-memory-lifecycle) |

## Recording a result

1. Before measuring, check the relevant entry and its open question. Use the [memory](../../.agents/skills/wox-memory-debug/SKILL.md) or [CPU](../../.agents/skills/wox-cpu-debug/SKILL.md) workflow as appropriate.
2. Keep one `YYYY-MM-DD-topic.md` and one index row per topic per day. Append related measurements to that report and update its summary. Keep external plugin investigations and benchmarks in the plugin's own repository. Routine test passes need no entry.
3. Lead with the current result. Group retries together and label changes in workload, platform or approach in separate sections. Preserve earlier evidence, including reverted attempts and inconclusive comparisons. Link related reports across dates and reuse existing module documentation where it already contains the measurements.
4. Keep the note with the change. Use relative links and sanitized summaries. Leave profiles, raw logs, local paths, user data, tokens and binaries out of Git.

Copy the sections that apply. A small experiment can fit in a few lines.

```md
# Symptom and platform

**Decision** — What did we keep, revert or leave unresolved, and why?
**Setup** — Date, machine alias, model, CPU, RAM, OS build and architecture, displays, power, revision and local changes, build, profiler, process scope and relevant data/cache state.
**Reproduce** — Command or steps, warm-up, input order, repetitions and exact sampling points.
**Evidence** — Before → after with units, sample count and variation. Define the timing endpoints or memory counter.
**Tradeoffs** — Include contrary runs, failed approaches, correctness checks and any unmeasured costs.
**Next check** — What observation would change the decision? Link the owner, test or follow-up.
```
