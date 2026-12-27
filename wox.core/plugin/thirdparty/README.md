# Third-party launcher import

Each launcher under this folder registers one `migrate.Source`. Onboarding discovers installations through that API and does not name a product.

## Imported plugin sources

Installed plugin settings group compatibility hosts by `Layer.Name()` and present the launcher using `Layer.DisplayName()`. Supply the shared brand mark through each host's `plugin.RuntimeIcon`. Multiple hosts in the same layer share one source filter. A source appears only while at least one of its plugins is installed, including disabled plugins. Registration alone never adds a migration option to the plugin store or runtime settings.

## Main hotkey

When the source launcher has a main shortcut that can be written as a Wox chord, the catalog always includes it and import always stages it.

- Catalog id is `setting:main_hotkey`, title key is `main_hotkey`, and the row stays selectable.
- `Import` returns one `SettingWrite` with key `MainHotkey` and that chord. Do not register the shortcut with the operating system here.
- Onboarding marks the chord as pending until the main hotkey step registers it. Jumping ahead still visits that step. Skipping or closing the guide with a pending chord asks for confirmation and preserves the existing shortcut.
- A chord that matches Wox's current main hotkey, or that another program already holds, is still listed and still imported. The hotkey step shows the imported chord and reports the conflict there. Do not drop the row, mark it unsupported, or leave the previous shortcut on that page.

Omit the row only when the source shortcut cannot be expressed as a Wox chord. There is then nothing for the hotkey step to confirm.

## Quicklinks

A link quicklink becomes a Web Search row. A file or folder quicklink becomes a Folder favorite.

- An `http` or `https` target stays a quicklink: keyword from the name, URL with Wox parameter placeholders, optional browser.
- An absolute path, a `file:` URL, or a `~/` path stays in the Quicklinks catalog and imports as a Folder favorite. The favorite name is the quicklink name and the path is the file or folder. Folder search opens either one by that name.
- Hide a path that is missing, a name that already points at the same path, and a name that already points at a different path. Do not overwrite an existing favorite.

## Raycast notes

Raycast maps the source blocks into `markdowndoc.Document`. During preview it asks
the Note plugin's read-only `preview_note_imports` tool to classify candidates by
fingerprint and title/body digest. The plugin owns duplicate and conflict checks
and repeats them on `import_note` before writing. When Note is unavailable, its
rows are disabled and the other import categories remain usable.
