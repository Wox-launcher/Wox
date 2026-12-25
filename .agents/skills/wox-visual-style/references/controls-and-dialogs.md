# Ordinary controls, forms, and dialogs

Use normal-density logical units for authored sizes. Scale text, line boxes, and containing controls together exactly once with `UiDensity` (compact 0.9, normal 1, comfortable 1.1, large 1.2). Default to normal when unspecified.

| Ordinary tier | Height | Scope |
| --- | --- | --- |
| Compact | 28 | Dense table actions and genuinely constrained utility controls |
| Standard | 32 | Ordinary buttons, single-line fields, dropdowns, and icon buttons |
| Search | 40 | Page-level Settings and catalog search |

Default to Standard. Keep adjacent actions the same height and use style to distinguish importance. Center checkbox and switch visuals within their interaction frames. Expand rows for wrapped help or validation. Keep justified page exceptions local.

Use secondary buttons for ordinary Settings actions. Keep the focus ring, action target, and label aligned when adjacent controls use different variants. Preserve help, validation messages, IME state, and keyboard navigation when fields wrap.

## Settings value controls

- Use `WoxColorField` for one clickable swatch and color value. Use `WoxColorSwatch` in editable pickers too. Show transparency over a checkerboard.
- Use `WoxNumberField` or `WoxSettingNumberField` for numeric input. Keep the editable value centered between decrement and increment inside one outline. The owner defines valid steps, bounds, inherited values and persistence. Keep plain text, secrets and discrete choices in their original controls.
- Keep reset and locator actions in stable columns. Use a quiet metadata tag for inheritance, and keep controls in place when a value changes from inherited to explicit.

## Dialogs

Use `WoxDialog` for shared chrome, semantics, and focus trapping. Restore focus on dismissal. Settings dialogs can use `settingsScrollableDialog` and `settingsDialogActions` to keep the footer visible while the body scrolls. Count the footer's built-in spacing once. Check translated actions at narrow widths, validation failures, Escape, and focus return.
