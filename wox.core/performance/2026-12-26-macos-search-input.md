# macOS repeated searches and text input

**Decision** — Keep the [earlier key-window ordering](2026-12-26-macos-launcher-focus.md).
Store every caret rectangle, but skip coordinate invalidation before the window is visible and key unless
there is marked text. Keep normal interpretation, composition cleanup and the active input source.
For small sampled backdrops, use the same three box passes without vImage tiling.

## What changed during repeated searches?

The previous series cleared the field after every search. It included collapsing the results and expanding
the next list, and used `set_value`, which bypasses native key interpretation. In separate diagnostic builds
we timed 60 searches with the old activation order and two groups of 60 with the retained order. The three
groups had the same query sequence. No input context lookup or coordinate invalidation occurred between
any of these 180 edits and their first expanded frame.

| Stage, mean ms | Earlier order | Key first, run 1 | Key first, run 2 |
| --- | ---: | ---: | ---: |
| Query run start to first flush | 3.92 | 4.25 | 4.30 |
| AppKit frame resize | 2.19 | 2.21 | 2.18 |
| Resize return to expanded submission | 4.99 | 4.73 | 4.80 |
| Edit to expanded submission | 12.26 | 12.33 | 12.47 |
| Edit to observed current result | 13.75 | 13.76 | 14.04 |

Omitting the first edit of each group gives mean submission times of 12.42, 12.42 and 12.28 ms.
This does not reproduce a consistent penalty from the focus order. A nine-second main-thread sample
and native probes pointed to window resizing and painting. Skipping hidden title button layout saved
about 0.01 ms, so the experiment was removed.

## Input context

The [native input state](../ui/runtime/internal/window/native_darwin.m) can toggle during the pre-show
draw. Before resetting metrics, record the first enable, coordinate invalidation, context getter, window
delegate, application update and activation notification. Four fresh processes per version, alternating
order, gave these medians. Elapsed values start with the first input enable at process startup.

| Cold stage (ms) | Before | After |
| --- | ---: | ---: |
| First pre-focus coordinate invalidation | 19.50 | skipped |
| First input context getter | 0.11 | 0.14 |
| Key notification, elapsed | 53.06 | 30.10 |
| First application update after key | 4.11 | 25.16 |
| Application active, elapsed | 89.54 | 97.86 |

The expensive call was inside the first coordinate refresh. AppKit still performs work at first use.
The window became key earlier, while full application activation took longer in this small sample.
On ten warm reopens per build, invalidations fell from three to one, with total median time 0.44 → 0.42 ms.
The two pre-focus calls were cheap once warm. During 50 subsequent native numeric edits, median
`interpretKeyEvents:` took 0.21 ms and five context lookups together typically took under 0.01 ms.
The initial synthetic key also includes event creation and delivery. Keep that out of warm typing statistics.
The focus hook never requested an ABC switch in these traces. No system input source was changed for the test.

## Small blur samples

The toolbar used a 375 × 38 BGRA sample. In a separate instrumented run, the three passes for a short
result took 0.38 → 0.14 ms and the whole material took 1.37 → 1.07 ms. A tall list showed 0.37 → 0.13 ms
and 1.46 → 1.05 ms. Tone mapping alone took about 0.04 ms. The [blur workspace](../ui/runtime/internal/window/floating_material_darwin.m)
now uses `kvImageDoNotTile` for both sizing and convolution up to 128 KiB of sampled pixels.
Scaling and larger convolutions retain the previous policy. At 1500 × 152 physical pixels and sigma 12,
the workspace request fell from 1,927,104 to 344,576 bytes. Measure physical footprint separately from capacity.
The existing idle, hide and close release paths are unchanged.

## Native changes in isolation

