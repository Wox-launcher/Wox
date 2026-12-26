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

For example, a Node.js feed plugin can implement the following method. Here `syncFeeds` updates the subscription cache and returns the same map as `fetchFeeds`. Each returns a map keyed by feed ID.

```js
async refresh(ctx, option) {
  const ids = [...new Set(option.Widgets.map(w => w.Settings.feed))]
  const data = option.Scheduled
    ? await syncFeeds(ctx, ids)
    : await fetchFeeds(ctx, ids)
  const Snapshots = []
  for (const card of [...option.Widgets, ...option.Candidates]) {
    const feed = data.get(card.Settings.feed)
    if (feed) Snapshots.push({ InstanceId: card.InstanceId, Status: { Title: feed.title } })
  }
  return { Snapshots }
}
```

Test two cards with the same settings across surfaces and a third candidate with a different feed. Check that the first two share the fetch and the third adds no requests. Repeat with Scheduled denied and manual refresh during a pending request.

## Implement the legacy provider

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
