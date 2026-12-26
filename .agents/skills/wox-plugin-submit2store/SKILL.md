---
name: wox-plugin-submit2store
description: Check whether a Wox plugin is listed in the official store, prepare a store-plugin.json entry from a pinned release or script, or submit a store pull request to Wox-launcher/Wox.
---

# Submit a Wox plugin to the store

Use the plugin ID to check the current upstream catalog. For a listing check, report the result and stop. For a new submission, follow the workflow below. Only change `store-plugin.json` in the submission PR.

## Check the listing

1. Read the plugin's `Id` from its local `plugin.json` or the leading JSON comment in the live `.js` or `.py` file. Single-file SDK plugins usually live under `~/.wox/wox-user/plugins/single-file/`.
2. Look up the full ID in `store-plugin.json` on the default branch of `Wox-launcher/Wox`. Trim whitespace and compare case-insensitively, as PR CI does.
3. If the ID exists, report the matching entry and its location. Stop before creating a fork or PR. Scheduled CI checks newer releases for existing plugins.

## Verify the published plugin

Complete these checks before creating a fork or cloning a workspace. Use [Store plugin entry](./references/store-plugin-entry.md) for the JSON template, download URL formats, and minimum versions.

1. Identify the public source using the plugin's repository remote or Gist. Prefer a public Gist for a new single-file SDK plugin. Existing scripts can also use a repository commit or a release asset.
2. Resolve one fixed `DownloadUrl` using the actual GitHub release tag, the script's Gist revision, or the full repository commit SHA. Use `latest` and default branches only for discovery. Keep a single version per plugin ID.
3. Download that exact artifact without credentials. Inspect the root `plugin.json` in a `.wox` archive or the script header without executing it. Compare the published metadata with the intended local build. If they disagree, report the mismatch before submitting. Never guess a release tag from the plugin version.
4. Check the artifact's `MinWoxVersion` against both the runtime floor and the latest published stable Wox release. If the required version is still pending, report the required and available versions and defer the PR. Do not lower the declared minimum to pass validation.
5. Verify a public icon and at least one public screenshot of the plugin running in Wox. Check that each screenshot returns image content via an unauthenticated HTTPS GET following redirects. Do not submit a placeholder, an empty `ScreenshotUrls` array, or a promise to add images later.

## Prepare the catalog change

- Reuse the user's fork of `Wox-launcher/Wox` when present. If a fork is needed, create one with authenticated GitHub CLI or use [GitHub's fork page](https://github.com/Wox-launcher/Wox/fork). Direct contributors may use a branch in the upstream repository.
- Work in a temporary clone. For a fork, set `origin` to the fork and `upstream` to the official repository. Base the branch on the latest upstream default branch. Recheck the plugin ID before editing.
- Add one entry using the [field mapping and checklist](./references/store-plugin-entry.md). Preserve existing entries, ordering, and formatting. Do not add `StarCount`, `DownloadCount`, `UpdateUrl`, or a version history.
- Check non-wildcard trigger keywords case-insensitively against existing plugins. Report any shared keyword and plugin name as a warning. Preserve the plugin's own keywords and continue.
- Review the diff and run the same validator as `plugin-store-pr.yml` from the cloned repository root. Save the base catalog before editing or read it from the branch's base commit.

```sh
base_catalog=$(mktemp)
git show HEAD:store-plugin.json > "$base_catalog"
(cd ci && go run . validate-plugin-pr --base "$base_catalog" --head ../store-plugin.json)
```

Run this before committing, while `HEAD` still points to the unchanged base. The validator checks the artifact, pinned GitHub URLs, metadata, runtime floors, and screenshot URLs. The stable Wox release check above also covers new submissions before the scheduled updater sees them.

## Submit and report

For a requested submission, commit only the catalog change on a branch such as `add-<plugin-name>-store-entry`, push the branch, and open a PR against `Wox-launcher/Wox`. Use a title such as `Add <Plugin Name> to store`. Include the plugin, website, fixed download URL, and every public screenshot URL in the body.

Report the PR URL or the prepared entry if the user requested preparation only. If blocked, identify the specific missing asset, version mismatch, validation failure, or access issue.
