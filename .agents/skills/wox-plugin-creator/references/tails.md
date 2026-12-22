# Simulated Tail Tags

Prefer a native `text` tail whenever the label is only text. Wox draws compact rounded rectangles and owns theme, selected-row colors, font rendering, and density scaling. Use at most three tails on one result; additional facts belong in the subtitle, copied text, or a preview.

Use an SVG `image` tail only when an icon and label must share one tag. Match the current native text-tail geometry; do not reuse the old pill shape or outlined capsule examples. At normal density, the logical dimensions are:

| Property | Value |
| --- | --- |
| Height | 22 |
| Corner radius | 4 (`rx="4"`), not half the height |
| Side inset | 7 on each side; text-only width is measured text width plus 14 |
| Font | 11, regular weight |
| Border | None; omit `stroke` |
| Default | Row foreground text; background uses the same RGB at alpha 13/255, or 24/255 when selected |
| Success | Fill `#027A48`, label `#FFFFFF` |
| Danger | Fill `#B42318`, label `#FFFFFF` |
| Warning | Fill `#B54708`, label `#FFFFFF` |

Use native `TextCategory` / `text_category` for semantic text tails. Status fills remain solid; ordinary metadata has a subtle background. Do not make every secondary fact a status badge just to add color.

For an icon-and-label SVG, width is `7 + icon width + gap + measured label width + 7`. Set `ImageWidth` to that width and `ImageHeight` to 22, or the launcher defaults to a 20px image slot. For example, a 90-unit tag starts with `<svg viewBox="0 0 90 22" ...><rect width="90" height="22" rx="4" fill="#027A48"/>...`, with no stroke. Keep the image-tail corners consistent with adjacent native tags.

Image tails keep their authored colors; Wox does not automatically apply text-tail selection or theme styling to them. For neutral metadata, prefer native text instead of hardcoding white text on a transparent SVG. If a custom image is necessary, use `GetThemeColors` / `get_theme_colors` to choose readable light/dark colors and include those colors in its cache key. Avoid claiming an SVG matches selected-row styling when the plugin has no selection state.

Draw side-by-side icon labels as filled glyph paths inside the SVG. The SVG rasterizer does not draw general `<text>`. One `<text text-anchor="middle">` whose `x` is the viewBox center is extracted and painted centered on the whole image; it is unsuitable for a label beside an icon because that shifts the intended spacing.
