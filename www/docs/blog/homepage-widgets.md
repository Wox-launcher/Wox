---
title: "Introducing Homepage Widgets"
description: "Configure a 12-column homepage above your frequent results with built-in system metrics, world clocks, clipboard favorites, media controls, and plugin cards."
date: 2026-12-17
category: product
cover: /images/blog/homepage-widgets.webp
coverDark: /images/blog/homepage-widgets-dark.webp
coverAlt: "A flat illustration of a launcher panel with three widget cards arranged above search result rows"
---

# Introducing Homepage Widgets

Before you type a query, Wox's homepage can already show your most-used apps and saved results. Often, though, what you check several times an hour is not an app to launch—it is memory pressure, a teammate's time zone, a pinned clipboard snippet, or the track currently playing.

**Homepage Widgets** place a configurable grid of live cards at the top of the Wox homepage, right above your frequent results. You can glance at live readings, trigger card actions from the keyboard, or combine widgets with a widget-only start page.

![Wox launcher homepage showing Now Playing, a stock chart, and Favorite exchange rates widgets above frequent results](/images/blog/homepage_widget.jpeg)

## Enable widgets and open the editor

Widgets appear on the homepage only when **Start page** is set to **Homepage**:

1. Open **Settings → General → Start page** and make sure **Homepage** is selected.
2. In the nested **Enable widgets** row, turn the switch on and click **Manage widgets** (or run **Open Widget Settings** directly from the launcher by searching `widgets`).
3. Drag any widget from **Available widgets** into **Homepage layout**, or click a card in the library to append it.

![Wox Settings Widgets editor showing a multi-row homepage layout with stock charts, media controls, usage gauges, world clock, and per-card widget settings below](/images/blog/homepage-widget-setting.png)

## Built-in widgets ready out of the box

Several system plugins ship with ready-to-use widgets so you can build a useful layout without installing anything extra:

| Plugin | Widget | What it shows |
| --- | --- | --- |
| **Glance** | Memory / System Load | Live memory usage (`stats`) and combined CPU & memory gauges (`gauges`) |
| **Converter** | World Clock / Exchange Rates / Target Date | Custom time zones, currency pairs, and countdown or elapsed day counters |
| **Clipboard** | Favorites | Your starred clipboard items ready to paste or copy |
| **Media Player** | Now Playing | Current track, artwork, progress bar, and playback controls |
| **Shell** | Saved Commands | Quick-launch list of your saved shell commands |
| **Doctor** | Plugin Processes | Running or all plugin processes with CPU and memory readings |

## Arrange, resize, and paginate your layout

Each row in the editor uses a 12-column grid and holds up to 4 cards, with up to 5 rows (20 cards) total:

- **Reorder and start new rows**: Drag a card to swap or move it within a row, or drop it onto **Drop in a new row** to start a separate line before the current row fills. Drag a card outside the layout area (or select it and press `Backspace`) to remove it.
- **Resize in place**: Drag the divider between two cards to adjust column widths. Width-aware widgets automatically adapt their content density without flashing a loading spinner.
- **Per-card settings and auto-paging**: Select a pinned card in the editor to configure instance options (such as time zones, currency pairs, or process filters), background refresh permissions, and **Auto-page** (`Off`, `On each open`, or every `5s` / `10s` / `15s` / `30s`) when a card has multiple pages.

Widget layouts, instance settings, and cached snapshots stay local to the current device so each machine can keep a layout tailored to its screen size.

## Navigate widgets without leaving the keyboard

On the homepage, widgets sit naturally in the vertical navigation loop:

- Pressing `↑` from the first result row moves focus into the widget strip; pressing `↑` or `↓` moves between widget rows, and `←` / `→` moves across cards.
- Pressing `Enter` triggers the card's primary action (or refreshes it), and opening the **Action Panel** (`Cmd+K` on macOS, `Ctrl+K` on Windows/Linux) exposes all actions for the focused card or item.
- For cards with multiple pages, use the page dots, horizontal swipe, or scroll wheel on a compact homepage to turn pages.

If you prefer a pure dashboard when opening Wox, turn off **Show frequent results** under **Settings → General → Start page** to hide the result list below the widgets.

![Widget-only Wox homepage with frequent results hidden, displaying three rows of stock charts, media controls, usage gauges, world clock, awake status, and unread articles](/images/blog/homepage-widgets-full.png)

## Extend with plugin widgets

Third-party plugins across **Wox WASM**, **Node.js**, and **Python** can also declare custom widgets using seven built-in templates (`stats`, `gauges`, `charts`, `list`, `status`, `timer`, and `media`). Wox handles layout, theme colors, focus, and pagination while plugins supply snapshots and card actions.

You can browse plugins that ship with homepage widgets by filtering for **Widgets** in the [Wox Plugin Store](/store/plugins.html?widgets=1), including Obsidian, Spotify, Git Projects, Moodist, Memos, and RSS Reader.

![Wox Plugin Store filtered by Widgets, showing plugins with the Widgets badge such as Obsidian, Spotify, Git Projects, Moodist, Memos, and RSS Reader](/images/blog/homepage-widgets-store.png)
