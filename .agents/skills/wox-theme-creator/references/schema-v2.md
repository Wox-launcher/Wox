# Maintaining legacy themes

Use these flat fields only when working with the legacy schema. For v3 use [nested fields](schema-v3.md). Preserve source keys when migrating and compare rendered states.

### Maintaining published v2 themes

Use the following flat keys only for existing v2 themes or targets limited to v2. For v3, use the nested paths in the schema 3 section. The v2.5.4 originals are under `wox.core/common/testdata/theme_v2_5_4`.

A minimal v2 document follows. Replace the sample ID and name.

```json
{
  "SchemaVersion": 2,
  "MinWoxVersion": "2.4.3",
  "ThemeId": "66288aad-d3fa-493b-bc46-7e8e7280c40d",
  "ThemeName": "Jade",
  "BaseBackgroundColor": "rgba(28, 35, 37, 0.72)",
  "BaseTextColor": "#E5ECE9",
  "BaseAccentColor": "#70D6A6"
}
```

The three base colors, ID, and name are required. Explicitly declare schema 2. Set `MinWoxVersion` to the release supporting the features used; check the target version against the supported v2 features. `Version` is the theme's own version, separate from schema and minimum Wox versions. Include truthful author, description, and URL metadata when available. Do not mark a custom theme as system-installed. Automatic appearance themes use `IsAutoAppearance`, `DarkThemeId`, and `LightThemeId`; their required base colors still provide a fallback.

Group overrides by surface: window, query/Glance/Attention, result container/items, Action Panel/items/query, preview/tags, toolbar/keycaps. Keep the document sparse; add overrides for intentional design differences.

| Authored value                            | Meaning                                                  |
| ----------------------------------------- | -------------------------------------------------------- |
| Missing optional style                    | Inherit parent, or schema default at the root            |
| `null` at the root                        | Same as omitted: schema default                          |
| `null` on a platform or variant           | Clear the inherited value and restore the schema default |
| Integer `0`                               | Explicit zero; never substitute a default                |
| `transparent` or alpha zero               | Explicit transparency                                    |
| Empty color, negative/fractional geometry | Invalid                                                  |

Colors accept `#RRGGBB`, `#RRGGBBAA` (alpha last), `rgb(r,g,b)`, `rgba(r,g,b,a)`, and `transparent`. RGB channels are 0–255; alpha is 0–1. Geometry uses logical units, not physical screen pixels.

Font sizes are controlled by the application Interface size setting; do not add theme font-size overrides.

## Design the surfaces together

Start with background, text, and accent roles. Most optional colors derive from these roles. Some inherit another surface color, as described below. Base alpha also affects derived colors. Consult the resolver for exact defaults.

