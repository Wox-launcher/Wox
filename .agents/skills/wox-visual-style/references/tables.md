# Settings tables

Use `FormTableField` and the shared table styling. Let the table own its spacing and avoid extra page padding. Keep useful column headings and descriptions, including the AI Built-in Tools table. Preserve the sizing contract of fixed-height dialog grids.

## Shared geometry

- Use [table_style.go](../../../../wox.core/ui/launcher/view/table_style.go) for column-based tables. `newTableSurfaceStyle` resolves header and row heights, backgrounds, header text, borders, and dividers. At normal density the header is 32 logical units and rows are 36. Reuse the shared frame and cell helpers so adjoining borders draw once.
- Follow [Settings spacing](settings.md). Keep `SettingsDescriptionGap` from title to help, `SettingsContentGap` before the grid, and one `SettingsBlockGap` after a natural-height inline table. Let long help wrap. Center a title without help against its actions.
- Keep operation labels aligned with their action columns. Use [shared keycaps](hotkeys.md) in shortcut cells.

Check the empty state, a populated grid, long translated help, disabled rows, keyboard focus, and scroll ownership. Measure the gap from the last grid row to the next block. Run `TestSettingsTableSpacing` and compare AI and Hotkey when the shared table changes.
