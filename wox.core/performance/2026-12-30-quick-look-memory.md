# Quick Look memory after closing file previews

**Finding** — Repeated binary plist previews retained native text layout objects even after the Quick Look views disappeared. The same window repeatedly showing a BMP stayed stable. Treat this as a format-specific retention risk. Clearing the preview item before closing did not resolve it.

**Setup** — Mac15,11, M3 Max, 36 GiB, macOS 27.3 (26C62), arm64, built-in 3456 × 2234 Retina display, AC power. A temporary Go executable linked the Wox UI runtime at `daaeb1da2` with local native fallback changes. Each run used a single offscreen, nonactivating 320 × 240 point window. The measurements cover the host process only. The full launcher, system helper processes and Windows were outside the experiment.

**Reproduce** — Warm the window by showing and hiding it. Check native support for a synthetic DB-SHM, BMP and plist. In separate processes, repeatedly open the same 512 × 512 RGB BMP (PID 27486) or the same 218-byte binary plist (PID 27487, a dictionary with an integer and an array of 140 repeated strings). Call `ShowNativeFilePreview` for 350 ms, then `HideNativeFilePreview` for 40 ms, advancing the generation on every call. Hide the window after each 20 previews. Record the median of Mach physical footprint at 10, 12 and 14 seconds after hiding. Take one more sample after 34 seconds on the last block. No forced GC or working set trim.

| Host footprint in MiB | Before lookup | After lookup | 20 closes | 40 closes | 60 closes | 34 s idle |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| BMP | 18.13 | 19.09 | 20.94 | 20.94 | 21.00 | 20.91 |
| Binary plist | 18.63 | 19.53 | 34.72 | 42.03 | 48.99 | 48.99 |

**Attribution** — Both Go heaps rose from 1.68 to 1.70 MiB between 20 and 60 closes. Weak references to sampled Quick Look views were empty at every hidden checkpoint. The plist process's native heap snapshots showed 20 → 60 `NSTextLayoutManager` objects and 2,360 → 7,080 `NSTextLayoutFragment` objects. Native allocated bytes rose from 15.0 to 28.1 million. The retaining reference and long-term ceiling remain unknown. In a separate single-preview run (PID 27402), plist footprint reached 226.0 MiB at one second and fell to 28.66 MiB at two seconds while still open.

**Cross-checks** — Alternating BMP and plist at 620 ms per file (PID 27276) yielded 30.20, 32.34, 34.61 and 36.69 MiB after 12, 24, 36 and 48 closes. A temporary build assigning `previewItem = nil` before `close` (PID 27717) reached 34.38 and 41.47 MiB after 20 and 40 plist closes, with 40 layout managers still allocated. Discard that change. Compare a bounded built-in plist preview or the existing details view before enabling this path broadly.

**Implementation follow-up** — Keep BMP inline and offer binary plist only on demand in a fresh preview process. A macOS test harness opened a synthetic plist through the private RPC session and the real Quick Look view. Each launch used a distinct PID. The parent observed process exit after Escape, Close and focus loss. A canceled handoff exited without showing a preview. These checks establish the Wox helper lifetime only. They do not measure memory retained by system services or third-party providers.
