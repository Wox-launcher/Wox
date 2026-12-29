## Preview before installing

On builds that support `POST /api/v1/themes/preview`, render a draft before installation. Use the same local API credentials as the installer. The preview script writes a local PNG, prints structured diagnostics and never calls install.

```sh
python3 scripts/preview_wox_theme.py ./theme.json /tmp/search.png --state searching --width 800 --scale 1.25 --time-ms 500 --seed 42
python3 scripts/preview_wox_theme.py ./theme.json /tmp/idle.png --state idle --reduced-motion
python3 scripts/preview_wox_theme.py ./theme.json /tmp/panel.png --state actions --time-ms 1200
python3 scripts/preview_wox_theme.py ./theme.json /tmp/preview.png --state preview --appearance dark
```

Inspect the actual images. Compare the same seed and time before and after edits. Check a narrow and wide window, a held pose and a moving pose, the four outside edges, the active row and panel text. The width is 320..1600 logical units before exterior insets. Scale is 1..3. Time is 0..600000 ms after opening and entering the state. Appearance only selects WoxView light/dark colors. Use different seeds to exercise choices. Keep the still pose readable.

Treat `lowContrast` as a color estimate. Check `clipped`, `outsideCanvas` and `hiddenLayer` against intentional crops and available space. Inspect `hostAnimation`, `largeAnimatedLayer` and `imageBudget` for avoidable work. These are hints, not performance measurements. The simulated launcher has synthetic text, no desktop material or live plugin data. Older builds may return 404. Report limitations, then follow the requested installation workflow. Never substitute an install with `--no-apply` for preview.

## Compare states and replay interaction

Run from the skill directory. Use a fresh output directory for each matrix.
Start with the supplied [sample theme](../examples/continuity.json) and
[event sequence](../examples/interaction.json), then substitute the actual design.

```sh
python3 scripts/preview_wox_theme.py examples/continuity.json /tmp/theme-check --matrix --seed 42 --time-ms 1500
python3 scripts/preview_wox_theme.py examples/continuity.json /tmp/row.png --state widgets --events examples/interaction.json --seed 42 --time-ms 1900
python3 scripts/preview_wox_theme.py examples/continuity.json /tmp/replay.mp4 --state widgets --events examples/interaction.json --seed 42 --duration 5 --fps 24
```

The matrix tests four empty-query layouts plus search, actions, preview, reduced-motion search and a long query at 360, requested (default 800) and 1200 logical units. Use the same seed and sample time for all layouts. Inspect a moving pose and an occluded pose.

| State | Empty-query content | Check |
| --- | --- | --- |
| `idle` | Query only | Preserve proportions in a short window without a toolbar. |
| `widgets` | Dense card grid | Respect card fills and gaps. |
| `home-results` | Selected results | Check for duplicate subjects and decorations showing through result text. |
| `home-mixed` | One card row above selected results | Verify both occlusion boundaries. Move selection before typing and after clearing. |

Use `--state home-mixed --events examples/interaction.json` to check returning to the same layout. A build with homepage preview support is required for the last two states. Inspect the PNGs and local index.json. It contains local paths. For other combinations use individual renders. For example, check `--state widgets --reduced-motion` separately.

The MP4 helper needs ffmpeg with libx264. It requests individual frames sequentially with a fixed seed. Use 1..60 fps and at most 1800 frames. The video starts at `--time-ms`. Jump directly to a late gesture to avoid rendering minutes of idle time. Compare live responsiveness separately. Use PNGs for exact color and transparency.

Each sample replays the same ordered history through the sample time. Supply up to 32 events with absolute `at` milliseconds from opening. Optional Show goes first at 0. Query and Compose replace the whole input with committed or composing text. Select takes a zero-based index (0..5). OpenActions, CloseActions, OpenPreview and ClosePreview require results. Clear returns to the initial homepage layout, or idle for a preview started in a search state. A replay-aware build is required for events and the complete matrix. If unavailable, use supported single states and check transitions in Wox. Never treat separate stills of independent states as proof of continuity.

