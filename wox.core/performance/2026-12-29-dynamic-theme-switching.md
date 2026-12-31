# Dynamic theme switching on macOS

The catalog retained the full decoded JSON tree of every installed v3 theme
alongside the resolved drawing bytes. The manager and UI also resolved an
unchanged target repeatedly. Keep compact raw sections, index asset names once
and reuse the immutable resolved profile when the effective target matches.
A target change costs another decode of the relevant sections. It still starts
from the original variables and layer definitions. All branches are validated
at install time. See [the reuse and retargeting tests](../common/theme_v3_test.go).

## Replay

2026-12-29, MBP-M3Max-01, Mac15,11, M3 Max, 36 GiB, macOS 27.3 (26C62),
built-in Retina display (3456 × 2234), AC. Go 1.26.5 arm64, c8c5e760f
plus local v3 changes. Compare optimized builds before and after the common
theme changes with tags `sqlite_fts5,wox_automation,wox_ghostty` and
`GODEBUG=memprofilerate=262144`. Use a fresh isolated smoke profile per run
with onboarding and telemetry disabled. Copy the five manifests into the
user themes directory before startup. Wait three seconds after automation
starts, show the launcher, wait 500 ms, type `a` and wait 1.5 seconds.

Use a temporary test overlay to call `Manager.ChangeTheme` with the theme
returned by `GetThemeById` over local automation. Cycle Moonwake 1.6.1,
Victoria Harbour 1.2.3, Paper Town 1.3.1, Dig Deep 1.2.1, Inkleaf 1.3.1 and
the system default four times. Sample `perf.runtime_stats` 850 ms after each
call. At the end of cycles 1 and 4 only, run two diagnostic Go collections
and take a heap profile. Hide for 12 seconds after cycle 4. No GC calls
or additional automation endpoints ship in the app.

| Measurement | Before | After |
| --- | ---: | ---: |
| Highest sampled physical footprint, MiB | 180.20 | 136.41 |
| Default footprint after cycle 4 and GC, MiB | 157.70 | 125.13 |
| Live Go heap after cycles 1 / 4 and GC, MiB | 42.48 / 42.50 | 18.19 / 18.46 |
| Hidden footprint, MiB | 136.56 | 105.17 |
| Median Dig Deep switch call, ms (4 samples) | 331.0 | 114.4 |
| Estimated Go allocations over cycles 2–4, MiB | 1658 | 586 |

The default window was 750 × 569 logical units. Both queries completed
with the same visible layout, but the live app index returned 180 and 164
results. Call times include IPC and exclude presentation. Samples can miss
transient peaks. These results cover the launcher with search results.
A personal homepage, debug build and Settings previews can differ.

The fourth heap profile attributed about 24.7 MiB to v3 parsing before and
4.4 MiB after. Retained heap was already nearly flat across cycles before
the change. A separate 60-switch run with the compact source and base
reuse, before extending reuse to identical override targets, used 450 ms
waits and no forced GC. Default footprint was 120.86 MiB after cycle 1,
122.92–124.86 MiB over cycles 3–10 and 103.61 MiB after hiding for 12 s.
These five themes have no platform overrides. The measurements support
a warm-up cost and allocation churn. They cannot rule out slower growth.

Keep normal GC scheduling. If switching still feels slow, profile the active
decoration parser first. It accounted for about 210 MiB of the 586 MiB of
transient allocations. Caching every parsed scene would increase retention.
