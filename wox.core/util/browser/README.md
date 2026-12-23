# Browser and external-link ownership

This package owns browser discovery, launch arguments, private-window policy,
external-link validation, default-application routing, and its native bridges.
Existing `OpenURL` and `OpenURLInPrivate` contracts remain unchanged.

`GetInstalledBrowsers` dynamically discovers installed browsers on each platform
while keeping canonical `SupportedBrowsers` IDs and ordering intact:
Windows enumerates `SOFTWARE\Clients\StartMenuInternet` (HKCU, HKLM, and
WOW6432Node), macOS queries Launch Services via `NSWorkspace` for apps that
open `https` and HTML, and Linux scans XDG `.desktop` directories (including
Flatpak and Snap exports). Non-canonical browsers such as Firefox Nightly,
Zen Browser, or Vivaldi receive stable platform-prefixed IDs (`win:`, `mac:`,
`linux:`) and infer private-window flags from their browser family.

WebExtension protocol handler schemes (`ext+*` and `web+*`, such as
`ext+container:...`) are handled internally by the browser rather than
registered as OS-level URL handlers. When `OpenURL` or `OpenURLInPrivate` is
invoked with `System Default` (or an unknown synced browser ID), Wox resolves
the local default `https` browser executable directly and passes the URI to it
instead of delegating to `shell.Open`.

`OpenExternalURL` accepts HTTP, HTTPS, and mail drafts, preserving the original
string through publication so long checkout URLs and fragments are not
re-encoded. Windows uses `shell.OpenWithOwner` for ordinary links so the effective
system association takes precedence over potentially stale browser registry values.
HTTP(S) links longer than 2048 bytes retain direct browser arguments when the default
browser is known, avoiding truncation of long checkout URLs. Unknown browsers use
`shell.OpenWithOwner`; failed direct browser launches first try `shell.Open`
inside `OpenURL`, then `shell.OpenWithOwner` if that fallback also fails. macOS uses Launch Services;
Linux uses GTK owner-aware URI dispatch, preserving desktop activation and portal
context rather than replacing it with a subprocess in the native UI path.

The caller dispatches to its GUI thread and supplies only a native owner handle:
HWND on Windows, GtkWindow on Linux, and zero on macOS. Window validity, focus,
and event-loop lifetime belong to the caller. No UI window type, native header,
or session state enters this package. Linux without CGO uses the existing shell
opener; GTK builds require `gtk+-3.0`.

Launch-policy tests inject desktop launch capabilities so checkout, mail, and
fallback regressions can be tested without opening applications.
