# Screenshot ownership

This package owns screenshot capture workflows, the portable editor, object selection, export, and recording orchestration. Screenshot-specific native code belongs here too:

- `object_selection.go` owns portable selection paths, cancellation, foreground/refinement scheduling, and preview transitions.
- `object_selection_darwin.*`, `object_selection_windows.*`, and `object_selection_linux*` implement bounded native geometry queries; the editor receives rectangle values. Windows keeps a lazy cache for the current frozen HWND on a single MTA worker, capped at 4096 nodes. Expanded nodes retain only geometry; unloaded nodes and partially decoded sibling batches retain UIA references until expansion, window changes, or session cleanup. Cancellation preserves cache progress. AX/AT-SPI references stay inside the query lifetime.
- `selection_darwin.m` owns the macOS capture snapshot, selection session, inspector, selection layers, click/drag handling, and scrolling border. `selection_darwin.h` is its package-local C bridge; `platform_darwin.go` owns the Go handoff.
- `platform_*.go` maps capture and native coordinates into the editor. Linux desktop-specific capture behavior stays in the corresponding environment file.

Plasma capture and launcher placement share KWin output identity and logical/native
geometry through `util/screen`. GTK supplies launcher workareas; its integer buffer
scale must not replace KWin's fractional scale for screenshot pixels. Plasma freezes
every output before showing any masks. `selection_linux.go` owns one selection
surface per output, reusing portable editor hover, color inspection and drag logic.
Keyboard shortcuts follow the pointer's output independently of native layer-shell
keyboard focus. A drag stays on its starting output. The selected output enters the
ordinary editor with its original pixels and a fixed-output recapture callback;
all masks close once that editor is shown. No desktop-spanning image is resampled.

Dependencies point from `screenshot` to `runtime`. Runtime supplies general window/event-loop, cursor, coordinate, and image-capture capabilities; it does not own selection policy or call screenshot implementations. `runtime/internal/window/native_darwin_platform.h` exposes the shared overlay panel and platform primitives to native feature code without depending on screenshot headers or session types. Selector tests and native provider fixtures live in this package; shared overlay cursor tests stay in runtime.

## Screenshot process

On macOS, Windows and Linux, new captures, history edits and plugin screenshot
requests launch `--internal-helper screenshot`. The helper owns the selector,
editor, export and editable scene. Each capture uses its own `rpcprocess.Start`
session. The repeat shortcut sends a stop notification to the current editor.
The launcher passes the editor control style, font and five resolved overlay
colors. Sending the authored theme would make each new process compile
launcher artwork before capture. See the [Windows startup measurements](../../performance/2026-12-29-windows-screenshot.md).
Clipboard publication, editor closure and completion use acknowledged RPC calls
so a later save failure cannot overtake a successful clipboard notification.
After editor closure the next capture can start while the previous child saves
its scene. The launcher waits for a clean process exit before consuming the
result. Loss of the parent connection terminates the selector or recording.

macOS and Windows publish clipboard formats in the helper. macOS materializes
promised formats before exit. On Linux, the helper stages the encoded PNG and
the launcher publishes it on its GTK display so it can answer selection requests
after the helper exits. Text publication uses the same acknowledgment. The
launcher owns pinned windows, clipboard history and the committed scene index.
The helper prepares history thumbnails for built-in captures and edits.

On macOS, Windows and Linux, the interactive capture helper starts decoding the
wallpaper before desktop capture. The editor prepares a hidden preview once the
selection settles and reuses the decoded wallpaper across selection changes.
Space toggles the preview, including while it is still loading. An unused
preview stays out of editable history. History edits, automatic confirmation
and captures with hidden annotation tools skip this preload.

## Coordinate contract

macOS native selection uses global top-left logical points and maps captured pixels using the actual image dimensions. Windows selection uses physical desktop pixels relative to the captured virtual desktop. Linux selection uses the capture's logical bounds, with native pixel geometry converted at the platform boundary. Selection chrome follows the active display's scale.

Display and window geometry is frozen before capture overlays appear. Hyprland reads mapped clients on each monitor's active workspace, plus a shown special workspace and pinned windows, and places those rectangles in the capture's logical coordinates. An element is kept only when its AT-SPI frame matches that frozen window. Other Wayland sessions still fall back to the display and a manual region. A failed control query falls back to its frozen window; empty desktop falls back to the queried display. Windows refreshes its UIA tree once on pointer dwell because Chromium/Electron may expose descendants after the initial request; subsequent foreground and refinement queries reuse the cache. Monitor gaps stay unselectable, and the display fallback does not qualify for isolated window-image capture.

