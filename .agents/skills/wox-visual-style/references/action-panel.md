# Action Panel

Use the panel's own density and geometry throughout search, group headings, action rows, and shortcut tails. Check [actions_view.go](../../../../wox.core/ui/launcher/view/actions_view.go) and the corresponding Launcher demo when shared appearance changes.

- Use `ActionText` and `ActionSelectedText` for row foregrounds, with `ActionSelected` behind the selected row. Keep tinted glyphs legible in both states. Preserve fixed brand colors.
- Use the `action.execute` lightning icon for Execute actions. Keep [keycaps](hotkeys.md) aligned with their row labels.
- Preserve the selected row through hover. Verify keyboard navigation and scrolling with group headings, long translated actions, and search filtering in light and dark themes.
