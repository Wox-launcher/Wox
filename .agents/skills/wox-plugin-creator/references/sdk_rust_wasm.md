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
    export_wox_plugin, Context, HttpFetchOption, InitParams, Query, QueryResponse, QueryResult,
    WoxApi, WoxImage, WoxPlugin,
};

#[derive(Default)]
pub struct MyPlugin;

impl WoxPlugin for MyPlugin {
    fn init(&mut self, ctx: &Context, api: &WoxApi, _params: InitParams) -> Result<(), String> {
        api.on_mru_restore(ctx, |_ctx, _api, mru| {
            let id = mru.context_data.get("id")?.clone();
            Some(QueryResult::new(id.clone(), id, "").identity_key(id))
        });
        Ok(())
    }

    fn query(&mut self, ctx: &Context, api: &WoxApi, query: Query) -> Result<QueryResponse, String> {
        let res = api.http_fetch(ctx, HttpFetchOption::new("https://api.example.com/data"));
        let title = if res.success { res.body } else { res.err_msg };
        let action = api.action(ctx, "Copy", move |ctx, api, _| {
            api.copy(ctx, wox_plugin_rust::CopyParams::text(&title));
        });
        let result = QueryResult::new("item-1", "Result", "Fetched via sandboxed HttpFetch")
            .icon(WoxImage::emoji("🛡️"))
            .identity_key("item-1")
            .action(action);
        Ok(QueryResponse::from_results(vec![result]))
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

### Core `WoxApi` Methods
- **Network (allowlisted via `Permissions.Network`)**: `http_fetch`, `http_fetch_batch`
- **UI / Results**: `action`, `action_with_id`, `form_action`, `form_action_with_id`, `wox_view_preview`, `update_result`, `refresh_query`, `change_query`, `get_theme_colors`, `show_toast_msg`, `show_toolbar_msg`, `clear_toolbar_msg`, `hide_app`, `show_app`, `is_visible`
- **State & System**: `get_setting`, `set_setting`, `read_cache`, `write_cache`, `delete_cache` (machine-local rebuildable cache persisted across cold starts/scheduled runs), `get_translation`, `copy`, `open_url`, `log`
- **Lifecycle**: `on_mru_restore`, `on_setting_changed`, `on_unload`

---

## 3. `plugin.json` Manifest Requirements

```json
{
  "Id": "your-uuid-v4",
  "Name": "My WASM Plugin",
  "Description": "Sandboxed plugin",
  "Author": "YourName",
  "Version": "1.0.0",
  "MinWoxVersion": "2.4.5",
  "Runtime": "WASM",
  "Entry": "plugin.wasm",
  "Icon": "relative:images/app.png",
  "TriggerKeywords": ["my"],
  "SupportedOS": ["Windows", "Darwin", "Linux"],
  "Permissions": {
    "Network": ["api.example.com"],
    "Capabilities": ["open_url", "clipboard"]
  },
  "Lifecycle": {
    "Mode": "on_demand"
  }
}
```

### `Permissions`
- `Network`: Domain allowlist (e.g., `["api.example.com", "*.yahoo.com"]`). Without it, `http_fetch` / `http_fetch_batch` are denied by Core.
- `Capabilities`: Optional host capabilities such as `"clipboard"`, `"open_url"`, `"plugin_tools"`.

### `Lifecycle`
- `Mode`: `"on_demand"` (default), `"scheduled"`, or `"background"`.
- For `"scheduled"`, also set `IntervalSeconds` (minimum `1`), `Handler` (passed to `on_scheduled`), and `Description` (shown in the permission prompt & Process settings).

### `PluginTools`
- Declare static `PluginTools` in `plugin.json` and handle invocations in `WoxPlugin::on_manifest_tool`.

---

## 4. Build and Package (`.wox`)

```bash
rustup target add wasm32-wasip1
cargo build --release --target wasm32-wasip1
cp target/wasm32-wasip1/release/wox_plugin_example.wasm dist/plugin.wasm
cp plugin.json dist/
# Copy images/ or lang/ if used, then zip dist contents into my-plugin.wox
cd dist && zip -r ../my-plugin.wox .
```
