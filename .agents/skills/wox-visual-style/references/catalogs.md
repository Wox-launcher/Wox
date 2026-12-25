# Plugin and theme catalogs

Use `SettingsCatalogContentSize`, `SettingsCatalogListWidth`, and `settingsCatalogSplit`. Share the frame, divider, and detail geometry. Derive the list viewport from the actual search height, scaled gap, and any pinned rows.

- Take the outer inset, detail inset, header height, and divider gutter from [settings_metrics.go](../../../../wox.core/ui/launcher/component/settings_metrics.go). Keep controller measurements and view layout in sync. The catalog frame already supplies its outer padding.
- Use `SettingsSearchHeight` and the scaled `SettingsBlockGap` for the search area. Derive popover placement from the same geometry. Keep the selected item visible as the list scrolls.
- Reuse [Settings](settings.md) field spacing and [Tables](tables.md) in the detail pane. Keep the scrollbar clear of trailing actions. Preserve the theme being previewed.

## Catalog rows

- Use the shared search field with a leading magnifier, secondary placeholder, and primary query text. Keep filters, clear, and locate actions at the trailing edge.
- Scale `SettingsCatalogTitleFontSize` (14) and `SettingsSecondaryFontSize` (12) together. Keep metadata secondary even when a row is selected. Group status icons so the title and author have room.
- For store plugins, reserve space for the current sort metric before truncating the author. Keep versions in plugin details and the installed list.
- Use `pluginCatalogIcon` for plugin rows and detail headers. Preserve the original artwork and keep the backdrop stable across hover and selection. Check dark transparent glyphs alongside opaque and multicolor logos on both appearances.

## Plugin details

Keep the name and version above the author and statistics beside one icon. Give the description the full content width. Wrap runtime and sandbox information below it, keeping the website link accessible. Derive the short sandbox warning from the same disclosure as the full privacy section and retain both.

Use `PluginWidgetList` for store and installed plugin widgets. Keep the shared table frame and separators. Stack the name and wrapping description beside the manager’s read-only `widgetCatalogThumbnail`, moving it below the text in a narrow pane. Use the declared template and available static examples. Omit the thumbnail for unknown templates. Never start a provider to draw previews. Keep tool tables unchanged.

## Verification

Compare store and installed views with matching window sizes. Check empty, populated, and filtered lists, long descriptions, and pinned creation rows. Run `TestCatalogSearchSpacing` when search or viewport geometry changes.
