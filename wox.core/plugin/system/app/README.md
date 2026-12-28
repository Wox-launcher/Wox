# Application launching

Normal Open keeps the existing activation-first behavior. Open New Window prefers an explicit window-creation strategy and reuses the normal Open action when no strategy is available. Errors from a supported launch are reported without retrying an ambiguous launch or cancelled elevation request.

Open New Window is always shown, including for MRU results. Support is resolved only when invoked, using the current shortcut or desktop entry. Unsupported entries launch or activate the app exactly as Open does. Query/action construction does not read launch metadata.

- Windows: recognize executable identities and preserve the original shortcut's arguments, directory, show mode and elevation through `util/shell`. Explicit executable launches accept AppUserModel.ID, IsDualMode and ToastActivatorCLSID metadata found in Firefox and Chrome shortcuts; default Shell activation and deduplication remain strict. Opaque Shell entries, incompatible launch modes and packaged applications without a supported executable entry fall back to Open.
- macOS: use `/usr/bin/open -n -a` and bundle-ID-based arguments for known browsers and VS Code. The operating system requests another instance; applications can still prohibit multiple instances.
- Linux: use GIO's desktop action API for declared `new-window`, `NewWindow`, or `new_window` actions. Otherwise, add known arguments to an in-memory copy of the desktop entry and launch through GIO. This preserves Exec field expansion, working directory and terminal handling without writing desktop files. Environment-specific behavior belongs in separate adapters if needed later; this path uses the shared freedesktop contract.

Keep application policies in this package. The Shell package exposes only generic launch metadata and execution capabilities.

Windows indexes virtual `shell:AppsFolder` entries during discovery. A message-only window subscribes to changes in that namespace. The first notification starts a three-second window that collects related events before the app watcher reconciles the snapshot. The same watcher refreshes after ten minutes without a scan, including when Shell registration fails or the directory feed is unavailable. Reindexing and plugin unload stop the listener before replacing the index. Ordinary directory monitoring runs on its own schedule.

Initial indexing and later directory checks share in-memory parse failures by file fingerprint. Shortcuts with an empty filesystem target stay skipped until the file changes or the user explicitly rebuilds the index. For ordinary read errors the change loop retries after one second and then two seconds, leaving the loop free to handle other changes while waiting. After three failed attempts the next scan can try again after two minutes. The watcher uses one retry timer across paths and publishes recovered entries through the usual change handler.

Windows shortcuts resolve their own Shell artwork before falling back to the executable. The index keeps the full-size resolved PNG separately from the preprocessed list icon, so Launchpad rendering and icon classification preserve custom resource indices. Cache freshness tracks both the shortcut and its icon resource; a missing resolved PNG also forces reparsing. Native file, file-type and Shell namespace icon caches share a rendering version, and changes to indexed artwork also require an app-cache version bump.

Apps prepare list icons in the plugin's image cache during indexing, allowing query results to reuse the final image. The index also stores the original icon reference so it can recover after the plugin cache is cleared; older indexes are upgraded as entries are reused.

Windows shortcut validation returns a specific rejection reason. Explicit launch attempts log that reason at debug level before falling back to Open; background indexing and deduplication do not log rejected shortcuts. Wire-format constants live in `util/shell/shortcut_format_windows.go`, and the default-activation and explicit-executable policies retain separate metadata allowlists.

Windows search keeps every source in the index and merges aliases only in the result snapshot. Strict Shell launch keys take precedence. When the Shell reader rejects a link, only byte-identical copies up to 1 MiB with the same resolved absolute target share a key. Internet shortcuts need exactly one URL in a single `[InternetShortcut]` section. Ambiguous files stay separate, and opening a result still uses the selected shortcut path.

Parameter references:

- [Firefox command line](https://firefox-source-docs.mozilla.org/browser/CommandLineParameters.html)
- [Chromium switches](https://chromium.googlesource.com/chromium/src/+/main/chrome/common/chrome_switches.cc)
- [VS Code command line](https://code.visualstudio.com/docs/configure/command-line)
- [Windows Terminal command line](https://learn.microsoft.com/en-us/windows/terminal/command-line-arguments)
- [Desktop entry actions](https://specifications.freedesktop.org/desktop-entry/latest/extra-actions.html)

Linux builds require the `gio-unix-2.0` pkg-config package (provided by GLib development packages alongside the existing GTK dependencies).