- For translucent themes, consider app, query, Action Panel, action query, preview, and toolbar backgrounds together. An opaque surface can hide translucency beneath it; layered alpha and native materials affect the final appearance.
- V2 `AppContentInset` reserves a uniform logical inset around the entire launcher content, including the toolbar, previews, and floating panels. `AppContentBackgroundColor` paints the inner panel and `AppContentBorderRadius` rounds its background. Defaults are 0, transparent, and 0, preserving existing themes. These fields do not select custom window chrome: use a translucent `AppBackgroundColor` and omit `AppBorder*` to expose a native-material rim. Existing `AppPadding*` remains spacing inside the content panel. Child surfaces retain their own corner styles; the toolbar follows the panel's bottom corners.
- Floating overlays use `OverlayBackgroundColor` and `OverlayFontColor`. Omitted values follow the effective `AppBackgroundColor` and `ActionItemFontColor`. They do not change the launcher, Notes, or WebView windows. Image-backed themes must set both explicitly; see Image-backed themes.
- Set `ResultContainerPaddingTop` and `ResultContainerPaddingBottom` to the same value, normally 8, so the result list matches the built-in themes. The schema default is top 8 and bottom 0, so write both fields explicitly; omitting the bottom padding does not produce a matching gutter. Keep left and right at 0 unless a side inset is part of the design. Leave an existing theme's values unchanged unless that spacing is being authored.
- In schema 3, use `Effects.Regions.Results.Roles.Icon.Saturation` set to 0 to desaturate list and grid icons. Use `Components.ResultItem.States.Active.IconColor` for selected theme-aware glyphs. Use `Components.ResultItem.TailBackgroundColor`, `TailBorderRadius`, `TailPaddingHorizontal`, `TailPaddingVertical` and `States.Active.TailBackgroundColor` for result tails. The corresponding flat keys are unavailable in v2.
- V2 uses `ResultItemActiveIndicatorColor`, `ResultItemActiveIndicatorWidth`, `ResultItemActiveIndicatorInsetLeft`, `ResultItemActiveIndicatorInsetTop`, `ResultItemActiveIndicatorInsetBottom`, and `ResultItemActiveIndicatorBorderRadius` for the selected-result marker. Width defaults to 0, color to the base accent, and insets/radius to 0. Zero insets/radius reproduce the edge strip; use positive insets and radius for a short rounded marker. Reserve icon space with result-item padding; marker geometry does not shift content. The unreleased v2 `ResultItemActiveBorderLeftWidth/Color` fields were removed; v1 keeps its original fields. Check normal, selected, and hovered rows separately; `ResultItemHoverBackgroundColor` controls hover.
- `QuerySeparatorColor`, `QuerySeparatorThickness`, `QuerySeparatorPaddingLeft`, and `QuerySeparatorPaddingRight` draw the line under the query. Thickness is the stroke size in logical pixels; omitted thickness draws nothing. Left and right padding inset the line from the window edges, and omitted padding runs it across the window. The line does not follow the query box corner radius.
- Action Panel border fields are `ActionContainerBorderColor`, `ActionContainerBorderWidth`, and `ActionContainerBorderRadius`. `ActionContainerDividerColor` controls internal separators independently of `PreviewSplitLineColor`.
- Toolbar primary actions (default/bare Enter) support `ToolbarPrimaryFontColor` and `ToolbarPrimaryHotkey{Font,Background,Border}Color`. Omitted values inherit the corresponding effective toolbar colors; explicit transparency is preserved. Configure emphasis here rather than relying on automatic dimming of other actions.
- Keycaps have three independent v2 groups: `ToolbarHotkey{Font,Background,Border}Color`, `ActionItemHotkey{Font,Background,Border}Color`, and `ActionItemActiveHotkey{Font,Background,Border}Color`. All accept explicit transparency. Omitted values derive from base colors, not another surface's overrides: normal text uses secondary text and border uses divider; active text/border use base text; backgrounds default transparent. Set active colors explicitly for contrasting selection backgrounds (for example, white keycaps on blue). The unreleased shared `Hotkey*` fields were removed. Keep keycaps readable without competing with labels.
- `PreviewBorderRadius` and `PreviewTagBorderRadius` control generic preview and metadata-tag corners in logical units. Omitted values retain 8; zero is square.
- Preview has `PreviewBackgroundColor`, `PreviewBorderColor`, existing text/property/selection colors, and `PreviewTagFontColor`, `PreviewTagBackgroundColor`, `PreviewTagBorderColor`. Generic preview tokens do not necessarily control specialized chat, terminal, media, or native/web surfaces.
- Glance has `GlanceFontColor`, `GlanceIconColor`, `GlanceBackgroundColor`, and `GlanceHoverBackgroundColor`. Raster images retain their own colors.
- Attention has `AttentionFontColor`, `AttentionIconColor`, `AttentionBackgroundColor`, `AttentionBorderColor`, `AttentionHoverBackgroundColor`, and `AttentionHoverBorderColor`. Omitted values match Glance: transparent idle fill/border and a query-text hover wash. Raster images retain their own colors.
- Shared scrollbars expose `ScrollbarThumbColor`, `ScrollbarThumbHoverColor`, `ScrollbarThumbActiveColor`, `ScrollbarWidth`, `ScrollbarHoverWidth`, and `ScrollbarBorderRadius`. Widths default to 3/7 logical units; omitted radius follows half the animated thickness. Zero width/radius and transparent colors are explicit. Horizontal bars use width as thickness. Native/web-owned scrollbars remain outside this contract.
- Filters use `RefinementButton{Font,Icon,Background,Border,HoverBackground}Color` and their `RefinementButtonActive...Color` counterparts. Active means expanded or a non-default filter is applied. The expanded strip uses `Refinement{Background,Border,Title,Divider,Hotkey}Color`; options use `RefinementItem{Font,Background,HoverBackground}Color` and `RefinementItemActive...Color`. These are JSON overrides; preserve explicit alpha for every state, including selected-hovered options. Control dimensions remain launcher-density geometry.
- `AppBorderColor`, `AppBorderWidth`, and `AppBorderRadius` control launcher outer chrome. Width and radius use logical units. Zero width disables the outline. Zero radius is an explicit square corner for the painted outline. Omitted fields keep the previous platform behavior. Set width explicitly when designing an outline. If any one of these three fields is authored, every platform disables system window material (Windows Acrylic, macOS Liquid Glass/vibrancy, Linux compositor blur) so Go UI can paint the outline. Windows applies a DPI-scaled region plus DirectComposition clip only when a radius is authored, including 0; color or width alone leaves DWM's default corners. macOS detaches the glass/vibrancy wrapper and clips the renderer layer to the authored radius, but the launcher stays a titled window, so AppKit still masks the window and its shadow to the system corner radius. `AppBorderRadius: 0` therefore cannot produce fully square corners on macOS. Linux turns compositor blur off and paints the authored radius, including 0. Result, query, preview, and Action Panel radii are in-app geometry and can be square. Theme-color alpha still controls ordinary window transparency. Verify shadow and transparency on each target OS before promising identical results.

### Widget cards

Set `WidgetBackgroundColor` for the idle card fill and `WidgetBorderColor` for its outline. Built-in themes declare both explicitly. Choose a fill that keeps titles and values readable over the launcher background and a subtle border that separates adjacent cards. For example, Wox Glass uses a translucent charcoal fill and a white outline at about 6% opacity.

```json
{
  "WidgetBackgroundColor": "#1A1A1A3E",
  "WidgetBorderColor": "#FFFFFF10"
}
```

Both fields are optional in schema v2. An omitted fill inherits the effective `ActionContainerBackgroundColor`. An omitted border uses the RGB of `PreviewSplitLineColor` at 40% of its effective alpha. An explicit border uses its authored alpha directly. Use `transparent` to clear either paint. Platform and variant overrides can adjust the fill for different window materials.

Check idle, hovered and selected cards on the launcher homepage. Hover and selection use the corresponding result-row backgrounds unless the theme overrides them. The homepage layout preview in Settings → UI → Widgets → Manage widgets uses the active v3 palette and card overrides. Legacy themes use the bundled Glass preview.
