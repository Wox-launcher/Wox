## Image-backed themes

Use this section for existing packages or artwork that needs an image file.
Reuse the smallest suitable asset and avoid full-window raster layers for
details that occupy only a small area.

Wox 2.4.4 adds optional image surfaces to schema 2. Existing v1/v2 JSON files,
color defaults, window materials, and Action Panel placement are unchanged.
Image surfaces alone require Wox 2.4.4. Use the highest minimum required by
all features in the theme, including [WoxView](woxview.md).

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
When editing a package, retain image declarations and referenced assets.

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
Image `Decorations` are static and do not change control layout. For animation, use [WoxView](woxview.md).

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
