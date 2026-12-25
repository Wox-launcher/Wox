# Hotkeys and keycaps

Use `WoxSettingsHotkey` for read-only Settings cells and suggestions. Use `WoxHotkeyRecorder` for editable fields. Platform symbols affect display only.

- Route labels through [wox_hotkey_labels.go](../../../../wox.core/ui/launcher/component/wox_hotkey_labels.go). On macOS use familiar symbols such as ⌘, ⌥, ⌃, ⇧, and ↵. Keep side-specific modifiers and numpad keys distinguishable. Preserve binding order, alias text, and stored values.
- Match the same shortcut across editable fields, read-only cells, suggestions, and the Launcher. Keep each surface's own density and dimensions. Use `HotkeyDisplayText` when a chord cannot fit as separate keycaps.
- Use one brief localized recording prompt in regular secondary text. Avoid yellow and long lists of supported combinations. Reserve error styling for actual conflicts or invalid input. Keep the recorder and surrounding controls stable when feedback appears.

Check idle, recording, cancellation, and conflict states. Compare a long chord and a single key on macOS and a platform using text labels.
