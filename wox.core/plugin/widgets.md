# Widgets

A plugin can publish several widget definitions. Users can add widget instances to their homepage from **Settings → UI → Homepage → Manage widgets**. Cloud Sync shares the homepage layout as one setting, including the enabled state, row order, widths, instance IDs, background refresh and auto-page preferences. The most recent layout edit wins. Each device keeps its own last successful snapshots and refresh timestamps. Refreshes do not generate sync changes.

Cloud Sync includes declared, non-platform-specific textbox, select and checkbox values unless the plugin is excluded from sync. Keep credentials out of widget textboxes. A missing or disabled plugin keeps its slot in Settings. The homepage hides unavailable cards and shares their space among visible cards in the same row. The saved layout remains intact until the user edits it, and cards return when their providers become available.

Each row has twelve columns and holds up to four cards. The homepage holds up to five rows and twenty cards. Adding cards fills rows automatically. In the editor, drag a card onto **Drop in a new row** to start a separate row before the current row fills. Empty rows collapse.

**Show frequent results** is on by default and syncs across devices. When enabled, **Maximum frequent results** lets you choose how many results appear on the homepage, from 1 to 10 (default 8). Turn off **Show frequent results** for a widget-only homepage. Frequently used and manually added results return when you enable it again. Both homepage switches can be turned off for a search-box-only start.

The Settings editor previews pinned instances using their actual snapshots and refresh intervals. Drag a library item into the preview to add it, drag a pinned card to reorder it, or drop it outside the layout within the editor to remove it. You can also select a pinned card and press Backspace to remove it. When a card crosses into a row with space, the other cards slide aside to preview the insertion. Pointing at a card in a full row previews an exchange with that card. Release to keep the previewed layout or press Escape to cancel. Drag a divider to resize cards in whole columns. When the adjacent card is at its minimum width, the nearest card on that side with spare columns supplies the space. Reordering and paging reuse the existing snapshots. Resizing a card keeps its cached snapshot visible while requesting a `"resize"` update when the homepage or Settings preview is open, so width-aware widgets can adjust their content without flashing a loading state. In Settings and on a homepage that fits the window, a wheel notch or touchpad swipe turns one card page while preserving the current selection. On a taller homepage, scroll vertically through widgets and results together. Use the page dots or swipe horizontally to page a card. To turn another page in the same direction, swipe again or briefly pause before continuing.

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

## Unified refresh

Use this opt-in when Scheduled work and cards can share data, or when homepage and desktop cards can share a provider call. This excerpt applies to a package manifest or a single-file header. Keep existing features and widget declarations.

```json
{
  "MinWoxVersion": "2.5.5",
  "Features": [{ "Name": "unifiedRefresh" }],
  "Lifecycle": {
    "Mode": "scheduled",
    "Reason": "Sync saved feeds",
    "IntervalSeconds": 300
  }
}
```

Use an SDK and host with unified refresh support. A widget-only plugin can omit `Lifecycle`. An opted-in schedule can omit `Handler`. Without the flag, keep the existing scheduled handler and snapshot methods, even when the handler is named `refresh`. A migrated package needs the new version floor. Older Wox installations keep their existing plugin version.

| SDK | Optional entry point |
| --- | --- |
| Rust/WASM | `WoxPlugin::refresh(&mut self, ctx: &Context, api: &WoxApi, option: RefreshOption) -> PluginResult<RefreshResult>` |
| Node.js | Implement `Plugin & RefreshProvider` with `refresh(ctx, option): Promise<RefreshResult>` |
| Python | Implement `async def refresh(self, ctx: Context, option: RefreshOption) -> RefreshResult` using the SDK's wire dictionaries |

- Only `Scheduled: true` authorizes the scheduled side effect. It is absent when the schedule is revoked or not due. Scheduled-only calls can return `{"Snapshots":[]}`.
- On an approved Scheduled tick, eligible automatic cards with the same interval join `Widgets` even if their fallback is still in the future. An earlier fallback still runs, so a card can refresh twice while the clocks first align. Hidden homepage cards need background permission and desktop cards need auto refresh. Retries keep their own backoff.
- Plan fetches from the scheduled job and `Widgets`. Each target has `InstanceId`, `WidgetId`, `Settings`, `Width`, `Surface` (`homepage` or `desktop`) and its own `Reason` (`open`, `interval`, `background`, `manual` or `resize`). Rust exposes the instance fields on `item.request` and uses `item.surface` and `item.reason`.
- Deduplicate by data requirements, including account and range. Fetch and parse each shared input once. Use `Candidates` only when the data already covers the card. Never issue a request just for a candidate.
- Return complete `Snapshots` by `InstanceId`. Include a snapshot even for unchanged data to refresh its displayed timestamp and restart its fallback interval. A missing or failed required card keeps the last successful display and retries independently. Omitted candidates keep their prior deadlines. Choose whether partial data plus cached values is useful and label stale data when appropriate.
- Manual refresh during an in-flight call runs separately afterward. Avoid repeating scheduled side effects on manual calls or errors. Widget actions still use the existing action handler.

