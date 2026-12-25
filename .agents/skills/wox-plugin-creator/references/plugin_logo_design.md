# Plugin identity logos

Use this guide for the metadata `Icon` of a new plugin or a requested redesign. Keep a shipping logo during unrelated work. Respect a supplied identity, brand colors, gradients and any requested review step. The bundled [starter SVG](../assets/wasm_plugin_template/images/app.svg) shows the geometry. Replace its generic puzzle piece with a distinctive symbol before delivery.

## Match Wox's built-in plugins

1. Pick the object or gesture users should recognize in a crowded list. Use one silhouette and, if helpful, one distinguishing detail. For example, Wox uses a droplet for Color, two overlapping bubbles for Chat and a folder with a bent arrow for Quick Jump. A translation plugin could use two facing speech shapes. Prefer a recognizable contour over initials, tiny text or a copied system icon.
2. Author a self-contained SVG with `viewBox="0 0 48 48"`. Start with a solid `<rect width="48" height="48" rx="11" .../>` at the origin. The tile touches all four edge midpoints and the corners outside it stay transparent. Wox displays this silhouette as supplied. Avoid outer margins, extra frames, a second tile, drop shadows and painted backdrops.
3. Center the visible weight near (24, 24). Start with a mark spanning about 28–34 units on its longer axis. Adjust for thin, round or asymmetric shapes. Prefer bold filled shapes. For outlines, start around 3–4 units with rounded caps and joins. Leave enough open space for holes and gaps to survive at 16 px.
4. Choose one distinctive background color and a high-contrast mark, usually white. A light tile may need a dark mark. Add a supporting color only when it clarifies the shape. Use fixed SVG paints in both appearances. Keep `currentColor`, `var(--wox-theme-icon-color)` and selection tints out of the logo.
5. Use vector geometry. Avoid embedded bitmaps, external references, fonts, filters, emoji and raster masks for new artwork. For an explicitly requested raster logo, the optional `scripts/round_plugin_logo.py source.png logo.png` uses Pillow to mask full-bleed square artwork at a 23% radius. Preserve an already shaped logo without a second mask.

A weather plugin can use a partly covered sun to distinguish its cloud from Cloud Sync.

```svg
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 48 48">
  <rect width="48" height="48" rx="11" fill="#2075D5"/>
  <circle cx="31" cy="17" r="8" fill="#FFDA69"/>
  <path fill="#FFFFFF" d="M15 36a8 8 0 0 1-1-16 10 10 0 0 1 19 3 6.5 6.5 0 0 1 0 13Z"/>
</svg>
```

## Integrate the mark

- **WASM, Node.js and Python packages** use `"Icon": "relative:images/app.svg"` in `plugin.json` with the raw SVG in `images/app.svg`. Check the manifest after template initialization. Include the file at the same relative path in `dist/` and the final `.wox` archive. An inline `svg:` string also works.
- **Single-file plugins** use `"Icon": "svg:<svg …>…</svg>"` in the JSON comment header. Serialize the complete SVG with a JSON encoder on one line. Keep the file self-contained. Check the downloaded template for older sample artwork, including any duplicate in the sample result. If the user supplies a PNG to keep, inline it as `base64:data:image/png;base64,…`.
- **Results and actions** have their own roles. A row representing the plugin may reuse its mark. Preserve file and folder artwork, site favicons, thumbnails, swatches, media covers and status indicators for content. For sample results that repeat the logo, update the raw SVG alongside the header or replace it with the item's own image. Keep the [Action Panel verb](icons.md) a separate, theme-adaptive outline. Wox places the consumer logo on the right of cross-plugin actions.

## Check the delivered icon

Render the actual packaged or inline SVG at 16, 24, 32 and 48 px on light and dark backgrounds. Compare it beside built-in icons at the same size. Check edge contact, transparent corners, apparent size, balance and recognizable detail at 16 px. Simplify the mark if details merge. In Wox, check the installed plugin list on its fixed dark surface and Launcher in both themes, including selected rows. Report the asset or header location and checks actually run.
