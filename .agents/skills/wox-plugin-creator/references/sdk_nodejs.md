# Wox Node.js Plugin SDK Reference

Wox requires **Node.js 20 or later**.

For [unified refresh](homepage_widgets.md#unified-refresh), use `Plugin & RefreshProvider` with an async `refresh(ctx, option)` method. Keep the existing plugin interface for legacy handlers.

## Installation

`pnpm add @wox-launcher/wox-plugin`

## Core Interface

### Plugin

```typescript
interface Plugin {
  init(ctx: Context, params: PluginInitParams): Promise<void>;
  query(ctx: Context, query: Query): Promise<QueryResponse>;
}
```

Return `QueryResponse` when `plugin.json` declares `MinWoxVersion` >= `2.0.4`.
Use `QueryResponse.Layout.ResultPreviewWidthRatio` and
`QueryResponse.Layout.GridLayout` for query-scoped layout.

### Empty results

For an empty single-plugin query, return a passive empty state when a brief explanation helps. Omit it for the default no-match message. The title is required and the secondary hint is optional. Both support plugin-local translations.

```typescript
import type { QueryResponse } from "@wox-launcher/wox-plugin"

const response: QueryResponse = {
  Results: [],
  EmptyState: { Title: "i18n:no_bookmarks", SubTitle: "i18n:add_bookmark_hint" }
}
```

### PluginInitParams

```typescript
interface PluginInitParams {
  API: PublicAPI;
  PluginDirectory: string;
}
```

## Data Models

### Query

```typescript
interface Query {
  Type: "input" | "selection";
  RawQuery: string;
  TriggerKeyword: string;
  Command: string;
  Search: string;
  Refinements?: { [id: string]: string }; // selected refinement values
}
```

### QueryRefinement

Return refinements on `QueryResponse.Refinements`. Read selected values from `query.Refinements` on the next query. See `references/refinements.md`.

```typescript
interface QueryRefinement {
  Id: string;
  Title: string;
  Type: "singleSelect" | "multiSelect" | "toggle";
  Options: QueryRefinementOption[];
  DefaultValue?: string[];
  Hotkey: string; // e.g. cmd+shift+t on macOS, ctrl+shift+t on Windows/Linux
  Persist?: boolean;
}
```

Every refinement requires a non-empty `Hotkey`. Prefer `Primary+Shift+<key>` and use `process.platform === "darwin"` to choose `cmd` on macOS or `ctrl` on Windows and Linux. Check for conflicts before choosing a chord. [Built-in hotkeys and collisions](hotkeys.md)

### Result

```typescript
interface Result {
  Title: string; // Supports "i18n:key" prefix for auto-translation
  SubTitle?: string; // Supports "i18n:key" prefix
  Icon: WoxImage;
  IdentityKey?: string; // Durable results only. Unique to this result, stable when title or query changes. Omit on a temporary prompt, empty or error state, or one-time status.
  Actions?: ResultAction[];
  Payloads?: QueryResultPayload[];
  Score?: number; // 0-100, optional
  ContextData?: any; // Data passed to actions
}
```

### ResultAction

```typescript
interface ResultAction {
  Id?: string; // Omit for a host-generated unique ID, or assign a unique ID per action and query.
  Name: string;
  Icon?: WoxImage;
  IsDefault?: boolean;
  Hotkey?: string;
  Action: (ctx: Context, actionContext: ActionContext) => Promise<void>;
}
```

Action `Hotkey` is optional. Prefer the platform primary modifier and follow [hotkeys.md](hotkeys.md) to avoid Wox commands and duplicate refinement/action bindings. Keep the action accessible through the Action Panel when leaving it unbound.

### WoxImage

```typescript
type WoxImageType = "absolute" | "relative" | "base64" | "svg" | "url" | "emoji" | "lottie";
interface WoxImage {
  ImageType: WoxImageType;
  ImageData: string;
}
```

Generate the [bundled verbs](icons.md#use-the-assets-offline) for these examples with `python3 scripts/search_iconify.py action copy --format ts` and put the constants in `icons.ts`. For a single-file plugin use `--format js` and inline the constants. Use the same SVGs for native and cross-plugin actions.

## Public API Methods

The `ctx` object is required for all API calls.

### General

- `ChangeQuery(ctx, query: ChangeQueryParam)`: Update the search bar text or provide a complete `QueryHint`.
- `HideApp(ctx)`: Hide the Wox window.
- `ShowApp(ctx)`: Show the Wox window.
- Use `PushAttention(ctx, request)` for persistent notifications. When the source confirms a read, call `MarkAttentionRead(ctx, option)` with the same plugin-scoped `key`. Missing and already read items return `success = true`.
- `ShowToastMsg(ctx, option)`: Show an independent global Toast; no plugin query context is required.
- `ShowToolbarMsg(ctx, msg)`: Show status in the active plugin context with no automatic timeout. Call `ClearToolbarMsg(ctx, id)` when it is no longer needed, or Wox clears it when the plugin context is left. Updating a message does not close it. For a selected global result, publish from `OnEnterPluginQuery` using its context. See the skill's Toolbar status section.
- `Log(ctx, level, msg)`: Write to plugin logs. Levels: `"Info"`, `"Error"`, `"Debug"`, `"Warning"`.
- `Copy(ctx, params: CopyParams)`: Copy text or image to clipboard.
- `IsVisible(ctx)`: Check if Wox window is visible.

### Cache

On-disk cache goes in `GetCacheFolder`. Do not store cache with `SaveSetting` or `SetSetting`.

- `GetCacheFolder(ctx)`: Return `~/.wox/cache/plugins/<plugin-id>/`. Wox creates it if needed and deletes it on uninstall.
- If the path is empty, report the failure or disable caching. Pass the resolved path to background work; do not fall back to user data or the working directory.
- Call it once in `init()`, keep the path, and write downloads, thumbnails, fetched JSON, and other rebuildable snapshots under it.
- Plugin setting writes are cloud-synced. A cache value saved as a setting is replicated on every change and fills sync history, even when the key is hidden from `SettingDefinitions`.
- `IsLocal: true` keeps a small machine-local preference out of cloud sync. Do not use it as a cache store. `IsPlatformSpecific` still syncs.
- Do not invent `cache/`, `tmp/`, or `downloads/` next to the plugin file, under user data, or under a hardcoded folder name.
- User preferences, API keys, and favorites are settings. Use `GetSetting` / `SetSetting` for those.

### Theme

Requires Wox >= 2.4.5.

- `GetThemeColors(ctx, option?: GetThemeColorsOption)`: Opaque `#RRGGBB` launcher colors for HTML/webview previews: `Background`, `Text`, `SecondaryText`, `Border`, `Accent`, `AccentText`, `Selection`, plus `Dark`. Call this only when building HTML previews so light and dark Wox themes stay in sync. Markdown previews follow the launcher theme without this API.

### Settings

Prefer these APIs for user settings. A normal write syncs across machines through Wox cloud sync. Do not persist ordinary settings in local files or a custom store, and do not store cache here.

- `GetSetting(ctx, key)`: Retrieve a stored setting.
- `SaveSetting(ctx, key, value, isPlatformSpecific)`: Save a setting. Normal plugin settings are eligible for cloud sync, so pass `true` for platform-only values such as local paths, executable paths, shell commands, hotkeys, browser profiles, application paths, and system integrations.
- `OnSettingChanged(ctx, callback)`: Subscribe to setting changes.
- `OnGetDynamicSetting(ctx, callback)`: Provide runtime-generated setting definitions for `dynamic` settings.
- `restoreQueryResult(ctx, request)` *(optional method on `Plugin`)*: Reconstruct a restorable result outside its original query (`request` contains `IdentityKey`, `Data`, `Title`, `SubTitle`, `Icon`, `Env`). Return `null` when the item permanently no longer exists so Wox removes it from Homepage, or throw an error on transient failure so Wox preserves the offline snapshot.

### UI Updates

- `UpdateResult(ctx, result: UpdatableResult)`: Update one visible result in place. Keep the same `Id`. See `SKILL.md`.
- `PushResults(ctx, query, results)`: Append results for the original query. The return value tells you whether Wox accepted the batch. See [query lifetimes and cancellation](query_lifecycle.md).
- `RefreshQuery(ctx, param)`: Re-run the current query. Use only when rows must be added or removed. See `SKILL.md`.
- `GetUpdatableResult(ctx, resultId)`: Get your plugin’s editable row, including its payloads and native actions.

### Cross-plugin result actions

A producer can return this bookmark from `query` and `restoreQueryResult`. The same row can carry native `Actions` alongside its public payloads.

```typescript
import type { Result } from "@wox-launcher/wox-plugin"

export function bookmark(title: string, url: string): Result {
  return {
    Title: title,
    Icon: { ImageType: "emoji", ImageData: "🔖" },
    IdentityKey: url,
    Payloads: [{ Type: "url", URL: url, Title: title }]
  }
}
```

In a separate consumer plugin, call `await registerLinkAction(ctx, params.API)` during `init`. Define `copy_link_with_title` in the consumer’s translations. The callback below copies the full URL and title when the user chooses the action.

```typescript
import type { Context, PublicAPI } from "@wox-launcher/wox-plugin"
import { ACTION_COPY_SVG } from "./icons"

export async function registerLinkAction(ctx: Context, api: PublicAPI) {
  const result = await api.RegisterResultAction(ctx, {
    Action: {
      Id: "copy_link_with_title",
      Name: "i18n:copy_link_with_title",
      Icon: { ImageType: "svg", ImageData: ACTION_COPY_SVG },
      Matcher: { Types: ["url"], URLSchemes: ["https"] }
    },
    Handler: async (actionCtx, { Payload, Source }) => {
      if (Payload.URL) {
        await api.Copy(actionCtx, { type: "text", text: [Payload.Title || Source.Title, Payload.URL].join("\n") })
      }
    }
  })
  if (!result.Success) throw new Error(result.ErrMsg)
}
```

For a form, set `Action.Type` to `"form"`, put the field definitions in `Action.Form`, and read `Values` in `OnSubmit`. To withdraw either kind, call `await api.UnregisterResultAction(ctx, { Id: "copy_link_with_title" })`. In single-file CommonJS plugins, use plain JavaScript functions and the host-supplied `params.API`. [Matching, ownership and lifecycle](result_actions.md)

### Plugin Tools

Runtime-registered callable operations. Requires Wox >= 2.4.5. See `references/plugin_tools.md`.

- `RegisterPluginTool(ctx, option)`: Publish a tool owned by this plugin.
- `UnregisterPluginTool(ctx, option)`: Remove one of this plugin's tools.
- `ListPluginTools(ctx, option)`: Snapshot of callable tools.
- `InvokePluginTool(ctx, option)`: Validate arguments, run another plugin's tool, validate output.

### AI & LLM

- `AIChatStream(ctx, model, conversations, options, callback)`: Stream responses from AI providers. `model` is required. Pass `{}` when no thinking mode or loop policy is needed.

### Internationalization (i18n)

- `GetTranslation(ctx, key)`: Get a raw translated string (without formatting).
  > **Note**: You must handle string formatting (e.g., `sprintf` or template literals) in your code. This method only returns the raw string from the lang file.

## Settings Authoring Notes

- Prefer `GetSetting`, `SetSetting`, and `OnSettingChanged` for user settings. These APIs participate in Wox cloud sync across machines. `SaveSetting` remains for plugins that must run before Wox 2.4.0. Avoid local files or custom persistence for values the user would expect to follow them to another device.
- Put cache under `GetCacheFolder(ctx)`. Do not save fetched payloads or other rebuildable data with `SaveSetting` or `SetSetting`. Do not invent a cache directory under the plugin folder or user-data tree.
- Read `references/plugin_json_schema.md` before writing `plugin.json` settings.
- For ready-to-copy settings examples and advanced patterns, read `references/settings_patterns.md`.
- `OnGetDynamicSetting` is used together with a `dynamic` entry in `SettingDefinitions`.
- Match runtime `SaveSetting(ctx, key, value, isPlatformSpecific)` calls to the setting metadata. Do not hardcode `false` for dynamically saved settings if their `SettingDefinitions` entry uses `IsPlatformSpecific: true`.
- `DisabledInPlatforms` only controls where the setting is disabled; it does not isolate cloud-synced values.
- Use static `QueryRequirements` in `plugin.json` when a query requires settings such as API keys. Wox blocks the query before calling `query()` and shows only the built-in `query_requirement_settings` setup preview.
- There is no runtime `register_query_requirements` API. Declare query requirements in metadata.

### QueryRequirements Types

```typescript
export interface PluginQueryRequirement {
  SettingKey: string;
  Validators?: PluginSettingValidator[];
  Message?: string;
}

export interface PluginQueryRequirements {
  AnyQuery?: PluginQueryRequirement[];
  QueryWithoutCommand?: PluginQueryRequirement[];
  QueryWithCommand?: Record<string, PluginQueryRequirement[]>;
}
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

## Usage Example

```typescript
import { Plugin, Query, Result, WoxImage } from "@wox-launcher/wox-plugin";
import { ACTION_COPY_SVG } from "./icons";

class MyPlugin implements Plugin {
  private api: any;

  async init(ctx, params) {
    this.api = params.API;
  }

  async restoreQueryResult(ctx, request) {
    const id = request.Data?.id || request.IdentityKey;
    if (!id) return null;
    return {
      Title: id,
      IdentityKey: id,
      Restore: { Data: { id } },
      Actions: [{ Name: "Copy", Icon: { ImageType: "svg", ImageData: ACTION_COPY_SVG }, Action: async () => {} }],
    };
  }

  async query(ctx, query) {
    // Example: Getting a translation and formatting it
    const rawTemplate = await this.api.GetTranslation(ctx, "hello_template"); // "Hello, %s!"
    const greeting = rawTemplate.replace("%s", query.Search);

    return [
      {
        Title: greeting,
        IdentityKey: `greet:${query.Search}`,
        Icon: { ImageType: "emoji", ImageData: "👋" },
        Restore: { Data: { id: query.Search } },
        Actions: [{ Name: "Copy", Icon: { ImageType: "svg", ImageData: ACTION_COPY_SVG }, Action: async () => {} }],
      },
    ];
  }
}
export const plugin = new MyPlugin();
```

## Static HTML preview

A result preview is only for a large body that does not fit the row. See `SKILL.md`. When a preview is required, prose, lists, links, and images belong in `markdown`. Use `webview` for inline HTML, including CSS, only after markdown cannot express that preview. HTML is the last option because the webview can steal query focus, miss theme colors, and hit layout bugs. No HTTP server or temporary HTML file is needed; `html` is a payload field, not a preview type.

Do not rasterize documents as SVG/`image` previews.

When HTML is required, paint the page from `GetThemeColors` so light and dark launcher themes stay in sync. Put a theme color in `cacheKey`.

```typescript
import type { WoxPreview, WoxPreviewWebviewData } from "@wox-launcher/wox-plugin"

const colors = await this.api.GetThemeColors(ctx, {})
const preview: WoxPreview = {
  PreviewType: "webview",
  PreviewData: JSON.stringify({
    html: `<!doctype html><html><body style="background:${colors.Background};color:${colors.Text}">Hello Wox</body></html>`,
    cacheKey: `hello:${colors.Background}`
  } satisfies WoxPreviewWebviewData)
}
// Assign preview to Result.Preview.
```

Set either `html` or `url`. Optional JSON fields are `injectCss`, `userAgent`, `cacheDisabled`, and `cacheKey` (defaults to the URL or HTML). Inline HTML has no plugin-relative base URL: embed CSS/images or use absolute resource URLs. This is browser content, not sanitized Markdown; escape untrusted text before interpolating it into HTML.

For dynamic updates to an existing inline HTML page, prefer script-mode updates through the existing result-update API. See [HTML preview updates](html_preview_updates.md) for examples and lifecycle rules. Keep returning complete current HTML from `query()`; do not replace the document for each progress update. This does not change the preview-selection guidance in `SKILL.md`.

## Structured query arguments and blocks

See [QueryHint](query_hint.md) for `Commands[].Aliases`, suffix
templates in `Commands[].QueryHint`, complete `ChangeQuery` instances, and
SDK usage. `QueryHint` remains optional for `input` queries; do not
embed markup in `QueryText` or infer argument boundaries from pasted text.
