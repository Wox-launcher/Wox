# Theme Manager

Theme applies, installs, removes, and restores Wox themes.

![The Theme plugin](/images/guide/plugin_theme.jpg)

## Quick Start

```text
theme
```

`theme` lists the current theme, system themes, and store themes. Press `Enter` to apply a theme.

Press `⌘F` on macOS or `Ctrl+F` on Windows and Linux to combine filters for theme type, source, and installation status. A dynamic theme that uses images appears under both **Dynamic** and **Image**. Offline, only installed themes appear and the installation status filter is hidden.

In Settings → Installed Themes, Wox Auto follows the system light/dark appearance. You can also create named Auto themes at the bottom of that list, pick a light theme and a dark theme, and apply the new Auto theme like any other. Edit a user Auto theme from its detail pane; the built-in Wox Auto pair stays read-only.

AI assistance is available in Settings → Theme editor and needs a configured provider. See [Theme generation](../../ai/theme.md) and the [theme store](/store/themes).

## Result tags

In the theme editor for a v2 theme, open the results group and look under Tags. You can set separate backgrounds for normal and selected rows. Set both backgrounds to transparent to show only the text. Corner radius and horizontal and vertical padding apply to both states, so the tags stay in place when you move the selection.

Built-in themes use compact tags. Existing custom themes keep their original appearance until you change these settings. Success, warning and danger tags keep their status colors.
