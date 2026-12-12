---
name: wox-plugin-creator
description: Create, scaffold, implement, design logos for, and package Wox plugins (wasm [Rust, default recommended], nodejs, python, singlefile-python, singlefile-nodejs). Use for plugin metadata, settings, i18n, APIs, refinements, hotkeys, structured queries, cross-plugin result actions, homepage widgets, Plugin Tools, permissions, lifecycle, and local packaging. For official store submission or listing checks, prefer wox-plugin-submit2store.
---

# Wox Plugin Creator

## Quick Start

- **WASM (Rust — default recommended for new packaged plugins)**:
  - Stronger security (isolated WebAssembly sandbox with zero default filesystem, environment, or network access; explicit permission allowlist; green shield badge in the Wox Store), ~1–3 MB memory footprint, millisecond cold start, and zero external runtime dependencies for end users.
  - Read [Rust WASM SDK](references/sdk_rust_wasm.md) for `Cargo.toml`, `plugin.json` (`Runtime: "WASM"`, `Entry: "plugin.wasm"`), `WoxPlugin` + `export_wox_plugin!`, `cargo build --release --target wasm32-wasip1`, and `.wox` ZIP packaging.
- Scaffold a Node.js plugin (clones template repo):
  - `python3 scripts/scaffold_wox_plugin.py --type nodejs --output-dir ./MyPlugin --name "My Plugin" --trigger-keywords my`
- Scaffold a Python plugin (clones template repo):
  - `python3 scripts/scaffold_wox_plugin.py --type python --output-dir ./MyPlugin --name "My Plugin" --trigger-keywords my`
