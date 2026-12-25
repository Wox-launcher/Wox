# Settings layout and spacing

Keep Settings chrome on its fixed dark palette. Inspect the shared page, field, and table builders before recommending changes from a screenshot. For recurring issues, fix the shared metric or component and check its consumers. Keep page-specific exceptions local.

Use [settings_metrics.go](../../../../wox.core/ui/launcher/component/settings_metrics.go) as the source of truth. The values below are normal-density logical units. Reference the named metrics in code. Scale content spacing once with `ControlTheme.Scaled` at the active [control density](controls-and-dialogs.md). Keep frame insets independent of density.

| Relationship | Default | Shared metric |
| --- | ---: | --- |
| Title to description | 4 | `SettingsDescriptionGap` |
| Related content, including table heading to grid | 8 | `SettingsContentGap` |
| Independent settings or table blocks | 20 | `SettingsBlockGap` |
| Page header to content or separate dashboard sections | 24 | `SettingsSectionGap` |
| Nested option indent | 16 | `SettingsNestedIndent` |
| Label to trailing control column | 32 | `SettingsLabelControlGap` |
| Ordinary page content inset on each side | 40 | `SettingsPageHorizontalInset` |

Give each gap one owner. Check the previous child's bottom padding, the parent gap, and the next child's top padding together.

- **Ordinary pages** use `view.SettingsPage` and `SettingsPageContentWidth`. The frame owns the top and bottom insets, scroll viewport, and scrollbar gutter. Keep the content edges aligned across tabs. Avoid local viewport arithmetic and trailing spacer rows.
- **Headings and fields** use `WoxPageHeader`, `WoxSectionHeader`, and `SettingRow` or `WoxSettingField`. Stack them directly. The page header supplies `SettingsSectionGap` before the first group. A standard 56-unit row already includes its trailing `SettingsBlockGap`. Let translated descriptions grow the row while preserving that gap. Use `SettingsFieldPadding` and `SettingsFieldColumnsWidth` for custom rows. Indent nested labels while keeping trailing controls aligned.
- **Dependent settings** default to hidden while their parent switch is off. Reveal them directly below the parent when enabled, without an extra disclosure control. Preserve their values and help text across toggles. Use the same visible rows for layout, keyboard navigation and search. Apply `SettingsNestedIndent` to the left and keep trailing controls aligned with the parent.
- See [Tables](tables.md) for inline table spacing, [Hotkeys](hotkeys.md) for shortcut controls, and [Controls and dialogs](controls-and-dialogs.md) for ordinary control sizes.
- **Dashboards** use `SeparateSections` for panels without trailing spacing. If a panel ends in a padded setting, let that field supply the space before the next divider.
- Use the [shared catalog layout](catalogs.md) for split plugin and theme pages.

## Settings layout checks

Compare a standard form, a table page, and both catalogs when their shared layout changes. Check long translations, wrapped descriptions, empty and populated tables, nested controls, and keyboard scrolling. Verify that a change in density or display scale preserves the intended gap and keeps controls reachable.

From `wox.core`, run `go test -tags wox_automation ./ui/launcher/component ./ui/launcher/view ./ui/launcher`. Keep `TestSettingsRoutesSharePageFrame`, `TestSettingsTableSpacing`, and `TestCatalogSearchSpacing` in sync with intentional changes. Cover all four density levels and exercise 1×, 1.5×, and 2× display scaling for measured spacing.
