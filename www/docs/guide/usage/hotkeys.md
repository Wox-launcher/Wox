# Hotkeys

Wox has one main launcher hotkey, plus optional hotkeys that run a prepared query. Open **Settings -> Hotkey** to change them.

## Main Hotkey

The default toggle is:

| Platform | Default |
| --- | --- |
| Windows | `Alt + Space` |
| macOS | `Command + Space` |
| Linux | `Ctrl + Space` (`Alt + Space` on Omarchy) |

Select text or files and press the **Selection Hotkey** to send that selection to Wox. The main hotkey toggles Wox without reading the selection. On Wayland, selection queries work on KDE Plasma and on Hyprland under Omarchy.

On macOS, grant Accessibility if hotkey recording asks for it. On Linux Wayland, ordinary combinations such as `Ctrl + Space` use a desktop-specific shortcut backend; double-modifier and CapsLock combos need extra input permissions. See the [Wayland FAQ](../faq.md#wayland-double-modifier-hotkeys).

## Fullscreen Applications

Enable **Settings -> Hotkey -> Ignore hotkeys in fullscreen** to suppress the main, selection and query hotkeys while the foreground window is fullscreen. It is off by default; ordinary maximized windows are unaffected. Plugin hotkeys are independent of this launcher setting.

Fullscreen detection works on Windows, Linux X11 with `xprop`, and Hyprland with `hyprctl`. Wox hides this setting on macOS and disables it on other Wayland desktops or when the required Linux command is missing. If detection fails, hotkeys remain active.

This suppresses Wox actions without unregistering the shortcuts, so it does not guarantee that the foreground application receives those keys.

## Query Hotkeys

A Query Hotkey binds a shortcut to a query. Instead of opening Wox and typing `x ` or `window group Work`, the shortcut does that in one step.

Open **Settings -> Hotkey -> Query Hotkeys**, add a row, and start from a preset:

| Preset | Use it for |
| --- | --- |
| Normal Query | Show the launcher and run the query |
| Preview Query | Hide the query box and toolbar; useful for WebView panels and file previews |
| Silent Run | Run the default action without showing the launcher when the query returns a single result |
| Custom | Keep the preset defaults, then override position, width, result count, or chrome |

You can still override window position, width, result count, or whether the query box and toolbar stay visible.

When editing a Query Hotkey, click **Test this query** to try it out.

### Examples

| Query | What the hotkey does |
| --- | --- |
| `app launchpad` | Open the app grid |
| `x ` | Open a compact X panel |
| `window group Work` | Restore a saved workspace |
| `ai translate {wox:selected_text}` | Translate the current selection |

For the X example, configure a fixed URL in WebSearch, enable **Open in WebView by default**, and include a trailing space after its keyword.

Silent translation is the same pattern: create an AI Command, then bind a Query Hotkey with the **Silent Run** preset. See [AI Commands](../ai/commands.md).

## Tray Queries

Tray Queries are the mouse-friendly version of Query Hotkeys. In **Settings -> General -> Tray Queries**, add an icon and a query. Clicking the tray or menu-bar item opens Wox near the tray and runs that query.

On Linux, Tray Queries require an Omarchy Hyprland session with `DESKTOP_SESSION` set to `omarchy`.

Try a dashboard, a WebView site, clipboard history (`cb`), or `note` with the [Notes plugin](/features/notes) enabled.

## Other Hotkeys

| Feature | Where |
| --- | --- |
| Open the Action Panel | Default `Ctrl+K` (`Cmd+K` on macOS); change it in **Settings -> Hotkey** |
| Toggle preview | `Ctrl+P` (`Cmd+P` on macOS). Customizable in Hotkey settings since v2.5.2-beta.1. |
| Recall previous query (development builds) | `Ctrl+Shift+H` (`Cmd+Shift+H` on macOS). Press repeatedly to step through recent queries. |
| Clear query (development builds) | Unassigned by default. Set a shortcut in **Settings → Hotkey**. |
| Open a Web Search in WebView | Result action `Ctrl+Enter` (`Cmd+Enter` on macOS); the query box stays visible; Escape returns focus to the query |
| Close the current WebView page | Windows/macOS Action Panel `Ctrl+W` (`Cmd+W` on macOS); destroys the page so its memory can be released |
| Hide a background WebView page | Windows/macOS Action Panel `Ctrl+H` (`Cmd+H` on macOS); only on query-hotkey full preview windows with Run in background |
| Plugin global hotkeys | Configure them in the plugin settings |
| Capture a screenshot | In **Settings → Hotkey → Query Hotkeys**, bind `screenshot new` with **Silent Run** for one-key capture. Type `screenshot` to browse saved captures. |
| Hotkey overview | Query `hotkeys` to list registered shortcuts |
