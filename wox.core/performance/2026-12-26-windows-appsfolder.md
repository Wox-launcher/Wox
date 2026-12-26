# Windows AppsFolder notifications on WIN-155H-01

The [previous investigation](2026-12-26-windows-render-idle.md#restoring-only-appsfolder)
attributed 2.53–2.59 percentage points of one core to enumerating virtual
apps every 15 seconds. The [Windows watcher](../plugin/system/app/app_appsfolder_watch_windows.go)
now registers for Shell events under `shell:AppsFolder` using
[SHChangeNotifyRegister](https://learn.microsoft.com/en-us/windows/win32/api/shlobj_core/nf-shlobj_core-shchangenotifyregister).
The first event starts a three-second collection window. A ten-minute
refresh covers missed notifications and registration failures. Both paths
use the same snapshot reconciliation as before. The directory feed and
periodic plugin work remain enabled.

## Method

Compared `ce540d511` and the notification change on 2026-12-26 using the
[Windows replay setup](2026-12-26-windows-end-to-end.md#setup) on AC power
(Core Ultra 7 155H, 32 GiB, Windows 11 build 26300, 1728 × 1085 at 96 DPI,
Go 1.27.3 amd64, CGO, WARP). Both isolated production-mode builds used
`sqlite_fts5,wox_automation,wox_ghostty` and counted `ListExtraApps` calls
via the plugin log in the exported copies. No debugger or CPU profiler
ran during timing. A first baseline startup timed out before measurement.
The retry used a fresh copy and a longer automation startup timeout.

Each arm used its own copy of the same snapshot. Start with Settings as a
search query, clear, replay 40 seeded searches with clears (seed 11), hide
for ten seconds, show and run the 120 prefix edits from the
[Mac workload](macos/workload.py). Clear, wait three seconds, hide, then
wait ten seconds. Sample the Windows process counters once per second for
120 seconds without interacting with the UI. Add kernel and user CPU time
across cores, with one logical core at 100%. The tree includes the launcher,
supervisor and observed descendants. Report private working set as the
median of the last three one-second samples and retained Go memory at the end.

## Evidence

| Hidden metric | 15-second poll | Shell + ten-minute fallback |
| --- | ---: | ---: |
| Launcher / supervisor PID | 28788 / 22568 | 15140 / 1188 |
| Indexed apps | 1,201 | 1,201 |
| Hidden seconds | 120.02 | 120.01 |
| AppsFolder refreshes | 7 | 0 |
| Widget calls / WASM starts | 16 / 4 | 16 / 4 |
| Launcher CPU seconds | 5.203 | 2.141 |
| Tree CPU seconds | 5.250 | 2.172 |
| Launcher CPU mean / median / max (%) | 4.34 / 1.56 / 78.21 | 1.78 / 0.00 / 32.77 |
| Tree CPU mean / median / max (%) | 4.37 / 1.56 / 78.21 | 1.81 / 0.00 / 32.77 |
| Tree CPU in successive 30 s periods (%) | 5.99, 5.10, 3.96, 2.45 | 1.82, 2.71, 1.25, 1.46 |
| Private working set, launcher / tree (MiB) | 71.1 / 106.7 | 67.7 / 101.0 |
| Launcher total working set / private commit (MiB) | 183.3 / 127.2 | 179.4 / 124.6 |
| Launcher Go retained (MiB) | 49.2 | 45.6 |

Hidden tree CPU fell by about 59% (2.56 percentage points of one core).
Both sessions were quiet and both launchers returned a calculator result
after hiding. No 15-second peak sequence remained. At the last expected
baseline tick the index owner was busy reconciling ordinary directories.
This single pair covers the quiet interval between fallback scans. It does
not measure the ten-minute average or installation-heavy usage.

The 120 prefix edits matched result counts individually. Launcher CPU
mean / median / max between edits was 152 / 151 / 534% before and
169 / 155 / 549% after, with 23.81 vs 16.88 CPU seconds over 15.67 vs
10.01 wall seconds. Startup and indexing varied substantially (183 vs
11 seconds indexing, completed before hidden sampling). Two widget calls
overlapped the old prefix run and none overlapped the new one. Draw no
active-search conclusions from this pair.

## Notification checks and tradeoffs

The first post-measurement burst produced no scan in eight seconds while
the directory reconciler was reading metadata. Repeated the notification
check separately in PID 33104 (supervisor 25092) on the same isolated
profile. Sent two bursts of four `SHCNE_UPDATEDIR` notifications for the
AppsFolder PIDL through `SHChangeNotify`, 150 ms apart. Each produced one
enumeration. The first waited about 26 seconds behind ordinary directory
work, including four metadata failures spaced six seconds apart. The next
started after three seconds with the index owner free. The collection
window does not guarantee an upper bound on discovery time.

The [timer test](../plugin/system/app/app_appsfolder_test.go) uses Go's
simulated clock to cover successive ten-minute fallbacks, coalescing and
cancellation. The [Windows test](../plugin/system/app/app_appsfolder_windows_test.go)
restarts the message window twice. No packages were installed or removed.
Whether each Store or PWA installer emits a matching event remains unverified.
Keep the fallback for missed events. Investigate directory metadata stalls
separately if they routinely delay discovery.

The [directory retry follow-up](2026-12-26-windows-app-retries.md)
reproduces the delay and measures the fix with the same Start Menu entries.
The [hidden CPU breakdown](2026-12-26-windows-idle-breakdown.md) revisits
the remaining load and records an intermittent COM registration failure.