Text and numbered annotations share the editor's native measurement and drawing
path with PNG export. Export composites transparent tiles in capture pixels at
each mark's paint order, including the clean underlay used by highlighters.
When native offscreen drawing is unavailable, the OpenType fallback preserves
headless export, but its font selection and glyph metrics can differ.

Export encodes PNG once, publishes it with the platform compatibility formats, and invokes the in-process clipboard-ready callback immediately after successful publication. The system plugin uses this callback for its success notification, before history file writes, display validation, or editable-scene snapshots. The capture worker continues that work while retaining native capture resources; file-based API callers still receive a completed result only after the history image is written. Editable scene preparation snapshots pixels and annotations before capture resources close; high-precision window conversion, compression, hashing, and scene file writes run in the returned background save job. Window and cursor alpha retain their 16-bit scene precision for re-editing. A later history or scene save failure reports a persistence warning without treating the delivered clipboard image as failed.

The system plugin owns the configurable history directory and its background relocation workflow in `plugin/system/screenshot/screenshot_storage.go`. It passes the current destination through `CaptureScreenshotRequest.ExportDirectory`; the editor reserves collision-safe filenames in that folder. Other callers retain the default destination or an explicit `ExportFilePath`. Folder changes persist the destination and unfinished transfer as one local-only setting. New captures use the destination immediately; the transfer waits for captures and deferred scene/OCR writes from the previous directory, then copies each image with its companions before removing originals. The settings service delegates coordinated setting updates to the owning plugin so pending transfers can reject another folder change before persistence.

`util/imageencode` owns the lossless PNG Sub filter and fast deflate stream. Windows CGO builds use native packed-row filtering without an additional full-image buffer; other builds keep the equivalent Go implementation. Export diagnostics separate PNG encoding, native clipboard preparation/commit, display validation, and scene pixel snapshots so debug-build costs are distinguishable from clipboard contention.

On Hyprland, recording changes the reused screenshot toolbar from exclusive to
on-demand keyboard focus. An exclusive layer also captures pointer input outside
its bounds, preventing the separate border and desktop from receiving clicks.
The fullscreen screenshot keeps exclusive focus until this recording transition.

The recording key display uses `util/keyboard`'s passive Hyprland Lua key-event
listener when available, without requiring input-device permissions. Events stay
in a bounded memory queue drained over IPC; closing the recording removes the
listener, and a two-second lease expires it if Wox exits unexpectedly. Config
reloads recreate the listener while its subscription remains open. Older
Hyprland versions retain the existing evdev fallback.

## Verification

From `wox.core`, run `go test -race -tags sqlite_fts5 ./util/screen ./ui/runtime ./ui/screenshot` and `go build -tags sqlite_fts5 .`. The macOS selector fixture uses a deterministic AX provider and AddressSanitizer without requesting accessibility permission. Windows native changes also require a CGO-enabled Windows build; Linux desktop integration must be checked in the affected desktop session.

The Plasma output lookup has a read-only live check:
`WOX_LIVE_KWIN_SCREEN=1 go test ./util/screen -run 'Test(KWinLive|KDELive)' -v -count=1`.
It verifies the active output and GTK workareas for every compositor output without moving the pointer.

The multi-output selection check uses the real GTK/layer-shell windows with solid
test rasters, without reading the desktop or changing the pointer/clipboard:
`WOX_LIVE_KWIN_SELECTION=1 go test -tags sqlite_fts5 ./ui/screenshot -run '^TestLinuxLiveMultiOutputSelection$' -v -count=1 -timeout=45s`.
It briefly shows masks on every output, selects each output in turn, verifies
native-resolution PNG exports and logical desktop coordinates, and checks mask cleanup.

The Hyprland key listener has an opt-in live check (requires `wtype`):
`WOX_TEST_HYPRLAND_RAW_KEYS=1 go test -race -tags sqlite_fts5 ./util/keyboard -run TestHyprlandRawKeyLive`.
It injects one Shift press/release and checks listener removal and lease expiry,
without typing text or changing the desktop configuration.
