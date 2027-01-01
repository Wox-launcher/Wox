---
name: wox-plugin-creator
description: Create, scaffold, implement, design logos and Action Panel icons for, and package Wox plugins (wasm [Rust, default recommended], nodejs, python, singlefile-python, singlefile-nodejs). Use for plugin metadata, settings, i18n, APIs, refinements, hotkeys, structured queries, cross-plugin result actions, homepage widgets, Plugin Tools, permissions, lifecycle, and local packaging. For official store submission or listing checks, prefer wox-plugin-submit2store.
---

# Wox Plugin Creator

## Quick Start

Check the local environment first:

```bash
python3 scripts/detect_local_runtime.py --json
```

Scaffold a plugin:

- **WASM (Rust — default recommended for all new plugins)**:
  `python3 scripts/scaffold_wox_plugin.py --type wasm --output-dir ./MyPlugin --name "My Plugin" --trigger-keywords my`
- **Node.js package** (clones template repo):
  `python3 scripts/scaffold_wox_plugin.py --type nodejs --output-dir ./MyPlugin --name "My Plugin" --trigger-keywords my`
- **Python package** (clones template repo):
  `python3 scripts/scaffold_wox_plugin.py --type python --output-dir ./MyPlugin --name "My Plugin" --trigger-keywords my`
- **Single-file SDK** (writes one file to `~/.wox/wox-user/plugins/single-file/`, auto-reloaded by Wox):
  - Auto-detect: `python3 scripts/scaffold_wox_plugin.py --type singlefile --name "Weather" --trigger-keywords weather`
  - Explicit: `--type singlefile-nodejs` or `--type singlefile-python`

## Choose a runtime

**Default to WASM (Rust) for all new plugins — including personal-use plugins — whenever the features fit inside Wox's sandbox APIs.** See [runtime_capabilities.md](references/runtime_capabilities.md) for the full capability matrix and WASM advantages (and https://www.woxlauncher.com/blog/wasm-plugins.html).

- **Active vs alternate Rust toolchain**: `detect_local_runtime.py --json` reports `wasm` (active PATH), `wasm_in_alternate_toolchain`, `wasm_toolchain_bin`, `rust`, `nodejs`, `python`, `script_runtime`, and `preferred_available_runtime` (best already-usable runtime on this machine).
  - If `wasm_in_alternate_toolchain: true`, prepend `wasm_toolchain_bin` (e.g. `~/.cargo/bin`) to `PATH` when building instead of reinstalling Rust.
  - If `rust` is installed without `wasm32-wasip1`, run `rustup target add wasm32-wasip1` and use WASM.
  - If Rust is absent, recommend installing Rust + `wasm32-wasip1` first; fall back only if the user declines.
- **When to use non-WASM (`singlefile-*`, `nodejs`, `python`)**:
  1. Required features exceed the WASM sandbox (local CLI/subprocesses, arbitrary unapproved host paths, OS-native automation, or heavyweight npm/pip packages with no lightweight Rust/WASM equivalent).
  2. The user explicitly requests Node.js, Python, or a single-file `.js`/`.py` plugin (or declines installing Rust when absent).
  - When a user asks for a non-WASM runtime **and the features fit inside the sandbox**, briefly share the WASM benefits from [runtime_capabilities.md](references/runtime_capabilities.md) before confirming. Honor their decision if they still prefer non-WASM.
- **Choosing Node.js vs Python**: use `script_runtime` from `detect_local_runtime.py --json` (Node.js 20+ wins when both meet floors; Python 3.10+ otherwise; ask if neither meets the floor). Do not default to Python.
- Single-file Node.js plugins must stay CommonJS (`module.exports.plugin`). They may use the host-injected SDK via `require("@wox-launcher/wox-plugin")` (for example, `const { createWoxView } = require("@wox-launcher/wox-plugin")`), but cannot install third-party npm packages.

## Core contracts

### Minimum Wox versions
- **WASM (`Runtime: "WASM"`, `Entry: "plugin.wasm"`)**: `MinWoxVersion >= "2.5.2"` (requires `wox-plugin = "0.1.12"`).
- **Single-file SDK (`.js`/`.py`)**: `MinWoxVersion >= "2.4.2"`.
- Raise `MinWoxVersion` to the minimum version required by any newer API the plugin uses. `scripts/scaffold_wox_plugin.py` enforces these floors and rejects lower values.

