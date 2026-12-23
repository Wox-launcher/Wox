# Runtime Capabilities Matrix

Wox defaults to **WASM (Rust)** for all new plugins — including personal-use plugins — whenever the required features fit inside the sandbox.

| Capability | WASM (Rust) | Node.js / Python (`.wox`) | Single-file SDK (`.js`/`.py`) |
| --- | --- | --- | --- |
| Minimum Wox version | `>= 2.5.2` | `>= 2.0.0` (raise for newer APIs) | `>= 2.4.2` (raise for newer APIs) |
| External runtime for end users | None (built into Wox via `wazero`) | Node.js 20+ / Python 3.10+ | Node.js 20+ / Python 3.10+ |
| Sandbox & green shield badge | Default-zero sandbox, Core-enforced | Full user-account host access | Full user-account host access |
| Background auto-upgrade | Safe when no new permissions requested | Requires trusting full host code | Requires trusting full host code |
| HTTP requests | Allowlisted (`Permissions.Network`) | Full access | Full access |
| User-authorized directory read | Supported (`filesystem_read` + `dirPath` or runtime prompt) | Full access | Full access |
| User-authorized directory write | Supported (`filesystem_read` + `filesystem_write` + `AllowCustomFilesystem: true` + `WriteExtensions` + `ReadWrite` runtime grant) | Full access | Full access |
| Arbitrary unapproved host paths | Not supported | Supported | Supported |
| Local CLI / subprocesses / OS APIs | Not supported | Supported | Supported |
| Third-party npm / pip packages | Not supported (use Rust crates) | Supported | Not supported (std lib only) |
| Plugin Tools | Static in `plugin.json` (`on_manifest_tool`) | Dynamic in `init()` | Dynamic in `init()` |
| Cross-plugin Result Actions | Static in `plugin.json` (`on_manifest_result_action` / `on_manifest_result_form_action`) | Dynamic in `init()` | Dynamic in `init()` |
| SQLite / rebuildable cache | Built-in sandboxed SQLite (`db_*`) & cache API | Manual under `GetCacheFolder` | Manual under `GetCacheFolder` |
| Homepage Widgets | Supported | Supported | Supported |
| Global Glances | Supported | Not supported | Not supported |
| Local install / reload | `.wox` via `scripts/install_wox_plugin.py` | `.wox` via `scripts/install_wox_plugin.py` | Auto-reload on save in `~/.wox/wox-user/plugins/single-file/` |

## Why Wox Recommends WASM

When a user asks for a non-WASM runtime (or prefers not to install Rust) **and the plugin's features fit inside the sandbox**, briefly share these advantages before confirming their choice (see https://www.woxlauncher.com/blog/wasm-plugins.html):

- **Zero runtime setup**: runs inside Wox's built-in `wazero` runtime with no external Node.js/Python installation or version drift across Windows, macOS, and Linux.
- **Lighter, faster on-demand execution**: no separate interpreter process; starts on demand, sleeps when idle, caches compiled modules, and tracks per-plugin memory in Wox Doctor (~1–3 MB).
- **Default-zero sandbox & visible permissions**: host filesystem, environment variables, and raw sockets are blocked by default; network allowlists, capabilities, and authorized folders are enforced by Core, shown with the green **Sandboxed** shield badge, and inspectable/revocable in Privacy settings.
- **Safer background auto-upgrades**: updates with no new permissions can auto-upgrade in the background, while new permission requests pause for user approval.
