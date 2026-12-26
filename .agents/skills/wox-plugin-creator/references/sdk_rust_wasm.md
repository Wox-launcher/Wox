# Wox Rust WASM SDK Reference (`wox-plugin`)

WASM is Wox's **default recommended runtime** for new packaged plugins. Plugins compile to `wasm32-wasip1`, run in Wox's embedded `wazero` sandbox with zero external runtime dependencies, use ~1–3 MB of memory, and receive the green **Sandboxed** shield badge in the Wox Store and Installed list.

> **Boundary**: Use WASM when the plugin operates through Wox's sandbox APIs (`http_fetch` / `http_fetch_batch`, `open_url`, `copy`, settings, i18n, `WoxView`, `update_result`, scheduled ticks, `PluginTools`, `Glances`, plugin SQLite, data files, and authorized `filesystem_read` / `filesystem_write` paths). Use Node.js or Python instead when the plugin needs to spawn local subprocesses/CLI tools, access arbitrary unapproved host paths, use OS-specific automation, or rely on heavyweight npm/pip packages.

---

## 1. Project Setup (`Cargo.toml`)

```toml
[package]
name = "wox-plugin-example"
version = "1.0.0"
edition = "2021"

[lib]
crate-type = ["cdylib"]

[dependencies]
wox-plugin = "0.1.12" # requires Wox 2.5.2 or later
serde = { version = "1", features = ["derive"] }
serde_json = "1"

[profile.release]
opt-level = "z"
lto = true
codegen-units = 1
panic = "abort"
strip = true
```

---

## 2. Implementing `WoxPlugin`

For this example generate `ACTION_COPY_SVG` with `python3 scripts/search_iconify.py action copy --format rust` in the skill directory and put the output in the plugin's `src/icons.rs`. Keep [action variants](icons.md#translation-example) consistent across query, update and restore. The default scaffold already includes a Copy constant in `src/lib.rs`.

```rust
mod icons;
use wox_plugin::{
    export_wox_plugin, Context, CopyParams, HttpFetchOption, InitParams, PluginResult, Query,
    QueryResponse, QueryResult, QueryResultRestore, RestoreQueryResultRequest, WoxApi, WoxImage,
    WoxPlugin,
};

#[derive(Default)]
pub struct MyPlugin;

impl WoxPlugin for MyPlugin {
    fn init(&mut self, _ctx: &Context, _api: &WoxApi, _params: InitParams) -> PluginResult<()> {
        Ok(())
    }

    fn query(&mut self, ctx: &Context, api: &WoxApi, _query: Query) -> PluginResult<QueryResponse> {
        let res = api.http_fetch(ctx, HttpFetchOption::new("https://api.example.com/data"));
        let title = if res.success { res.body } else { res.err_msg };
        let action = api.action(ctx, "Copy", move |ctx, api, _| {
            api.copy(ctx, CopyParams::text(&title));
        }).with_icon(WoxImage::svg(icons::ACTION_COPY_SVG));
        let result = QueryResult::new("Result")
            .with_subtitle("Fetched via sandboxed HttpFetch")
            .with_icon(WoxImage::emoji("🛡️"))
            .with_identity_key("item-1")
            .with_restore(QueryResultRestore::new().with_data([("id".into(), "item-1".into())].into()))
            .with_actions(vec![action]);
        Ok(QueryResponse::from_results(vec![result]))
    }

    fn restore_query_result(
        &mut self,
        ctx: &Context,
        api: &WoxApi,
        request: RestoreQueryResultRequest,
    ) -> PluginResult<Option<QueryResult>> {
        let id = request.data.get("id").cloned().unwrap_or(request.identity_key);
        if id.is_empty() {
            return Ok(None);
        }
        let action = api.action(ctx, "Copy", move |ctx, api, _| {
            api.copy(ctx, CopyParams::text("restored"));
        }).with_icon(WoxImage::svg(icons::ACTION_COPY_SVG));
        Ok(Some(
            QueryResult::new("Result")
                .with_identity_key(id.clone())
                .with_restore(QueryResultRestore::new().with_data([("id".into(), id)].into()))
                .with_actions(vec![action]),
        ))
    }

    fn on_scheduled(&mut self, _ctx: &Context, _api: &WoxApi, handler: &str) -> Result<(), String> {
        if handler == "refresh" {
            // Perform periodic refresh
        }
        Ok(())
    }
}

export_wox_plugin!(MyPlugin);
```

