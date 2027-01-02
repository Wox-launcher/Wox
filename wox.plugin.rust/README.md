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

## Empty results

When the collection itself is empty, return a short title and an optional hint.
For example, a bookmarks plugin can explain how to add the first bookmark.

```rust
use wox_plugin::{QueryEmptyState, QueryResponse};

let response = QueryResponse::default().with_empty_state(
    QueryEmptyState::new("i18n:no_bookmarks").with_subtitle("i18n:add_bookmark_hint"),
);
```

Both fields accept plain text or keys from the plugin's translation catalog.
Omit the empty state for a search that simply has no matches. A missing or
blank title also uses the default message. Wox shows the message only when
a single-plugin list or grid finishes with zero results and no plugin preview.
Filters stay available. The message has no selection or actions. Global and
multi-plugin searches ignore it. Older hosts can ignore this optional field.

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

## Result snapshots and drag events

Use `api.get_updatable_result(ctx, "row")` to get an owned snapshot. A missing or expired
row returns `None`. Pass the edited snapshot to `api.update_result`. To remove a row, call
`api.remove_result(ctx, RemoveResultOption { result_id: "row".into(), selected_result_id: "next".into() })`
and check `success`. Leave `selected_result_id` empty to let Wox choose the selection.

Register a listener once in `init`. The event reports a completed drag and cannot cancel it.

```rust
api.on_drag_out(ctx, |ctx, api, event| {
    if event.status == DragOutStatus::Success {
        api.log(ctx, LogLevel::Info, format!("Dragged {}", event.result_id));
    }
});
```

In `query`, set `row.drag_data = Some(QueryResultDragData { drag_type: "files".into(),
files: vec![path], prevent_hide_after_drag: false })` on a result with a stable ID.
The listener also receives `Cancel` and `CancelInSource` outcomes.

## System and plugin APIs

### Confirm a decision

```rust
let decision = api.confirm(ctx, ConfirmOption {
    title: "Delete this entry?".into(),
    message: "This cannot be undone.".into(),
    confirm_label: "Delete".into(),
    destructive: true,
    ..Default::default()
});
if !decision.confirmed {
    return;
}
```

Only an explicit approval returns true. Cancellation, a changed query and an unavailable launcher all return false. The title is required. The message and both button labels support `i18n:` keys. Cancel is focused initially.

Declare only the capabilities you use in `Permissions.Capabilities` in `plugin.json`.

| Rust method | Capability | Behavior |
| --- | --- | --- |
| `screenshot` | `screenshot` | Pass `ScreenshotOption` with optional `hide_annotation_toolbar` and `auto_confirm` flags. Check `success` before using `screenshot_path`. |
| `get_os_permission_status` | `os_permission` | Check `OsPermission::Microphone` without prompting. |
| `request_os_permission` | `os_permission` | Pass the same `OsPermissionOption` with a plain text or i18n `reason`. Check the returned `status`. |
| `get_plugin_info` | None | Pass `GetPluginInfoOption { plugin_id }`. Check `installed`, `enabled`, and `ready` separately. |
| `list_plugin_tools` | `plugin_tools` | Use `ListPluginToolsOption::default()` for all available tools or set `plugin_id` to filter. |
| `invoke_plugin_tool` | `plugin_tools` | Pass `InvokePluginToolOption` with the target `plugin_id`, tool `name`, and JSON object `arguments`. Check `error` before using `output`. |

A screenshot path does not grant general filesystem access. Tool calls follow Core's
permission and schema checks. Declare query commands in the manifest's `Commands` array.

## Streaming AI chat

Add `"Features": [{"Name": "ai"}]` to the manifest. Use a model configured in Wox.
The optional `provider_alias` selects a particular provider configuration.

```rust
fn ask(ctx: &Context, api: &WoxApi, model: Model, row_id: String) -> PluginResult<()> {
    let message = Conversation {
        role: ConversationRole::User,
        text: "Summarize the current task.".into(),
        ..Default::default()
    };
    api.ai_chat_stream(ctx, model, vec![message], ChatOptions::default(), move |ctx, api, event| {
        api.update_result(ctx, UpdatableResult::new(&row_id).with_title(event.data));
    })
}
```

Setup failures return `Err` immediately. Each event contains cumulative `data` and separate
`reasoning`. Replace the previous text on each update. `Finished` and `Error` release the
handler. A stream can continue after the initiating guest call returns. Host shutdown
cancels it. `ChatOptions` supports thinking mode and loop policy, with timeout in nanoseconds.
Use inline base64 or URL images and quote attachments. The sandbox rejects local image paths
and file attachments. Tool executors and debug traces stay in Core.

## Global Glance

Declare a plugin-local ID in `plugin.json`, for example
`"Glances": [{"Id": "status", "Name": "Status", "RefreshIntervalMs": 60000}]`.
Implement these methods on `WoxPlugin` to serve selected items and handle clicks.

```rust
fn glance(&mut self, _ctx: &Context, _api: &WoxApi, request: GlanceRequest)
    -> PluginResult<GlanceResponse>
{
    let mut response = GlanceResponse::default();
    if request.ids.iter().any(|id| id == "status") {
        response.items.push(GlanceItem {
            id: "status".into(),
            text: "Ready".into(),
            action: Some(GlanceAction {
                id: "refresh".into(),
                name: "Refresh".into(),
                ..Default::default()
            }),
            ..Default::default()
        });
    }
    Ok(response)
}

fn on_glance_action(&mut self, ctx: &Context, api: &WoxApi, action: GlanceActionContext)
    -> PluginResult<()>
{
    if action.action_id == "refresh" {
        api.refresh_glance(ctx, &[action.glance_id])?;
    }
    Ok(())
}
```

Use stable action IDs so Wox can revalidate a click after idle shutdown.
Call `refresh_glance` when data changes outside the normal refresh cycle.
An empty ID slice requests a refresh of the plugin's selected item.

## Building for Wox

```bash
rustup target add wasm32-wasip1
cargo build --target wasm32-wasip1 --release
```

The compiled `.wasm` binary will be at `target/wasm32-wasip1/release/<crate_name>.wasm`, which you package together with `plugin.json` (`"Runtime": "WASM"`) into a `.wox` archive.

## Links

- [Wox Repository](https://github.com/Wox-launcher/Wox)

## Query keyword highlighting

Set `DefaultQueryHint` in `plugin.json` to share a hint across explicit triggers,
including user-defined aliases. Use `TriggerQueryHints` for individual overrides.
A trigger or command can use `QueryHint.Highlights` without argument slots.
For example, `{"Highlights":[{"Pattern":"(?:^| )((?:in|ext):)","Group":1,"Kind":"keyword"}]}`
colors the operator and colon in the search suffix. Wox selects the blue for
the current theme. See [matching rules and limits](../wox.core/ui/launcher/QUERY_HINT.md#keyword-highlighting).
