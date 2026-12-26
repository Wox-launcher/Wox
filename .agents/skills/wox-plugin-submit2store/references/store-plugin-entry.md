# Store plugin entry

Add one JSON object to the existing array in `store-plugin.json`. Use the published artifact for metadata and GitHub for the pinned download URL. Replace each placeholder with a value from the plugin being submitted.

## Entry template

```json
{
  "Id": "<plugin-id>",
  "Name": "<name-or-i18n-key>",
  "Author": "<author>",
  "Version": "<artifact-version>",
  "MinWoxVersion": "<minimum-wox-version>",
  "Runtime": "<runtime>",
  "Description": "<description-or-i18n-key>",
  "IconUrl": "<public-icon-url>",
  "Website": "<repository-or-gist-url>",
  "DownloadUrl": "<pinned-artifact-url>",
  "ScreenshotUrls": ["<public-screenshot-url>"],
  "SupportedOS": ["<supported-os>"],
  "DateCreated": "<local-creation-time>",
  "DateUpdated": "<utc-update-time>",
  "TriggerKeywords": ["<trigger-keyword>"]
}
```

## Resolve the download URL

Use the repository or Gist HTML URL for `Website`. Choose the `DownloadUrl` format by source.

| Source | Pinned `DownloadUrl` |
| --- | --- |
| GitHub release | `https://github.com/<owner>/<repo>/releases/download/<tag>/<asset-filename>` |
| Public Gist | `https://gist.githubusercontent.com/<owner>/<gist-id>/raw/<revision>/<script-filename>` |
| Repository script | `https://raw.githubusercontent.com/<owner>/<repo>/<commit-sha>/<script-path>` |

- **Release** — Query `repos/<owner>/<repo>/releases/latest`, select the exact asset by filename, and copy its `browser_download_url`. Read `Version` from the artifact. The release tag may differ from that version. Prefer a stable filename across releases.
- **Gist** — Query `gists/<gist-id>` and copy the script's `files[filename].raw_url`. Preserve the 40-character revision and filename escaping. Files in the same Gist can have different revisions.
- **Repository script** — Resolve `repos/<owner>/<repo>/commits/HEAD` and use the full 40-character `sha` before the script's repository-relative path. Scheduled CI follows that path on the default branch.

## Check Wox compatibility

Read the published artifact's `MinWoxVersion`. CI treats an omitted value as `2.0.0`. Verify the format-specific floor in `ci/plugin_validate.go` before comparing against the latest stable Wox release.

| Artifact | Runtime | Minimum Wox |
| --- | --- | --- |
| `.wox` | `nodejs` or `python` | `2.0.0` |
| `.wox` | `wasm` | `2.5.2` |
| `.js` | `nodejs` | `2.4.2` |
| `.py` | `python` | `2.4.2` |

```sh
gh api repos/Wox-launcher/Wox/releases/latest --jq '{tag_name, published_at, draft, prerelease}'
```

Require a published release with a valid stable SemVer tag. Exclude drafts, prereleases, and tags with a prerelease suffix. Compare versions using SemVer, allowing equality. The repository's `updater.json` can change before the corresponding release is published.

If the release cannot be verified, report the lookup failure. If the minimum exceeds the stable release, defer the submission. For an existing listing, scheduled CI retries on later runs. A new plugin still needs its initial submission.

## Field mapping

- Copy `Id`, `Name`, `Author`, `Version`, `MinWoxVersion`, `Runtime`, and `Description` from the verified package or script. Use lowercase runtime names. Resolve any template placeholders before submission.
- Copy the complete `TriggerKeywords` list, preserving order and `"*"`. The artifact must contain at least one nonempty keyword. Other plugins sharing a keyword trigger a warning only.
- Include the actual supported operating systems in `SupportedOS`. Use `Windows`, `Darwin`, and `Linux`, mapping macOS aliases to `Darwin`.
- Set `DateCreated` to the current local time. For release assets, use the release's `published_at` in UTC for `DateUpdated`. For Gist or repository scripts, use the current UTC time. Format both as `YYYY-MM-DD HH:MM:SS`.
- For WASM, use the catalog permissions derived from the published manifest by `ci/plugin.go`. Include the capabilities implied by `ai` and `queryEnv` features when present. Omit `Permissions` for other runtimes.
- Use a public icon and at least one cropped Wox launcher screenshot showing the plugin's actual results. Repository images or GitHub user attachments are suitable. The download pin applies to `DownloadUrl`. Screenshot and icon URLs can follow their own image sources.
- When the plugin declares widgets, include the summaries produced by `normalizeCatalogWidgets` in `ci/plugin.go`. Preserve `Id`, `Name`, and applicable `Description`, `Template`, and `SupportedOS` fields. Leave out runtime settings and refresh intervals.
- Include only translations referenced by `i18n:` keys in plugin or widget names and descriptions. Preserve all available locales from the artifact's `I18n` and `lang/<locale>.json`. Omit empty locales and unused optional fields.

For example, merge these fields into the same entry if a plugin declares this widget and translations.

```json
{
  "Widgets": [
    {
      "Id": "recent",
      "Name": "i18n:widget_recent",
      "Template": "list"
    }
  ],
  "I18n": {
    "en_US": {
      "widget_recent": "Recent items"
    },
    "zh_CN": {
      "widget_recent": "最近项目"
    }
  }
}
```

## Validation checklist

- Confirm the upstream catalog has no matching ID and the diff adds one entry.
- Verify the pinned URL downloads the intended public artifact. Reject floating release links, Gist URLs without a revision, and branch-based script URLs.
- Check that the entry matches the downloaded artifact's ID, version, runtime, minimum Wox version, and trigger keywords. Check both the runtime floor and the published stable Wox version.
- Verify every screenshot URL serves a public image. Require at least one screenshot showing the plugin in Wox.
- Run the PR validator against the unmodified base catalog as described in [the submission workflow](../SKILL.md).