### Empty results

For an empty single-plugin query, return a passive empty state when a brief explanation helps. Omit it for the default no-match message. The title is required and the secondary hint is optional. Both support plugin-local translations.

```rust
use wox_plugin::{QueryEmptyState, QueryResponse};

let response = QueryResponse::default().with_empty_state(
    QueryEmptyState::new("i18n:no_bookmarks").with_subtitle("i18n:add_bookmark_hint"),
);
```

### Cooperative query cancellation

Wox runs one query at a time on a WASM instance. When new input supersedes a running query, the guest currently has a 15 ms grace period to return. Returning in time keeps the in-memory index available for the next query. If the guest is still executing after the grace period, Wox interrupts the instance and the next query has to restore it and run `init` again.

In a CPU-heavy `query`, place the check inside the loop that does the expensive work. For example, if `self.index` holds stable IDs and titles as `Vec<(String, String)>`, the query body can scan it in batches.

```rust
let mut results = Vec::new();
for batch in self.index.chunks(256) {
    if ctx.is_canceled() {
        return Ok(QueryResponse::default());
    }
    for (id, title) in batch {
        if title.contains(query.search.as_str()) {
            results.push(QueryResult::new(title.as_str()).with_identity_key(id.as_str()));
        }
    }
}
Ok(QueryResponse::from_results(results))
```

Choose a batch size that takes comfortably less than the grace period on a slower machine. If one helper call takes most of that time, pass `ctx` into the helper and check there, or use the library's chunked or cancellable API. Keep partial matches local. When rebuilding a shared index, build the replacement separately and assign it to `self.index` only once complete, so an early return leaves a usable index.

`ctx.is_canceled()` uses the existing ABI v1 `wox_api` cancel probe when advertised by the host and safely returns `false` on older hosts, so plugins do not need to bump `MinWoxVersion` to use it.

