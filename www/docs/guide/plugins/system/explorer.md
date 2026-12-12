# Quick Jump Plugin

Quick Jump was previously called Explorer. It is contextual: it helps you move between folders when File Explorer, Finder, or an open/save dialog is active. The trigger keyword is `jump`.

Windows and macOS are supported. Linux does not have this plugin.

![The Quick Jump plugin](/images/guide/plugin_quickjump.png)

## In File Explorer or Finder

Open Wox while the file manager is focused and type part of a child folder or file name:

```text
Documents
Downloads
project
```

Matches in the current directory rank above the rest of the index. Select a folder to navigate there. Use the Action Panel to reveal it or open it in a separate window. Starting with v2.5.2-beta.1, install and enable the [Notes plugin](/features/notes) to use **Save to Notes**.

## In Open/Save Dialogs

Open Wox while a dialog is active to jump to:

- Folders already open in the file manager
- Recently used folders for the active app
- Saved Quick Jump paths
- Common locations such as Desktop, Documents, and Downloads

Wox can also navigate its own Windows folder pickers, including 32-bit hosts such as Office and Foxmail.

## Saved Paths and Ignored Apps

Open **Settings -> Plugins -> Quick Jump** to:

- Save per-OS folder paths for `jump add`
- Ignore applications that should not trigger Quick Jump

```text
jump add
```

## Quick Switch

When a file manager and an open/save dialog are both available, Quick Jump can switch between them so you land in the folder you were already browsing.

Supported file managers are File Explorer and Finder. On Windows, Directory Opus also works as a source: the dialog follows the folder in the focused pane of the lister you switched from.

## Notes

- Results stay quiet when no supported context is active.
- If an app's dialogs misbehave, add that app to the ignore list instead of disabling the plugin.