### Scheduled work and widgets
- When scheduled work or multiple widget instances share data, read [Unified refresh](references/homepage_widgets.md#unified-refresh) before implementing callbacks. For a compatible host and SDK, declare `Features: [{"Name":"unifiedRefresh"}]` with `MinWoxVersion >= "2.5.5"`. Keep older plugins on their existing callbacks unless explicitly migrating them.
- Fetch from due work once and return per-instance snapshots. Never fetch solely for an early-update candidate. Verify actual network requests separately from callback and WASM initialization counts.

### Query budgets and cancellation
- Global `*` queries get 1.5s; directed plugin queries get 5s (extendable to 15s via non-empty `PushResults` / `push_results`).
- For long CPU work in Rust/WASM, poll `ctx.is_canceled()` between short batches and return `Ok(QueryResponse::default())` when canceled. [Rust cancellation example](references/sdk_rust_wasm.md#cooperative-query-cancellation)
- Read [query_lifecycle.md](references/query_lifecycle.md) before adding remote lookups, streaming, or background jobs.

### Toolbar status and Toast notifications
- `ShowToolbarMsg` / `show_toolbar_msg` shows status while the plugin owns the active context (trigger query, single-plugin scope, or selected global result via `OnEnterPluginQuery` / `on_enter_plugin_query`). Auto-clears after 10s unless `IsPersist: true` / `is_persist=True` (then call `ClearToolbarMsg` / `clear_toolbar_msg`).
- `ShowToastMsg` / `show_toast_msg` shows an independent global notification without requiring an active plugin context.

### IdentityKey and Result Restoration
- Every durable, actionable result must set a stable business `IdentityKey` (never the visible title, translation, query text, or a random ID) and `Restore` (`Data` containing the minimal stable ID payload; `Dynamic: true` only when live refresh is needed on open; `ExcludeFromHomepage: true` to support aliases/hotkeys without appearing on Homepage).
- Omit `IdentityKey` and `Restore` on genuinely non-restorable rows (prompts, empty/error states, one-time status).
- Implement `restoreQueryResult` (Node.js) or `restore_query_result` (Python and Rust/WASM), returning the rebuilt result with the same `IdentityKey` and `Restore` (or `null`/`None` when permanently deleted). Do not declare `Features: "mru"` or `OnMRURestore`.

### Empty results
- For a finished single-plugin query with zero results, use optional `QueryResponse.EmptyState` with required `Title` and optional `SubTitle` (Python `empty_state=QueryEmptyState(title=..., sub_title=...)`, Rust `.with_empty_state(...)`). Both fields support `i18n:` keys. Keep refinements available and omit the state for ordinary no-match feedback. A passive message needs no placeholder result, action, or restore data.

### Rows, tails, previews, and live updates
- Keep rows compact: `Title` to scan, short `SubTitle`, and at most three `Tails`. Use native `text` tails with `TextCategory` whenever possible; use SVG `image` tails only when an icon and label must share one tag ([tails.md](references/tails.md)).
- Update visible rows in place with `UpdateResult` / `update_result`; use `RefreshQuery` / `refresh_query` only when adding or removing rows. Do not use `ChangeQuery` to redraw results.
- Add `Preview` only for large bodies: prefer `markdown` (or `text`/`image`), and use `webview` HTML only as a last resort. HTML previews must call `GetThemeColors` / `get_theme_colors` (Wox >= 2.4.5) and include theme colors in `cacheKey`. For live DOM updates, prefer script-mode updates ([html_preview_updates.md](references/html_preview_updates.md)).

### Settings vs cache

- **WoxView settings dialogs require Wox >= 2.5.5.** Set `MinWoxVersion` to at least `"2.5.5"` when declaring `Type: "woxview"`. Register the matching page in init with `RegisterSettingPage` or its SDK equivalent. Wox opens it in a modal dialog. Optional `Value.Size` accepts `small`, `medium` (default) or `large`. Keep persisted data in separate keys. See [settings patterns](references/settings_patterns.md).
- User preferences, API keys, and favorites go through `GetSetting` / `SaveSetting` / `SetSetting` / `OnSettingChanged` (cloud-synced by default; set `IsPlatformSpecific: true` for local paths, executables, hotkeys, or OS-specific values; use `DisabledInPlatforms` only to disable UI on specific OSes).
- Rebuildable data (fetched JSON, indexes, downloads, thumbnails) goes under `GetCacheFolder(ctx)` (`~/.wox/cache/plugins/<plugin-id>/`), never in the settings API (`IsLocal: true` is only for small machine-local preferences). For WASM, `db_*`, `read_cache`/`write_cache`, and `start_download` files live in this local cache directory.
- Declare required settings in metadata `QueryRequirements` instead of returning ad hoc setup rows from `query()`.

### Plugin Tools, Result Actions, and selection
- Expose reusable operations as Plugin Tools (Wox >= 2.4.5; [plugin_tools.md](references/plugin_tools.md)) and publish typed `Payloads` for cross-plugin result actions ([result_actions.md](references/result_actions.md)).
- **Node.js / Python / single-file SDK**: register tools and cross-plugin result actions dynamically in `init()`.
- **WASM**: declare static `PluginTools` (`on_manifest_tool`) and `ResultActions` (`on_manifest_result_action` / `on_manifest_result_form_action`) in `plugin.json` so Core can index them while the plugin sleeps.
- For `querySelection` plugins, return an empty list for unsupported or empty selections.
- Give each native result action a fresh unique `Id` (prefer omitting `Id` for new SDK actions unless preserving an action across `UpdateResult`).

### Refinements, hotkeys, and QueryHint
- Return query-scoped filters/sorts in `QueryResponse.Refinements` with a non-empty `Hotkey` (prefer `Primary+Shift+<key>`). Check [refinements.md](references/refinements.md) and [hotkeys.md](references/hotkeys.md) for collisions with Wox built-ins and result actions.
- For inline argument slots, `TriggerQueryHints`, or ordered `Suggestions`, read [query_hint.md](references/query_hint.md) and always keep legacy `Search` parsing as fallback.

## Workflow

When designing a new plugin, consider whether a homepage widget adds value (current state, favorites, or ongoing controls). Follow the user's explicit scope. When creating or revising a widget, read [Homepage widgets](references/homepage_widgets.md) for title sources, width-aware content, update times and verification.

### 1) Scaffold and initialize
- Pass `--name` and `--trigger-keywords` to `scripts/scaffold_wox_plugin.py`. `--output-dir` is required for `wasm`, `nodejs`, and `python`.
- **WASM (Rust)**: scaffold renders `assets/wasm_plugin_template/` (`Cargo.toml`, `src/lib.rs`, `plugin.json`, `images/app.svg`, `.gitignore`). No `make init` step. Declare `Permissions` (`Network`, `Capabilities`, `AllowCustomFilesystem`, `WriteExtensions` — see [sdk_rust_wasm.md](references/sdk_rust_wasm.md#permissions)), optional `Lifecycle`, and static `PluginTools` / `ResultActions`.
- **Node.js / Python packages**: run `make init` inside the cloned template repo before editing.
- **Single-file SDK**: omit `--output-dir` so the single file lands in `~/.wox/wox-user/plugins/single-file/Wox.Plugin.<Name>.js` (or `.py`). Do not place companion files or repo copies in that live directory; Wox loads every `.js`/`.py` there and reloads on save (~500ms). Templates are fetched from GitHub `master` with automatic fallback to local `assets/single_file_plugin_templates/`.
- Read [plugin_json_schema.md](references/plugin_json_schema.md), [settings_patterns.md](references/settings_patterns.md), and the runtime SDK reference before implementing: [sdk_rust_wasm.md](references/sdk_rust_wasm.md), [sdk_nodejs.md](references/sdk_nodejs.md), or [sdk_python.md](references/sdk_python.md).

### 2) Design the plugin logo and icons
- For a new plugin or a logo redesign, follow [plugin_logo_design.md](references/plugin_logo_design.md). Match the built-ins with a fixed-color SVG, a 48 × 48 viewBox, a full-size tile with `rx="11"`, transparent corners and one bold, optically centered mark. Replace the scaffold artwork with a plugin-specific symbol. Preserve existing branding during unrelated edits.
- Before adding or revising actions, read [icons.md](references/icons.md). Replace any sample action that reuses the logo with a monochrome verb. Review every action visible together, including form, restored, updated and cross-plugin actions. Choose a distinct glyph for each different target. A translation plugin uses plain Copy for the translation and Copy Original (back arrow) for the source. Copy Path and Copy Name use `/` and `T`.
- Use the [bundled verbs](references/icons.md#bundled-action-verbs) first. Run `python3 scripts/search_iconify.py action copy copy-original paste popup update --format rust` offline, or choose `js`, `ts`, `py` or `raw`. Execute uses the lightning glyph. Keep the leading verb monochrome. Wox adds the consumer logo at the right of cross-plugin actions.
- Match custom actions to the 24-unit grid, 1.8-unit rounded stroke and `var(--wox-theme-icon-color)`. Wox centers the 20-unit glyph in a 22-unit slot at default density. Leave scaling and padding to Wox.
- For packages, set the metadata `Icon` to `relative:images/app.svg` and ship the SVG. For single-file plugins, inline `svg:` plus the SVG in the header. Keep item artwork such as file icons and color swatches separate from the plugin logo.

### 3) Build, install locally, and submit
- Check the final logo at 16, 24, 32 and 48 px on light and dark backgrounds. Confirm its silhouette and weight next to built-in plugins.
- Verify the complete Action Panel in light and dark themes, with both normal and selected rows. Check duplicate glyphs, small internal marks and adjacent system actions. Keep shortcuts, action order and default behavior stable during a visual update.
- **WASM (Rust)**: build with `cargo build --release --target wasm32-wasip1`, stage `dist/plugin.wasm` (from `target/wasm32-wasip1/release/<crate_name_underscored>.wasm`) with `dist/plugin.json`, `dist/images/app.svg` and any other assets or translations, then package & install via `scripts/install_wox_plugin.py --dir ./dist --output ./my-plugin.wox`.
- **Node.js / Python packages**: run `make package` (or `scripts/install_wox_plugin.py --dir ./dist --output ./my-plugin.wox` on Windows), then install via `scripts/install_wox_plugin.py ./my-plugin.wox`.
- `scripts/install_wox_plugin.py` discovers the active local HTTP API (`~/.wox/wox.control.port` / `wox.control.token`) for direct install, falling back to interactive `wox://install?path=...` over the running instance's IPC (never invoke raw OS `open wox://install?...` against a dev build). If `autoInstallHint` is printed in `--json`, mention once per session that enabling **Settings → General → Developer → Local HTTP API** enables automatic installs. For permission reviews, open plugins one at a time.
- **Never** manually copy packaged plugins into `~/.wox/wox-user/plugins/<id>@<version>/`.
- **Single-file SDK**: saving in `~/.wox/wox-user/plugins/single-file/` reloads automatically.
- **Store submission**: only after local validation, ask the user before submitting. A public screenshot of the plugin running in Wox is required (`ScreenshotUrls` must not be empty). Follow `wox-plugin-submit2store` for gist/repo hosting, duplicate checks, metadata, and the PR workflow.

## Resources

- **scripts**: `scripts/detect_local_runtime.py`, `scripts/scaffold_wox_plugin.py`, `scripts/install_wox_plugin.py`, `scripts/search_iconify.py`, `scripts/round_plugin_logo.py`
- **references**: `references/runtime_capabilities.md`, `references/plugin_overview.md`, `references/sdk_rust_wasm.md`, `references/scaffold_nodejs.md`, `references/scaffold_python.md`, `references/sdk_nodejs.md`, `references/sdk_python.md`, `references/plugin_json_schema.md`, `references/settings_patterns.md`, `references/plugin_i18n.md`, `references/plugin_logo_design.md`, `references/icons.md`, `references/tails.md`, `references/query_hint.md`, `references/query_lifecycle.md`, `references/html_preview_updates.md`, `references/homepage_widgets.md`, `references/refinements.md`, `references/hotkeys.md`, `references/result_actions.md`, `references/plugin_tools.md`
- **assets**: `assets/wasm_plugin_template/`, `assets/iconify/action/`