### Core `WoxApi` Methods
- **Network (allowlisted via `Permissions.Network`)**: `http_fetch`, `http_fetch_batch`, `start_http_request`, `cancel_http_request`, `get_http_request_status`, `request_network_permission`, `list_network_permissions`, `revoke_network_permission`
- Use `push_attention(ctx, request)` for persistent notifications. When the source confirms a read, call `mark_attention_read(ctx, option)` with the same plugin-scoped `key`. Missing and already read items return `success = true`.
- **UI / Results / Windows**: `action`, `action_with_id`, `form_action`, `form_action_with_id`, `wox_view_preview`, `push_results`, `update_result`, `get_updatable_result`, `remove_result`, `update_plugin_preview`, `update_plugin_preview_data`, `refresh_query`, `change_query`, `get_theme_colors`, `show_toast_msg`, `show_toolbar_msg`, `clear_toolbar_msg`, `hide_app`, `show_app`, `is_visible`, `create_window`, `window_show`, `window_hide`, `window_close`, `window_set_options`, `window_content_set`, `window_content_update`, `window_content_command`, `window_get_bounds`, `window_save_file`, `on_drag_out`
- **Alarms / Audio / Speech / KeepAlive**: `create_alarm`, `clear_alarm`, `clear_all_alarms`, `get_alarm`, `list_alarms` (handled via `WoxPlugin::on_alarm`, persistent across restarts by default), `play_audio` (`effect`, `media`, `ambient` concurrent background loops), `play_audio_effect`, `control_audio`, `get_audio_state` (requires `"audio"` capability), `speak_text`, `stop_speech`, `list_speech_voices`, `acquire_keep_alive`, `release_keep_alive`
- **Authorized Filesystem Access**: `list_dir`, `stat_path`, `read_file`, `open_folder` (requires `filesystem_read` / `open_folder`), `write_file`, `create_dir`, `move_path`, `delete_path` (requires `filesystem_read` + `filesystem_write`, `AllowCustomFilesystem: true`, non-empty `Permissions.WriteExtensions`, and a `FilesystemAccessMode::ReadWrite` grant from `request_filesystem_permission`), plus interactive on-demand path requests via `request_filesystem_permission` / `list_filesystem_permissions` / `revoke_filesystem_permission` (supports `$CONFIG_DIR` and `~` expansion).
- **Plugin Data Files**: `read_data_file`, `write_data_file`, `delete_data_file`, `list_data_files`, `copy_file_to_data`, `ensure_data_file`, `sync_data_file`, `open_data_file`
- **Plugin SQLite (cache-backed, no capability needed, isolated per plugin)**: `db_exec` (single statement or `DbExecOption::batch` in one transaction; use `DbStatement::with_rows` for prepared bulk inserts), `db_query`, `db_delete`, `db_rename` (atomic swap, e.g. build `index_building` then rename to `index`). `ATTACH`, `DETACH`, `load_extension` and `VACUUM INTO` are rejected.
- **Large downloads and archives (URLs must match `Permissions.Network`)**: `start_download` (background, resumable, retries and `FallbackURLs`, optional SRI `Integrity`; the closure receives every `DownloadStatus` and, after `Completed`, is called again while it returns `true` so heavy post-processing can run in short steps without blocking queries), `get_download_status`, `cancel_download`, `delete_download_cache`, `open_archive` / `read_next_archive_entry` / `close_archive` (sequential `.tar.gz` / `.zip` reader over a downloaded file).
- **System / AI / Glance / Tools**: `screenshot` (`screenshot`), `get_os_permission_status` / `request_os_permission` (`os_permission`), `ai_chat_stream` (`ai`), `refresh_glance` (with `WoxPlugin::glance` / `on_glance_action`), `get_plugin_info`, `list_plugin_tools` / `invoke_plugin_tool` (`plugin_tools`)
- **State, Clipboard & System**: `get_setting`, `set_setting`, `list_settings`, `set_settings`, `read_cache`, `write_cache`, `delete_cache` (machine-local rebuildable cache persisted across cold starts/scheduled runs), `get_translation`, `copy`, `get_clipboard_revision`, `copy_if_unchanged`, `paste`, `open_url`, `match_strings`, `on_hotkey`, `on_deep_link`, `log`
- **Lifecycle & Restoration**: `WoxPlugin::restore_query_result` (recommended), `on_setting_changed`, `on_get_dynamic_setting`, `on_enter_plugin_query`, `on_leave_plugin_query`, `on_unload`

> **Storage vs. Settings**: Plugin SQLite (`db_*`), `read_cache`/`write_cache`, and `start_download` files all live under the plugin's machine-local cache directory. They are **not cloud-synced**, stay on the local machine only, and **may be deleted** (cache cleanup, privacy clear, or uninstall). Only store rebuildable data (indexes, offline catalogs, downloaded assets) there. Always use `get_setting` / `set_setting` (and `SettingDefinitions` in `plugin.json`) for user configuration and persistent preferences.

---

## 3. `plugin.json` Manifest Requirements

```json
{
  "Id": "your-uuid-v4",
  "Name": "My WASM Plugin",
  "Description": "Sandboxed plugin",
  "Author": "YourName",
  "Version": "1.0.0",
  "MinWoxVersion": "2.5.2",
  "Runtime": "WASM",
  "Entry": "plugin.wasm",
  "Icon": "relative:images/app.svg",
  "TriggerKeywords": ["my"],
  "SupportedOS": ["Windows", "Darwin", "Linux"],
  "Permissions": {
    "Network": ["api.example.com"],
    "Capabilities": ["open_url", "clipboard_write"]
  },
  "Lifecycle": {
    "Mode": "on_demand"
  }
}
```

