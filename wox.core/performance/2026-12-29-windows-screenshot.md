# Windows screenshot shortcut delay

On WIN-155H-01, sending five resolved overlay colors alongside the existing
control style and font cut median shortcut-to-selector time by 1,421 ms
(75%). Keep a separate process per capture. The previous request serialized
the authored theme, so the child validated and compiled launcher artwork
before entering the timed Windows capture routine.

## Paired runs

Windows 11, Core Ultra 7 155H, 7040 × 2880 physical virtual desktop, Go
1.27.3 windows/amd64 with CGO. Compare revision `07a60672f` and the change
in this checkout using `-gcflags='all=-N -l'` and build tags
`sqlite_fts5,wox_automation,wox_ghostty`. Both builds used a temporary Go
source overlay to skip Windows protocol and file registration. No debugger
or profiler was attached. Power state was not recorded.

Use separate clean offline profiles with debug logging, onboarding skipped,
launcher hidden, no external plugins and the same 1,254,521-byte v3 drawing
theme. Confirm the selected theme after migrations. Bind Ctrl+Alt+Shift+F9
to the silent screenshot new command with its trailing space. Wait four
seconds after renderer initialization and shortcut registration. Send the
keys through Windows SendInput, cancel the foreground selector with Escape
after show, wait for the action to finish and pause at least 650 ms before
repeating. Run the original build first. Include the first capture.

| Elapsed ms | Original, in order | Changed, in order | Median before → after |
| --- | --- | --- | --- |
| SendInput to selector show | 1963, 1886, 1856, 1797, 2220 | 469, 544, 447, 465, 426 | 1886 → 465 |
| Hotkey callback to selector show | 1957, 1880, 1850, 1789, 2212 | 463, 537, 441, 460, 421 | 1880 → 460 |
| Windows capture entry to selector show | 416, 312, 331, 322, 314 | 349, 405, 332, 349, 316 | 322 → 349 |

The endpoint is the child timestamp for `screenshot overlay ready` after
the window show call returns. It excludes physical display scanout, region
selection and annotation toolbar construction. The last row is the existing
`total` field. It misses the delay before capture and did not improve in
this pair. A separate startup probe with an invalid IPC address stopped
before desktop capture. The debug helper exited after 1,782–2,034 ms
with the full theme versus 197–209 ms with no overlay theme.

The [helper request test](../ui/screenshot/session_test.go) checks the
color fallbacks, font and density. New overlay styling must extend the
snapshot explicitly. If startup remains slow, measure desktop copying
and first presentation separately on the same display layout.