| Compare | Look for |
| --- | --- |
| First frame, idle, dense widgets, narrow width | No cropped edges or unintended show-through. Still art survives reduced motion. |
| 899 / 900 / 1150 ms in the example | The idle glint is visible before composition. It disappears immediately on composition. Committed text stays clear. Check the exact boundary, which a movie may skip. |
| 1750 / 1900 / 2050 ms | The glint follows selection. Delete one Select in a copy and compare at the same time. The x coordinate should agree. |
| 2600 / 3400 ms | Panel decoration avoids labels and shortcuts. Preview keeps its intended color treatment. |
| 4099 / 4100 / 4200 / 4700 ms | Clear, type again and clear. No unintended fade, reset, duplicate subject or leftover splash. |
| Same seed then several different seeds | Preserve the accepted route and vary only the intended choices. Inspect contact, loop and pause boundaries. |

## Install and test in Wox

For requested installs use `scripts/install_wox_theme.py` with Wox running. It calls `POST /api/v1/themes/install` and applies by default.

```sh
python3 scripts/install_wox_theme.py /absolute/path/to/theme.json --json
python3 scripts/install_wox_theme.py /absolute/path/to/theme-dir
python3 scripts/install_wox_theme.py /absolute/path/to/theme-dir --pack ./dist/my-theme.wox-theme
python3 scripts/install_wox_theme.py /absolute/path/to/my-theme.wox-theme --no-apply
```

- Requires **Settings → General → Developer → Local HTTP API** to be enabled with Wox running. The script discovers the port and bearer token automatically from `~/.wox/wox.control.port` and `~/.wox/wox.control.token` (or `--port` / `--token` / `WOX_API_PORT` / `WOX_API_TOKEN`).
- Accepted inputs are a single `.json` file (loading any referenced sibling assets), a `.wox-theme` archive, or a directory containing `theme.json`.
- If validation fails (HTTP 422), read the returned `error.message`, fix the theme document or assets, and rerun.
- Use `--no-apply` to install without immediately switching the active theme.

For an update compare the `--json` reply fields `themeId`, `version` and `schemaVersion` with the source. Check `applied` against the intended activation. Inspect the installed manifest in the actual configured user data directory when accessible. Check that a visible detail changed in the running build before claiming a live reload. If the old version is still visible, check the port, effective directory, active ID, generator output and Wox version before changing the artwork again. Never include credentials in the report.

## Deliver and check

For local debugging, use the user's requested path or the normal user theme directory `~/.wox/wox-user/themes/`. Deliver `<ThemeId>.json` for any self-contained theme, including WoxView scenes without image files. If any layer uses image files, including WoxView `image` or `sprite` nodes, deliver a `.wox-theme` package containing root `theme.json` and its assets. Installed packages live under `<ThemeId>/`. Do not overwrite an unrelated theme or publish to the store as part of local authoring.

Validate JSON and use Wox's actual parser/resolver to check fields, colors, platform nodes, and version compatibility. Existing checks include `wox.core/common/theme_schema_freeze_test.go`, `theme_v3_test.go` and `wox.core/ui/theme_release_compatibility_test.go`; for changes to parsing run `go test -tags 'sqlite_fts5,wox_automation' ./common` from `wox.core`. That suite validates the implementation, not an arbitrary new file: load the authored file through Wox or a focused parser check as well.

When a running preview is available, compare the empty query above widgets with
a long query at narrow, default and wide widths. Check that the input still draws
the eye. Open the Action Panel with short and scrolling lists, move selection and
filter to no matches. Check for overlap during motion and with reduced motion.
Inspect selected/hovered results, keycaps, toolbar, preview/tags and Glance. Compare transparency on light and dark desktops. Report native material behavior only on platforms you observed.

Resource-backed themes are local-only for now: Cloud Sync skips their install, update, deletion, and snapshot payloads. Ordinary JSON themes continue to sync. Share image themes using the `.wox-theme` file.
