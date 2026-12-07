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

## Building for Wox

```bash
rustup target add wasm32-wasip1
cargo build --target wasm32-wasip1 --release
```

The compiled `.wasm` binary will be at `target/wasm32-wasip1/release/<crate_name>.wasm`, which you package together with `plugin.json` (`"Runtime": "WASM"`) into a `.wox` archive.

## Links

- [Wox Repository](https://github.com/Wox-launcher/Wox)
