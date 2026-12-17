# Wox Rust WASM SDK Reference (`wox.plugin.rust`)

WASM is Wox's **default recommended runtime** for new packaged plugins. Plugins compile to `wasm32-wasip1`, run in Wox's embedded `wazero` sandbox with zero external runtime dependencies, use ~1–3 MB of memory, and receive the green **Sandboxed** shield badge in the Wox Store and Installed list.

> **Boundary**: Use WASM when the plugin operates through Wox's general sandbox APIs (`HttpFetch` / `HttpFetchBatch`, `OpenURL`, `Copy`, settings, i18n, `WoxView`, `UpdateResult`, MRU, scheduled ticks, static `PluginTools`). Use Node.js or Python instead when the plugin needs host filesystem access, local subprocesses/CLI tools, or OS-specific APIs outside the sandbox.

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
wox-plugin-rust = { path = "../Wox/wox.plugin.rust" } # or git dependency
serde = { version = "1", features = ["derive"] }
serde_json = "1"

[profile.release]
opt-level = "z"
lto = true
codegen-units = 1
strip = "symbols"
```

---

## 2. Implementing `WoxPlugin`

```rust
use wox_plugin_rust::{
    export_wox_plugin, Context, HttpFetchOption, InitParams, PluginResult, Query, QueryResponse,
    QueryResult, QueryResultRestore, RestoreQueryResultRequest, WoxApi, WoxImage, WoxPlugin,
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
            api.copy(ctx, wox_plugin_rust::CopyParams::text(&title));
        });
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
            api.copy(ctx, wox_plugin_rust::CopyParams::text("restored"));
        });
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
- **Network (allowlisted via `Permissions.Network`)**: `http_fetch`, `http_fetch_batch`
- Use `push_attention(ctx, request)` for persistent notifications. When the source confirms a read, call `mark_attention_read(ctx, option)` with the same plugin-scoped `key`. Missing and already read items return `success = true`.
- **UI / Results / Windows**: `action`, `action_with_id`, `form_action`, `form_action_with_id`, `wox_view_preview`, `update_result`, `refresh_query`, `change_query`, `get_theme_colors`, `show_toast_msg`, `show_toolbar_msg`, `clear_toolbar_msg`, `hide_app`, `show_app`, `is_visible`, `create_window`, `window_show`, `window_hide`, `window_close`, `window_set_options`, `window_content_set`, `window_content_update`, `window_content_command`
- **Alarms / Sound / KeepAlive**: `create_alarm`, `clear_alarm`, `clear_all_alarms`, `get_alarm`, `list_alarms` (handled via `WoxPlugin::on_alarm`, persistent across restarts by default), `play_audio` (`effect`, `media`, `ambient` concurrent background loops), `play_audio_effect`, `control_audio`, `get_audio_state` (requires `"audio"` capability), `acquire_keep_alive`, `release_keep_alive`
- **Authorized Directory Access**: `list_dir`, `stat_path`, `read_file` (requires `filesystem_read`), `open_folder` (requires `open_folder`), plus interactive on-demand path requests via `request_filesystem_permission` / `list_filesystem_permissions` / `revoke_filesystem_permission` (requires `filesystem_read` + `Permissions.AllowCustomFilesystem: true`, supports `$CONFIG_DIR` and `~` expansion) — strictly confined to directories configured by the user in `dirPath` settings or approved via `request_filesystem_permission`.
- **Plugin SQLite (cache-backed, no capability needed, isolated per plugin)**: `db_exec` (single statement or `DbExecOption::batch` in one transaction; use `DbStatement::with_rows` for prepared bulk inserts), `db_query`, `db_delete`, `db_rename` (atomic swap, e.g. build `index_building` then rename to `index`). `ATTACH`, `DETACH`, `load_extension` and `VACUUM INTO` are rejected.
- **Large downloads and archives (URLs must match `Permissions.Network`)**: `start_download` (background, resumable, retries and `FallbackURLs`, optional SRI `Integrity`; the closure receives every `DownloadStatus` and, after `Completed`, is called again while it returns `true` so heavy post-processing can run in short steps without blocking queries), `get_download_status`, `cancel_download`, `delete_download_cache`, `open_archive` / `read_next_archive_entry` / `close_archive` (sequential `.tar.gz` / `.zip` reader over a downloaded file).
- **State & System**: `get_setting`, `set_setting`, `read_cache`, `write_cache`, `delete_cache` (machine-local rebuildable cache persisted across cold starts/scheduled runs), `get_translation`, `copy`, `open_url`, `log`
- **Lifecycle & Restoration**: `WoxPlugin::restore_query_result` (recommended), `on_setting_changed`, `on_enter_plugin_query`, `on_leave_plugin_query`, `on_unload` (`on_mru_restore` is deprecated)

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
  "Icon": "relative:images/app.png",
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
- `Capabilities`: Optional host capabilities such as `"clipboard_write"`, `"open_url"`, `"plugin_tools"`, `"window"`, `"alarm"`, `"sound"`, `"filesystem_read"`, `"open_folder"`.
  - `filesystem_read` and `open_folder` only allow access to directories explicitly persisted by the user in Settings (`dirPath` settings or `table` columns with `Type: "dirPath"`) or approved at runtime via `request_filesystem_permission`. `DefaultValue` in `plugin.json` never grants access, and sandboxed plugins cannot write `dirPath` settings. `open_folder` supports the OS file manager (`App: ""`) or allowlisted editors (`vscode`, `cursor`, `windsurf`, `zed`, `antigravity`).

### `Lifecycle`
- `Mode`: `"on_demand"` (default), `"scheduled"`, or `"background"`.
- For `"scheduled"`, also set `IntervalSeconds` (minimum `1`), `Handler` (passed to `on_scheduled`), and `Description` (shown in the permission prompt & Process settings).

### `PluginTools`
- Declare static `PluginTools` in `plugin.json` and handle invocations in `WoxPlugin::on_manifest_tool`.

---

## 4. Build, Package (`.wox`), and Install Locally

```bash
rustup target add wasm32-wasip1
cargo build --release --target wasm32-wasip1
# Stage dist/ with plugin.wasm, plugin.json, and any images/ or lang/
mkdir -p dist
cp target/wasm32-wasip1/release/wox_plugin_example.wasm dist/plugin.wasm
cp plugin.json dist/
# Package into .wox and install/reload into a running Wox (cross-platform; no zip needed on Windows):
python3 scripts/install_wox_plugin.py --dir dist --output my-plugin.wox
```

If you already built a `.wox` archive (for example via `make package`), install and reload it live with:

```bash
python3 scripts/install_wox_plugin.py ./my-plugin.wox
```

Do **not** manually overwrite `~/.wox/wox-user/plugins/<id>@<version>/`—Wox does not hot-reload direct file copies there.
