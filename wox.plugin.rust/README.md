# wox-plugin

Rust SDK for building sandboxed WebAssembly (`wasm32-wasip1`) plugins for [Wox](https://github.com/Wox-launcher/Wox) (requires Wox 2.5.2 or later).

## Installation

Add `wox-plugin` to your plugin's `Cargo.toml` and configure `crate-type = ["cdylib"]`:

```toml
[lib]
crate-type = ["cdylib"]

[dependencies]
wox-plugin = "0.1"
```

## Quick Start

```rust
use wox_plugin::*;

#[derive(Default)]
struct HelloPlugin;

impl WoxPlugin for HelloPlugin {
    fn query(&mut self, _ctx: &Context, _api: &WoxApi, query: Query) -> PluginResult<QueryResponse> {
        let title = format!("Hello, {}!", query.search.trim());
        Ok(QueryResponse::from_results(vec![QueryResult::new(title)]))
    }
}

export_wox_plugin!(HelloPlugin);
```

## Syncing persistent notifications

Use a stable key for each thread. When the service confirms a thread was read elsewhere, call `mark_attention_read` with the same key. A missing thread in a partial response does not establish that it was read.

```rust
let key = format!("thread:{}", thread.id);
if thread.unread {
    api.push_attention(ctx, PushAttentionRequest::new(key, thread.title.clone()));
} else {
    let result = api.mark_attention_read(ctx, MarkAttentionReadOption { key });
    // Retry on the next sync if result.success is false.
}
```

The key belongs to the calling plugin. Marking an item read updates the badge and keeps the item in history without running its action. An already read or missing item returns `success = true` without creating a record. A blank key or storage failure returns `success = false`. Pushing the same title and description preserves read status. Changing either makes the item unread again.

## Building for Wox

```bash
rustup target add wasm32-wasip1
cargo build --target wasm32-wasip1 --release
```

The compiled `.wasm` binary will be at `target/wasm32-wasip1/release/<crate_name>.wasm`, which you package together with `plugin.json` (`"Runtime": "WASM"`) into a `.wox` archive.

## Links

- [Wox Repository](https://github.com/Wox-launcher/Wox)
