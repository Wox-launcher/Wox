# Homepage widgets

Declare each widget in `Widgets` in the packaged plugin's `plugin.json` or in a single-file SDK plugin's JSON header. Give it a stable `Id`, a catalog `Name`, and a `Template`. The user can then add it from the homepage widget settings.

## Choose what to show

| Content | Template and snapshot field |
| --- | --- |
| A short health or availability message | `status` → `Status` |
| Current readings such as exchange rates | `stats` → `Stats` |
| Progress or utilization with a known range | `gauges` → `Gauges` with `Fraction` from 0 to 1 |
| Trends or distributions | `charts` → `Chart` or `Charts` |
| Favorites, devices or recent builds | `list` → `Items` |
| Elapsed time or a countdown | `timer` → `Timer` |
| Now playing and transport controls | `media` → `Media` |

For example, a CI plugin can keep its build search and show the latest builds from a pinned repository. Merge this fragment into its manifest and supply the referenced translations in the plugin's catalog.

```json
{
  "Widgets": [{
    "Id": "recent-builds",
    "Name": "i18n:recent_builds",
    "Template": "list",
    "Title": "i18n:recent_builds",
    "RefreshIntervalSeconds": 60,
    "SettingDefinitions": [{
      "Type": "textbox",
      "Value": { "Key": "repo", "Label": "i18n:repository", "DefaultValue": "Wox-launcher/Wox" }
    }]
  }]
}
```

A list header appears when the declaration supplies `Title`, `TitleIcon`, or both. Leave them empty for a compact list. Choose a refresh interval that suits the source. Zero or omitted requests updates on open and manual refresh. Periodic intervals start at 10 seconds and use Wox's scheduler.

## Implement the provider

| Runtime | Snapshot handler | Handler for actionable cards |
| --- | --- | --- |
| Node.js | `getWidgetSnapshots` | `runWidgetAction` |
| Python and Rust/WASM | `get_widget_snapshots` | `run_widget_action` |

Wox sends an `Instances` batch. Use each request's `WidgetId` to choose the declaration, read its `Settings`, and return the matching `InstanceId`. Reuse the query's data source and action logic. Fetch once for instances with the same inputs. For the CI example, this is the wire response for one instance after reading its configured repository.

```json
{
  "Snapshots": [{
    "InstanceId": "pinned-repo-1",
    "Items": [{ "Id": "42", "Title": "Build #42", "Accessory": "✓", "ActionId": "open/Wox-launcher/Wox/42" }],
    "Actions": [{ "Id": "open/Wox-launcher/Wox/42", "Title": "i18n:open_build" }]
  }]
}
```

Every referenced action ID must exist in the same snapshot and identify its target after a plugin restart. For translated action titles, return an `i18n:` key so both the displayed name and the English translation are searchable. For a dynamic title, include the English label in `SearchAliases`. On success return `{"Success":true}` so Wox requests fresh state, including the actions that now apply.

Verify the card in the widget catalog and on the homepage. For configurable cards, exercise two instances with different settings. For interactive cards, execute an action, check the refreshed state and search for the available action in both the display language and English.
