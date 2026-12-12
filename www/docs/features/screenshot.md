---
title: "Screenshot capture and history in Wox"
description: "Capture, annotate, pin, and search screenshots from the Wox launcher, with optional OCR."
---

# Screenshot capture and history in Wox

<ReleaseStamp />

The Screenshot plugin captures the screen, lets you annotate the image, and keeps a searchable history in the launcher.

![Screenshot capture in Wox](/images/guide/plugin_screenshot.png)

## What it is

Query `screenshot` or `截图` to browse history. Use `screenshot new` to start a capture.

From the editor you can crop, add numbered markers, inspect colors, type a pixel size, export PNG or JPEG, and pin a capture as a desktop overlay. History is kept for 15 days by default.

OCR is optional. Enable it in **Settings -> Plugins -> Screenshot** to search captures by text in the image. You can use the system OCR engine or a downloadable offline PaddleOCR model.

Choose a **Screenshot folder** in the same settings page to save captures to a local folder, including a synced OneDrive folder. New captures use the new folder immediately, while existing screenshots, OCR data, and editable scenes move in the background. History remains searchable during the move. Wait for the transfer to finish before changing the folder again. Interrupted transfers resume when Wox restarts, and temporary failures are retried automatically. This folder setting is local to each device; the screenshot retention period still applies.

In a custom folder, history, retention, and later folder moves only include Wox screenshot filenames. Other images in that folder are left alone.

## Common actions

| Action | Use |
| --- | --- |
| Copy | Put the image on the clipboard |
| Pin | Keep a floating overlay on the desktop |
| Save to Notes | Create a new note with the capture. Starting with v2.5.2-beta.1, install and enable the [Notes plugin](./notes.md) first. |
| Open | Open the file in the default image app |

## How to use it

1. Run `screenshot new`, or bind a hotkey to that query.
2. Select the region and annotate if needed.
3. Later, type `screenshot` and filter by date or OCR text.

On Windows and macOS, hover over a window to highlight it and click to select it. Starting in v2.4.9, Wox also supports window selection on Hyprland. Other Wayland desktops fall back to display or manual region selection. Drag to select a custom region. Overlapping windows follow their visible stacking order. On macOS, a window spanning displays is selected within the display under the pointer.

When native window capture is available, an unchanged window selection uses the window's own pixels at export, preserving transparent rounded corners without the desktop behind them. The editor keeps showing the original desktop pixels. Moving, resizing, or replacing the selection cancels this transparency effect, even if you later return to the original bounds. Transparent captures are saved as PNG by default and keep their alpha when copied or pinned. Choosing JPEG explicitly produces an opaque image.

Window screenshots also have a **Show background** toolbar toggle (D). The editor preloads the wallpaper in the background and prepares the composition once window pixels are ready; subsequent toggles reuse it. It centers the original-size window on the current system wallpaper inside a rounded canvas. Horizontal and vertical margins use the same percentage of the window width and height, keeping the original aspect ratio. The selection outline, handles, and size label follow the full background canvas and preview the composition before copying, saving, or pinning. Turning it off restores the transparent-window export. Changing the selection cancels both effects. Exiting the editor cancels pending background work and releases its images; the history job releases its own image data after saving. Editable history retains the wallpaper and toggle state.
