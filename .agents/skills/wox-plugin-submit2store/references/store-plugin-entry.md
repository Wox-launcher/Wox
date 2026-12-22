# Store Plugin Entry

Use this reference when constructing a new object inside `store-plugin.json`.

## Field Mapping

Use this shape as the starting point and adapt it to the current plugin:

```json
{
  "Id": "<plugin-id>",
  "Name": "<plain name or i18n key>",
  "Author": "<author>",
  "Version": "<version>",
  "MinWoxVersion": "<min-wox-version>",
  "Runtime": "<runtime>",
  "Description": "<plain description or i18n key>",
  "IconUrl": "<public icon url>",
  "Website": "<gist html url or github repository url>",
  "DownloadUrl": "<gist raw .js/.py url or github latest-release .wox asset url>",
  "ScreenshotUrls": ["<public screenshot url>"],
  "SupportedOS": ["Windows", "Darwin", "Linux"],
  "DateCreated": "YYYY-MM-DD HH:MM:SS",
  "DateUpdated": "YYYY-MM-DD HH:MM:SS"
}
```

Add `Widgets` when the plugin declares homepage widgets (omit when the plugin has no widgets):

```json
"Widgets": [
  {
    "Id": "<widget-id>",
    "Name": "<widget name or i18n:key>",
    "Description": "<optional widget description or i18n:key>",
    "SupportedOS": ["Windows", "Darwin", "Linux"]
  }
]
```

Keep each widget entry lightweight: include only `Id`, `Name`, optional `Description`, and optional `SupportedOS` (only needed when narrower than the plugin's `SupportedOS`, normalized to `Windows`, `Darwin`, `Linux`). Do not copy runtime-only declaration fields such as `Template`, `RefreshIntervalSeconds`, `SettingDefinitions`, or `PreviewMetrics`.

For an entry with `"Name": "i18n:plugin_name"` and `"Description": "i18n:plugin_description"`, include the referenced translations.

```json
"I18n": {
  "en_US": {
    "plugin_name": "<english name>",
    "plugin_description": "<english description>"
  },
  "zh_CN": {
    "plugin_name": "<simplified chinese name>",
    "plugin_description": "<simplified chinese description>"
  }
}
```

## Sourcing Rules

Read fields from the local `plugin.json` for packaged plugins, or from the single-file `.js`/`.py` header.

- `Id`, `Name`, `Author`, `Version`, `MinWoxVersion`, `Runtime`, `Description`: local metadata. Store `Runtime` is lowercase (`wasm`, `nodejs`, `python`).
- `TriggerKeywords` (optional): when syncing metadata, preserve the full `TriggerKeywords` list from the artifact (including `"*"` and original order) so it matches CI metadata verification. Ignore `"*"` when checking for conflicts. Warn about other shared keywords and continue submission.
- `SupportedOS`: normalize to `Windows`, `Darwin`, `Linux` even if local metadata uses `Macos` or lowercase values.
- `Widgets`: when local metadata declares `Widgets`, copy each widget's `Id`, `Name`, optional `Description`, and optional normalized `SupportedOS`. If `Name` or `Description` uses `i18n:<key>`, include the corresponding translations (from `plugin.json` `I18n` or `lang/<locale>.json`) in `I18n`. `ci/plugin.go` also keeps `Widgets` synchronized automatically on scheduled runs, but declaring it at submission time ensures widget filtering works immediately.
- `DateCreated`: use the current local time. `DateUpdated`: use the latest release's publication time in UTC for packaged plugins, or the current UTC time for single-file plugins, in `YYYY-MM-DD HH:MM:SS` format.
- `I18n`: collect the exact keys following `i18n:` in the published plugin and widget names and descriptions. Keep their translations in all available locales. Omit unreferenced keys, empty locales, and empty `I18n` objects. The scheduled sync removes unused translations.

### Single-file SDK (gist)

Prefer a public GitHub gist. Example: https://gist.github.com/qianlifeng/04a9609de66eaa582a473f5852450ede

- `Website`: gist HTML URL, `https://gist.github.com/<user>/<gist-id>`
- `DownloadUrl`: unversioned gist raw URL **including the filename**, `https://gist.githubusercontent.com/<user>/<gist-id>/raw/Wox.Plugin.<Name>.js` (or `.py`). Do not include a revision hash; the URL must track the current gist content. The GitHub Release `latest` URL rule does not apply to gists.
- `IconUrl` and `ScreenshotUrls`: GitHub user-attachment URLs after uploading the images, `https://gist.github.com/user-attachments/assets/<id>` (for example `https://gist.github.com/user-attachments/assets/7502acdc-1ea5-4ef6-a3fb-31875353dabe`). `ScreenshotUrls` is required and must contain at least one image of the plugin running in Wox.
- Keep exactly one gist file, named `Wox.Plugin.<Name>.js` or `.py`. Do not use a `.wox` package.

### Packaged SDK (GitHub repo)

- `IconUrl`: public raw image in the plugin repository.
- `Website`: canonical GitHub repository URL, not the raw URL.
- `DownloadUrl`: use `https://github.com/<owner>/<repo>/releases/latest/download/<asset>.wox`, never a version-pinned release URL. The latest release must contain the asset, and its filename must be stable across releases rather than embedding a version. If there is no stable asset, stop and explain that the release needs one before submission.
- Verify the published asset's `plugin.json` matches the entry's `Id`, `Version`, and `MinWoxVersion` (defaulting the latter to `2.0.0` if omitted).
- `ScreenshotUrls`: required for every plugin. Include at least one public `https://` URL that shows the plugin running in Wox. Do not omit the field or leave it empty. Use a cropped Wox launcher screenshot that shows the query and the plugin's real results, like https://raw.githubusercontent.com/Wox-launcher/Wox.Plugin.ColorPicker/main/images/screenshot1.png. Commit screenshots under `images/` in the plugin repo and use `raw.githubusercontent.com` URLs (or drag them onto a GitHub gist/issue for `user-attachments` URLs). Do not submit an icon, a README image, source code, or a full-desktop capture.

## Validation Checklist

- Verify that `Id` is absent from the current upstream `store-plugin.json` before adding the object.
- Verify that every non-`*` trigger keyword is unique against existing store plugins (wildcard `"*"` is excluded).
- Verify that every URL is public and stable (`https://`).
- Verify that `ScreenshotUrls` contains at least one reachable public image URL (HTTP 2xx with image content). Do not submit the entry without it.
- Verify that every translation in `I18n` is referenced by a plugin or widget name or description. Exclude internal command, action, and settings translations.
- If the plugin declares `Widgets`, verify that `Widgets` is included with normalized `SupportedOS` and that any `i18n:` keys used in widget `Name`/`Description` are present in `I18n`.
- For single-file plugins, verify that `DownloadUrl` is a public unversioned gist raw URL, its path ends with `.js` or `.py`, and the gist file name matches.
- For packaged plugins, verify that the latest-release URL downloads the published `.wox` file and its stable asset name and metadata meet the rules above.
- Verify that the entry matches the existing JSON formatting in the cloned Wox repository.
