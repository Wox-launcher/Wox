# Wox Plugin JSON Schema Specification

This document defines the schema for `plugin.json`, the manifest file required for SDK plugins (Node.js/Python).

## File Structure

The `plugin.json` file must be a valid JSON object located in the root of your plugin directory.

> **Note**: Single-file SDK plugins do **not** use `plugin.json`. They embed a JSON metadata block inside the file header comments and must set `MinWoxVersion` to `"2.4.2"`.

## Fields Specification

### Required Fields

| Field             | Type       | Description                                                                                        | Example                                    |
| ----------------- | ---------- | -------------------------------------------------------------------------------------------------- | ------------------------------------------ |
| `Id`              | `string`   | Unique identifier (UUID v4 recommended).                                                           | `"570997a3-e47f-4796-9ee8-7dc5df649419"`   |
| `Name`            | `string`   | Display name of the plugin. Supports i18n prefixes (e.g., `i18n:plugin_name`).                     | `"Calculator"`                             |
| `Description`     | `string`   | Short description of the plugin. Supports i18n.                                                    | `"Calculator plugin"`                      |
| `Author`          | `string`   | Name of the author.                                                                                | `"Wox-Launcher"`                           |
| `Website`         | `string`   | URL to the plugin's website or repository.                                                         | `"http://www.github.com/Wox-launcher/Wox"` |
| `Version`         | `string`   | Semantic version string.                                                                           | `"1.0.0"`                                  |
| `MinWoxVersion`   | `string`   | Minimum Wox version required (SemVer). Single-file SDK plugins must use `"2.4.2"`.                  | `"2.0.0"` / `"2.4.2"`                      |
| `Runtime`         | `string`   | Runtime environment. Enum: `WASM` (default recommended), `NODEJS`, `PYTHON`. Wox requires Python 3.10+ or Node.js 20+ for non-WASM runtimes. | `"WASM"`                                 |
| `Entry`           | `string`   | Main entry file path relative to plugin root.                                                      | `"plugin.wasm"`, `"main.py"`, or `"dist/index.js"` |
| `Icon`            | `Icon`     | Plugin logo. See [Icon Formats](#icon-formats) below.                                              | `"emoji:🧮"`                               |
| `TriggerKeywords` | `string[]` | Array of keywords to trigger the plugin. Use `"*"` for global triggers (careful!). Can't be empty. | `["calc", "math"]`                         |
| `SupportedOS`     | `string[]` | Array of supported operating systems. Enum: `Windows`, `Linux`, `Darwin`. Can't be empty.          | `["Windows", "Darwin"]`                    |

### Optional Fields

| Field                | Type                   | Description                                                                                    |
| -------------------- | ---------------------- | ---------------------------------------------------------------------------------------------- |
| `I18n`               | `map[lang][key]string` | Inline translations (Recommended). e.g., `{"en_US": {"key": "val"}}`                           |
| `Commands`           | `Command[]`            | List of specific commands provided by the plugin.                                              |
| `Features`           | `Feature[]`            | List of advanced features enabled for the plugin.                                              |
| `SettingDefinitions` | `Setting[]`            | Definition of user-configurable settings. See [SettingDefinitions](#settingdefinitions) below. |
| `QueryRequirements`  | `QueryRequirements`    | Static query preconditions for required settings. See [QueryRequirements](#queryrequirements). |
| `Permissions`        | `MetadataPermissions`  | WASM sandbox allowlist: `{"Network": ["api.example.com"], "Capabilities": ["open_url", "clipboard_write"]}`. |
| `Lifecycle`          | `LifecycleConfig`      | Process lifecycle policy: `Mode` (`"on_demand"`, `"scheduled"`, `"background"`), plus `IntervalSeconds` (`>= 1`), `Handler`, `Description` for `scheduled`. |
| `PluginTools`        | `PluginTool[]`         | Static tool definitions for WASM/manifest-declared tools handled by `on_manifest_tool`. |

### QueryRequirements

Use `QueryRequirements` when a plugin query cannot run until one or more settings are configured. Wox checks these requirements before calling the plugin `query()` method. If a requirement fails, Wox returns a system setup result with the `query_requirement_settings` preview and a zero preview-width ratio so plugin-scoped queries show only that focused settings form.

Do not return a custom "please configure this plugin" result from `query()` for these cases. Static metadata gives grid results and normal list results the same setup flow.

#### Scopes

| Field                 | Type                                  | Checked when                                                                 |
| --------------------- | ------------------------------------- | ---------------------------------------------------------------------------- |
| `AnyQuery`            | `QueryRequirement[]`                  | Every query for the plugin.                                                  |
| `QueryWithoutCommand` | `QueryRequirement[]`                  | Query has no command. Wox checks `AnyQuery + QueryWithoutCommand`.           |
| `QueryWithCommand`    | `map[command]QueryRequirement[]`      | Query has that command. Wox checks `AnyQuery + QueryWithCommand[command]`.   |

If a query has a command that is not declared in `QueryWithCommand`, Wox checks only `AnyQuery`.

#### Requirement Shape

```json
{
  "SettingKey": "accessKey",
  "Validators": [{ "Type": "not_empty", "Value": {} }],
  "Message": "i18n:access_key_required"
}
```

Rules:

- `SettingKey` must match a configurable setting key from `SettingDefinitions`.
- `Validators` is optional. If omitted or empty, Wox reuses the validators from the matching setting definition.
- If both the requirement and setting definition have no validators, Wox does not block the query. Put `not_empty` on the requirement when the query must not run with an empty value.
- `Message` is optional and supports `i18n:` keys. Use it for field-specific setup guidance.

Example:

```json
{
  "SettingDefinitions": [
    {
      "Type": "textbox",
      "Value": {
        "Key": "accessKey",
        "Label": "i18n:access_key",
        "DefaultValue": "",
        "Tooltip": "i18n:access_key_tooltip",
        "Validators": [{ "Type": "not_empty", "Value": {} }],
        "Style": { "Width": 400 }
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
    "QueryWithCommand": {
      "download": [
        {
          "SettingKey": "downloadDirectory",
          "Validators": [{ "Type": "not_empty", "Value": {} }],
          "Message": "i18n:download_directory_required"
        }
      ]
    }
  }
}
```

### SettingDefinitions

Define a list of UI controls for user configuration. Each item is an object with `Type` and `Value`.
Use this reference as the source of truth when authoring `SettingDefinitions` in a published plugin or skill.

#### Common Properties

| Property              | Type       | Description                                                                                                       |
| --------------------- | ---------- | ----------------------------------------------------------------------------------------------------------------- |
| `Type`                | `string`   | Component type. Enum: `head`, `textbox`, `password`, `checkbox`, `select`, `label`, `newline`, `table`, `selectAIModel`, `dynamic` |
| `Value`               | `object`   | Configuration object specific to the type.                                                                        |
| `DisabledInPlatforms` | `string[]` | Optional. Platforms where this setting is disabled. Uses SDK platform names such as `windows`, `darwin`, `linux`. |
| `IsPlatformSpecific`  | `boolean`  | Optional. If `true`, Wox stores different values per platform. Normal plugin settings are eligible for cloud sync, so use this for values that should not be shared across Windows, macOS, and Linux. |

#### Cloud Sync And Platform-Specific Settings

SDK and single-file SDK plugins persist user settings through the Public API (`GetSetting` / `SaveSetting` / `SetSetting` / `OnSettingChanged`, or Python `get_setting` / `save_setting` / `set_setting` / `on_setting_changed`). A normal setting write is cloud-synced. Do not store ordinary plugin settings in local files or a custom store.

Cache stays out of those APIs. Fetched JSON, subject or entity snapshots, search indexes, downloads, and thumbnails go under `GetCacheFolder` / `get_cache_folder` (`~/.wox/cache/plugins/<plugin-id>/`). Do not pass them to `SaveSetting`, `SetSetting`, `save_setting`, or `set_setting`, including a hidden key that is absent from `SettingDefinitions`. Each settings write becomes a sync record, so a cache blob is uploaded on every refresh and fills sync history. `IsPlatformSpecific` still syncs. `IsLocal` / `is_local` is only for a small machine-local preference, such as a window position, and is not a cache store. Do not create a custom `cache/` directory beside the plugin or under user data.

Before adding a setting, decide whether cloud sync should share one value across all devices or keep a separate value per platform.

- Use `IsPlatformSpecific: false` for account IDs, API keys, remote service hosts, feature toggles, and user preferences that mean the same thing on every platform.
- Use `IsPlatformSpecific: true` for local paths, executable paths, shell commands, hotkeys, system integrations, browser profiles, application paths, and any value that is likely to be invalid on another OS.
- `DisabledInPlatforms` only controls where a setting is disabled in the UI. It does not create separate stored values and should not be used as a substitute for `IsPlatformSpecific`.
- When code calls `SaveSetting` / `save_setting`, pass the same platform-specific decision used by the setting metadata. Do not hardcode `false` for dynamically saved platform-specific settings.

Shared value example:

```json
{
  "Type": "textbox",
  "Value": {
    "Key": "api_key",
    "Label": "API Key",
    "DefaultValue": ""
  },
  "IsPlatformSpecific": false
}
```

Platform-specific value example:

```json
{
  "Type": "textbox",
  "Value": {
    "Key": "executable_path",
    "Label": "Executable Path",
    "DefaultValue": ""
  },
  "IsPlatformSpecific": true
}
```

#### Validators

Validators are used inside textbox/select values and table columns.

Supported validator types:

- `not_empty`
- `is_number`

Examples:

```json
{
  "Type": "textbox",
  "Value": {
    "Key": "timeout_ms",
    "Label": "Timeout",
    "DefaultValue": "300",
    "Validators": [
      {
        "Type": "is_number",
        "Value": { "IsInteger": true, "IsFloat": false }
      }
    ]
  }
}
```

```json
{
  "Type": "textbox",
  "Value": {
    "Key": "api_key",
    "Label": "API Key",
    "DefaultValue": "",
    "Validators": [
      {
        "Type": "not_empty",
        "Value": {}
      }
    ]
  }
}
```

#### 1. Textbox

```json
{
  "Type": "textbox",
  "Value": {
    "Key": "apiKey",
    "Label": "i18n:api_key",
    "DefaultValue": "",
    "Tooltip": "Enter your API key",
    "MaxLines": 1,
    "Suffix": "",
    "Validators": [],
    "Style": { "Width": 400 }
  }
}
```

#### 2. Checkbox

```json
{
  "Type": "checkbox",
  "Value": {
    "Key": "enableFeature",
    "Label": "Enable Feature",
    "DefaultValue": "true",
    "Tooltip": "Toggle this feature",
    "Style": {}
  }
}
```

#### 3. Select (Dropdown)

```json
{
  "Type": "select",
  "Value": {
    "Key": "theme",
    "Label": "Theme",
    "DefaultValue": "light",
    "Suffix": "",
    "Tooltip": "Theme selection",
    "IsMulti": false,
    "Options": [
      { "Label": "Light", "Value": "light" },
      { "Label": "Dark", "Value": "dark" },
      { "Label": "All", "Value": "all", "IsSelectAll": true }
    ],
    "Validators": [],
    "Style": {}
  }
}
```

`select` notes:

- `IsMulti` enables multi-select.
- `Options[].Icon` is supported.
- `Options[].IsSelectAll` is supported for multi-select flows.

#### 4. SelectAIModel

```json
{
  "Type": "selectAIModel",
  "Value": {
    "Key": "default_model",
    "Label": "Default model",
    "DefaultValue": "",
    "Tooltip": "Choose one configured AI model",
    "Validators": [],
    "Style": {}
  }
}
```

#### 5. Table (List of Items)

```json
{
  "Type": "table",
  "Value": {
    "Key": "shortcuts",
    "DefaultValue": "[]",
    "Title": "Shortcuts",
    "Tooltip": "Editable shortcut list",
    "SortColumnKey": "name",
    "SortOrder": "asc",
    "MaxHeight": 500,
    "Groups": [
      { "Key": "advanced", "Title": "Advanced", "CollapsedByDefault": true }
    ],
    "Columns": [
      {
        "Label": "Name",
        "Key": "name",
        "Type": "text",
        "Width": 100,
        "Validators": [{ "Type": "not_empty", "Value": {} }]
      },
      { "Label": "Enabled", "Key": "enabled", "Type": "checkbox", "Width": 50 },
      {
        "Label": "Model",
        "Key": "model",
        "Type": "selectAIModel",
        "Width": 120
      },
      {
        "Label": "Notes",
        "Key": "notes",
        "Type": "text",
        "HideInTable": true,
        "Group": "advanced"
      }
    ],
    "Style": {}
  }
}
```

Supported table column types include:

- `text`
- `textList`
- `queryVariable`
- `queryVariableList`
- `checkbox`
- `dirPath`
- `filePath`
- `select`
- `selectAIModel`
- `aiModelStatus`
- `aiMCPServerTools`
- `aiSelectMCPServerTools`
- `woxImage`

A standalone file path setting and a table column can use `filePath`:

```json
{ "Type": "filePath", "IsPlatformSpecific": true, "Value": { "Key": "config", "Label": "Config file", "Extensions": ["json", "yaml"] } }
```

`Extensions` is optional and contains extensions without dots. An empty list shows all files. The filter applies to the native picker only; Windows also offers an all-files option. Manually entered paths remain editable and should be validated by the plugin when needed. File paths normally use `IsPlatformSpecific: true`. Table columns use the same `Extensions` property.

Table column notes:

- `Validators` are supported on columns.
- `SelectOptions` are only used when column type is `select`.
- `TextMaxLines` is only used when column type is `text`, `textList`, `queryVariable`, or `queryVariableList`.
- `QueryVariableKind` selects the `{wox:...}` picker set for `queryVariable` and `queryVariableList` (`queryHotkey`, `aiCommand`, `dictation`, `webSearch`). Those fields show variable chips and open the picker when the user types `{`.
- `HideInTable` hides the column in the list but keeps it in the edit dialog.
- `HideInUpdate` hides the column in the edit dialog but keeps it in the list.
- `EmptyAsZero` maps blank integer editor text to persisted `0`.
- `Groups` names collapsible sections in the add/edit dialog (`Key`, `Title`, optional `Tooltip`, `CollapsedByDefault`).
- `Group` on a column is a `Groups[].Key`. Empty `Group` fields stay ungrouped at the top. Declared groups appear below in `Groups` order.

#### 6. Dynamic

`dynamic` is a placeholder setting that must be resolved at runtime through the plugin API callback:

- Node.js: `API.OnGetDynamicSetting(...)`
- Python: `api.on_get_dynamic_setting(...)`

Example:

```json
{
  "Type": "dynamic",
  "Value": {
    "Key": "separatorPreview"
  }
}
```

#### 7. Other Types

- `head`: Section header using `Content`, `Tooltip`, and `Style`
- `label`: Static text using `Content`, `Tooltip`, and `Style`
- `newline`: Vertical spacer with optional `Style`

## Icon Formats

The `Icon` string uses a `prefix:data` format. Supported prefixes:

| Prefix      | Description                                  | Example                               |
| ----------- | -------------------------------------------- | ------------------------------------- |
| `emoji:`    | Use a unicode emoji.                         | `"emoji:🚀"`                          |
| `relative:` | Path relative to the plugin directory.       | `"relative:assets/icon.png"`          |
| `absolute:` | Absolute file path.                          | `"absolute:/usr/local/bin/python"`    |
| `fileicon:` | Use the system icon for a specific file/app. | `"fileicon:/Applications/Safari.app"` |
| `base64:`   | Base64 encoded image data (PNG), use data URI format. | `"base64:data:image/png;base64,iVBORw0KGgoAAAANSUhEUg..."`  |
| `svg:`      | raw SVG string.                              | `"svg:<svg>...</svg>"`                |
| `url:`      | Remote image URL.                            | `"url:https://example.com/icon.png"`  |
| `lottie:`   | Lottie animation JSON.                       | `"lottie:{...}"`                      |

Plugin metadata and result-row `Icon` values may use any of these formats. Action Panel leading icons should be `svg:` markup that paints with `var(--wox-theme-icon-color)`. See `references/icons.md`.

## Features Specification

Enable optional capabilities by adding them to the `Features` array.

### 1. AI Integration

Allows the plugin to provide LLM-based chat interactions.

```json
{ "Name": "ai" }
```

### 2. Query Selection

Allows the plugin to access the user's currently selected text or files from the active application.

```json
{ "Name": "querySelection" }
```

A file or text selection comes through the selection query. To offer an action on a result already shown by another plugin, register it through the runtime API. This works independently of manifest features. [Cross-plugin result actions](result_actions.md)

### 3. Query Environment

Allows the plugin to access context about the active window or browser.

```json
{
  "Name": "queryEnv",
  "Params": {
    "requireActiveWindowName": true,
    "requireActiveWindowPid": true,
    "requireActiveWindowIcon": false,
    "requireActiveWindowIsOpenSaveDialog": false,
    "requireActiveBrowserUrl": false
  }
}
```

### 4. Debounce

Delays query execution until the user stops typing for `IntervalMs`.

```json
{
  "Name": "debounce",
  "Params": { "IntervalMs": 300 }
}
```

### 5. MRU (Most Recently Used)

SDK and single-file SDK plugins should enable MRU by default. Wox records a result after the user executes an action, then asks the plugin to rebuild it on the launcher start page.

Skip MRU only when the plugin is clearly unsuitable: results depend on the current selection, foreground app, or Open/Save dialog; the plugin is a one-shot action; it is diagnostic or maintenance-only; or it already is a history/inbox surface. If you skip it, document why.

Declare the feature and implement `OnMRURestore` / `on_mru_restore`. Put restore identity on the executed action's `ContextData`. Return `null` / an error when the item is gone.

The restore callback must return immediately from memory or local cache. Wox waits 300ms for each start-page MRU restore. If the callback has not returned, Wox discards that item, logs the timeout, and shows the next MRU item. Do not fetch, scan disk, or call host APIs inside the callback.

`HashBy` options:

- `identityKey`: result `IdentityKey`. Use this for a durable result. Its `IdentityKey` / `identity_key` identifies that result alone and stays the same when its title changes. Omit it on a temporary prompt, empty or error state, or one-time status. `scoreKey` is the older name and is still accepted.
- `title` (default when `HashBy` is omitted): `Title` + `SubTitle`
- `rawQuery`: original `Query.RawQuery`
- `search`: `Query.Search`

```json
{
  "Name": "mru",
  "Params": {
    "HashBy": "identityKey",
    "Dynamic": true,
    "RefreshIntervalSeconds": 30
  }
}
```

Optional dynamic refresh parameters for `on_demand` plugins whose MRU display changes over time (for example weather, stock quotes, or container status):

- `Dynamic` (`bool`, default `false`): When `true`, Core renders the cached snapshot immediately on the start page and wakes the sleeping plugin asynchronously to refresh the row in place and persist the updated snapshot. Already-running plugins always restore live without throttling.
- `RefreshIntervalSeconds` (`number`): Minimum interval between cold-wake refreshes. Core enforces a runtime floor of `3` seconds for `WASM` and `30` seconds for `Node.js` / `Python`.

### 6. Grid Layout (Deprecated)

Displays results in a grid instead of a list.

Prefer returning `QueryResponse.Layout.GridLayout` from the SDK query method.
The metadata feature is deprecated because it can only express static plugin or
command defaults, while QueryResponse can choose the layout for each query.

```json
{
  "Name": "gridLayout",
  "Params": {
    "Columns": 4,
    "ShowTitle": true,
    "ItemPadding": 10,
    "ItemMargin": 5,
    "Commands": [] // Empty = apply to all, or list specific trigger keywords
  }
}
```

### 7. Other Features

- `deepLink`: Handle custom URI schemes (e.g., `wox://plugin/myplugin?arg=value`).
- `ignoreAutoScore`: Disable Wox's default frequency-based learning for this plugin.
- `resultPreviewWidthRatio` (deprecated): Customize the split ratio between result list and preview panel (0.0 - 1.0). Prefer `QueryResponse.Layout.ResultPreviewWidthRatio` so the ratio can change per query.

## Complete Example

```json
{
  "Id": "a1b2c3d4-e5f6-7g8h-9i0j-k1l2m3n4o5p6",
  "Name": "Super Search",
  "Version": "1.2.0",
  "MinWoxVersion": "2.0.0",
  "Runtime": "NODEJS",
  "Entry": "dist/index.js",
  "Icon": "emoji:🔍",
  "TriggerKeywords": ["ss", "search"],
  "SupportedOS": ["Windows", "Darwin"],
  "Features": [{ "Name": "querySelection" }, { "Name": "debounce", "Params": { "IntervalMs": 200 } }]
}
```

## Structured query arguments and blocks

See [QueryHint](../SKILL.md#queryhint) for `Commands[].Aliases`, suffix
templates in `Commands[].QueryHint`, complete `ChangeQuery` instances, and
SDK usage. `QueryHint` remains optional for `input` queries; do not
embed markup in `QueryText` or infer argument boundaries from pasted text.