## Return snapshots

For plugins without `unifiedRefresh`, Wox calls `getWidgetSnapshots` in Node.js, `get_widget_snapshots` in Python and Rust, and `GetWidgetSnapshots` in Go. Each batch contains due instances of one plugin. Identify the declaration with `WidgetId` and return each snapshot under the corresponding `InstanceId`. Each request also includes `Width`, the card's share of the twelve-column row (`3` to `12`), so widgets can tailor text density for narrow or wide cards. The instance settings are strings and include declared defaults. The following Node.js handler assumes the plugin provides an asynchronous `readDiskUsage(volume)` function.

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

Stats and gauges accept multiple metrics. Set snapshot `TitleIcon` to a Wox image string to show the instance’s icon next to its title. The header falls back to the declaration icon if the instance image is unavailable. A fraction ranges from zero to one. Gauges support `ring` (default) and `dial`. Charts accept the WoxView `line-chart`, `bar-chart`, `scatter-chart` and `pie-chart` data props and chart options. Set `props.style.color` to a WoxView color to choose the series color. When a line chart enables `fill`, its gradient inherits the line color unless `fillColor` is supplied. A positive pie `innerRadius` produces a donut. Wox owns card sizing, text, focus and spacing.

Each stat can provide its own `Icon` and optional `IconTint`. On a page with one reading, Wox shows that icon next to the card title and falls back to `TitleIcon` if needed. On a page with multiple readings, Wox keeps the shared heading and places each icon beside its value. For example, a forecast can show a different weather symbol for each day, and a world clock can show a flag for each city.

For stats and gauges, set `UpdatedAtMs` to the time the source data last changed or refreshed, in Unix milliseconds. Wox shows its relative age in the header and updates the label between plugin refreshes. Omit it when the source timestamp is unknown.

A sampled running timer or playback position includes `ObservedAtMs` as Unix milliseconds. Wox advances the display from that timestamp and clamps it to `DurationMs` when provided. Set `Running` to false to freeze at `ElapsedMs`. Media positions also accept the absolute start, end and pause timestamps described under Timer. List items can include an `Icon`, and media can include a `Cover`, both in Wox image-string format.

### Empty, loading and failed states

For `stats`, `gauges`, `charts`, `list`, `timer` and `media`, supply an optional `EmptyState` with a required `Title` and optional `Subtitle`, `Icon` and `IconTint`. Wox displays it when the collection has no entries or the timer or media is absent. The card icon stays in the top-left header, the empty-state copy (and optional `Icon`) is centered in the card body, and the card keeps its actions. A populated snapshot can include the same empty state; its content takes precedence. Without a custom message Wox uses the widget name and a localized “No data” message. The `status` template already has a title and description of its own.

For example, the following snapshot lets a user start a focus session from an idle timer.

```json
{
  "InstanceId": "focus",
  "EmptyState": {"Title": "Ready to focus?", "Subtitle": "Start a focus session"},
  "CardActionIds": ["start"],
  "Actions": [{"Id": "start", "Title": "Start session"}]
}
```

After `start` succeeds, the handler can return the same instance with a `Timer` containing `EndsAtMs`, `DurationMs` and `Subtitle`. A completed countdown stays at zero. Return an empty snapshot to show the prompt again. For a signed-out account the same pattern can pair a sign-in action with an empty list, chart, or media card.

Loading lasts until the asynchronous snapshot handler returns. Wox shows the cached content during refresh, or a loading indicator on first open. Return a successful empty snapshot for a known empty result. A failed request, a missing instance in a batch, or an explicit `Error` retains cached content. **Show widget error** opens the latest failure details.

### Template capabilities

