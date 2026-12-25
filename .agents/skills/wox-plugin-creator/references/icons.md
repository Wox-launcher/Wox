# Icons

## Result and action identity

- Give the plugin a distinct [metadata logo](plugin_logo_design.md). Reserve image generation and the rounded-square mask for that logo.
- A result icon identifies the item. Use a brand mark, product artwork or a colorful SVG where appropriate. Single-file plugins can use inline SVG, base64, emoji or a URL for result identity.
- The **left** icon in the Action Panel shows what the action does. Use a monochrome outline SVG. Keep logos, emoji, colored tiles and photographs out of this column.
- For [cross-plugin actions](result_actions.md#action-panel-behavior), the consumer sets the leading verb on its descriptor. Wox adds the consumer logo at the **right**. For “Save to Notes”, use a pencil or add glyph on the left and let Wox supply the Notes logo once. The plugin publishing the text has no icon to set for that action.

## Design the set together

1. List the actions that can appear together, including default, form and injected actions. Repeat for selection, restored results, updates, errors and retry states. Retain the same icon for the same operation across states.
2. Start with a [bundled verb](#bundled-action-verbs). For similar actions keep a shared silhouette and use one clear interior mark for the distinct target. For different destinations, show the destination. Keep labels explicit and localized so the meaning survives without the mark.
3. Check the whole panel next to Wox actions such as Pin, Reset Ranking and Settings. Keep plugin favorites distinct from ranking pins. Reserve the trash can for deletion. Removing an item from a collection should show the collection or an appropriate minus.
4. Keep artwork independent of locale, hotkeys and selection. A change in color alone cannot distinguish two actions. Avoid tiny badges, flags, font-dependent text and extra outlines.

### Translation example

A DeepL-style result offers two different clipboard actions. Keep the default copy simple. Put a short return arrow inside the source copy so the pair remains distinct even when filtering the panel to “Copy”.

| Visible action | Bundled verb | Meaning |
| --- | --- | --- |
| Copy | `copy` | Copy the translation, plain double sheet |
| Paste to active window | `paste` | Clipboard |
| Show in popup | `popup` | Small window in front of the main window |
| Copy original | `copy-original` | Double sheet with a left arrow back to the source |
| Retranslate | `update` | Repeat the operation, clockwise arrow |

Before translation, use `execute` for Translate and `edit` for a target-language form. A setup panel offering two hotkeys can show `popup` for the popup shortcut and `paste` for the replacement shortcut. Keep the shortcut wording in the labels.

## Bundled action verbs

Third-party plugins cannot call Go's `icons.Get`. Use the files in `assets/iconify/action/`. Each verb below is the filename without `.svg`. The SVGs mirror the Wox `action.*` catalog byte for byte. The default WASM scaffold embeds the bundled Copy SVG when it creates the project.

| Verb | Use for |
| --- | --- |
| `copy` | Default copy or duplicate, empty front sheet |
| `copy-path` / `copy-name` | Copy path (slash) / copy name (T) |
| `copy-original` | Copy original, source or unmodified input (left arrow) |
| `copy-text` / `copy-image` / `copy-expression` | Copy text, an image or an expression with its result |
| `copy-rgb` / `copy-hsl` | Copy RGB channels or hue, saturation and lightness. Keep the default color copy plain. |
| `copy-complement` / `copy-analogous` | Copy the complementary color or a pair of neighboring colors |
| `paste` | Paste or replace selection |
| `open` / `open-containing-folder` | Open a target / reveal in its folder |
| `context-menu` | Show the context menu for an item |
| `browse` / `jump` | Browse a folder in Wox / jump to a destination |
| `move-left` / `move-right` | Move an item horizontally or navigate back and forward |
| `popup` / `preview` | Open a floating window / preview content |
| `execute` | Execute or run a command (lightning) |
| `execute-background` | Run a command in the background |
| `terminal` / `code` | Open an interactive terminal / choose an interpreter or inspect code |
| `update` | Refresh, retry or repeat |
| `edit` / `add` / `delete` | Edit or fill a form / create / delete |
| `save` / `remove` | Save changes / remove from a collection without deleting |
| `switch` / `mark-unread` | Switch between alternatives / mark a message as unread |
| `star` / `unstar` | Add to / remove from plugin favorites |
| `add-to-homepage` / `remove-from-homepage` | Homepage membership (house with plus or minus). Avoid duplicating Wox-provided actions. |
| `search` / `settings` / `hotkey` | Search / open settings / configure a shortcut |

### Use the assets offline

Run from the skill directory. Choose only the verbs the plugin needs.

```bash
python3 scripts/search_iconify.py action copy copy-original paste popup update --format rust
python3 scripts/search_iconify.py action copy-path copy-name --format ts
python3 scripts/search_iconify.py action execute edit --format js
python3 scripts/search_iconify.py action star unstar --format py
python3 scripts/search_iconify.py action popup --format raw
```

Place the emitted constants in the plugin's `icons.rs`, `icons.ts` or `icons.py`, or directly inside a single-file plugin. Merge them with existing constants. The skill directory is only available at authoring time.

| Runtime | Example using the emitted constant |
| --- | --- |
| Rust/WASM | `.with_icon(WoxImage::svg(ACTION_COPY_ORIGINAL_SVG))` |
| Node.js / TypeScript | `Icon: { ImageType: "svg", ImageData: ACTION_COPY_ORIGINAL_SVG }` |
| Python | `icon=WoxImage.new_svg(ACTION_COPY_ORIGINAL_SVG)` |
| WASM manifest `ResultActions` | Use an `Icon` object with `ImageType` set to `"svg"` and the raw SVG string in `ImageData`. Serialize it with a JSON encoder. |

## Custom outlines and theme colors

If no bundled verb covers the operation, design one simple mark or adapt a monochrome outline such as Lucide or Tabler. Use a 24 × 24 viewBox, about 3 units of outer space, a 1.8-unit stroke, rounded caps and joins, and no background. Match the visible weight of neighboring verbs. At default density Wox centers the 20-unit image in a 22-unit slot. Leave the slot padding, row height, selection, search icon and trailing keys to Wox. Never bake display scaling into the file.

```xml
<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="var(--wox-theme-icon-color)" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
  <rect x="8" y="8" width="12" height="12" rx="2"/>
  <path d="M16 8V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h2"/>
</svg>
```

- Use `stroke="var(--wox-theme-icon-color)"` or `fill="var(--wox-theme-icon-color)"` for adaptive paints. Wox resolves it to white in dark themes and black in light themes. The Action Panel tints adaptive SVGs to `ActionText` or `ActionSelectedText`. A browser or HTML preview needs its own color definition.
- Authored black, white and `currentColor` do not request Wox tinting. Preserve fixed brand colors, gradients and mask paints in mixed-color artwork. Keep those assets separate from action outlines.
- For a missing verb, `python3 scripts/search_iconify.py search "split" --prefixes tabler,lucide --palette monotone` finds candidate outlines. `python3 scripts/search_iconify.py fetch lucide:split --height 24` replaces `currentColor` only. Inspect the viewBox, stroke, margins and any child overrides before use. For multicolor result artwork use `--no-wox-theme`.

## Verify in Wox

Check light and dark appearances, idle and selected rows, default and compact density, and 1× and 2× rendering where available. Look for clipped outlines, filled-in internal marks, duplicate logos, uneven weight and shifts in the label column. Filter by a repeated verb such as “Copy” to check the variants side by side. Confirm the same icons survive updates and restoration. An icon-only revision should preserve labels, hotkeys, callbacks, default action and ordering.

When maintaining Wox, update the semantic catalog first and mirror the SVG in this skill. Run `TestPluginCreatorSkillActionAssetsMatchCatalog` and the scaffold tests to catch drift.
