# Wox Python Plugin SDK Reference

Wox requires **Python 3.10 or later**.

For [unified refresh](homepage_widgets.md#unified-refresh), use `async def refresh(self, ctx: Context, option: RefreshOption) -> RefreshResult`. Keep the existing plugin interface for legacy handlers.

## Installation

`uv add wox-plugin`

## Key Classes

### Plugin Base Class

```python
from wox_plugin import Plugin, Query, QueryResponse, Result, Context, PluginInitParams

class MyPlugin(Plugin):
    async def init(self, ctx: Context, params: PluginInitParams) -> None:
        self.api = params.api

    async def query(self, ctx: Context, query: Query) -> QueryResponse:
        return QueryResponse(results=[])
```

Return `QueryResponse` when `plugin.json` declares `MinWoxVersion` >= `2.0.4`.
Use `QueryResponse.layout.result_preview_width_ratio` and
`QueryResponse.layout.grid_layout` for query-scoped layout.

### Empty results

For an empty single-plugin query, return a passive empty state when a brief explanation helps. Omit it for the default no-match message. The title is required and the secondary hint is optional. Both support plugin-local translations.

```python
from wox_plugin import QueryEmptyState, QueryResponse

response = QueryResponse(
    empty_state=QueryEmptyState(title="i18n:no_bookmarks", sub_title="i18n:add_bookmark_hint")
)
```

### Data Models

```python
class Query:
    type: str  # "input" or "selection"
    raw_query: str
    trigger_keyword: str
    command: str
    search: str
    refinements: dict[str, str]  # selected refinement values

class QueryRefinement:
    id: str
    title: str
    type: QueryRefinementType  # SINGLE_SELECT, MULTI_SELECT, or TOGGLE
    hotkey: str  # e.g. cmd+shift+t on macOS, ctrl+shift+t on Windows/Linux
    options: list[QueryRefinementOption]
    default_value: list[str] = []
    persist: bool = False

class Result:
    title: str # Supports "i18n:key" prefix for auto-translation
    icon: WoxImage
    sub_title: str = "" # Supports "i18n:key" prefix
    actions: List[ResultAction] = []
    payloads: list[QueryResultPayload] = []
    score: float = 0.0
    context_data: Any = None

class WoxImage:
    # Factory methods
    @classmethod
    def new_svg(cls, data: str) -> "WoxImage"
    @classmethod
    def new_emoji(cls, char: str) -> "WoxImage"
    @classmethod
    def new_absolute(cls, path: str) -> "WoxImage"
    @classmethod
    def new_relative(cls, path: str) -> "WoxImage"
```

Use `icon=WoxImage.new_svg(ACTION_COPY_SVG)` on a native action or cross-plugin descriptor. Generate the [bundled verb](icons.md#use-the-assets-offline) with `python3 scripts/search_iconify.py action copy --format py` and put it in `icons.py`. Inline the constant for single-file plugins.

Return refinements on `QueryResponse.refinements`. Read selected values from `query.refinements` on the next query. See `references/refinements.md`.

Every refinement requires a non-empty `hotkey`. Prefer `Primary+Shift+<key>` and use `sys.platform == "darwin"` to choose `cmd` on macOS or `ctrl` on Windows and Linux.

`ResultAction.hotkey` is optional. Prefer the platform primary modifier for action defaults. Check for conflicts before choosing a chord for either kind of binding. [Built-in hotkeys and collisions](hotkeys.md)

## Public API Methods

All methods are async and require `ctx`.

### General

- `change_query(ctx, query: PlainQuery)`: Update search bar.
- `hide_app(ctx)`: Hide Wox.
- `show_app(ctx)`: Show Wox.
- Use `push_attention(ctx, request)` for persistent notifications. When the source confirms a read, call `mark_attention_read(ctx, option)` with the same plugin-scoped `key`. Missing and already read items return `success = true`.
- `show_toast_msg(ctx, option)`: Show an independent global Toast without requiring an active plugin context.
- `show_toolbar_msg(ctx, msg)`: Show status in the active plugin context with no automatic timeout. Call `clear_toolbar_msg(ctx, id)` when it is no longer needed, or Wox clears it when the plugin context is left. Updating a message does not close it. For a selected global result, publish from `on_enter_plugin_query` using its context. See the skill's Toolbar status section.
- `log(ctx, level, msg)`: Write log. Levels: `"Info"`, `"Error"`.
- `copy(ctx, params: CopyParams)`: Copy text/image.
- `is_visible(ctx)`: Check visibility.

### Cache

On-disk cache goes in `get_cache_folder`. Do not store cache with `save_setting` or `set_setting`.

- `get_cache_folder(ctx)`: Return `~/.wox/cache/plugins/<plugin-id>/`. Wox creates it if needed and deletes it on uninstall.
- Call it once in `init()`, keep the path, and write downloads, thumbnails, fetched JSON, and other rebuildable snapshots under it.
- If the path is empty, report the failure or disable caching. Pass the resolved path to background work; do not fall back to user data or the working directory.
- Plugin setting writes are cloud-synced. A cache value saved as a setting is replicated on every change and fills sync history, even when the key is hidden from `SettingDefinitions`.
- `is_local=True` keeps a small machine-local preference out of cloud sync. Do not use it as a cache store. `is_platform_specific` still syncs.
- Do not invent `cache/`, `tmp/`, or `downloads/` next to the plugin file, under user data, or under a hardcoded folder name.
- User preferences, API keys, and favorites are settings. Use `get_setting` / `set_setting` for those.

### Theme

Requires Wox >= 2.4.5.

- `get_theme_colors(ctx, option=None)`: Opaque `#RRGGBB` launcher colors for HTML/webview previews: `background`, `text`, `secondary_text`, `border`, `accent`, `accent_text`, `selection`, plus `dark`. Call this only when building HTML previews so light and dark Wox themes stay in sync. Markdown previews follow the launcher theme without this API.

### Settings

Prefer these APIs for user settings. A normal write syncs across machines through Wox cloud sync. Do not persist ordinary settings in local files or a custom store, and do not store cache here.

- `get_setting(ctx, key)`: Get setting.
- `save_setting(ctx, key, value, is_platform_specific)`: Save setting. Normal plugin settings are eligible for cloud sync, so pass `True` for platform-only values such as local paths, executable paths, shell commands, hotkeys, browser profiles, application paths, and system integrations.
- `on_setting_changed(ctx, callback)`: Listen for changes.
- `on_get_dynamic_setting(ctx, callback)`: Provide runtime-generated setting definitions for `dynamic` settings.
- `restore_query_result(self, ctx, request)` *(optional method on `Plugin`)*: Reconstruct a restorable result outside its original query (`request` is `RestoreQueryResultRequest` with `identity_key`, `data`, `title`, `sub_title`, `icon`, `env`). Return `None` when the item permanently no longer exists so Wox removes it from Homepage, or raise an exception for transient failures so Wox keeps the offline snapshot.

### UI Updates

- `update_result(ctx, result: UpdatableResult)`: Update one visible result in place. Keep the same id. See `SKILL.md`.
- `push_results(ctx, query, results)`: Append results for the original query. The return value tells you whether Wox accepted the batch. See [query lifetimes and cancellation](query_lifecycle.md).
- `refresh_query(ctx, param)`: Re-run the current query. Use only when rows must be added or removed. See `SKILL.md`.
- `get_updatable_result(ctx, result_id)`: Get your plugin’s editable row, including its payloads and native actions.

### Cross-plugin result actions

A producer can return this text row from `query` and `restore_query_result`. Use the original text as the payload when the visible title is abbreviated.

```python
from wox_plugin import QueryResultPayload, Result, ResultPayloadType, WoxImage

def excerpt(record_id: str, title: str, text: str) -> Result:
    return Result(
        title=title,
        icon=WoxImage.new_emoji("📄"),
        identity_key=record_id,
        payloads=[QueryResultPayload(type=ResultPayloadType.TEXT, text=text)],
    )
```

In a separate consumer, call `await register_quote_action(ctx, params.api)` during `init`. Define `copy_as_quote` and `line_prefix` in the consumer’s translations. On form submission this action copies the text with the user's chosen prefix on each line.

```python
from wox_plugin import (
    Context, CopyParams, CopyType, PublicAPI, RegisterResultActionOption,
    ResultActionDescriptor, ResultActionMatcher, ResultFormActionContext,
    ResultPayloadType, WoxImage, create_textbox_setting,
)
from icons import ACTION_COPY_SVG

async def register_quote_action(ctx: Context, api: PublicAPI) -> None:
    async def submit(action_ctx: Context, subject: ResultFormActionContext) -> None:
        prefix = subject.values["prefix"]
        quoted = "\n".join(prefix + line for line in subject.payload.text.splitlines())
        await api.copy(action_ctx, CopyParams(type=CopyType.TEXT, text=quoted))

    result = await api.register_result_action(ctx, RegisterResultActionOption(
        action=ResultActionDescriptor(
            id="copy_as_quote", name="i18n:copy_as_quote", type="form",
            icon=WoxImage.new_svg(ACTION_COPY_SVG),
            matcher=ResultActionMatcher(types=[ResultPayloadType.TEXT]),
            form=[create_textbox_setting("prefix", "i18n:line_prefix", default_value="> ")],
        ),
        on_submit=submit,
    ))
    if not result.success:
        raise RuntimeError(result.err_msg)
```

For an execute action, supply `handler` and omit the form fields. The handler receives `ResultActionContext` with `payload` and `source`. To withdraw the action, pass `UnregisterResultActionOption(id="copy_as_quote")` to `await api.unregister_result_action(ctx, option)`. Packaged and single-file Python plugins use the same SDK models. [Matching, ownership and lifecycle](result_actions.md)

### Plugin Tools

Runtime-registered callable operations. Requires Wox >= 2.4.5. See `references/plugin_tools.md`.

- `register_plugin_tool(ctx, option)`: Publish a tool owned by this plugin.
- `unregister_plugin_tool(ctx, option)`: Remove one of this plugin's tools.
- `list_plugin_tools(ctx, option)`: Snapshot of callable tools.
- `invoke_plugin_tool(ctx, option)`: Validate arguments, run another plugin's tool, validate output.

### AI

- `ai_chat_stream(ctx, model, conversations, callback, options=None)`: Stream LLM response. `model` is required. `options` is an optional `ChatOptions`.

### Internationalization (i18n)

- `get_translation(ctx, key)`: Get raw translated string.
  > **Note**: Returns raw string. Use f-strings or `.format()` for parameter substitution.

## Settings Authoring Notes

- Prefer `get_setting`, `set_setting`, and `on_setting_changed` for user settings. These APIs participate in Wox cloud sync across machines. `save_setting` remains for plugins that must run before Wox 2.4.0. Avoid local files or custom persistence for values the user would expect to follow them to another device.
- Put cache under `get_cache_folder(ctx)`. Do not save fetched payloads or other rebuildable data with `save_setting` or `set_setting`. Do not invent a cache directory under the plugin folder or user-data tree.
- The Python SDK exports helper builders for:
  - `create_textbox_setting()`
  - `create_checkbox_setting()`
  - `create_label_setting()`
- There is no built-in `create_select_setting()` helper today.
- For advanced settings such as `select`, `table`, validators, or `dynamic`, construct `PluginSettingDefinitionItem` and the corresponding value objects directly, or emit the expected JSON shape manually.
- For the exact `plugin.json` and validator shape, read `references/plugin_json_schema.md`.
- For ready-to-copy advanced settings examples, read `references/settings_patterns.md`.
- Match runtime `save_setting(ctx, key, value, is_platform_specific)` calls to the setting metadata. Do not hardcode `False` for dynamically saved settings if their `SettingDefinitions` entry uses `IsPlatformSpecific: true`.
- `DisabledInPlatforms` only controls where the setting is disabled; it does not isolate cloud-synced values.
- Use static `QueryRequirements` in `plugin.json` when a query requires settings such as API keys. Wox blocks the query before calling `query()` and shows only the built-in `query_requirement_settings` setup preview.
- There is no runtime `register_query_requirements` API. Declare query requirements in metadata.

## QueryRequirements Dataclasses

```python
from dataclasses import dataclass, field

@dataclass
class PluginQueryRequirement:
    setting_key: str
    validators: list[dict] = field(default_factory=list)
    message: str = ""

@dataclass
class PluginQueryRequirements:
    any_query: list[PluginQueryRequirement] = field(default_factory=list)
    query_without_command: list[PluginQueryRequirement] = field(default_factory=list)
    query_with_command: dict[str, list[PluginQueryRequirement]] = field(default_factory=dict)
```

Metadata example:

```json
{
  "SettingDefinitions": [
    {
      "Type": "textbox",
      "Value": {
        "Key": "accessKey",
        "Label": "i18n:access_key",
        "DefaultValue": "",
        "Validators": [{ "Type": "not_empty", "Value": {} }]
      }
    }
  ],
  "QueryRequirements": {
    "AnyQuery": [
      {
        "SettingKey": "accessKey",
        "Message": "i18n:access_key_required"
      }
    ],
    "QueryWithoutCommand": [],
    "QueryWithCommand": {}
  }
}
```

## Dynamic Setting Example

```python
from wox_plugin import (
    PluginSettingDefinitionItem,
    PluginSettingDefinitionType,
    PluginSettingValueLabel,
)

async def _on_get_dynamic_setting(ctx, key):
    if key == "separator_preview":
        return PluginSettingDefinitionItem(
            type=PluginSettingDefinitionType.LABEL,
            value=PluginSettingValueLabel(content="Preview: 1,234.56"),
        )

    return PluginSettingDefinitionItem(
        type=PluginSettingDefinitionType.LABEL,
        value=PluginSettingValueLabel(content="Unknown setting"),
    )
```

## Usage Example

```python
from wox_plugin import Plugin, Query, QueryResultRestore, Result, RestoreQueryResultRequest, WoxImage

class HelloPlugin(Plugin):
    async def init(self, ctx, params):
        self.api = params.api

    async def restore_query_result(self, ctx, request: RestoreQueryResultRequest):
        item_id = (request.data or {}).get("id") or request.identity_key
        if not item_id:
            return None
        return Result(
            title=item_id,
            identity_key=item_id,
            icon=WoxImage.new_emoji("👋"),
            restore=QueryResultRestore(data={"id": item_id}),
            actions=[],
        )

    async def query(self, ctx, query):
        # I18n with formatting
        raw_fmt = await self.api.get_translation(ctx, "hello_format") # "Hello {name}"
        title = raw_fmt.format(name=query.search)

        return [Result(
            title=title,
            identity_key=f"hello:{query.search}",
            icon=WoxImage.new_emoji("👋"),
            restore=QueryResultRestore(data={"id": query.search}),
            actions=[]
        )]

plugin = HelloPlugin()
```

## Static HTML preview

A result preview is only for a large body that does not fit the row. See `SKILL.md`. When a preview is required, prose, lists, links, and images belong in `markdown`. Use `WoxPreviewType.WEBVIEW` with a JSON-encoded `html` field only after markdown cannot express that preview. HTML is the last option because the webview can steal query focus, miss theme colors, and hit layout bugs. No HTTP server or temporary HTML file is needed; there is no separate `html` preview type.

Do not rasterize documents as SVG/`image` previews.

When HTML is required, paint the page from `get_theme_colors` so light and dark launcher themes stay in sync. Put a theme color in `cache_key`.

```python
import json
from wox_plugin import WoxPreview, WoxPreviewType

colors = await self.api.get_theme_colors(ctx)
preview = WoxPreview(
    preview_type=WoxPreviewType.WEBVIEW,
    preview_data=json.dumps({
        "html": f'<!doctype html><html><body style="background:{colors.background};color:{colors.text}">Hello Wox</body></html>',
        "cacheKey": f"hello:{colors.background}",
    }),
)
# Assign preview to Result(preview=preview, ...).
```

Set either `html` or `url`. Optional JSON fields are `injectCss`, `userAgent`, `cacheDisabled`, and `cacheKey` (defaults to the URL or HTML). Inline HTML has no plugin-relative base URL: embed CSS/images or use absolute resource URLs. This is browser content, not sanitized Markdown; use `html.escape` for untrusted text before interpolation.

For dynamic updates to an existing inline HTML page, prefer script-mode updates through the existing result-update API. See [HTML preview updates](html_preview_updates.md) for examples and lifecycle rules. Keep returning complete current HTML from `query()`; do not replace the document for each progress update. This does not change the preview-selection guidance in `SKILL.md`.

## Structured query arguments and blocks

See [QueryHint](query_hint.md) for `Commands[].Aliases`, suffix
templates in `Commands[].QueryHint`, complete `ChangeQuery` instances, and
SDK usage. `QueryHint` remains optional for `input` queries; do not
embed markup in `QueryText` or infer argument boundaries from pasted text.
