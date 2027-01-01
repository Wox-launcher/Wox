# Browser Bookmark Plugin

Browser Bookmark is a global plugin. Type a bookmark title or part of a URL and Wox can open the matched page. `b` is available when you want only bookmark results.

![The Browser Bookmark plugin](/images/guide/plugin_bookmark.png)

## Quick Start

```text
github
docs
wox launcher
github.com/Wox-launcher
b github
```

The plugin uses stricter matching than broad text search so bookmark results do not flood every query.

## Supported Browsers

| Browser | Notes |
| --- | --- |
| Chrome | Reads common profiles such as `Default`, `Profile 1`, `Profile 2`, and `Profile 3`. |
| Edge | Reads common profiles on Windows, macOS, and Linux. |
| Firefox and Firefox Nightly | Select either browser or both. Wox reads each profile's `places.sqlite` database. |
| Safari | On macOS, indexes Favorites and bookmarks in folders. |

On Linux, Firefox supports both `~/.mozilla/firefox` and `$XDG_CONFIG_HOME/mozilla/firefox` (`~/.config/mozilla/firefox` by default), plus Snap and Flatpak data directories. Chrome supports `$XDG_CONFIG_HOME/google-chrome` and Flatpak's `~/.var/app/com.google.Chrome/config/google-chrome`. Browsers with data in these locations can be indexed even when their executable is absent from the host PATH.

## Settings

Open **Settings -> Plugins -> Browser Bookmark** to choose which browsers Wox should index. Keep only the browsers you actually use enabled if you have many duplicate bookmarks.

Bookmarks reload when Wox starts or when the browser selection changes in plugin settings. Restart Wox to pick up bookmark file changes. Firefox bookmarks are read from a temporary copy of the profile database and its transaction files, so Firefox can stay open.

## Icons and Ordering

Wox prefetches bookmark favicons in the background and keeps them cached. Frequently opened bookmarks move up over time through MRU.

## Troubleshooting

### A bookmark is missing

- Confirm the browser is enabled in plugin settings.
- Confirm the bookmark is in a supported profile.
- If Safari bookmarks are missing, grant Wox **Full Disk Access** in **System Settings → Privacy & Security**, then restart Wox.
- Restart Wox if the browser just synced or rewrote its bookmark database.

### Duplicate bookmarks appear

The plugin removes exact duplicates with the same title and URL. Similar bookmarks from different profiles or different URLs are kept.

## Related Plugins

- [WebSearch](websearch.md) for searching the web
- [Application](application.md) for launching a browser
