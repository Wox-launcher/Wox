# Wox Plugin Architecture Overview

This document provides a high-level overview of the Wox plugin system for developers and AI agents.

## Core Concepts

A Wox plugin is an event-driven module that interacts with the main application via JSON-RPC.

1. **Trigger**: User types a keyword (e.g., `npm`) or a global query.
2. **Execution**: Wox spawns or calls the plugin process.
3. **Response**: The plugin returns a list of **Results** (Items) to be displayed.
4. **Action**: User selects a result, triggering an **Action** callback in the plugin.

## Plugin Types

### 1. SDK Plugins (Managed)

Designed for complex, production-grade extensions. Wox manages the lifecycle of these plugins.

- **WASM (Rust — Recommended Default)**: Written in Rust (`wox-plugin`) and compiled to `wasm32-wasip1` (`Runtime: "WASM"`, `Entry: "plugin.wasm"`). Runs in Wox's built-in `wazero` sandbox with zero external runtime dependencies, ~1–3 MB memory, explicit `Permissions`, and the green **Sandboxed** shield badge in the Store. Prefer WASM unless the plugin needs local subprocesses, arbitrary unapproved host paths, or OS-native automation outside the sandbox.
- **Node.js**: Written in TypeScript/JavaScript. Uses `@wox-launcher/wox-plugin`. Requires Node.js 20+. Use when OS-specific / host-filesystem / local-process access or npm packages are needed.
- **Python**: Written in Python 3.10+. Uses `wox-plugin`. Use when OS-specific / host-filesystem / local-process access or Python packages are needed.

**Benefits**:

- Full access to the Wox API (Notifications, Settings, Filesystem, AI, etc.).
- Persistent processes for faster response times.
- Strong typing and better tooling support.
- Multi-file layout, resources, and third-party dependencies inside a `.wox` package.

### 2. Single-file SDK Plugins

One `.py` or CommonJS `.js` file that loads into the existing Python or Node.js runtime host.

- Full Public API, same as a packaged SDK plugin.
- Query/action do not start a new process.
- Metadata lives in a comment JSON header.
- Requires Wox 2.4.2 or later. Header `MinWoxVersion` must be `>= "2.4.2"` (raise it for newer APIs).
- Saving the file reloads the plugin.
- Python can `import wox_plugin`. Single-file Node.js plugins must stay CommonJS (`module.exports.plugin`) and may `require("@wox-launcher/wox-plugin")` (injected by the host, e.g. `const { createWoxView } = require("@wox-launcher/wox-plugin")`).
- No pip/npm dependencies, relative images, or extra files.

## Development Workflow

1. **Scaffold**:
   - **WASM (Rust)**: Run `python3 scripts/scaffold_wox_plugin.py --type wasm --output-dir ./MyPlugin --name "My Plugin" --trigger-keywords my`.
   - **Node.js/Python packages**: Clone the official template repos.
     - https://github.com/Wox-launcher/Wox.Plugin.Template.Nodejs
     - https://github.com/Wox-launcher/Wox.Plugin.Template.Python
   - **Single-file SDK plugins**: Write one `.js` or `.py` file into `~/.wox/wox-user/plugins/single-file/` using the scaffold (omit `--output-dir`). Do not also create a copy in the current repository.
2. **Configure**:
   - SDK plugins: edit `plugin.json` to define metadata, trigger keywords, supported OS, features, i18n, and `SettingDefinitions`.
   - Single-file SDK plugins: edit the JSON metadata block in the file header comments. Keep `MinWoxVersion >= "2.4.2"`.