The following mapping follows the [Raycast Widget API](https://developers.raycast.com/api-reference/widget). Names in the Wox column are snapshot fields. Wox owns layout, keyboard focus and painting in both the launcher and Settings preview.

| Template | Wox plugin contract |
| --- | --- |
| Stats | Each metric has a `Label`, formatted `Value` and optional `Unit`. `Fraction` and `Color` draw progress rings. Multiple readings share concentric rings with matching dots and hover emphasis. `IsStale` adds a clock beside the value and `Tooltip` describes its age. |
| Gauges | Use snapshot `GaugeStyle` for the whole card, or metric `Style` for individual rings or dials. An omitted `Fraction` leaves the gauge without a reading. A supplied `Value` overrides the rounded percentage. Metrics support `Color`, `Subtitle`, a ring `Icon` and `IconTint`, faded `IsStale` readings and a `Tooltip`. |
| Charts | A chart can have its own `Title`, `Accessories` and actions even when several share a page. A `line-chart` can use `Series` for timed or evenly spaced readings, gaps, explicit bounds and a reference line. The existing WoxView `props` form also supports filled lines, bars, scatter plots and pies. |
| List | Choose `ListLayout: "tiles"` or `"rows"`. Wox retains rows as its default for existing plugins. Each item supports `SubtitleColor`, `IconTint`, `IconTooltip` and ordered `Accessories` in addition to its existing fields. List cards that declare a header (`Title` or `TitleIcon`) also render `TitleAccessory` spans at the right edge of the header and accept a snapshot `TitleIcon` override. Items without actions can omit `Id`. |
| Media | The sampled `Position` advances locally. Supply `AppIcon` for the current player's corner artwork, independently of the track `Cover`. Duration is optional for live streams. Playback controls use action IDs. To resume from an empty state, supply `EmptyState`, a media object with an empty title and a `PlayPauseActionId`, and its action descriptor. Wox also displays available progress on narrow cards. |
| Status | `Status.Title` and optional `Status.Description` form the card content, with the declaration icon in the corner. |
| Timer | Set `Timer.EndsAtMs` for a countdown or `StartedAtMs` for a stopwatch. These are Unix millisecond timestamps. `EndsAtMs` takes priority. `PausedAtMs` freezes the display at that instant. `DurationMs` adds a countdown progress bar. `Color` colors the bar or, without a bar, the time. `Subtitle` describes the session. The existing elapsed/observed sample format remains supported. |

Colors use the WoxView format. Supply a hex literal, a semantic token such as `"$success"`, or a light/dark pair such as `{"light":"#166534","dark":"#86efac"}`. The theme selects the active color when drawing the card. An accessory supports `Text`, `Color`, `Icon`, `IconTint` and `Tooltip`. A text-and-icon pair is one hover target. Existing `Tone` values and the singular list `Accessory` remain supported. Fractional readings are clamped to 0–1.

### Sampled lines

Use `Series.Values` for evenly spaced numbers or `Series.Points` for timestamped readings. A null value breaks the line. Use `Min` and `Max` for vertical bounds and `Start` and `End` for a time window. Wox clips segments crossing the window and leaves trailing time empty if readings stop. A `ReferenceLine` extends an automatic range or is hidden outside an explicit bound. A series keeps the latest 120 evenly spaced readings or reduces timed readings across their time range while retaining extrema. A single sampled chart draws its line across the full card width. A chart with fewer than two readings keeps its heading.

```json
{
  "InstanceId": "latency",
  "Charts": [{
    "type": "line-chart",
    "Id": "api",
    "Title": "API latency",
    "Accessories": [{"Text": "48 ms", "Color": "$success"}],
    "Series": {
      "Min": 0, "Max": 100, "ReferenceLine": 75,
      "Points": [{"Time": 1700000000000, "Value": 30}, {"Time": 1700000060000, "Value": null}, {"Time": 1700000120000, "Value": 48}]
    }
  }]
}
```

### Chart headers

For a `charts` snapshot, set `Title` to the label on the left. Optionally set `TitleIcon` to an instance-specific Wox image string. The header uses the declaration icon while the instance image loads or if it is unavailable.

`TitleAccessory` displays a list of text spans at the right edge of the header, in order. Each span has `Text` and an optional `Tone` of `neutral` (default), `positive` or `negative`. Use a sign or label to convey meaning independently of color. Both fields are optional. For example, a rate chart can show one reading, `"TitleAccessory": [{"Text":"240/s"}]`. A price chart can show two:

```json
{
  "InstanceId": "my-meter",
  "Title": "AAPL",
  "TitleIcon": "relative:images/apple.png",
  "TitleAccessory": [{"Text":"$341.43"}, {"Text":"-3.08%", "Tone":"negative"}],
  "Chart": {"type":"line-chart","props":{"values":[345.1,344.7,341.43],"style":{"color":"$error"},"chart":{"lineWidth":1,"fill":true}}}
}
```

## Automatic pagination

Return the items in priority order in one snapshot. Wox paginates the full snapshot. Long pagers show a moving window of dots that fades toward hidden pages. The template and the card's share of the row determine the number visible per page.

For charts that each need a full page at every card width, send `ChartPages` in display order. A nonempty `ChartPages` takes precedence over `Charts` and `Chart`. Each page contains a required `Chart` and can set its own `Title`, `TitleIcon`, and `TitleAccessory`. An optional `ActionId` references a snapshot action and makes it the Enter target on that page. For example, a service monitor can show a latency chart for each region and open that region's dashboard.

| Template | ¼ | ⅓ | 5/12 | ½ | ⅔ | ¾ | Full |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Charts and list tiles | 1 | 1 | 1 | 2 | 2 | 3 | 4 |
| Stats | 1 | 1 | 2 | 2 | 3 | 3 | 4 |
| Gauges | 1 | 1 | 1 | 2 | 3 | 3 | 4 |
| List rows | 3 | 3 | 3 | 6 | 6 | 9 | 9 |

List snapshots default to rows, with three rows per column. Set `"ListLayout": "tiles"` on the snapshot for side-by-side items. For chart collections, each entry in `Charts` is a complete chart. A nonempty `Charts` takes precedence over the single `Chart` field. Status, timer and media each show one view.

Give a list item an `ActionId` to make its entire row or tile highlight on hover, select on a single click, and run that action on a double click or Enter. Items without an action display their content as text. Right-clicking a row or tile selects it and opens the Actions panel with that item's actions first.

List widgets can declare `Title` (localizable text) and `TitleIcon` (a Wox image) to show a header above every page of rows or tiles. Set either field or both. Leaving both empty gives the entries the full card height. When a list widget declares a header, snapshots can also supply `TitleAccessory` spans to display summary readings at the right edge of the header (using the same `TextSpan` format as chart headers) and an optional `TitleIcon` override.

```json
{ "Id": "favorites", "Name": "Clipboard favorites", "Template": "list", "Title": "Favorites", "TitleIcon": "relative:images/star.png" }
```

Existing list snapshots can still use `Title` for a short empty message. New widgets can declare a two-line `EmptyState` on every snapshot.

Click a dot on the right of the card to select a page, or select the card and use ⌘⇧↑/↓ on macOS or Ctrl+Shift+↑/↓ on Windows and Linux. Each homepage card remembers its page when you hide and reopen the launcher or return from a search. Page changes read the cached snapshot locally. Scheduled and manual refreshes continue on their own schedule. When the card changes width, Wox keeps the previously visible first item on screen when possible.

For templates that support pagination (`list`, `stats`, `gauges`, and `charts`), each pinned instance exposes an **Auto-page** dropdown in **Widget settings** (off by default): **Off**, **On each open** (advances one page each time you reopen the launcher), or a timed interval (**Every 5 / 10 / 15 / 30 seconds**). Auto-paging reads the cached snapshot locally without waking plugins, runs only while the homepage is visible, and pauses while the card is hovered, selected, dragged, or covered by the Actions panel.

## Refresh and actions

Wox opens the homepage with the cached snapshot and requests stale instances asynchronously. `RefreshIntervalSeconds` is optional. Set it to at least 10 for periodic updates. Adding a widget with a refresh interval enables background refresh for that instance by default. Users can turn it off in the instance settings. An omitted or zero interval requests data on homepage open and on manual refresh. The host may coalesce due work. `Reason` is one of `open`, `interval`, `background`, `manual` or `resize`. On `resize`, network-backed plugins can reformat from cached data without re-fetching. Missing, erroneous and invalid snapshots preserve the last successful display. Turn off **Enable widgets** to suspend updates and retain the layout.

Declare each action as a stable descriptor, for example `"Actions": [{"Id":"toggle","Title":"Play or pause"}]`. List and media action references must match an ID in that snapshot. Media also supports `PreviousActionId` and `NextActionId`. Hover highlights a card. Clicking its body or selecting it with the keyboard shows its default action in the footer. Enter invokes the first action, or refreshes a card with no actions. For a paginated list showing a single item with an `ActionId`, Enter invokes that item's action. The footer’s Actions button, the configured Actions shortcut, and a right-click on the card open the same searchable panel. Alongside plugin actions, Wox provides refresh, widget and plugin settings, and removal of the selected instance. Move and resize commands appear when the layout permits them. A lone card fills the row. With two or three cards, changing one width redistributes the remaining columns. With four, each uses three columns.

Use a translation key such as `"Title": "i18n:action_play"` to display the action in the current language and make its `en_US` translation searchable. For a dynamically generated title, supply the English label or other search terms in the optional `SearchAliases` field, for example `{"Id":"resume","Title":"继续播放","SearchAliases":["Resume playback","Play"]}`.

The footer uses `Title` by default. Set the optional `ToolbarTitle` when the action panel needs more context, for example `{"Id":"copy/link","Title":"Copy release link","ToolbarTitle":"Copy"}`. Both titles accept translation keys.

Implement `runWidgetAction` (Node.js), `run_widget_action` (Python and Rust) or `RunWidgetAction` (Go). The option contains `InstanceId`, `WidgetId`, `Settings` and `ActionId`. Check that the action still applies to the underlying object. Return `{ "Success": true }` after performing it, or `{ "Success": false }` if it no longer applies. Wox requests a fresh snapshot in either case so the card offers the current actions. An action that starts a long-running task can call `AcquireKeepAlive` and release its lease when the task ends. If the homepage closes during an action, Wox still dispatches it while the instance, settings and action ID remain valid. When background refresh is unavailable, Wox requests the updated snapshot the next time the homepage or its preview opens. The handler can run in a new plugin process, so its action IDs must remain meaningful across restarts. Python wire types are available in `wox_plugin.widget`, TypeScript types in `@wox-launcher/wox-plugin`, and Rust structs in `wox_plugin`. Rust providers can match `option.refresh_reason()` against `WidgetReason` and use `serde_json::to_value(WidgetChart { ... })` to populate the existing JSON chart fields.

### Item and card actions

Register action descriptors in `Actions`. For `Stats`, `Gauges`, `Items` and chart entries, supply a stable, unique item `Id` and an ordered `ActionIds` list. Single-clicking an actionable list item (or an item on a multi-item `Stats`, `Gauges`, or `Charts` page) selects that item, shows its primary action in the footer, and puts its commands first in the Actions panel; double-clicking or pressing Enter runs its first action. A page with exactly one actionable item as its only entry gives that item's commands priority on Enter and in the Actions panel. Read-only entries still occupy their numeric positions.

Use `CardActionIds` to explicitly order the card's own commands separately from item and media commands. An empty array declares no card-specific commands. Clicking any card body (including cards with `CardActionIds` or a custom empty state) selects the card, and double-clicking or pressing Enter runs its primary action. Explicit inline controls such as media transport buttons and pagination dots still activate on a single click.

On a selected card, each actionable item shows the shortcut for its first action, such as `Cmd+1` on macOS or `Ctrl+1` on Windows and Linux. The Actions panel shows and accepts the same shortcut. Positions start at one on each page and stay fixed when you filter the panel. If several items share an action, the panel shows its first shortcut and accepts all of them.

Set `HideShortcutBadges` to `true` in a widget declaration to hide the shortcuts on the card. They still work and remain visible in the Actions panel.

For a position across all visible cards use ⌥⌘ plus the digit on macOS or Ctrl+Shift plus the digit on Windows and Linux. Zero addresses position ten. A selected media card uses Space or ⌘/Ctrl+P for play/pause, and Alt/Option+← or → for previous/next.

## Desktop pinned widgets

In addition to the homepage strip, users can pin independent single-card widgets directly onto the desktop from **Settings → UI → Homepage → Manage widgets → Desktop**, or by selecting **Pin to desktop** in any homepage widget's Actions panel. Desktop widgets are stored locally per device and managed independently from homepage widgets.

Each desktop widget uses one of four fixed logical size presets:

| Preset | Logical size | Virtual `Width` (`3..12`) | List rows (no header / with header) |
| --- | --- | ---: | ---: |
| Small (default) | `240 × 120` | 4 | 3 / 2 |
| Medium | `360 × 180` | 6 | 5 / 4 |
| Large | `360 × 340` | 6 | 9 / 8 |
| Extra Large Tall | `360 × 532` | 6 | 12 / 12 |

Existing plugins work on the desktop without changes: Wox maps the preset's logical width onto `Request.Width`, shares the same snapshot validation and action execution pipeline, and isolates homepage and desktop refresh lifecycles so hiding the launcher never cancels an in-flight desktop update.

Right-click a desktop widget to access plugin actions, **Refresh**, page navigation, **Size**, **Always on top**, **Lock position**, **Widget settings**, **Duplicate widget**, and **Remove from desktop**. Desktop widgets sit on the desktop layer without stealing focus by default, and pause live clock and auto-page timers while occluded. On Linux, Wayland layer-shell compositors (Hyprland, wlroots, KDE Plasma, COSMIC) place desktop widgets on the bottom layer (`TOP` when pinned), and X11 uses `keep_below` / `stick`; on GNOME Wayland (without `layer-shell`), positioning is best-effort because Mutter may ignore client window moves.
