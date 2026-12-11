# Widgets

A plugin can publish several widget definitions. Users can add widget instances to their homepage from **Settings → UI → Widgets → Manage widgets**. Wox stores the row, instance settings, background permissions and last successful snapshots on the current device. The row has twelve columns and holds up to four cards.

The Settings editor previews pinned instances using their actual snapshots and refresh intervals. Drag a library item into the preview to add it, drag a pinned card beside another to reorder it, or drop it outside the row within the editor to remove it. Drag a divider to resize cards in whole columns. When the adjacent card is at its minimum width, the nearest card on that side with spare columns supplies the space. Reordering, resizing and paging reuse the existing snapshots. In the launcher and Settings preview, a wheel notch or touchpad swipe turns one page while preserving the current selection. To turn another page in the same direction, swipe again or briefly pause before continuing.

The launcher uses the active theme for card colors. The Settings layout preview uses the bundled Wox Glass theme. In a schema v2 theme, `WidgetBackgroundColor` defaults to `ActionContainerBackgroundColor`, and `WidgetBorderColor` defaults to `PreviewSplitLineColor` at 40% of its opacity. Set either field to `"transparent"` for a clear fill or border. Hover and selection use the result list colors.

## Declare a widget

Add this field to the top level of the existing `plugin.json` or single-file SDK plugin manifest.

```json
{
  "Widgets": [
    {
      "Id": "storage",
      "Name": "Disk usage",
      "Description": "Used and available space on a volume",
      "Template": "charts",
      "RefreshIntervalSeconds": 60,
      "SettingDefinitions": [
        {
          "Type": "textbox",
          "Value": { "Key": "volume", "Label": "Volume", "DefaultValue": "/" }
        }
      ]
    }
  ]
}
```

Keep `Id` stable and unique within the plugin. `Name` and `Description` support plugin translations. The widget library shows the plugin's icon next to each widget name. The declaration's `Icon` supplies artwork for the widget itself and defaults to the plugin icon. `SupportedOS` can narrow the plugin's supported platforms. Instance settings support the Wox `textbox`, `select` and `checkbox` definitions.

Settings draws each catalog thumbnail from the widget declaration. For `stats` and `gauges`, you can supply up to two example readings in `PreviewMetrics`, using the same metric fields as a snapshot. For example, `"PreviewMetrics": [{"Value":"09:41","Label":"UTC"}]` shows a clock reading. Wox provides a sample when the field is omitted.

## Return snapshots

Wox calls `getWidgetSnapshots` in Node.js, `get_widget_snapshots` in Python and Rust, and `GetWidgetSnapshots` in Go. Each batch contains due instances of one plugin. Identify the declaration with `WidgetId` and return each snapshot under the corresponding `InstanceId`. The instance settings are strings and include declared defaults. The following Node.js handler assumes the plugin provides an asynchronous `readDiskUsage(volume)` function.

```ts
import type { Plugin } from "@wox-launcher/wox-plugin"

const getWidgetSnapshots: NonNullable<Plugin["getWidgetSnapshots"]> = async (_ctx, { Instances }) => ({
  Snapshots: await Promise.all(Instances.map(async ({ InstanceId, Settings }) => {
    try {
      const { used, free } = await readDiskUsage(Settings.volume)
      return {
        InstanceId,
        Title: Settings.volume,
        Chart: {
          type: "pie-chart" as const,
          props: { values: [used, free], pointLabels: ["Used", "Free"], chart: { innerRadius: 0.6 } }
        }
      }
    } catch {
      return { InstanceId, Error: "Volume unavailable" }
    }
  }))
})
```

The declared template determines the snapshot field. `Title` overrides the card heading. Here are the data fields for individual snapshots.

| Template | Snapshot field | Example payload |
| --- | --- | --- |
| `stats` | `Stats` | `[{"Label":"Temperature","Value":"21","Unit":" °C"}]` |
| `gauges` | `Gauges` | `[{"Label":"Memory","Value":"64%","Fraction":0.64,"Style":"dial"}]` |
| `charts` | `Charts` (or `Chart` for one chart) | `[{"type":"bar-chart","props":{"values":[3,7],"pointLabels":["Mon","Tue"]}}]` |
| `list` | `Items` | `[{"Id":"build-18","Title":"Build 18","Subtitle":"main","Accessory":"Passed","ActionId":"open-build"}]` |
| `status` | `Status` | `{"Title":"Online","Description":"All services operational"}` |
| `timer` | `Timer` | `{"ElapsedMs":3000,"DurationMs":60000,"Countdown":true,"Running":false}` |
| `media` | `Media` | `{"Title":"Track","Subtitle":"Artist","Position":{"ElapsedMs":3000,"DurationMs":90000},"PlayPauseActionId":"toggle"}` |

Stats and gauges accept multiple metrics. A fraction ranges from zero to one. Gauges support `ring` (default) and `dial`. Charts accept the WoxView `line-chart`, `bar-chart`, `scatter-chart` and `pie-chart` data props and chart options. Set `props.style.color` to a WoxView color to choose the series color. When a line chart enables `fill`, its gradient inherits the line color unless `fillColor` is supplied. A positive pie `innerRadius` produces a donut. Wox owns card sizing, text, focus and spacing.

For stats and gauges, set `UpdatedAtMs` to the time the source data last changed or refreshed, in Unix milliseconds. Wox shows its relative age in the header and updates the label between plugin refreshes. Omit it when the source timestamp is unknown.

A running timer or playback position includes `ObservedAtMs` as Unix milliseconds. Wox advances the display from that timestamp and clamps it to `DurationMs` when provided. Set `Running` to false to freeze at `ElapsedMs`. List items can include an `Icon`, and media can include a `Cover`, both in Wox image-string format.