3. **Implement**:
   - `init()`: Initialize API clients and load settings. Called on every load/reload for SDK and single-file SDK plugins. Read and write user settings through the Public API setting methods so values can sync across machines. Resolve `get_cache_folder` / `GetCacheFolder` here when the plugin caches anything it can rebuild, and write those files under that path. Do not store cache with the settings API.
   - `query()` & `restore_query_result()` / `restoreQueryResult()`: Return `QueryResponse` with durable results that set `IdentityKey` / `identity_key` and `Restore` / `restore` (`Data`, optional `Dynamic`, optional `ExcludeFromHomepage`). Every result should be restorable unless it is genuinely non-restorable (temporary prompt, empty/error state, loading indicator, or ephemeral context-bound one-shot). Implement the optional `restore_query_result` / `restoreQueryResult` method to rebuild any restorable result (or return `None`/`null` if permanently deleted). Give each refinement a non-empty hotkey and prefer `Primary+Shift+<key>`. Check Wox built-ins and duplicate bindings when assigning refinement and action shortcuts. [Refinements](refinements.md) · [Hotkeys](hotkeys.md)
   - Cross-plugin results: publish the row’s typed payloads in `query()` and `restore_query_result()` / `restoreQueryResult()`. Consumers register actions in `init()` and receive the matched payload only when the user executes or submits. [Cross-plugin result actions](result_actions.md)
   - Plugin Tools: register them in `init()` at the same time as query/action features so other plugins can call the same capabilities. See `references/plugin_tools.md`. Requires Wox 2.4.5+.
   - Result rows use title, subtitle, and at most three tails. A fourth tail tag can be clipped. Add a preview only for a large body. Refresh a visible row with `UpdateResult` / `update_result`. Current rounded-rectangle tail metrics are in [tails.md](tails.md) (4-unit radius, no border).
   - Register unload callbacks if you create timers, watchers, or sockets.
4. **Internationalize**: Use the `I18n` field in `plugin.json` or the file header (recommended) or `lang/` files for packaged plugins. Single-file plugins only support inline `I18n`. See `plugin_i18n`.
5. **Validate settings-related work**:
   - Prefer the Public API setting methods for user settings. Those APIs are what Wox cloud-syncs between machines.
   - Cache is anything the plugin can rebuild: downloads, thumbnails, fetched JSON, and entity snapshots. Put those files under `get_cache_folder` / `GetCacheFolder` (`~/.wox/cache/plugins/<plugin-id>/`). Do not write them with `SaveSetting` / `SetSetting` / `save_setting` / `set_setting`. A setting write is cloud-synced even when the key is hidden, so cache stored that way fills sync history. Do not create a sibling `cache/` directory. Wox deletes the cache folder on uninstall.
   - Read `references/plugin_json_schema.md` before authoring `SettingDefinitions`.
   - For validator syntax and advanced controls, read `references/settings_patterns.md`.
6. **Package & Test Locally**:
   - **Packaged `.wox` plugins (WASM / Node.js / Python)**: Run `python3 scripts/install_wox_plugin.py ./my-plugin.wox` (or `--dir ./dist --output ./my-plugin.wox` to package and install in one cross-platform step) to atomically install and hot-reload into a running Wox instance. Do not manually copy files into `~/.wox/wox-user/plugins/<id>@<version>/`.
   - **Single-file SDK plugins**: Saving the file in `~/.wox/wox-user/plugins/single-file/` reloads it automatically.

## Minimal Single-file SDK Plugin (Quick Start)

Single-file SDK plugins are the fastest way to get a Python or Node.js plugin that can call the full Wox API. They require Wox 2.4.2 or later.

When the user does not specify a language, detect this machine: only Node.js 20+ → Node.js, only Python 3.10+ → Python, both → Node.js.

1. **Create**: Write `Wox.Plugin.<Name>.js` or `.py` into `~/.wox/wox-user/plugins/single-file/`. That is the only file to create; a running Wox instance loads it immediately.
2. **Edit**: Update the JSON metadata block in that file. Keep `MinWoxVersion >= "2.4.2"`.
3. **Implement**: Modify `query` in the same live file. Saving reloads the plugin.
4. **Run**: Trigger the plugin by typing its `TriggerKeywords` in Wox.

## Key References

- [Plugin JSON Schema](plugin_json_schema.md): Schema specification for `plugin.json`.
- [Rust WASM SDK](sdk_rust_wasm.md), [Node.js SDK](sdk_nodejs.md), [Python SDK](sdk_python.md): Detailed API documentation per runtime.
- [Plugin I18n](plugin_i18n.md): Guidelines for implementing multi-language support.