### `Permissions`
- `Network`: Domain allowlist (e.g., `["api.example.com", "*.yahoo.com"]`). Without it, `http_fetch` / `http_fetch_batch` are denied by Core.
- `AllowCustomNetwork`: Allows runtime `request_network_permission` prompts for additional exact hosts.
- `AllowCustomFilesystem`: Allows runtime `request_filesystem_permission` prompts for specific files or directories (supports `$CONFIG_DIR` and `~` expansion; requires `filesystem_read`).
- `URLSchemes`: Custom app URL schemes allowed for `open_url` (e.g., `["obsidian"]`; dangerous/script schemes like `file` or `javascript` are rejected).
- `Capabilities`: Optional host capabilities declared in `plugin.json`: `"clipboard_write"`, `"screenshot"`, `"ai"`, `"query_env"`, `"os_permission"`, `"window"`, `"plugin_tools"`, `"open_url"`, `"alarm"`, `"audio"`, `"filesystem_read"`, `"filesystem_write"`, `"open_folder"`.
  - User-configured `dirPath` settings (and `table` columns with `Type: "dirPath"`) grant **read-only** access (`filesystem_read` / `open_folder`) and never grant write access. `DefaultValue` in `plugin.json` never grants access, and sandboxed plugins cannot write `dirPath` settings. `open_folder` supports the OS file manager (`App: ""`) or allowlisted editors (`vscode`, `cursor`, `windsurf`, `zed`, `antigravity`).
  - `filesystem_write` requires **all** of the following: both `"filesystem_read"` and `"filesystem_write"` in `Capabilities`, `"AllowCustomFilesystem": true`, a non-empty `WriteExtensions` list (e.g. `[".md", ".canvas"]`), and runtime user approval via `request_filesystem_permission` with `FilesystemAccessMode::ReadWrite`:

```json
{
  "Permissions": {
    "Capabilities": ["filesystem_read", "filesystem_write"],
    "AllowCustomFilesystem": true,
    "WriteExtensions": [".md", ".canvas"]
  }
}
```

### `Lifecycle`
- `Mode`: `"on_demand"` (default), `"scheduled"`, or `"background"`.
- For `"scheduled"`, set `IntervalSeconds` (minimum `1`) and `Reason`. Use [unified refresh](homepage_widgets.md#unified-refresh) to share a fetch with widgets. Otherwise set `Handler` and dispatch it in `on_scheduled`.

### `PluginTools` and `ResultActions`
- For each manifest result action, put the [leading SVG verb](icons.md#use-the-assets-offline) in `ResultActions[].Icon`. Wox supplies the trailing logo.
- Declare static `PluginTools` and `ResultActions` in `plugin.json` so Core can index them without waking sleeping WASM plugins:
  - Plugin Tool: `WoxPlugin::on_manifest_tool`
  - Execute Result Action: `WoxPlugin::on_manifest_result_action`
  - Form Result Action: `WoxPlugin::on_manifest_result_form_action`

---

## 4. Build, Package (`.wox`), and Install Locally

Cargo names the output `.wasm` file after `[package].name` in `Cargo.toml` with hyphens replaced by underscores (for example, `wox-plugin-my-plugin` produces `target/wasm32-wasip1/release/wox_plugin_my_plugin.wasm`).

If `detect_local_runtime.py --json` reports `wasm_in_alternate_toolchain: true`, prepend `wasm_toolchain_bin` (for example `$HOME/.cargo/bin`) to `PATH` when invoking `cargo` instead of installing Rust again.

```bash
rustup target add wasm32-wasip1
cargo build --release --target wasm32-wasip1
# Include the logo referenced by plugin.json and any additional assets or lang/ files.
mkdir -p dist/images
cp target/wasm32-wasip1/release/<crate_name_underscored>.wasm dist/plugin.wasm
cp plugin.json dist/
cp images/app.svg dist/images/
# Package into .wox and install/reload into a running Wox (cross-platform; no zip needed on Windows):
python3 scripts/install_wox_plugin.py --dir dist --output my-plugin.wox
```

If you already built a `.wox` archive (for example via `make package`), install and reload it live with:

```bash
python3 scripts/install_wox_plugin.py ./my-plugin.wox
```

Do **not** manually overwrite `~/.wox/wox-user/plugins/<id>@<version>/`—Wox does not hot-reload direct file copies there.
