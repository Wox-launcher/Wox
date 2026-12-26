# macOS launcher activation and keyboard focus

**Decision** — For an inactive app's launcher panel, run the existing input-source hook, make the panel key,
set its first responder and then request application activation in the same call. The panel already supports
keyboard focus without app activation. Keep the existing Secure Input, accessory transition and regular-window paths.
See [focus_darwin_window](../ui/runtime/internal/window/native_darwin.m).

## Where the wait occurred

The [previous measurement](2026-12-26-macos-wake-frames.md) subtracted first submission from verified readiness.
This spans several AppKit turns and automation calls. The synchronous show call can return before the panel becomes key.

- A main-thread sample during repeated shows and hides found Quick Jump querying Accessibility and WindowServer
  in the workspace activation observer. Separate timestamp probes isolated the show path from restoring the previous app on hide.
  In 19 of 19 warm activations the notification named Wox, while the workspace still reported the previous app and
  the key window was nil. The observer took 13.24 ms at the median. The interval containing the visual window check
  accounted for 12.23 ms. The Go focus callback itself took 0.08 ms.
- A temporary Quick Jump fast path reduced that observer to 0.19 ms. The next AppKit window update still took
  16.46 ms at the median. Native samples showed text input context activation and synchronous input method calls.
  The durations include other AppKit work. They do not measure input method CPU time.
- Moving the key-window request earlier lets the [existing observer](../plugin/system/quickjump/monitor_darwin.m)
  recognize its own panel. The temporary plugin change was removed. The application still activates, so normal focus
  loss and returning to the previous application retain their original policy.

Separate diagnostic builds recorded timestamps at the native show transaction, key-window delegate, workspace observer
and first application update following activation. These are 20 warm activations per version, PIDs 70488 and 66794.
Times are medians. Rows marked elapsed share the show request as their origin. The observer moves from before the
key notification to after it.

| Stage | Before (ms) | After (ms) |
| --- | ---: | ---: |
| Initial submission, elapsed | 3.79 | 4.30 |
| Key-window notification, elapsed | 34.06 | 6.21 |
| Show transaction committed, elapsed | 11.66 | 15.70 |
| Application did become active, elapsed | 34.43 | 21.02 |
| Quick Jump activation observer, duration | 18.98 | 0.21 |
| First application update, duration | 0.96 | 0.01 |
| Verified readiness, elapsed | 38.50 | 27.16 |

In the original path the activation request took 4.96 ms, ordering the panel took 2.12 ms and the interval from
the observer returning to the key notification took 2.48 ms. The key window was present at native show return
in 0/20 → 20/20 cases. The variable application update cost across probes makes it unsafe to attribute a fixed
delay to the input method. The most consistent difference was avoiding unnecessary window inspection.

## Reproduction

2026-12-26, macOS 27.3 arm64, Go 1.26.5. Both optimized CGO builds used `9b861aa69` and the uncommitted
surface retry change, the same Christmas animation date override, `sqlite_fts5,wox_automation,wox_ghostty`
and fresh isolated copies of local settings and caches. The only production difference was AppKit call order.
No profiler, timing probes or debugger during the comparison.

Use the [previous activation and shuffled search workload](2026-12-26-macos-wake-frames.md#reproduction)
in baseline, candidate, candidate, baseline order. The second pair also samples at 31 and 36 seconds.
Per process, omit four warmup activations and one warmup group of 20 searches. Report pooled median / nearest-rank P95
in milliseconds. Measure each end-to-end interval directly, since medians of different phases do not add up.

## Wake results

| 40 measured wakes per build, ms | Before | After |
| --- | ---: | ---: |
| Initial native submission | 4.48 / 6.68 | 4.93 / 6.72 |
| Show RPC returned | 13.39 / 18.93 | 19.91 / 24.88 |
| Input node observed | 45.26 / 61.53 | 26.84 / 34.68 |
| Input, visibility and submission verified | 47.29 / 64.15 | 27.70 / 36.20 |
| First edit to expanded result submission | 7.70 / 11.14 | 9.18 / 12.00 |
| First edit to observed result | 8.97 / 12.45 | 10.19 / 13.23 |
| Show request to expanded result submission | 56.48 / 73.61 | 37.49 / 45.85 |
| Show request to observed result | 57.49 / 74.71 | 38.45 / 47.25 |

Readiness medians by pair were 58.22 → 28.51 and 41.47 → 27.55 ms. More work completed inside the show call.
The first edit arrived earlier and took longer on its own. Submission timestamps measure completion of the native frame call,
before display scanout. Both builds submitted every initial frame at height 75. No surface-busy drops were recorded.
Coalesced frames rose from 13 to 34. In all 34 candidate cases a height-177 result followed the superseded input-only frame.
The combined path improved in both pairs.

## Search and memory

Across 120 shuffled searches per build, observed current results took 11.40 / 17.14 → 12.93 / 17.40 ms.
The medians were 10.70 → 12.93 in pair one and 13.13 → 12.89 in pair two. Pooled query medians rose for
`1+1` (10.60 → 11.53), `2+2` (10.32 → 10.95), `wox` (14.28 → 15.58) and `settings` (14.22 → 14.57).
Native encode and submit took 2.00 / 4.93 → 2.09 / 5.16 ms. The first baseline built 335 frames during
the timed searches, versus 268–279 in the other processes. Do not assume the whole difference comes from activation.

| Main process physical footprint (MiB) | Before | After | Change |
| --- | ---: | ---: | ---: |
| Search readiness, median | 75.14 | 74.35 | −1.1% |
| Search readiness, highest sample | 85.16 | 81.39 | −4.4% |
| 85 ms after result, median | 75.08 | 74.26 | −1.1% |
| Visible idle, median | 69.41 | 68.20 | −1.7% |
| Hidden 10.6–12 s, median of process medians | 61.80 | 62.05 | +0.4% |
| Hidden 36 s, pair two only | 56.95 | 61.47 | +7.9% |

Main PIDs (baseline → candidate) were 69950 → 70040 and 70281 → 70173.
The hidden medians moved in opposite directions (65.41 → 61.08 and 58.19 → 63.02 MiB).
Neither process in pair two moved by more than 0.01 MiB from 31 to 36 s. Its first wake after idle took
53.34 → 26.47 ms and the subsequent query took 17.13 → 13.87 ms. A single long-idle pair cannot establish
a memory trend. Retain the change for wake latency only.

The window, IME, Quick Jump and targeted launcher tests passed, along with launcher smoke cases 044, 047, 048 and
both Quick Jump cases. These cover Secure Input, stale content on reshow and real first keystrokes. They do not
cover every input method. Next, measure the first typed character through native delivery and composition under
different active input sources, separately from shuffled search latency.

The [follow-up on repeated searches and text input](2026-12-26-macos-search-input.md) separates initial
context access, warm keystrokes and the cost of expanding a results window on every search.
