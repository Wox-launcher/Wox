# Clipboard ownership

This package owns clipboard formats, image preparation, native publication and
provider state, change detection, self-write bookkeeping, and exit persistence.
Its native headers, implementations, tests, and standalone fixtures stay here.
It does not import UI packages or include their native headers.
Source files, tests, and native fixtures use the `clipboard_` prefix; the package
entry file remains `clipboard.go`.

`PrepareImage` and `PrepareImageFile` prepare a `PreparedImage` on the calling
worker. Windows converts packed RGBA/NRGBA directly into its compatibility DIB
and reuses supplied PNG bytes. macOS and GTK retain encoded PNG when available;
compatibility TIFF/pixbuf formats are produced only when requested. JPEG file
input continues through native pixels without an unnecessary PNG encode.

The window adapter dispatches `PreparedImage.Publish` and `PublishText` onto the
owning UI thread. The only native capability it passes is a Windows HWND or Linux
GdkDisplay; macOS uses the system pasteboard. Prepared formats and provider
lifecycle state belong to this package. `Close` is idempotent and serialized
against publication so interrupted window teardown cannot free in-flight data.
Borrowed input pixels and PNG bytes remain immutable until publication returns.
On GNOME Wayland, screenshot PNGs prefer the Shell extension or approved
clipboard portal from the worker, because confirmation happens in a separate process and the launcher
can be unfocused. The portal write uses the same history notification as `Write`.

`Flush` accepts a generic UI-dispatch callback to materialize promised formats
before normal process exit. Windows eager formats need no dispatcher. The
clipboard package never calls a UI-specific native symbol or stores a UI window type.

The history watcher captures one immutable image payload per clipboard change.
Before reading any payload, the watcher drops changes carrying OS-level
sensitive/transient markers (macOS `org.nspasteboard.ConcealedType` /
`org.nspasteboard.TransientType`, Windows
`ExcludeClipboardContentFromMonitorProcessing` / `CanIncludeInClipboardHistory=0`,
and Linux `x-kde-passwordManagerHint`), while direct `Read*` calls remain
available for explicit paste and restore operations.
Images of at least one million pixels go through `--internal-helper clipboard-history-image`
on macOS, Windows and Linux. The helper decodes a staged file, hashes the pixels,
and writes the full PNG, preview, icon and Windows DIB cache. The launcher owns
duplicate detection, history insertion, failed-job cleanup and subsequent OCR.
Text, file lists and smaller images keep their existing in-process handling.
A single copied image file follows the same size policy.

High-level `Write`, `WriteImageBytes`, `WritePNGFile`, and `WriteAnimatedGIF` open a short
settle window so the watcher does not read a half-published clipboard. The copy
stays visible after that window, so clipboard history records text and images
Wox itself copies. Low-level UI publication is observable immediately. These
entry points have different caller policies, not separate ownership of clipboard
resources. Sequential paste restore still opts out in the clipboard plugin.
The Linux portal backend reads its own selection from retained publication bytes,
because GNOME rejects reading the owning session through `SelectionRead`.
Ownership changes disable these local reads, even when the offered formats match.
Linux desktop selection remains in `clipboard_linux.go` with each environment's
implementation in its own file. `clipboard_image_linux_gtk.*` is the UI-thread transport;
it does not select or alter GNOME, KDE, Hyprland, or X11 policies.

KDE Wayland reads and watches through `ext-data-control-v1`; text and file writes
use a native data-control source that serves immutable payloads until ownership
changes. This avoids creating a RemoteDesktop session, whose startup authorization
dialog appears on every launch. No `wl-copy` executable is required. Image writes
retain the focused GTK adapter. Cached PNGs go directly to that adapter by
path. Other Linux backends receive the original PNG bytes. Windows publishes
the PNG with the cached DIB or builds only the missing DIB from the PNG.

On GNOME Wayland, Wox first checks for the optional Wox Launcher Shell
extension. Its per-display Unix socket carries a private D-Bus connection.
The history watcher checks MIME metadata before requesting the selected
revision. A change of owner invalidates an in-flight transfer. Wox supports
UTF-8 text, local URI lists and PNG images up to 32 MiB over this connection.
The extension does not require a RemoteDesktop session. If it becomes
available after startup, Wox retires the clipboard portal. After this switch
Wox waits through Shell restarts or lock cycles without requesting a new
portal session. Restart Wox with the extension disabled to use the portal again.

Without the extension, once a user authorizes the GNOME portal session
after startup, Wox watches for session
teardown (`Session.Closed`, portal owner changes, dead-session errors, and wake
checks) and automatically re-opens the portal authorization dialog after screen
unlock. Declining either the initial prompt or a re-authorization prompt disables
further automatic prompts for the rest of the process lifetime.

On Windows, independently build this package and run image/lifetime/watcher
tests with CGO enabled. Native image-format fixtures inspect prepared handles
without modifying the desktop clipboard. macOS PNG/TIFF and Linux GTK format
tests require their platform SDKs and opt in with `WOX_TEST_NATIVE_CLIPBOARD=1`;
GTK compilation requires `gtk+-3.0`. Existing live-clipboard tests must be run
separately from isolated format tests.
