Due to the GO's cyclic reference limitation, some common type definitions are defined in this package

## Image conversion

Keep SVG artwork as a `WoxImage` until a surface needs pixels. The icon
conversion paths preserve inline SVG, SVG data URIs and local SVG files.
`MaterializeURLImage` caches the original bytes and recognizes extensionless
SVG downloads. `LocalSource` performs cache-only resolution. Neither operation
creates a PNG thumbnail for SVG artwork.

For bitmap outputs, `WoxImageRenderOptions.PixelWidth` and `PixelHeight` specify
physical pixels. A single dimension preserves the intrinsic aspect ratio. Without
a target, SVG exports use absolute document dimensions or the viewBox, capped
at 4096 pixels on the longest side. Explicit requests are limited to 16384 pixels
per axis and 16 megapixels. Raster input keeps its existing dimensions.

`WoxImage.ToImageWithOptions` lets raster consumers supply the surface appearance
and disable remote fetches. Explicit `var(--wox-theme-icon-color)` paints resolve
to white in dark appearances and black in light appearances; fixed paints and
SVG `currentColor` retain their authored meaning. SVG conversion errors return
a nil `image.Image`, so optional icons can safely fall back without hiding a nil
`*image.RGBA` inside the interface. Existing conversion methods keep their remote
fetch behavior and default to the light icon color.

File Search's `filetypeicon` is a core-only lazy source keyed by extension.
It is held in the backend's lazy image store and resolved to an absolute image
before rendering; it is not an additional SDK image type. With `AllowLazy`, type
sources are deferred at list and grid sizes. Per-file artwork and thumbnail
sources retain their own identities. Native extraction, like remote downloads,
runs outside the plugin artifact lock, with generation checks before and after
resolution so stale work cannot publish into a new plugin cache generation.
On a cold miss, transparent padding is cropped in memory and the resized PNG is
cached under the original source key. Older intermediate crops remain readable.
Type icons first probe the completed direct-resize and crop-then-resize artifacts
using the versioned native PNG path without accessing that source. A surviving
final file is reusable even after the source or intermediate crop is removed.
Only a miss performs native lookup. Generic fallback paths remain separate from
successful per-type paths, preserving the native negative-cache retry policy.
Per-file icons retain their source-mtime validation and normal resolution path.

## Status colors

`SuccessColor`, `WarningColor`, `WarningTextColor`, and `ErrorColor` are optional
theme colors for custom/plugin surfaces in both schema versions. `WarningColor`
is a badge/background fill, paired with the `WarningTextColor` foreground.
Unspecified values use `Theme.StatusColors` defaults for the receiving surface's
appearance. Dark defaults preserve the previous plugin-window palette; light
defaults use darker success/error foregrounds. Explicit transparent colors are
preserved. Settings retains its independent fixed palette.

Schema v2 validates these fields, supports normal platform/variant inheritance,
and lets a null override restore the default. Saving preserves authored values
and never materializes fallback colors into the theme document. Overlay adapters
consume this shared palette instead of maintaining feature-local status colors.

## Result tail tags

Schema v2 supports five optional properties for labels at the right of a
launcher result. Wox Glass uses the following values.

```json
{
  "ResultItemTailBackgroundColor": "#FFFFFF0D",
  "ResultItemActiveTailBackgroundColor": "#FFFFFF0B",
  "ResultItemTailBorderRadius": 5,
  "ResultItemTailPaddingHorizontal": 6,
  "ResultItemTailPaddingVertical": 2
}
```

The normal and selected backgrounds default independently to the corresponding
tail text RGB with alpha 13/255 and 24/255. Use `transparent` to remove a fill.
Success, warning and danger tags retain their status colors.

Geometry uses non-negative integers in logical units before interface scaling.
The legacy defaults are radius 4, horizontal padding 7 per side, and vertical
padding 4 above and below a 14-unit line. Zero is a valid override. Selection
keeps the same geometry. Wox limits large values to fit the available space.

## Theme variants

Theme overrides resolve before schema defaults: root → operating system → matching
OS/desktop variant → available capabilities nested under that variant.
Windows variants are `win10` and `win11`; Linux desktop variants are `hyprland`,
`kde`, and `gnome`. Unknown desktops use the shared `linux` fields.

```json
"linux": {
  "AppBorderRadius": 8,
  "variants": {
    "kde": {
      "backgroundBlur": {
        "AppBackgroundColor": "#16161A84",
        "AppBorderRadius": 8
      }
    },
    "hyprland": {
      "backgroundBlur": {
        "AppBackgroundColor": "#16161AA0",
        "AppBorderRadius": 8
      }
    }
  }
}
```

The capability sits directly under the desktop (`linux.variants.kde.backgroundBlur`),
without another `variants` wrapper. `backgroundBlur` is selected only when the native runtime exposes backdrop material.
On Linux this requires `ext-background-effect-v1` with the blur capability; a theme
cannot force protocol support. Desktop siblings never inherit one another's
capability styles. Omitted fields inherit; JSON `null` clears an inherited field
and restores its schema default. Inactive nested variants are validated and kept
when editing, saving, packaging, and syncing a theme.

Linux blur follows the authored rounded outline in surface-local logical units.
Without blur support, translucent window washes become opaque. Fully transparent
image-theme windows opt out of blur so their clear margins remain clear. Windows
and macOS retain their existing custom-outline material behavior.


## Toolbar backdrop controls (schema v2, Wox 2.4.5+)

`ToolbarBlurSigma` controls the local toolbar blur in logical units (0–64, default
12). Zero removes spatial blur; brightness and saturation can still adjust the
sampled pixels. `ToolbarBlurBrightness` and `ToolbarBlurSaturation` accept 0–2 and
default to 1. Brightness 0 produces black RGB; saturation 0 produces grayscale.
These multipliers adjust the platform's existing material result, preserving its
alpha. `ToolbarBackgroundColor` remains a separate tint and can be fully transparent.
Opaque tint hides the backdrop and skips its processing. Renderer fallbacks without
backdrop sampling retain the existing tint-only behavior.

All three controls accept decimals and the same platform/desktop overrides as
other v2 fields. Omission inherits; `null` restores the native default. Example:

```json
"linux": {
  "variants": {
    "kde": {
      "backgroundBlur": {
        "ToolbarBackgroundColor": "#00000000",
        "ToolbarBlurSigma": 4,
        "ToolbarBlurBrightness": 0.8,
        "ToolbarBlurSaturation": 0.5
      }
    }
  }
}
```

These settings affect Wox's local toolbar material, not the desktop compositor's
whole-window blur. The editor and launcher preview use the same controls. The
internal `Container.Floating` flag remains necessary: ordinary containers and the
content inside an already-blurred rounded toolbar must not add another blur pass.

Capability overrides and toolbar backdrop controls require Wox 2.4.5. The theme
editor raises `MinWoxVersion` on drafts using these features, including inactive
platform overrides, while preserving higher requirements and the loaded source.