### Chart headers

For a `charts` snapshot, set `Title` to the label on the left. Optionally set `TitleIcon` to an instance-specific Wox image string. The header uses the declaration icon while the instance image loads or if it is unavailable.

`TitleAccessory` displays a list of text spans at the right edge of the header, in order. Each span has `Text` and an optional `Tone` of `neutral` (default), `positive` or `negative`. Use a sign or label to convey meaning independently of color. Both fields are optional. For example, a rate chart can show one reading, `"TitleAccessory": [{"Text":"240/s"}]`. A price chart can show two:

```json
{
  "InstanceId": "my-stock",
  "Title": "AAPL",
  "TitleIcon": "relative:images/apple.png",
  "TitleAccessory": [{"Text":"$341.43"}, {"Text":"-3.08%", "Tone":"negative"}],
  "Chart": {"type":"line-chart","props":{"values":[345.1,344.7,341.43],"style":{"color":"$error"},"chart":{"lineWidth":1,"fill":true}}}
}
```

## Automatic pagination

Return the items in priority order in one snapshot. Wox shows up to 12 items across up to four pages per card. The template and the card's share of the row determine the number visible per page.

For charts that each need a full page at every card width, send `ChartPages` in display order. A nonempty `ChartPages` takes precedence over `Charts` and `Chart`. Each page contains a required `Chart` and can set its own `Title`, `TitleIcon`, and `TitleAccessory`. An optional `ActionId` references a snapshot action and makes it the Enter target on that page. For example, a service monitor can show a latency chart for each region and open that region's dashboard.

| Template | ¼ | ⅓ | ½ | ⅔ | ¾ | Full |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Charts and list tiles | 1 | 1 | 2 | 2 | 3 | 4 |
| Gauges | 1 | 2 | 3 | 4 | 4 | 4 |
| Stats | 1 | 2 | 2 | 3 | 3 | 4 |
| List rows | 3 | 3 | 6 | 6 | 9 | 9 |

List snapshots default to rows, with three rows per column. Set `"ListLayout": "tiles"` on the snapshot for side-by-side items. For chart collections, each entry in `Charts` is a complete chart. A nonempty `Charts` takes precedence over the single `Chart` field. Status, timer and media each show one view.

Give a list item an `ActionId` to make its entire row or tile highlight on hover and run that action on a single click. Items without an action display their content as text. Right-clicking a row or tile opens the card's Actions panel.

List widgets can declare `Title` (localizable text) and `TitleIcon` (a Wox image) to show a header above every page of rows or tiles. Set either field or both. Leaving both empty gives the entries the full card height.

```json
{ "Id": "favorites", "Name": "Clipboard favorites", "Template": "list", "Title": "Favorites", "TitleIcon": "relative:images/star.png" }
```

When `Items` is empty, a snapshot can supply a short empty-state message in its own `Title` field.

Click a dot on the right of the card to select a page, or select the card and use ⌘⇧↑/↓ on macOS or Ctrl+Shift+↑/↓ on Windows and Linux. Page changes read the cached snapshot locally. Scheduled and manual refreshes continue on their own schedule. When the card changes width, Wox keeps the previously visible first item on screen when possible.

## Refresh and actions

Wox opens the homepage with the cached snapshot and requests stale instances asynchronously. `RefreshIntervalSeconds` is optional. Set it to at least 10 for periodic updates. Adding a widget with a refresh interval enables background refresh for that instance by default. Users can turn it off in the instance settings. An omitted or zero interval requests data on homepage open and on manual refresh. The host may coalesce due work. `Reason` is one of `open`, `interval`, `background` or `manual`. Missing, erroneous and invalid snapshots preserve the last successful display. Turn off **Enable widgets** to suspend updates and retain the layout.

Declare each action as a stable descriptor, for example `"Actions": [{"Id":"toggle","Title":"Play or pause"}]`. List and media action references must match an ID in that snapshot. Media also supports `PreviousActionId` and `NextActionId`. Hover highlights a card. Clicking its body or selecting it with the keyboard shows its default action in the footer. Enter invokes the first action, or refreshes a card with no actions. For a paginated list showing a single item with an `ActionId`, Enter invokes that item's action. The footer’s Actions button, the configured Actions shortcut, and a right-click on the card open the same searchable panel. Alongside plugin actions, Wox provides refresh, widget and plugin settings, and removal of the selected instance. Move and resize commands appear when the layout permits them. A lone card fills the row. With two or three cards, changing one width redistributes the remaining columns. With four, each uses three columns.

Use a translation key such as `"Title": "i18n:action_play"` to display the action in the current language and make its `en_US` translation searchable. For a dynamically generated title, supply the English label or other search terms in the optional `SearchAliases` field, for example `{"Id":"resume","Title":"继续播放","SearchAliases":["Resume playback","Play"]}`.

The footer uses `Title` by default. Set the optional `ToolbarTitle` when the action panel needs more context, for example `{"Id":"copy/link","Title":"Copy release link","ToolbarTitle":"Copy"}`. Both titles accept translation keys.

Implement `runWidgetAction` (Node.js), `run_widget_action` (Python and Rust) or `RunWidgetAction` (Go). The option contains `InstanceId`, `WidgetId`, `Settings` and `ActionId`. Check that the action still applies to the underlying object, perform it and return `{ "Success": true }` to request an updated snapshot. The handler can run in a new plugin process, so its action IDs must remain meaningful across restarts. Python wire types are available in `wox_plugin.widget`, TypeScript types in `@wox-launcher/wox-plugin`, and Rust structs in `wox_plugin`.