- Scaffold a single-file SDK plugin (fetches the latest template from GitHub; plugin-id auto-generated; writes **one** file into the live user plugin directory so a running Wox instance can load it immediately). Omit `--output-dir`; default is `~/.wox/wox-user/plugins/single-file/` (Windows: `%USERPROFILE%\.wox\wox-user\plugins\single-file\`):
  - Auto-detect this machine: `python3 scripts/scaffold_wox_plugin.py --type singlefile --name "Weather" --trigger-keywords weather`
  - Explicit Node.js: `python3 scripts/scaffold_wox_plugin.py --type singlefile-nodejs --name "Weather" --trigger-keywords weather`
  - Explicit Python: `python3 scripts/scaffold_wox_plugin.py --type singlefile-python --name "Weather" --trigger-keywords weather`

## Query budgets and slow work

- Treat `*` as a fast global search path. The current scheduler gives each plugin 1.5 seconds for global queries and 5 seconds for queries directed to a plugin, such as `repo search fix` when `repo` is the trigger keyword.
- A nonempty result batch accepted via `PushResults` / `push_results` can extend a running directed query, up to 15 seconds total. Give users useful partial results when available. For work that can exceed the budget or must continue after the launcher closes, offer a named action that starts the job and gives the user a way to monitor or cancel it.
- For a Rust/WASM query that scans a large index or does other long CPU work, check `ctx.is_canceled()` between short batches and return `Ok(QueryResponse::default())` when canceled. This lets the next query reuse the same instance and index. [Rust query example](references/sdk_rust_wasm.md#cooperative-query-cancellation)
- Handle cancellation when the user changes the query or hides the launcher. Read [Query lifecycle and long-running work](references/query_lifecycle.md) before adding remote lookup, streaming, or background work. It covers timeout and circuit-breaker behavior, how to guide the user, and Node.js and Python cancellation.

## Toolbar status and Toast notifications

Choose the API by lifetime and scope:

- `ShowToolbarMsg` / `show_toolbar_msg` displays immediate status in the current
  launcher toolbar. It is available while the plugin owns the current context:
  a trigger-keyword query, a query scoped to this one plugin, or a global query
  while one of this plugin's results is selected. The same selected-result
  rule applies to ownerless selection and multi-plugin scoped queries. This includes plugins whose
  only trigger keyword is `*`. For global results, use `OnEnterPluginQuery` /
  `on_enter_plugin_query` and its callback context to publish the status once
  a result is selected; the initial global `query` runs before selection.
  Result actions also receive the selected result's context.
- A toolbar message disappears after 10 seconds by default; each update resets
  the timer. For ongoing work or actionable errors, set `IsPersist: true` /
  `is_persist=True` and explicitly call `ClearToolbarMsg(ctx, id)` /
  `clear_toolbar_msg(ctx, id)` when it is no longer needed. Wox also automatically
  clears messages when the user leaves the plugin context. In a global or other
  ownerless query, selecting another plugin or having no selected result leaves
  that context; switching between results from the same plugin keeps the message.
  Preserve the original
  session and query context for asynchronous updates. If the user leaves a plugin
  and later returns to it in the same query, an earlier callback can still update
  the toolbar; name the relevant object in messages about a particular item.
- `ShowToastMsg` / `show_toast_msg` displays an independent global notification
  and does not require an active plugin context. Use it for one-off events and
  optional notification actions. The legacy `Notify` / `notify` API is
  deprecated and also displays a Toast.

## Choose a plugin type

- **WASM SDK plugin (`.wox`, default recommended)**: compiled Rust `wasm32-wasip1` module (`Runtime: "WASM"`, `Entry: "plugin.wasm"`) running inside Wox's built-in `wazero` WebAssembly sandbox. Zero default filesystem, environment, or network access; explicit `Permissions.Network` / `Permissions.Capabilities` allowlist; ~1–3 MB memory; zero external runtime dependencies for end users; and receives the green **Sandboxed** shield badge in the Wox Store and Installed list.
- **Node.js / Python SDK plugin (`.wox`)**: multi-file package with npm/pip dependencies, resources, TypeScript/Python, and `plugin.json`. Use when the plugin needs host-OS capabilities outside the WASM sandbox.
- **Single-file SDK plugin**: one `.py` or CommonJS `.js` file with full Public API, loaded into the existing Python/Node runtime host. No extra process per query. Create and edit **only** `~/.wox/wox-user/plugins/single-file/Wox.Plugin.<Name>.js` (or `.py`); Wox watches that directory and reloads on save. Requires Wox 2.4.2+; header `MinWoxVersion` must be `"2.4.2"`. Use for quick personal scripts or when the user asks for a single-file `.js`/`.py` plugin.

Node.js first version must stay CommonJS (`module.exports.plugin`) and must not import `@wox-launcher/wox-plugin`.

## Choose a runtime language

**Default to WASM (Rust)** for new packaged plugins whenever the plugin works through Wox's general sandbox APIs (queries, HTTP requests via `HttpFetch` / `HttpFetchBatch`, settings, translations, clipboard, `OpenURL`, `WoxView`, `UpdateResult`, MRU, scheduled refreshes, static `PluginTools`).

Use WASM for local file reads and directory listing when the user can grant access. For a directory configured by the user, use a `dirPath` setting. To request access to a specific file or directory at runtime, declare `filesystem_read` in `Permissions.Capabilities`, set `Permissions.AllowCustomFilesystem: true`, and call `request_filesystem_permission` from a user-triggered action. Once granted, use `read_file`, `list_dir`, or `stat_path` as appropriate. See [Rust WASM SDK permissions](references/sdk_rust_wasm.md#permissions).

Use **Node.js**, **Python**, or **single-file SDK** only when one of these applies:

1. The user explicitly requests Node.js, Python, or a single-file `.js`/`.py` plugin (including a `.py` or `.js` output filename).
2. The plugin requires capabilities intentionally outside the WASM sandbox, such as:
   - Spawning local CLI tools, shells, or background OS processes
   - Writing directly to arbitrary host paths, such as modifying another application's files or database in place
   - OS-specific automation or native system APIs (e.g., setting desktop wallpaper, AppleScript/Win32/DBus calls)
   - Heavyweight third-party npm/pip packages with no lightweight Rust/WASM equivalent

When using Node.js or Python and the user does not specify which one, detect this machine before scaffolding. Do not default to Python.

1. Run `python3 scripts/detect_local_runtime.py` (use `python` if `python3` is missing). It prints `nodejs`, `python`, or `none`.
2. If that script cannot run, check the floors yourself: `node --version` for Node.js 20+, and `python3 --version` for Python 3.10+. On Windows also try `py -3 --version` and `python --version`.
3. Decision:
   - Only one runtime meets the floor → use that runtime
   - Both meet the floor → use Node.js
   - Neither meets the floor → ask the user which language they want
4. Map the choice to `--type`: `singlefile-nodejs` / `singlefile-python`, or `nodejs` / `python`. `--type singlefile` applies the same detection inside the scaffold.

## Workflow

When designing a new plugin, ask what the user would want to see on the homepage before typing a query. If the plugin already provides useful current state, favorites, or controls for an ongoing activity, implement a homepage widget alongside its query flow. Weather for a saved city and the currently playing track are good fits. A one-shot text formatter that needs fresh input can stay query-only. Follow the user's explicit scope. [Homepage widget guide](references/homepage_widgets.md)

### 1) Scaffold plugin files

- Use `scripts/scaffold_wox_plugin.py` for `nodejs`, `python`, `singlefile`, `singlefile-python`, or `singlefile-nodejs`.
- Pass `--name` and `--trigger-keywords` for every runtime. The scaffold exits without them. `--output-dir` is required for packaged SDK plugins; omit it for single-file SDK plugins so the file lands in `~/.wox/wox-user/plugins/single-file/`.
- For Node.js and Python packages, the scaffold clones the official template repos and replaces placeholders like `{{.ID}}`, `{{.Name}}`, `{{.Description}}`, `{{.TriggerKeywordsJSON}}`, `{{.Author}}`.
- Before starting work in a new SDK plugin project, run `make init` in the project root when the project has not been initialized yet.
- Single-file SDK plugins are **single-file** host-loaded plugins. Prefer filenames like `Wox.Plugin.<Name>.js` or `Wox.Plugin.<Name>.py`.
- **Single-file SDK destination**: create and implement the plugin as one file in `~/.wox/wox-user/plugins/single-file/` (Windows: `%USERPROFILE%\.wox\wox-user\plugins\single-file\`). That directory is what a running Wox instance loads; saving reloads after about 500ms, so the user can query the trigger keyword immediately. Omit `--output-dir` when using the scaffold. Do not also create a copy under the current repository (`plugins/`, workspace root, or a new folder). Pass `--output-dir` only when the user asks for a different path.
- Do not put companion files (`*.test.js`, README, extra modules) in the live directory. Wox loads every `.js` and `.py` there as a plugin.
- Single-file SDK plugins must set header `MinWoxVersion` to `"2.4.2"`. The scaffold applies this default when `--min-wox-version` is omitted. Do not lower it; Wox 2.4.2 is the first release that can load this plugin type, and store/CI reject older floors.
- For single-file SDK plugins, the scaffold downloads the selected template from the official Wox repository’s `master` branch at creation time. Creating a scaffold requires network access.
- Prefer standard library features; avoid third-party dependencies unless absolutely necessary. Single-file SDK plugins cannot use pip/npm packages.
- For SDK usage and API details, read `references/sdk_rust_wasm.md` (WASM default), `references/sdk_nodejs.md`, or `references/sdk_python.md`.
- For WASM plugins, declare `Permissions` (`Network` host allowlist and `Capabilities` such as `clipboard_write`, `open_url`, `plugin_tools`), optional `Lifecycle` (`on_demand`, `scheduled` with `IntervalSeconds >= 1` + `Handler`, `background`), and static `PluginTools` in `plugin.json`. Handle `on_scheduled` / `on_manifest_tool` in `WoxPlugin`.
- When a result represents usable text, a URL, an image, files, a directory, or a custom object, publish it in `Payloads` / `payloads`. To offer an operation on another plugin’s results, register a stable action in `init()`. See [Cross-plugin result actions](references/result_actions.md) for matching rules, execute and form examples, and the selection and Plugin Tool entry points.
- For plugins declaring `querySelection`, return results only for selection types and content the plugin can process. Return an empty results list for unsupported, missing, or empty selection data instead of showing usage or help rows for unrelated selections.
- Keep a result on the row. `Title` is the name to scan. `SubTitle` is one short identity line, such as a code, place, or source. `Tails` are the few facts that must stay visible, such as a price and its change. Use at most three tail tags on one result. A fourth tag can be clipped, so part of a tag is not shown. Put any further fact in the subtitle, the copied text, or a preview. Do not add `Preview` for a quote, status, short record, or anything that fits on that row.
- A durable result must set `IdentityKey` (Python `identity_key`, script JSON `identity_key`) and `Restore` (Python `restore`, script JSON `restore`) whenever it represents an actionable item that can be reopened later (paths, URLs, notes, bookmarks, sessions, commands, converters, calculators, etc.). Wox uses `IdentityKey` for usage history, query pins, Result Bindings, and Homepage matching. The value must identify that one result and no other result from the plugin, and it must stay the same when the title, subtitle, translation, score, or query text changes. Use the item's own id, such as a path, URL, note id, command id, or record id. Do not use the visible title, a translated string, the current query, a random id, or one shared key for a whole list. The same item returned from search and from `RestoreQueryResult` must use the same key. `score_key` / `ScoreKey` is only the older name. Omit `IdentityKey` and `Restore` only on genuinely non-restorable temporary results: a prompt, an empty or error state, a one-time status, or a row that exists only for the current selection or query and cannot meaningfully be reopened later.
- Give each native action returned in `Result.Actions` / `Result.actions` a unique `Id` (`id` in Python) across results and query invocations, including execute and form actions. Older plugin hosts cache callbacks by action ID alone, so reusing an ID such as `open` can execute another result's callback. For new SDK result actions, prefer omitting the ID and letting the host generate it; create a fresh action object for each result and query. When an explicit ID is needed, use a UUID or combine a unique query ID, result identity, and action kind. Keep the ID for the lifetime of the displayed action when using `UpdateResult` / `update_result`, especially when preserving an existing callback; use action context data for stable business identity instead. This rule concerns action IDs, not result IDs or the stable `IdentityKey` above. If a fixed ID is essential, verify the supported host versions and ensure callbacks cannot collide.
- A text tail already has a theme-aware rounded container. Use an SVG image tail only when that tag must also contain an icon. Match the launcher metrics below, and see [Simulated tail tags](#simulated-tail-tags).
- Refresh a visible row in place with `UpdateResult` / `update_result`. Remember the results returned by the latest `query()`. Replace that list on the next query. When a background refresh or an action changes a row that is still on screen, call `UpdateResult` with the same result `Id` and only the fields that changed (`Title`, `SubTitle`, `Icon`, `Tails`, `Actions`, `Payloads`). The query text stays put and the list does not reload. Use `RefreshQuery` / `refresh_query` only when rows must be added or removed and `UpdateResult` cannot express that. Do not use `ChangeQuery` to redraw results.
- Add `Preview` only for a large body that cannot fit the row: a long document, many fields, a chart, a gallery, or syntax highlighting. When a preview is required, use `markdown` for prose, lists, links, and images. Use `text` or `image` when that is the whole preview. Use `webview` HTML only after markdown cannot express it, such as syntax highlighting, folding, or an interactive layout. HTML is the last option because the webview can steal query focus, miss launcher theme colors, and hit layout bugs. There is no separate `html` preview type; HTML uses `webview` with a JSON-encoded `html` field and no local HTTP server. See the HTML preview examples in the SDK references.
- For dynamic updates to an existing HTML WebView, prefer script-mode `UpdateResult` / `update_result` with `{"updateMode":"script","script":"..."}` instead of repeatedly replacing the full HTML. Update existing DOM nodes to preserve scrolling, text selection, and animations. This does not change the rule that HTML is the last preview option. Read [HTML preview updates](references/html_preview_updates.md) for the contract, lifecycle, safe serialization, and Python/Node.js examples.
- Do not rasterize documents as SVG/`image` previews; those scale as pictures, cannot select text, and do not follow theme colors.
- When HTML is required, follow the current Wox theme. Call `GetThemeColors` / `get_theme_colors` (Wox >= 2.4.5) when building the HTML and paint opaque `Background`, `Text`, `SecondaryText`, `Border`, `Accent`, `AccentText`, and `Selection`. Use `Dark` to choose a light or dark syntax palette. Do not hardcode only a dark page, and do not rely on `transparent` or `prefers-color-scheme` as a substitute for the launcher palette. Include a theme color in `cacheKey` so the preview refreshes after a theme change. If the API is missing, fall back to a dark and a light default.
- For inline command arguments or atomic query blocks, read [QueryHint](#queryhint). Command declarations contain suffix templates; `ChangeQuery` contains a complete instance. Keep legacy text parsing when structure is absent.
- Return query-scoped filters and sort controls in `QueryResponse.Refinements`. Give each refinement a non-empty `Hotkey` (Python `hotkey`) and prefer `Primary+Shift+<key>` to leave common `Primary+<key>` chords available for actions. See [references/refinements.md](references/refinements.md) for platform formatting and examples.
- Before assigning refinement or result action hotkeys, read [references/hotkeys.md](references/hotkeys.md). Prefer defaults that avoid Wox window commands, launcher bindings, focused-editor commands, and shortcuts for the plugin's preview type. Check refinements and actions together for duplicates. Choose another chord for a conflicting refinement shortcut. Result action shortcuts are optional.
- For `plugin.json`, `SettingDefinitions`, `QueryRequirements`, validators, dynamic settings, and feature flags, read `references/plugin_json_schema.md` first.
- When implementing an SDK or single-file SDK plugin, also register Plugin Tools in `init()` for capabilities other plugins should be able to call. Query results and actions stay for the user; tools expose the same work as structured operations. Read `references/plugin_tools.md` first. Requires Wox >= 2.4.5 (`MinWoxVersion` `"2.4.5"` or newer). Do not declare tools in `plugin.json`.
- SDK and single-file SDK plugins should make every durable query result restorable unless it is genuinely non-restorable (for example: prompts, empty/error states, one-time status rows, or transient context-only rows — explain why if skipped). Set `Restore` (`restore` in Python/Rust/script JSON) with `Data` containing the minimal stable identifier payload needed to rebuild that result, set `Dynamic: true` only when the item needs an async live refresh when Homepage/Result Alias opens (never for static items), and set `ExcludeFromHomepage: true` if the item should support Result Hotkeys/Aliases without appearing on Homepage. Implement `restoreQueryResult` (Node.js/Rust) / `restore_query_result` (Python) returning the refreshed `Result` with the same `IdentityKey` and `Restore`, or `null`/`None` when the underlying item no longer exists. Static restorable results render their offline snapshotted `Actions` at 0ms with zero plugin wakeup until the user executes an action; `RestoreQueryResult` only runs when refreshing a `Dynamic: true` item or waking an offline action. Do not declare `Features: "mru"`, `Params.Handler`, or `OnMRURestore` in new plugins.
- Persist user settings through the Public API (`GetSetting` / `SaveSetting` / `SetSetting` / `OnSettingChanged`, or Python `get_setting` / `save_setting` / `set_setting` / `on_setting_changed`). A normal setting write is cloud-synced and follows the user across machines. Use these APIs for preferences, API keys, favorites, and account configuration.

### Cache stays out of the settings API

Anything the plugin can rebuild is cache: fetched JSON, subject or entity snapshots, search indexes, downloaded files, and thumbnails. Write that data under the plugin cache folder. Do not pass it to `SaveSetting`, `SetSetting`, `save_setting`, or `set_setting`.

Plugin settings are cloud-synced. Each settings write becomes a sync record and is copied to the user's other devices, including a hidden key that is absent from `SettingDefinitions`. A cache blob stored this way is uploaded on every refresh and fills sync history. `IsPlatformSpecific` still syncs; it only keeps a separate value per operating system. `IsLocal` / `is_local` is for a small machine-local preference that must remain in the settings store, such as a window position. It is not a place for cache.

- For WASM plugins, `read_cache`/`write_cache`, plugin SQLite (`db_exec`/`db_query`/`db_delete`/`db_rename`), and `start_download` files all live in this same machine-local cache directory: they are never cloud-synced, stay on the local machine only, and may be deleted. Treat them as rebuildable data and keep all configuration and persistent preferences in the settings API (`GetSetting`/`SaveSetting`/`SetSetting`).
- Call `GetCacheFolder(ctx)` / `get_cache_folder(ctx)` once in `init()`, keep the path, and write cache files under it.
- If the API returns an empty path, report the failure or disable caching; never fall back to a user-data or working-directory cache. Pass the resolved path explicitly to background processes or tasks that need it.
- The folder is `~/.wox/cache/plugins/<plugin-id>/`. Wox creates it and deletes it when the plugin is uninstalled.
- Do not invent a `cache/`, `tmp/`, `downloads/`, or `data/` directory beside the plugin file, under user data, or under a hardcoded name.
- When authoring `SettingDefinitions`, always decide whether each setting is platform-specific before shipping it. Wox cloud sync replicates normal plugin settings across devices, so local paths, executable paths, shell commands, hotkeys, system integrations, browser profiles, and application paths should usually set `IsPlatformSpecific: true`. Account IDs, API keys, remote service hosts, and cross-platform user preferences should usually keep `IsPlatformSpecific: false`.
- Use `DisabledInPlatforms` only to disable a setting on selected platforms. It does not isolate stored values; use `IsPlatformSpecific` when the value must differ per platform after cloud sync.
- When a plugin cannot run a query without required settings such as access keys, declare those requirements in metadata `QueryRequirements` instead of returning ad hoc setup results from `query()`.
- For ready-to-copy patterns such as validated textbox/select fields, editable tables, AI model selectors, and dynamic preview settings, read `references/settings_patterns.md`.
- For Python settings APIs, note that helper builders are limited; advanced settings are often created by constructing `PluginSettingDefinitionItem` and value objects directly.

### 2) Design the plugin logo and author other icons

- When creating a plugin or designing its logo, use the Icon Design workflow adapted in [references/plugin_logo_design.md](references/plugin_logo_design.md). This generator and its rounded-square mask are for the plugin's identity logo in metadata, not for result, action, setting, or other functional icons. Create a distinctive iOS-like rounded-square logo with transparent corners. Respect an existing or user-supplied logo when the user wants to keep it.
- Read [references/icons.md](references/icons.md) before choosing result, action, or other functional icons. Prefer SVG for these icons; use other supported formats when appropriate to the content or explicitly requested. Result icons may be colorful; Action Panel leading icons must be monochrome and theme-adaptive.
- Scaffold icons are placeholders; replace the plugin identity placeholder with the designed logo. Keep or replace other scaffold icons with suitable SVGs.
- Prefer a bundled monochrome verb from `assets/iconify/action/` (copy, open, execute/lightning, delete, edit, paste, add, search, settings). These SVGs already use `var(--wox-theme-icon-color)` so the Action Panel can tint them to the row label.
- Do not use emoji, brand logos, the plugin logo, or mixed-color result art as the leading action icon. The panel only tints SVGs that contain the theme variable; anything else stays authored and looks inconsistent next to system actions.
- Execute actions use the lightning verb (`action/execute.svg`), not a gear or play triangle. Settings actions use the gear.
- For a new action metaphor, fetch a monochrome Iconify outline with `scripts/search_iconify.py` (it rewrites `currentColor` to the theme variable by default). Use `--no-wox-theme` only for colorful **result** icons.
- Single-file SDK plugins cannot use relative image paths. Inline action SVGs and prefer inline SVGs for results; emoji/URL/base64 are also available for result identity. Embed a generated plugin logo in metadata as described in `references/plugin_logo_design.md`.

### 3) Package, install locally, and submit plugin

- **Local install & live reload (packaged `.wox` plugins — WASM, Node.js, Python)**:
  - Use `scripts/install_wox_plugin.py` (cross-platform, requires no `zip` or `make` on Windows) to package and/or install into a running Wox instance:
    - Install an existing `.wox` package: `python3 scripts/install_wox_plugin.py ./my-plugin.wox`
    - Package a staged build directory (e.g. `dist/`) and install immediately: `python3 scripts/install_wox_plugin.py --dir ./dist --output ./my-plugin.wox`
    - Package only (without installing): `python3 scripts/install_wox_plugin.py --dir ./dist --output ./my-plugin.wox --package-only`
  - For direct installation enable **Settings → General → Developer → Local HTTP API**. Run the script without a port argument, even for custom ports. On each install it reads the active port from `~/.wox/wox.control.port` and the token from `~/.wox/wox.control.token`, then calls `POST /api/v1/plugins/install` on `127.0.0.1`. An explicit `--port` overrides `WOX_API_PORT`, which overrides discovery.
  - Default mode falls back to the interactive Wox installer (`wox://install?path=...`) when the API is unavailable or WASM permissions need review. Authentication failures stop the install. Use `--mode direct` for unattended runs or `--mode ui` for interactive installation.
  - To target the **exact running Wox instance** (including local dev builds such as `./__debug_bin_wox` or custom `--wox-data-dir` / `WOX_TEST_DATA_DIR` instances), UI mode first forwards `wox://install?path=...` over Wox's single-instance local IPC endpoint for that data directory and falls back to the OS protocol handler (`open` / `xdg-open` / `os.startfile`) only when no running instance is listening there. Never invoke raw OS `open wox://install?...` against a dev build—the OS URL handler may launch a different installed app bundle (e.g. `/Applications/Wox.app`) instead of the running dev binary. Always use `install_wox_plugin.py` (passing `--wox-data-dir` if non-default), or pass the `.wox` path directly to the exact running Wox executable.
  - When the installer opens, tell the user to confirm the pending installation in Wox. If multiple plugins require interactive permission review, open them **one at a time** and wait for the user to confirm each one before triggering the next so Wox's confirmation UI is not overwritten. If the script prints an automatic installation tip (`autoInstallHint` in `--json`), mention **once per development session** in the user's language that enabling **Settings → General → Developer → Local HTTP API** lets the AI install subsequent builds automatically. If already enabled, check that Wox is running and that no stale port override is set. Keep manual installation available and never ask the user to paste the token. Skip this tip for permission reviews and explicit `--mode ui` installs.
  - **Never** manually copy files into `~/.wox/wox-user/plugins/<id>@<version>/`. A running Wox instance does not watch or hot-reload that directory, and manual copies bypass manifest validation, atomic rollback, and permission review.
- For SDK plugins cloned from templates, run `make package` inside the template repo (or use `scripts/install_wox_plugin.py --dir dist` on Windows).
- Single-file SDK plugins embed JSON metadata in the file header. Keep `MinWoxVersion` as `"2.4.2"`.
- **Publish a single-file SDK plugin** on a public GitHub gist. That is the simplest store host. Reference: https://gist.github.com/qianlifeng/04a9609de66eaa582a473f5852450ede
  1. Create one public gist file named `Wox.Plugin.<Name>.js` or `Wox.Plugin.<Name>.py`. The store `DownloadUrl` path must end with `.js` or `.py` (a gist URL without that suffix will not install). Example: `gh gist create --public --desc "Wox.Plugin.YouTube" Wox.Plugin.YouTube.js`
  2. A screenshot of the plugin running in Wox is required. If the user has not provided one, stop and ask for it; do not continue the store submission without it. Use a cropped Wox launcher screenshot that shows the query and the plugin's real results, like https://raw.githubusercontent.com/Wox-launcher/Wox.Plugin.ColorPicker/main/images/screenshot1.png. Do not submit an icon, a README image, source code, or a full-desktop capture. Upload the screenshot and icon to GitHub (drag them onto the gist page or a gist comment). Copy the resulting `https://gist.github.com/user-attachments/assets/<id>` URLs, for example `https://gist.github.com/user-attachments/assets/7502acdc-1ea5-4ef6-a3fb-31875353dabe`.
  3. Then follow `wox-plugin-submit2store`: clone Wox and add a `store-plugin.json` entry. `Website` is the gist HTML URL, `DownloadUrl` is the gist raw URL including the filename (`https://gist.githubusercontent.com/<user>/<gist-id>/raw/Wox.Plugin.<Name>.js`), `IconUrl` and `ScreenshotUrls` are the user-attachments URLs. Runtime is `nodejs` or `python`. Do not ship a `.wox` for this plugin type.
- For packaged SDK plugins, use `wox-plugin-submit2store` with a GitHub repository and `.wox` release. Ask the user before submitting to the store. The store entry still requires at least one public screenshot; do not submit while `ScreenshotUrls` is missing or empty.

## Simulated tail tags

Prefer a native `text` tail whenever the label is only text. Wox draws compact rounded rectangles and owns theme, selected-row colors, font rendering, and density scaling. Use at most three tails on one result; additional facts belong in the subtitle, copied text, or a preview.

Use an SVG `image` tail only when an icon and label must share one tag. Match the current native text-tail geometry; do not reuse the old pill shape or outlined capsule examples. At normal density, the logical dimensions are:

| Property | Value |
| --- | --- |
| Height | 22 |
| Corner radius | 4 (`rx="4"`), not half the height |
| Side inset | 7 on each side; text-only width is measured text width plus 14 |
| Font | 11, regular weight |
| Border | None; omit `stroke` |
| Default | Row foreground text; background uses the same RGB at alpha 13/255, or 24/255 when selected |
| Success | Fill `#027A48`, label `#FFFFFF` |
| Danger | Fill `#B42318`, label `#FFFFFF` |
| Warning | Fill `#B54708`, label `#FFFFFF` |

Use native `TextCategory` / `text_category` for semantic text tails. Status fills remain solid; ordinary metadata has a subtle background. Do not make every secondary fact a status badge just to add color.

For an icon-and-label SVG, width is `7 + icon width + gap + measured label width + 7`. Set `ImageWidth` to that width and `ImageHeight` to 22, or the launcher defaults to a 20px image slot. For example, a 90-unit tag starts with `<svg viewBox="0 0 90 22" ...><rect width="90" height="22" rx="4" fill="#027A48"/>...`, with no stroke. Keep the image-tail corners consistent with adjacent native tags.

Image tails keep their authored colors; Wox does not automatically apply text-tail selection or theme styling to them. For neutral metadata, prefer native text instead of hardcoding white text on a transparent SVG. If a custom image is necessary, use `GetThemeColors` / `get_theme_colors` to choose readable light/dark colors and include those colors in its cache key. Avoid claiming an SVG matches selected-row styling when the plugin has no selection state.

Draw side-by-side icon labels as filled glyph paths inside the SVG. The SVG rasterizer does not draw general `<text>`. One `<text text-anchor="middle">` whose `x` is the viewBox center is extracted and painted centered on the whole image; it is unsuitable for a label beside an icon because that shifts the intended spacing.

## QueryHint

`QueryHint` is optional semantic background guidance for `input` queries. It can
carry actual argument values, but must never turn continuous input into a mandatory
form. Preserve normal caret movement, cross-element selection, deletion, clipboard,
undo and IME behavior. Tab is optional. When editing invalidates a semantic boundary,
keep the user's text and discard unreliable metadata rather than blocking input.

- Declare suffix elements in `Commands[].QueryHint`; `Aliases` use the same trigger.
  Wox inserts the matched command prefix with reserved ID `command`. Static metadata
  and `RegisterQueryCommands` / `register_query_commands` use the same model.
- `ChangeQuery` always requires `QueryType` and complete `QueryText` for input,
  or complete `QuerySelection` for selection. `QueryHint` is optional visual
  enhancement, never a replacement for query content. An input hint must describe
  exactly the supplied text, including trigger keyword, command, separators and values.
  An invalid or mismatching hint is ignored; the supplied `QueryText` is used unchanged. Explicit `QueryText: ""` remains valid for clearing.
  Python uses `ChangeQueryParam(query_type=QueryType.INPUT, query_text="set volume 50",
  query_hint=QueryHint(elements=[...]))`; `QueryHint` and `QueryElement` are SDK exports.
- Elements have nonempty, unique `Id` values. `text` uses `Text` (including explicit
  separators); `argument` uses `Value`, optional `Placeholder` and `Required`;
  `block` uses atomic `Value`. A highlighted argument remains freely editable.
- Placeholders support `i18n:` and never enter the query value or clipboard.
  `Required` is descriptive: validate empty values and business constraints before
  offering or executing actions. Querying itself must not perform the action.
- Read values by ID from `query.QueryHint.Elements` (Node.js) or
  `query.query_hint.elements` (Python). Keep legacy `Search` / `search` parsing when
  the hint is absent; an empty argument is not an absent hint. Wox supplies a lossy
  plain-text projection in existing query fields; do not reconstruct boundaries from it.
- Complete commands preview hints; space or Tab activates the template. Whole-command
  paste into ordinary text is not parsed into arguments. Reopening selects the entire
  query for replacement; undo and history preserve hints when possible.
- Keep the list flat; no nested elements, dropdowns, custom rendering or inline markup.
  Hints never carry plugin identity or create a scope. Routing uses the normal query
  text and explicit `QueryScope`; complete instances must include the trigger keyword
  when needed (for example `gh issues `). If both text and a hint are passed to `ChangeQuery`,
  the explicit query text remains authoritative; the hint must match it.
- Use SDK or single-file SDK APIs. Verify the first supporting Wox/SDK release before setting
  distribution requirements; the single-file runtime version floor alone is insufficient.
- Validate blank/valid/invalid arguments, multiple arguments, whole-query replacement
  after reopen, undo and the legacy path. Set Volume is the first built-in example.

Example command suffix (Wox adds the command text):

```json
{
  "Command": "set-volume",
  "Aliases": ["set volume", "volume"],
  "QueryHint": {
    "Elements": [
      { "Id": "volume", "Kind": "argument", "Placeholder": "Volume (0–100)", "Required": true }
    ]
  }
}
```

## Runtime Requirements

- **WASM**: Built directly into Wox (`wazero`). End users need **zero** external runtimes installed. Plugin authors build with Rust (`rustup target add wasm32-wasip1`).
- **Python**: 3.10 or later
- **Node.js**: 20 or later

For Python and Node.js, Wox enforces the same interpreter floors for SDK plugins and single-file SDK plugins (store install fails and queries show a setup result below these versions). Single-file SDK plugins run inside Wox's existing Python/Node runtime host and require **Wox 2.4.2 or later** (`MinWoxVersion`: `"2.4.2"`).

## Resources

- scripts: `scripts/scaffold_wox_plugin.py`, `scripts/install_wox_plugin.py`, `scripts/detect_local_runtime.py`, `scripts/search_iconify.py`, `scripts/round_plugin_logo.py`
- references: `references/plugin_overview.md`, `references/sdk_rust_wasm.md`, `references/scaffold_nodejs.md`, `references/scaffold_python.md`, `references/sdk_nodejs.md`, `references/sdk_python.md`, `references/plugin_json_schema.md`, `references/settings_patterns.md`, `references/plugin_i18n.md`, `references/plugin_logo_design.md`, `references/icons.md`, `references/refinements.md`, `references/hotkeys.md`, `references/result_actions.md`, `references/plugin_tools.md`
- assets: `assets/iconify/action/`