2026-12-26, macOS 27.3 arm64, Go 1.26.5, optimized CGO, `sqlite_fts5,wox_automation,wox_ghostty`.
Both builds used `9b861aa69`, the uncommitted surface retry and key-first changes, a Christmas date
override and fresh isolated copies of the same local settings and caches. No debugger, profiler or
diagnostic probes during comparisons. Run the [wake and shuffled workloads](2026-12-26-macos-wake-frames.md#reproduction)
in baseline, candidate, candidate, baseline order, then repeat a baseline and candidate pair to
check the long-idle samples. Main PIDs were 75127, 75212, 75299, 75460, 77442 and 77575.
Use median / nearest-rank P95 in ms. Submission ends at the native frame call, before scanout.

| 60 warm reopens and 180 mixed searches per build | Before | After |
| --- | ---: | ---: |
| Show to initial submission | 4.38 / 5.94 | 3.40 / 5.68 |
| Show to verified visibility, input and submission | 25.48 / 36.93 | 21.42 / 34.55 |
| First edit to expanded submission | 8.99 / 12.13 | 8.22 / 10.93 |
| First edit to current result | 10.09 / 13.32 | 9.49 / 12.51 |
| Show to current result | 36.09 / 47.57 | 30.71 / 45.79 |
| Mixed edit to expanded submission | 12.12 / 15.89 | 12.53 / 16.53 |
| Mixed edit to current result | 13.80 / 18.17 | 13.96 / 18.61 |

The individual wake medians were 18.64 → 18.75, 30.19 → 18.89 and 28.49 → 27.25 ms. Most of the gain
came from pair two. Mixed search medians were 13.67 → 14.26, 13.74 → 13.88 and 14.02 → 13.85 ms.
No surface acquisition misses occurred.
Matching the first nonempty flush log to each edit and submitted frame gives the following means, in ms.
The log timestamp has millisecond resolution. Keep sub-millisecond estimates approximate.

| Interval | Before | After |
| --- | ---: | ---: |
| Edit to first nonempty flush log | 4.18 | 4.58 |
| Remaining work through submission, excluding native encoding | 3.84 | 3.92 |
| Native encoding | 4.04 | 3.90 |
| Submission to observation | 1.70 | 1.66 |
| End to end | 13.76 | 14.06 |

For a separate typing workload, post a numeric key only to the test PID, then seed `1+1` and append
five more digits with 85 ms after each observed current result. Poll [query state](../ui/launcher/automation_perf.go)
every 2 ms. Use the same process order (75591, 75657, 75700, 75744), dropping two of twelve opens per process.
The first key measures text arrival. Appended digits require the current result. Results include event delivery.

| Native numeric input | Before | After |
| --- | ---: | ---: |
| First key to text, 20 | 8.90 / 11.26 | 8.79 / 14.00 |
| Appended key to result, 100 | 12.23 / 27.48 | 11.75 / 30.06 |
| Last four appends per open, 80 | 11.50 / 17.46 | 11.64 / 15.44 |

The first append after seeding had the largest tail. There is no uniform typing speedup.

## Footprint

| Main process physical footprint (MiB) | Before | After | Change |
| --- | ---: | ---: | ---: |
| Current result, median | 73.49 | 71.70 | −1.79 (−2.4%) |
| Current result, highest sample | 77.56 | 76.41 | −1.16 (−1.5%) |
| 85 ms later, median | 73.14 | 71.48 | −1.66 (−2.3%) |
| Visible idle, median | 67.45 | 66.41 | −1.05 (−1.6%) |
| Hidden 10.6–12 s, median of process medians | 59.72 | 59.86 | +0.14 (+0.2%) |
| Hidden 36 s, pair two | 54.86 | 59.50 | +4.64 (+8.5%) |
| Hidden 36 s, pair three | 59.36 | 55.75 | −3.61 (−6.1%) |

Changes use unrounded samples. Visible idle medians at 40, 60 and 80 cumulative searches including
warmup were 67.80, 66.13, 68.14 → 66.11, 65.81, 68.85 MiB. Search-time footprint fell in all three pairs.
At 36 s, wakes took 27.26 → 30.26 and 31.32 → 29.69 ms. Subsequent queries took 30.13 → 31.19 and
18.72 → 18.54 ms. The short series cannot establish long-idle savings or a leak. Helpers and Settings
were outside this launcher measurement.

## Which work gates the first batch?

In the three pairs above, 359 of 360 mixed searches first delivered nonempty results at completion.
In a separate 60-search probe of [job completion](../plugin/query_scheduler.go), the median job count
was 21. The last job was App in 21 searches, File Search in 13, WPM in 8 and Converter in 5.
These counts include normalization and delivery. They do not establish a regression in any one plugin.

Moving per-plugin start logs to Debug and skipping disabled Debug formatting was inconclusive. In two
opposite-order pairs of 60 searches, the mean delay to the first flush changed from 4.47 → 4.36 ms and
4.28 → 4.66 ms. Pooled search medians were 13.60 → 14.07 ms. Discarded the logging experiment.

**Correctness checks** — Temporary harnesses compared 112 randomized premultiplied BGRA draws byte for byte
at 1×, 1.25×, 1.5× and 2× and exercised all 64 combinations of visibility, key state, marked text,
previous and next input enablement and caret movement with a test double. No mismatches.
Window, IME, widget and targeted launcher tests passed. Launcher smoke cases 044, 047 and 048
covered Secure Input, stale frames on reopen and immediate native input.
Native numeric keys do not exercise a full Chinese input method candidate session.

**Next check** — Measure time from the first useful result to the last plugin completion for each
query, including result reordering. This would show whether earlier delivery can improve response
without making selections jump. Keep a separate same-height typing test for the first append tail.

The [built-in plugin audit](2026-12-26-macos-builtin-queries.md) measured the empty tail,
separated smoke fixtures from production plugins and traced shared work on zero-row replies.
