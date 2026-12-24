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
    "Title": "i18n:builds",
    "RefreshIntervalSeconds": 60,
    "SettingDefinitions": [{
      "Type": "textbox",
      "Value": { "Key": "repo", "Label": "i18n:repository", "DefaultValue": "Wox-launcher/Wox" }
    }]
  }]
}
```

A list header appears when the declaration supplies `Title`, `TitleIcon`, or both. Leave them empty for a compact list. Choose a refresh interval that suits the source. Zero or omitted requests updates on open and manual refresh. Periodic intervals start at 10 seconds and use Wox's scheduler.

## Design for the narrowest card

Keep the catalog `Name` descriptive. Prefer a short, localized card heading, often one word when the icon and content make it clear. Include a distinguishing project, account or topic when similar instances could be confused.

| Surface | What sets the visible heading |
| --- | --- |
| Row or tile list | Declaration `Title` and `TitleIcon`. A snapshot `Title` does not replace the list header. |
| Stats, gauges and a single chart | Snapshot `Title`, falling back to the catalog `Name`. Set it consistently across data, empty and error snapshots. |
| Paged or grouped charts | Check the active chart page or individual chart title as well. |

A chart headed `DAU` can show `1,034` and `-0.9%` in `TitleAccessory`. Omit a repeated `DAU` in the value and hover prefix. Drop an optional update time before dropping the change or clipping the reading.

For `stats` and `gauges`, supply `UpdatedAtMs` as the source update time in Unix milliseconds. Preserve it on cache hits and resize. Omit it when unknown. Core localizes and refreshes the age (English `now`, `7 min`, `2 hr`, `3 d`) and provides the detailed tooltip. Chart and list accessories are plugin-authored. Include a timestamp there only if it adds useful context.

## Adapt each instance to its width

`Instances[].Width` is the card's share of a 12-unit row, typically 3–12. The plugin cannot measure rendered text in pixels. Reuse fetched data and format each instance separately, including on `resize`. Restore optional details when space returns.

- For a row list, budget per visible column. Wox fills three rows per column, with up to `min(3, floor(Width / 3))` columns for valid widths. When building the snapshot, group items by page and count only populated columns on each page. At width 6, six stories fill two columns of three units each. A final page with three stories gets one column of six units. Tiles use different pagination.
- Keep the full item `Title` and stable action IDs. When space runs short, omit optional `Accessory` or `Accessories` entries along with their separators. For news, a useful starting point is to hide votes and age below four units per populated column. For builds, the pass/fail status may be the most important detail. Choose the cutoff and priority for the content.
- Let Core handle final ellipsis and hover for truncated rows. A field omitted from the snapshot cannot appear in that automatic tooltip. Keep important details available through the item's action or full query.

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

## Verify the widget

Test narrow → wide → narrow with the same data. Include a partial final page, a long translated title and a large reading. Check that optional fields return, titles stay identifiable, and the same actions still open the right items. For charts, compare the default and hovered readings.

Verify the card in the widget catalog and on the homepage. For configurable cards, exercise two instances with different settings. For interactive cards, execute an action, check the refreshed state and search for the available action in both the display language and English.
