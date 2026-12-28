---
name: wox-theme-creator
description: Design, create, refine, convert, and debug Wox launcher themes. Use schema v2 styles for the interface and prefer WoxView for detailed illustrations, textures, and static or animated scenes. Also supports platform overrides and existing image themes.
---

# Wox Theme Creator

Create a deliberately designed theme with a coherent palette, readable states, and a valid authored JSON document. Prefer schema v2 for new themes. Preserve the requested output location and existing theme identity when editing; generate a fresh UUID for a new theme.

## Embedded theme editor

When invoked by Wox's theme editor, work on the supplied current draft and editable property list. Follow the editor's response format and patch only requested, editable properties. If a design needs WoxView or assets outside that list, explain what requires editing the full theme document. Preserve existing layers and theme identity. The editor handles preview, undo, and saving. Do not require repository access, filesystem tools, or a new theme file.

## Choose how to draw the theme

Default to a self-contained theme JSON. Use ordinary theme properties for
the interface and [WoxView](#woxview-artwork-and-motion) for artwork, even
when the user wants a detailed, static illustration. Treat a reference image
as guidance for composition, color and lighting unless the user wants that
image embedded. Respect requests for still artwork or a specific technique.
Preserve existing assets and motion during focused edits and format conversions
unless the user asks to change them.

| Design goal | Preferred approach |
| --- | --- |
| Minimal or Glass-style themes, palette, spacing or selection colors | Use [theme properties](#author-the-document). Preserve native materials for Glass. |
| Ornate frames, line art or detailed illustrations | Layer WoxView paths for silhouettes, shading and highlights. |
| Wood grain, woven fabric or engraved metal | Suggest the material with a few curved bands, interlocking shapes or paired light and dark edges. |
| A landscape, holiday scene, star field, rain or a futuristic dashboard | Use WoxView layers for depth, timelines for coordinated movement and particles for dots or streaks. |
| Detailed illustration with local motion | Keep the scene in static paths and animate only the moving groups, such as a lantern flame or a dial needle. |

Recommend [image assets](#image-backed-themes) only when the user requests
them, the design must preserve specific pixels such as an original photograph,
or a simpler vector treatment cannot meet the required fidelity within WoxView's
limits. If cost is the reason to switch, compare memory and rendering time
before recommending a bitmap. Keep the exception local to the affected detail.
The same guidance applies to WoxView `image` and `sprite` nodes.

For a scene, consider subtle ambient motion even if the request names only a
setting. Design a complete still first so reduced motion preserves the scene.
For example, a moonlit coast can share one light source across the sky, water
and submerged panels. Align the reflection and underwater rays as the window
resizes. A quiet toolbar reef can complete the scene without covering actions.

### Keep search prominent in illustrated themes

Make the query box the first thing users notice, even when empty above a busy
homepage. Keep texture away from text and the caret. Increase the query fill
opacity or add a subtle outline if the field blends into the background.
Keep toolbar accents small and clear of controls.

- **Top decoration.** Aim for a `TopDecoration.Height` of 1–1.5 times the query box height.
  Start around 64–72 logical units for a 52-unit rendered box. Treat this as a design
  default within the schema range.
- **Action Panel.** Give `ActionContainer` a detail specific to the theme, such
  as a stamp on a letter or a crystal cart on a rail. Use the frame or free
  header space. Keep artwork clear of localized titles, rows, keycaps and the
  search field. Style the selection with `ActionItemActiveBackgroundColor`,
  `ActionItemActiveFontColor` and active keycap colors so it follows the row.
  Let any opening animation settle quickly and keep the still version
  recognizable with reduced motion.

By default, keep ambient motion continuous through typing and clearing. Selection changes
restart row playback, so favor a steady highlight or a subtle, brief fade.
Keep the launcher usable from the first frame.

## Source of truth

Paths below are relative to the Wox repository root. When working in the repository, check the relevant implementation before choosing fields. Do not invent theme tokens or copy resolved runtime values into a new theme.

- `wox.core/common/theme_schema_v2.go`: complete v2 document, accepted fields, color/geometry defaults, validation, and platform resolution.
- `wox.core/resource/themes/`: built-in themes as working examples.
- `wox.core/common/theme_surfaces.go` and `theme_package.go`: image surface declarations, resource validation, and package parsing.
- `wox.core/common/theme_view.go`: allowed WoxView decoration nodes, properties, states, triggers and limits.
- `wox.core/common/theme_schema_v1.go`: legacy wire format and behavior, needed when converting an old theme.
- `wox.core/common/theme_runtime.go` and `theme.go`: independent runtime representation, schema dispatch, and Wox version checks. These are not the authored JSON schema.

Each schema owns its complete document and parser. Missing `SchemaVersion` or historical zero means v1. Loading must not rewrite old files. Changing v2 default semantics would change sparse themes; a new format belongs in a separately registered schema, not a retrofit of v1 or v2.

## WoxView artwork and motion

For any theme that declares `Surfaces.<region>.WoxView`, use schema 2 and
set the root `"MinWoxVersion": "2.5.5"` or keep a higher minimum. This
includes static artwork, packaged assets and layers in platform or variant
overrides. A development build can load a theme before its release, so check
the declared minimum even when the local preview works.

In the repository, see `wox.core/ui/launcher/theme_motion.md` for playback
rules and `wox.core/ui/woxview/README.md` for drawing commands. The portable example
`wox.core/ui/launcher/testdata/signal-theme.json` shows how a selected row
can combine a static outline and a changing trace. The test fixture
`wox.core/ui/launcher/testdata/moonwake.json` draws an entire harbor and
underwater scene with WoxView, without any image files.
The test fixture `wox.core/ui/launcher/testdata/rain.json` demonstrates uniform particle fields.

Add a `WoxView` object inside any of the six `Surfaces` regions (`App`,
`QueryBox`, `ResultItemActive`, `ActionContainer`, `Preview`, `Toolbar`). Independent
`Background` and `Foreground` layers accept `View` (a version 1 document),
`States` and `Triggers`. Only `App.WoxView.TopDecoration` extends outside
the launcher. Give it an integer `Height` of 1–256 logical units. Even static
WoxView layers suspend holiday decorations. Keep text, focus and actions in the host.

- Use `path` for fixed silhouettes. Animate a group with translation, scale,
  rotation or opacity so Wox can reuse layout and composite eligible layers
  natively. Reserve `morph-path` for actual shape changes with matching
  commands. Animate `progress` from 0 to 1 and back for a seamless loop.
- Use `particles` for dots and streaks. A standalone unstyled full-window
  field can use native motion. Budget at most 256 simultaneous particles
  across all layers. Keep documents within 4 MiB, 5000 nodes and depth 64.
- Use `States.Idle` and `States.Searching` to change opacity or pause a
  persistent layer. On `ResultItemActive`, opt into `States.Inactive` to
  override the dimmed background or retain the foreground during actions.
  Use finite `OnShow` or `OnClear` timelines for explicit feedback. For
  independent events such as a shooting star, use `OnInterval` with optional
  `RandomPosition`. Keep continuous motion in the persistent `View`.
- For QueryBox and Toolbar decorations use `MinFreeWidth` to avoid controls.
  Add `PreferCenter` for fixed-width artwork that should stay centered.
  Check long text, IME, narrow widths, action-panel focus, reduced motion
  and preview behavior. Keep information legible when animation is paused.

### Drawing detail with paths

Build the silhouette first, then layer shadows, highlights and small accents
in a `stack`. A `path` fills a normalized outline. Use thin closed shapes for
fine lines. Combine disconnected marks of the same color with separate
`M`…`Z` subpaths when they move together. Keep only the details visible at
launcher size. For example, this WoxView node draws a leaf and a tapered vein.
Animate the parent to sway both parts together, or leave it static.

```json
{
  "type": "stack",
  "props": {"style": {"width": 32, "height": 20}},
  "children": [
    {"type": "path", "props": {
      "style": {"width": 32, "height": 20, "color": "#419A83"},
      "path": [{"op":"M","values":[0,1]}, {"op":"Q","values":[0.14,0.02,1,0]},
               {"op":"Q","values":[0.82,1.03,0,1]}, {"op":"Z"}]
    }},
    {"type": "path", "props": {
      "style": {"width": 32, "height": 20, "color": "#A7E2BC"},
      "path": [{"op":"M","values":[0,1]}, {"op":"Q","values":[0.29,0.50,0.83,0.16]},
               {"op":"Q","values":[0.33,0.58,0,1]}, {"op":"Z"}]
    }}
  ]
}
```

## Image-backed themes

Use this section for existing packages or artwork that needs an image file.
Reuse the smallest suitable asset and avoid full-window raster layers for
details that occupy only a small area.

Wox 2.4.4 adds optional image surfaces to schema 2. Existing v1/v2 JSON files,
color defaults, window materials, and Action Panel placement are unchanged.
Image surfaces alone require Wox 2.4.4. Use the highest minimum required by
all features in the theme, including [WoxView](#woxview-artwork-and-motion).

### Package layout

A `.wox-theme` file is a ZIP archive with `theme.json` at its root, not inside
an enclosing folder:

```text
ming.wox-theme
  theme.json
  assets/lacquer.png
  assets/palace-frame.png
  assets/crest.png
```

Open the package with Wox, or select the file and invoke Wox's selection query.
The installer shows its name and an Install action. Installation validates all
entries before replacing `<theme-directory>/<ThemeId>/`; failed staging leaves
the previous package intact. Plain `<ThemeId>.json` themes remain supported.
Resource-backed themes are excluded from Cloud Sync.
Theme editor color changes and Save As retain the image declarations and assets.

The package accepts PNG and JPEG images. Paths are case-sensitive, slash-separated,
relative to the package root. Absolute paths, traversal, symlinks, Windows device
names, and case-colliding archive entries are rejected. Limits are 128 archive
entries, 32 MiB uncompressed data, and 16 megapixels across all images. Nine-slice
source cuts must leave a nonempty center. Assets for inactive platforms must also
be included. No network image URLs or executable theme code are supported.

### Example package with supplied image assets

```json
{
  "SchemaVersion": 2,
  "MinWoxVersion": "2.4.5",
  "ThemeId": "6cf090bd-ef04-44e9-aa61-cbe0e1dc2275",
  "ThemeName": "明",
  "BaseBackgroundColor": "#721D16",
  "BaseTextColor": "#FFF0CA",
  "BaseAccentColor": "#F4C453",
  "AppBackgroundColor": "transparent",
  "OverlayBackgroundColor": "#721D16",
  "OverlayFontColor": "#FFF0CA",
  "Surfaces": {
    "App": {
      "ContentInsets": {"Top": 110, "Right": 48, "Bottom": 32, "Left": 48},
      "Background": {
        "Source": "assets/lacquer.png",
        "Mode": "tile",
        "Size": {"Width": 128, "Height": 128}
      },
      "Frame": {
        "Source": "assets/palace-frame.png",
        "Mode": "nineSlice",
        "Slice": {"Top": 160, "Right": 96, "Bottom": 96, "Left": 96},
        "Insets": {"Top": 80, "Right": 48, "Bottom": 48, "Left": 48}
      },
      "Decorations": [{
        "Source": "assets/crest.png",
        "Anchor": "topCenter",
        "Offset": {"X": 0, "Y": 0},
        "Size": {"Width": 120, "Height": 110}
      }]
    },
    "ActionContainer": {
      "Background": {"Source": "assets/lacquer.png", "Mode": "tile"}
    }
  }
}
```

### Surface contract

`InnerShadow` optionally shades inward over child fills to make a panel appear
recessed into its frame. It accepts `Color`, `Width` (0..64 logical units),
`Radius` and `Insets` (each 0..4096). Insets locate the inner panel relative to
the surface; match App ContentInsets and AppContentBorderRadius for an inset
launcher. For example: `"InnerShadow": {"Color":"rgba(25,42,55,0.25)",
"Width":7,"Radius":10,"Insets":{"Top":29,"Right":29,"Bottom":29,"Left":29}}`.
The shadow fades to transparent inward, follows display density, and allocates
no image cache. Keep its width within the content padding so text stays clear.
It paints after children, unlike image layers; omit it to preserve existing
appearance. This optional schema 2 extension requires Wox 2.4.5.

The supported regions are `App`, `QueryBox`, `ResultItemActive`,
`ActionContainer`, `Preview`, and `Toolbar`. Each accepts the same optional
`Background`, `Frame`, and `Decorations` declarations. The generic preview shell
is supported; embedded web/native content and specialized previews still own
their inner rendering.

The surface fill or material draws first, followed by the image `Background`,
WoxView background, image `Frame` and `Decorations`, borders, interactive
contents and WoxView foreground. Keep motion behind text unless the effect
needs to pass in front of it. Images do not introduce
hit targets. Transparent image pixels reveal the underlying fill; they do not
erase it. Author a transparent App background and custom chrome explicitly when
needed. AppBorder fields still disable the OS material as before. Native
arbitrary-shape input regions are not part of this extension.

`Background` and `Frame` accept these modes:

| Mode        | Geometry                                                                                             |
| ----------- | ---------------------------------------------------------------------------------------------------- |
| `stretch`   | Scale the image to the surface bounds.                                                               |
| `tile`      | Repeat at `Size` logical units; if absent, use the image's pixel dimensions as logical units.        |
| `nineSlice` | Cut at `Slice` source pixels, draw borders at `Insets` logical units, stretch the remaining regions. |

Stretch and tiled images follow the surface corner radius. Nine-slice images
retain their authored alpha silhouette; put rounded corners in the asset.
Four corners retain their destination size unless the surface is too small,
in which case opposing borders shrink proportionally. A frame's center is
also drawn, so use a transparent center when only an outline is wanted.
Tiled backgrounds retain only their latest raster size, at the active display's
physical pixel density, capped by the asset's authored density. Moving between
displays rebuilds this cache; `Size` remains in logical units. The limit is 16
megapixels per background; larger requests use the existing color fallback.
Nine-slice textures are likewise derived at display density from the shared
decoded source: borders and repeated tiles are downsampled to their logical
size times the display scale (never upsampled), while an axis that stretches
to the surface keeps its source pixels. Only the latest display scale is
cached per surface.
Reuse the same `Source` for shared textures: decoded pixels are shared across
surfaces, while each surface keeps its own size cache. PNG file size is not its
memory cost: decoded RGBA uses roughly width × height × 4 bytes, plus raster
and native renderer caches. Use reasonably sized texture tiles.

Decorations require `Source`, `Anchor`, and a positive logical `Size`; `Offset`
defaults to zero. Anchors are `topLeft`, `topCenter`, `topRight`, `centerLeft`,
`center`, `centerRight`, `bottomLeft`, `bottomCenter`, and `bottomRight`.
Offsets are in logical units and decorations stay clipped to their owner.
Image `Decorations` are static and do not change control layout. For animation, use [WoxView](#woxview-artwork-and-motion).

Only `App` accepts `ContentInsets`. These add to the existing uniform
`AppContentInset`, outside the inner content panel and existing `AppPadding`.
They reserve space for the entire launcher body, including the Toolbar and
Action Panel. Frame insets do not implicitly add layout padding.

Platform and variant `Surfaces` objects merge **by region**. A supplied region
replaces that region's whole declaration; omitted regions inherit. Set a region
to `null` to remove it, or `Surfaces: null` to remove every inherited surface.
Existing scalar platform override semantics are unchanged.

```json
{
  "windows": {"Surfaces": {"Toolbar": null}},
  "linux": {"Surfaces": null}
}
```

There is no separate package format version; the schema version belongs to
`theme.json`.

Floating overlays (text notifications, tooltips, image preview, timer, dictation,
and permission prompts) are not the launcher window. When `Surfaces` uses an
image, set `OverlayBackgroundColor` and `OverlayFontColor` explicitly.
Image-backed themes usually leave `AppBackgroundColor` transparent so the frame
asset is the window; overlays have no frame, so that transparent color lets the
desktop show through and the text becomes unreadable. Use an opaque fill that
matches the readable content surface, and a text color that contrasts with it.
Do not copy the transparent window color. Omitted overlay colors follow the
effective `AppBackgroundColor` and `ActionItemFontColor`, which is correct only
for themes whose window fill is already a readable wash. These fields do not
recolor the launcher, Notes, or WebView windows. Authoring them requires Wox
2.4.5.

## Author the document

### Localized name and description

Schema v2 supports optional inline `I18n`, using the same locale-to-key map as
plugin.json. Set `ThemeName` and `Description` to `i18n:` keys:

```json
{
  "ThemeName": "i18n:theme_name",
  "Description": "i18n:theme_description",
  "I18n": {
    "en_US": {"theme_name": "Ming", "theme_description": "An imperial red and gold theme."},
    "zh_CN": {"theme_name": "明", "theme_description": "朱红与金黄的皇家主题。"}
  }
}
```

Provide `en_US` as fallback, plus the intended languages (`zh_CN`, `ru_RU`,
`pt_BR`, `ko_KR`, `ja_JP`). Missing translations fall back to English, then
Wox's built-in translations, then the original key. Literal text stays literal.
Translations are resolved for display and search; saved JSON retains the keys
and translation map. `I18n` belongs at the root, not in platform overrides.
This extension uses schema 2 and requires Wox 2.4.4. Theme translations currently
use inline `I18n`; separate `lang/` files are not loaded.

A minimal v2 document looks like this; replace the sample ID and name:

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

The three base colors, ID, and name are required. Explicitly declare schema 2. Set `MinWoxVersion` to the release supporting the features used; check current built-ins rather than lowering the floor to make installation succeed. `Version` is the theme's own version, separate from schema and minimum Wox versions. Include truthful author, description, and URL metadata when available. Do not mark a custom theme as system-installed. Automatic appearance themes use `IsAutoAppearance`, `DarkThemeId`, and `LightThemeId`; their required base colors still provide a fallback.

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

## Default window shape and transparency

Unless the user explicitly requests a custom app outline or window corners, omit `AppBorderColor`, `AppBorderWidth`, and `AppBorderRadius` at the root and all platform/variant levels. Do not infer a custom window outline or radius from a reference screenshot or a general request for a rounded visual style. Keep the system/default window shape and use a slightly translucent `AppBackgroundColor` by default (for example, alpha 0.90).

If the user explicitly requests a custom app outline or window corners, author the requested `AppBorder*` fields and default `AppBackgroundColor` to fully opaque (alpha 1). An explicit request for transparency or opacity overrides that default. QueryBox, result, preview, and Action Panel corner settings do not count as a request for custom window chrome. Toolbar and Action Panel may retain modest in-app translucency in either case.

These are theme-authoring defaults, not changes to schema parsing. Apply them when creating themes or when the user asks to restyle an existing theme; do not silently rewrite other existing themes. Keep `BaseBackgroundColor` independent when an explicit app background override is sufficient, so changing window alpha does not unintentionally change every derived surface.

## Design the surfaces together

Start with background, text, and accent roles. Most optional colors derive from these roles. Some inherit another surface color, as described below. Base alpha also affects derived colors. Consult the resolver for exact defaults.

- For translucent themes, consider app, query, Action Panel, action query, preview, and toolbar backgrounds together. An opaque surface can hide translucency beneath it; layered alpha and native materials affect the final appearance.
- V2 `AppContentInset` reserves a uniform logical inset around the entire launcher content, including the toolbar, previews, and floating panels. `AppContentBackgroundColor` paints the inner panel and `AppContentBorderRadius` rounds its background. Defaults are 0, transparent, and 0, preserving existing themes. These fields do not select custom window chrome: use a translucent `AppBackgroundColor` and omit `AppBorder*` to expose a native-material rim. Existing `AppPadding*` remains spacing inside the content panel. Child surfaces retain their own corner styles; the toolbar follows the panel's bottom corners.
- Floating overlays use `OverlayBackgroundColor` and `OverlayFontColor`. Omitted values follow the effective `AppBackgroundColor` and `ActionItemFontColor`. They do not change the launcher, Notes, or WebView windows. Image-backed themes must set both explicitly; see Image-backed themes.
- Set `ResultContainerPaddingTop` and `ResultContainerPaddingBottom` to the same value, normally 8, so the result list matches the built-in themes. The schema default is top 8 and bottom 0, so write both fields explicitly; omitting the bottom padding does not produce a matching gutter. Keep left and right at 0 unless a side inset is part of the design. Leave an existing theme's values unchanged unless that spacing is being authored.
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

Inspect the draft in the theme editor’s widget preview, then check idle, hovered, and selected cards on the launcher homepage. Hover and selection use the corresponding result-row backgrounds. The layout preview in Settings → UI → Widgets → Manage widgets always uses the bundled Wox Glass palette.

## Explain the custom-chrome tradeoff

When creating, editing, or recommending a theme that authors any of `AppBorderColor`, `AppBorderWidth`, or `AppBorderRadius`, explicitly tell the user that this disables system window material on every platform (Acrylic, Liquid Glass, Linux compositor blur). The native window switches to transparent composition; theme-color alpha controls ordinary window transparency. This does not disable Wox's own in-app frosted-glass surfaces. Include this limitation in the delivery message, not only in JSON or internal notes.

Toolbar and Action Panel retain their application-rendered frosted-glass transparency independently of the native window material. When designing custom-chrome themes, consider modest transparency in `ToolbarBackgroundColor` and `ActionContainerBackgroundColor` (for example, alpha around 0.88–0.90), while keeping text readable. Do not make these surfaces opaque merely because custom window chrome is enabled. An opaque `AppBackgroundColor` can remain intentional: these panels reveal or blur underlying app content, not the desktop through that opaque background.

An explicit zero (`AppBorderWidth: 0` or `AppBorderRadius: 0`) also selects this path. To restore system material, omit all three fields. A child platform or variant can restore material after a parent outline by setting those fields to `null`; that clears the inherited chrome instead of painting a square window. Assigning a default-looking number does not restore the material. Background colors still need alpha below 1 to reveal anything underneath.

Suggested user-facing wording: “主题只要设置了 AppBorderColor、AppBorderWidth 或 AppBorderRadius 中的任意一项，所有平台都不会再使用系统窗口材质（Windows Acrylic、macOS Liquid Glass、Linux 合成器模糊）。窗口改用普通透明合成，透明程度由主题颜色的 Alpha 决定。Toolbar 和 Action Panel 的应用内磨玻璃效果仍保留，可以适度保留透明度。若要恢复系统材质，需要移除这三项配置。子级平台或变体可以把这三项设为 null，用来取消父级圆角/描边并重新打开系统材质。”

When `AppBorderRadius` is 0 at the root or on `macos`, including an explicit request for square window corners, also tell the user about the macOS window-shape limit in that same delivery message. Do not attach this warning to a positive radius, or to square result, query, preview, or Action Panel corners.

Suggested user-facing wording: “在 macOS 上，启动器窗口外形和阴影仍由系统标题栏窗口决定。AppBorderRadius 设为 0 只会让 Wox 按直角绘制内容，系统仍会把窗口裁成圆角，无法得到完全直角。”

## Platform overrides and compatibility

Resolution order is root authored values, then `windows`/`macos`/`linux`, then that platform's matching `variants` entry, then defaults. Read `theme_platform.go` for supported variant names. Omitted platform fields inherit the parent. JSON `null` on a platform or variant clears the inherited value so the schema default applies; this is how Hyprland can keep compositor blur after a shared Linux `AppBorderRadius`. Base colors may be overridden so dependent defaults derive from the effective palette. All platform variants are validated, including inactive ones.

Preserve authored values and platform nodes when editing or saving. Never flatten a resolved platform theme into the source document. When explicitly converting v1, retain its effective appearance with explicit v2 overrides where defaults differ; verify zero values, aliases, and legacy contextual color behavior rather than only changing `SchemaVersion`.

## Deliver and check

For local debugging, use the user's requested path or the normal user theme directory `~/.wox/wox-user/themes/`. Deliver `<ThemeId>.json` for any self-contained theme, including WoxView scenes without image files. If any layer uses image files, including WoxView `image` or `sprite` nodes, deliver a `.wox-theme` package containing root `theme.json` and its assets. Installed packages live under `<ThemeId>/`. Do not overwrite an unrelated theme or publish to the store as part of local authoring.

Validate JSON and use Wox's actual parser/resolver to check fields, colors, platform nodes, and version compatibility. Existing checks live in `wox.core/common/theme_v2_test.go` and `theme_document_test.go`; for changes to parsing run `go test -tags 'sqlite_fts5,wox_automation' ./common` from `wox.core`. That suite validates the implementation, not an arbitrary new file: load the authored file through Wox or a focused parser check as well.

When a running preview is available, compare the empty query above widgets with
a long query at narrow, default and wide widths. Check that the input still draws
the eye. Open the Action Panel with short and scrolling lists, move selection and
filter to no matches. Check for overlap during motion and with reduced motion.
Inspect selected/hovered results, keycaps, toolbar, preview/tags and Glance. Compare transparency on light and dark desktops. Report native material behavior only on platforms you observed.

Resource-backed themes are local-only for now: Cloud Sync skips their install, update, deletion, and snapshot payloads. Ordinary JSON themes continue to sync. Share image themes using the `.wox-theme` file.

## Resizable frames: stretch versus repeat

Schema v2 nine-slice images accept optional `"Repeat": {"X": "tile", "Y": "stretch"}`.
Each omitted axis defaults to `stretch`; accepted values are `stretch` and `tile`.
`Repeat` is invalid on whole-image `stretch` or `tile` modes. Existing declarations are unchanged.

Corners retain their authored logical Insets. X controls the top/bottom middle strips;
Y controls the left/right middle strips. The center follows both axes. Tiling starts
at the left/top of each slice; the final partial tile is clipped, never squeezed.
Top/bottom tile width equals source strip width multiplied by actual logical strip
height divided by source strip height. Left/right tile height uses the corresponding
width ratio. The center uses the first positive Insets/Slice ratio in Top, Bottom,
Left, Right order (or 1 if all are zero). Keep these ratios consistent for a uniform
material density. DPI is applied by the renderer; do not multiply Insets by display scale.
Very small windows shrink opposing borders proportionally. A pathological slice that
would require more than 4096 tile draws falls back to stretching that slice; avoid tiny
repeat units and verify the maximum supported window size.

When adapting an existing raster frame, stretch uniform strips, tile repeated
motifs and keep isolated emblems in fixed-size `Decorations`.
Nine-slice does not turn an arbitrary illustration into a seamless material. The full
middle strip is the repeat unit: its two ends must match in height, color, lighting,
alpha and motif phase. Do not include isolated statues in it. Keep curved-to-straight
transitions entirely within fixed corner slices; put cut lines only in straight,
regular sections and preserve tangent continuity. Corners and adjacent strips need
matching scale as well as matching pixels. Inspect the join at both ends, not only
repeat-to-repeat seams. A clipped final motif can meet the far corner at a different
phase; prefer a neutral join or a fixed decorative cap where this would be visible.

For an irregular Action/About panel with a supplied image frame, set ActionContainerBackgroundColor and its border
color to transparent, remove the separate rectangular Background image, and provide
an opaque interior inside a transparent-exterior Frame. This also skips the rectangular
floating material. Leave padding for the ornaments. App ContentInsets reserve draggable
outer chrome; controls remain inside the reserved content bounds.

Verify minimum, default and wide launcher widths, short and tall result lists, fractional
DPI (125%, 150%), fixed crest proportions, partial tiles, alpha silhouette, and Action/
About content clearance. Check the actual rendered UI before claiming seamless joins;
image generation and parser validation alone cannot establish that.
