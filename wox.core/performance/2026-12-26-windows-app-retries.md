# Windows directory retries and AppsFolder latency

The [notification experiment](2026-12-26-windows-appsfolder.md) saw a Shell
refresh wait 26 seconds behind a directory check. Four Start Menu shortcuts
returned empty filesystem targets. The initial scan discarded those errors.
The next check parsed each shortcut three more times, sleeping for one, two
and three seconds, including after the last attempt. That occupied the index
owner for 24 seconds of wall time.

Keep the [shared failure cache and retry timer](../plugin/system/app/app.go).
An empty shortcut target is skipped for the current file fingerprint.
Ordinary read errors get two delayed retries. Both the directory and virtual
app updates still run on the index owner. A genuinely slow native call can
still delay other work. The three-second notification window remains in place.

## Focused replay

On 2026-12-26, used WIN-155H-01 (Windows 11 build 26300, Core Ultra 7 155H,
32 GiB, Go 1.27.3 amd64, CGO, `sqlite_fts5,wox_automation,wox_ghostty`).
Compared the local Shell watcher on `ce540d511` immediately before the retry
change with the same watcher after it. Used a temporary Go test overlay in
the app package. Each run started a fresh process with an isolated cache.
This measures the real Windows retriever and watcher without the launcher UI.

1. Index the current user's Start Menu Programs directory at depth two using
   `indexAppsByPaths`. All runs saw 68 paths, 64 indexed apps and four skips.
   Use a pass-through icon converter and keep the live profile untouched.
2. Start the change loop. After 500 ms inject a directory modification into
   the feed. One second later send four real `SHCNE_UPDATEDIR` notifications
   for the AppsFolder PIDL, 150 ms apart. Measure from the first send to
   entry into `ListExtraApps` and to its return. Discard the returned snapshot
   after timing. This excludes index publication and UI refresh.
3. Repeat the burst with the directory idle, then stop the listener and
   time five more checks of the same directory. Each burst produced one
   enumeration. No software was installed or removed.

| Metric | Before | After 1 | After 2 | After 3 |
| --- | ---: | ---: | ---: | ---: |
| PID | 12568 | 26904 | 29224 | 28284 |
| First directory check (ms) | 24114 | 29 | 23 | 24 |
| Additional parse calls | 12 | 0 | 0 | 0 |
| Overlap, notification to enumeration start (s) | 26.115 | 3.007 | 3.006 | 3.006 |
| Overlap, notification to enumeration return (s) | 26.726 | 3.622 | 3.605 | 3.633 |
| Quiet, notification to enumeration start (s) | 3.006 | 3.005 | 3.006 | 3.005 |
| Quiet, notification to enumeration return (s) | 3.315 | 3.331 | 3.318 | 3.349 |
| Five subsequent checks (ms) | 31, 21, 22, 20, 24 | 26, 12, 16, 12, 22 | 27, 14, 12, 13, 13 | 28, 24, 24, 23, 20 |

The first check dropped to 24 ms median. Subsequent checks were already
fast with the old two-minute cache (22 ms median before, 20 ms after).
An earlier baseline reproduced 24.114 s but failed temporary directory
cleanup because the logger still held a file open. The table uses only
the successful rerun and the three final builds' measurements.

See the [hidden CPU breakdown](2026-12-26-windows-idle-breakdown.md)
for the cost of ordinary directory checks in the full launcher.
