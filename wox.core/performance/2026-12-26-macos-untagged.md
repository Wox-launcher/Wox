# Why macOS Untagged memory varied across Wox launches

**Decision** — Keep direct PNG crop-to-resize and bounded display list reuse for lower cumulative allocation.
The measurements did not establish a sustained reduction in hidden memory. A trial using `posix_spawn` was reverted.

## Reproduce the comparison

2026-12-26, macOS 27.3 arm64, Go 1.26.5, `c9bd93182` plus local changes. Both optimized CGO builds used
`sqlite_fts5,wox_automation,wox_ghostty`, no Delve, the same Christmas animation date override and isolated copies of the same settings and caches.
Only the launcher PID contributed to physical footprint. All memory values below are MiB.

For each of three fresh processes per version, wait 3 seconds after startup, cycle through `1+1`, `settings`, `wox`, `2+2` ten times,
then hide for 12 seconds. All runs indexed 290 applications. Compare medians across the three processes.

| Startup through 40 searches | Before | After |
| --- | ---: | ---: |
| Index duration (ms) | 2393 | 1845 |
| Go cumulative allocation | 585.97 | 328.42 |
| GC cycles | 144 | 90 |
| Peak physical footprint | 90.55 | 87.58 |
| Hidden physical footprint | 64.60 | 62.85 |
| Hidden Untagged dirty pages | 29.27 | 30.03 |
| Hidden HeapAlloc | 9.54 | 9.66 |

## How we traced the pages

`MallocStackLogging` and `vmmap -pages -stacks` traced about 29.16 MiB to Go's mmap trampoline.
In a separate diagnostic build, a temporary Go toolchain tagged mappings by the names passed to `runtime.sysMapOS` and `sysAllocOS`.
At 12 seconds hidden, Go accounted for 28.08 MiB of 28.50 MiB in that sample. Heap mappings including stack pages accounted for 22.58 MiB.
Across the three original processes, HeapAlloc varied by only 0.07 MiB while estimated dirty heap pages ranged from 21.77 to 27.92 MiB.
Compare live objects, released pages and OS accounting independently.

A standalone 16 MiB mapping retained 17.19 MiB of process footprint after a fork and 1.16 MiB with `posix_spawn`.
In Wox, switching to `posix_spawn` reduced copy-on-write dirty pages to about 0.4 MiB, but other dirty pages grew.
Median Untagged reached 31.08 MiB across three launches. Optimizing one mapping category would have been misleading.

## What changed and what got worse

- [Icon resizing](../common/image.go) passes the decoded PNG crop directly to Lanczos resizing. [Pixel tests](../common/image_test.go) covered 8-bit and 16-bit inputs and old caches.
- [Display list reuse](../ui/runtime/internal/window/window_darwin.go) keeps one spare per window after clearing references and drops oversized buffers.
  The 256-command recording benchmark fell from 98,304 to 113 bytes per frame. This excluded native drawing and presentation.

In a separate warmed series, run two blocks of 20 searches, then five measured blocks of 20 with matched shuffled inputs.
Sample 85 ms after results appear, wait 650 ms at each block end and take the median footprint at 10.6, 11.3 and 12 seconds after hide.
Go allocation during the 100 measured searches fell from 334.18 to 287.71 MiB and GC cycles from 94 to 78.
Hidden footprint rose from 58.63 to 59.63 MiB. CPU time increased from 6.94 to 8.12 seconds.
Input to first visible result observed by automation increased from 11.64 to 14.04 ms at P50 and 17.10 to 19.10 ms at P95.

**Follow-up** — [Separate page reclamation from search and drawing latency](2026-12-26-macos-heap-search.md).
The follow-up toggled both changes independently and compared actual result frames with automation observations.
