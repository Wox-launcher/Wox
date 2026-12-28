# WoxView theme layers

WoxView theme layers require Wox 2.5.5 or later. Set the root
`MinWoxVersion` to at least `"2.5.5"` even for static artwork or a layer
defined only in a platform override. Keep any higher minimum.

[Wox Moonwake](testdata/moonwake.json) is a test-only Theme v2 fixture.
It covers all six surfaces and a 136-unit top decoration. Its lighthouse
and moon anchor opposite ends of the window. The boat moves in a centered
stack, so resizing keeps it between the headlands. Nested timelines separate
its horizontal travel from pitching and bobbing. During search the harbor
stays at full opacity and keeps moving at the same target frame rate.
Meteors cross the sky every 9–28 seconds. A dolphin attempts a jump
every 15–40 seconds in open water on either side of the sailboat. The jump,
waterline clip and splashes share one position and direction. A 164-unit
central gap protects the boat's path. The jump is skipped below 608 logical
units of scene width. Typing and clearing leave both clocks running.
Inside the query box, a turtle makes a 16-second round trip. Three flipper
strokes lead into a glide, then the turtle banks and turns toward the viewer.
Bubbles rise independently from each breath. Typing and clearing the query
preserve the turtle's brightness and swimming rhythm. It hides when there
is too little space beside the text.

The reflection in `App.WoxView.TopDecoration`
and the rays in `App.WoxView.Background` share the same offset from the right edge
and meet at the waterline. The query box and selected row use translucent
fills so the rays stay continuous as the selection moves. The gold fades
to teal with depth, with small highlights on the shoal and reef.
The standalone foreground particle field fades and pauses during search.
Selection changes only brighten a thin reflection along the lower edge for
175 ms. The action panel has its own entrance timeline. A small submarine
arrives, lights its portholes and releases bubbles. The header settles within
600 ms, leaving the commands still. A jellyfish drifts into the preview.
The toolbar's shoal swims above coral in the space between the controls.
The same layer adds a short dart every 12–26 seconds while it fits.
The kelp bends at its tips using `morph-path` with timeline progress. Fixed
silhouettes use `path`. All artwork uses WoxView nodes, with no packaged assets.

[Signal](testdata/signal-theme.json) is an independent example with a static
accent and a pulsing waveform. It also shows independent focus behavior for
the selected row's two layers.

[Wox Rain](testdata/rain.json) is a smaller test-only example.
It uses no external images. Its near streaks fade and pause while the user types.
Clearing the query resumes the same field and plays a single toolbar ripple if
the toolbar is mounted.

## Add motion to a surface

Add `WoxView` directly to a surface in `Surfaces`. Each surface accepts
`Background` and `Foreground` independently. For example, this is a complete
single-file theme with two layers.

```json
{
  "SchemaVersion": 2,
  "MinWoxVersion": "2.5.5",
  "ThemeId": "example.blue-drift",
  "ThemeName": "Blue Drift",
  "BaseBackgroundColor": "#102130",
  "BaseTextColor": "#EAF5FF",
  "BaseAccentColor": "#8EDCEC",
  "Surfaces": {
    "App": {
      "WoxView": {
        "Background": {
          "View": {"version":1,"root":{"type":"particles","props":{
            "density":1.5,"maxCount":80,"velocity":{"x":8,"y":-14},
            "thickness":3,"color":"#A1DDFF60","seed":12
          }}},
          "States": {
            "Searching":{"Opacity":0.2,"Paused":true,"TransitionMs":120},
            "Idle":{"TransitionMs":180}
          }
        },
        "Foreground": {
          "Triggers": {
            "OnClear": {"version":1,"root":{"type":"view","props":{
              "style":{"width":40,"height":2,"backgroundColor":"$accent"},
              "timeline":{"duration":300,"keyframes":[
                {"at":0,"translateX":36,"translateY":8,"opacity":1},
                {"at":300,"translateX":76,"translateY":8,"opacity":0}
              ]}
            }}}
          }
        }
      }
    }
  }
}
```

| Surface | Paint bounds |
| --- | --- |
| `App` | The whole rounded launcher including content insets. Foreground is above the toolbar and below native web content, action panels and dialogs. Fullscreen and preview-only content skip this foreground. |
| `QueryBox` | The input box, excluding its margin and separator. A layer can opt into the free space after the query with `MinFreeWidth`. |
| `ResultItemActive` | The selected row or ordinary grid cell. A new selection starts a fresh playback. By default, opening the action panel keeps the background at 55% opacity and hides the foreground. Use `States.Inactive` per layer to override that behavior. Full-bleed cells keep their native highlight. |
| `ActionContainer` | The action panel, clipped to its corners. Its timelines restart when it opens. |
| `Preview` | The preview card body, excluding tags and full-bleed content. |
| `Toolbar` | The visible toolbar, even if its rounded background extends upward. A layer can opt into the free space between controls with `MinFreeWidth`. |

The existing image `Background` paints first, followed by the WoxView
background, image `Frame` and `Decorations`, interactive contents and WoxView
foreground. Existing insets and hit targets remain unchanged. A platform or
variant replaces the complete surface. Use `null` to remove an inherited one.

On `QueryBox` and `Toolbar`, set `MinFreeWidth` on either WoxView background
or foreground to a positive integer in logical units. Each layer positions its
contents relative to the free span, including any triggers.

For a fixed-width decoration, add `"PreferCenter": true` alongside a positive
`MinFreeWidth`. This centers a canvas of that width on the entire surface.
When a control encroaches on the canvas, it moves just far enough to fit
between the controls. The same placement applies to triggers. By default
the canvas fills the free span.

- `QueryBox` leaves room for the widest line, caret, IME composition, inline
  hints, scrollbar and trailing controls. Moonwake uses `"MinFreeWidth": 140`
  to fit the entire patrol, including turns and bubbles, in the rightmost
  140 logical units of that span.
- `Toolbar` accounts for status, icons, progress, shortcuts, actions and
  padding. Moonwake uses `"MinFreeWidth": 216` and `"PreferCenter": true`
  for its 200-unit reef. The reef stays centered on the toolbar as action
  labels change, with at least eight units of clearance on each side.

Below the threshold the layer stops, drops pending events and draws nothing
until it fits again. It never reserves space or shortens a label. Zero or
omission keeps the full width, so a divider can span the toolbar independently
of the reef.

Only `App.WoxView.TopDecoration` extends outside the launcher. It accepts
the same fields plus a required integer `Height` in 1–256 logical units.
Its bottom edge is attached to the main launcher. Dragging anywhere in
the visible strip with the primary mouse button moves the launcher.
Seasonal effects remain click-through. Insufficient room clips
the top of the scene. The first visible frame starts the animation. A preview
renders the accessory inside the card. An active WoxView theme suspends seasonal
decorations even if all its layers are static. The saved preference is preserved.

## Playback

- `View` is a persistent [WoxView document](../woxview/README.md).
  `States` requires a `View`. Both `Idle` and `Searching` default to
  `Opacity` 1, `Paused` false and `TransitionMs` 0. Opacity is 0–1 and a
  transition may take 0–2000 ms. Opacity applies once to the complete
  steady layer, including any overlapping particles. Pausing freezes the
  clock after the fade. An immediate pause captures the current playback
  position even between native compositor updates.
- `Searching` means query text or an IME composition is present. Nodes cannot
  access query text, results or callbacks. A prefilled query starts in its
  target state. Clearing the last text or cancelling the last composition
  while visible fires `OnClear` once.
- `ResultItemActive` alone accepts `States.Inactive`. While the action panel
  owns focus, this state takes precedence over `Idle` and `Searching` for
  the configured layer. It uses the same defaults as those states. For example,
  `"Inactive": {"Opacity": 0.35, "Paused": true, "TransitionMs": 150}`
  fades a foreground before freezing it. Focus returning to the same row
  resumes the current query state without restarting the animation. Omitting
  `Inactive` preserves the default behavior separately for each layer.
- Editor previews use the visible sample query for state changes. Clearing
  the sample can fire `OnClear`. The preview pane uses the same bound
  background and foreground as the other surfaces.
- `Triggers.OnShow` runs on a fresh opening. Focus changes, selection changes and
  switching themes do not replay it. Each trigger is a separate document with
  a required finite root `timeline` starting at zero, unpaused and non-looping.
  Its lifetime includes all child animations. One event at a time can draw
  over the steady tree. Explicit events replace it without changing the steady clock.
  A layer may supply triggers alone. On macOS, a compatible top decoration
  can play a trigger in a second native layer above the steady scene.
  The host wakes at the end to remove it and release its image budget.
  A mirrored placement or an unsupported drawing uses ordinary painting.
- Reduced motion holds the steady first frame, switches opacity immediately
  and skips triggers. Hiding or replacing a theme cancels pending frames.
- Host-rendered timelines, particles, transitions and triggers target 60 fps
  in both the launcher and the theme preview. Typing, IME composition,
  toolbar blur and surface area do not change the target. Actual frame
  delivery depends on rendering cost. Slower sprite clips keep their authored
  frame times and static layers do not request continuous repaints.
  Continuous layers within a window share one next frame deadline. A layer
  mounted mid-frame keeps its own start time and joins the pending update.
- A tree whose timelines only change position, scale, rotation or opacity
  can reuse its layout. In host paint, particle fields, sprite clips and
  morph progress use time-dependent builders. The painter expires retained layouts
  before sweeping unused images, and rebuilds them for size, display scale
  or control theme changes.
- On macOS, `TopDecoration` and the backgrounds of `App`, `QueryBox`,
  `ResultItemActive` and `Toolbar` can play these channels in Core Animation.
  A selected row can fade in once beneath its text and icons. A new
  selection restarts the timeline even at the same position. Partially
  clipped rows use ordinary painting during scrolling.
  On macOS 12 and later, long repeating timelines and one-shot fades
  without geometry changes prefer 60 Hz with room for higher refresh.
  Short loops, fast translations and one-shot motion keep the system default. The hint is independent of typing,
  window size and search state. Keyframe times and playback are unchanged.
  The same compositor supports `morph-path` progress between two outlines.
  Additional outlines use the host's cubic interpolation. A meter with an
  animated fill or a dial with a moving needle can run without periodic
  host updates. No opt-in or theme format change is required.
- A static `App` background can also move below the raster plane on macOS
  when the selected row has a compositable background. This allows a
  translucent selection to animate over the window artwork without
  redrawing the entire list. Use one non-repeating `drawing` in a plain
  `stack`. Its placement follows the window size. An eligible repeating
  background can use its own plane even without an animated selection.
- Each eligible surface retains its own layout, playback start and image
  reservation. A query or toolbar decoration still follows its measured
  free space. Text, controls and in-window triggers paint above it. Pauses,
  state fades, overlapping translucent surfaces, floating panels, sampled backgrounds,
  previews and unsupported commands use normal painting. So do Windows
  and Linux for these timelines. Switching paths keeps elapsed time.
  Texture filtering and outline antialiasing can change edge pixels.
- Translucent toolbars that blur, brighten, darken or change saturation
  need the earlier artwork in the same raster plane. This also applies
  to floating panels and visible decorations with `style.floating`.
  On macOS an unobstructed rectangular gap between toolbar controls can
  play its decoration above that plane. Only the portion covered by an
  opaque divider or window outline is clipped. Content insets can already
  clear the outline. Overlapping translucent strokes, active triggers
  and overlapping artwork restore normal painting. Sprite clips with
  integral source cells can animate the atlas crop independently of the
  parent's motion. Flipped or paused sprites use the host renderer.
- A plain `path` in a composited scene stays vector even when its parent
  moves. Its outline uses the measured box and does not need an image
  cache reservation. If the tree exceeds the native item or segment budget,
  Wox retries with the same raster batching used for ordinary painting.
  Adjacent fixed-position paths in a `stack` can share a 2× bitmap. Paths
  with all four insets set to zero can also share an authored sampling
  grid when their dimensions match. Resizing scales the combined texture.
  The active theme can keep up to 4 MiB of this artwork across hides,
  prioritizing the top scene's raster retry. Cached pixels still count
  against the shared image budget. Playback starts afresh on show. Sparse,
  very narrow or individually transformed paths keep separate rasters.
  Group compositing may change antialiasing at edges.
- During the first presentation, up to three workers can rasterize static
  `drawing` nodes. Visible surfaces enter the queue in a fixed order from
  the main surface and top decoration through the query box, selection,
  toolbar, preview and action panel. A `MinFreeWidth` larger than the
  content width skips prefetch. Actual control widths are measured later.
  The host only takes a complete result matching the palette
  and raster density. A miss uses synchronous rendering. The speculative
  queue holds up to 64 jobs with a 4 MiB output cap and uses at most half the free
  theme budget. Unclaimed results expire after two seconds, even if no
  later paint requests a texture. Memory pressure suppresses prefetch and
  warm retention.
  The launcher's ten-second idle trim also releases retained artwork.
- For pixel art, group adjacent marks of one color into `rects` drawing
  items. Horizontal or vertical runs are usually smaller than individual
  pixels. A canvas containing only these items on a half-unit grid can
  store each coordinate in two bytes. Other coordinates retain their
  original precision. Keep moving parts separate. On software playback, equal poses
  with a one-millisecond change at the next integral key time allow the
  host to sleep through the hold. A simultaneous fade or translation
  still uses its earlier sampling deadline.
- A canvas made entirely of solid `circle` fills stores the centers, radii,
  colors and bounds together. The rasterizer scales one shared unit
  circle for each dot. Overlaps keep their paint order and the same drawing
  limits apply. Patterns and strokes retain their own paths.
- A large non-repeating drawing pinned to all four edges can reuse a
  filtered image at the destination pixel size, for example when a
  selection moves between rows. Each node keeps just its last fitted
  size per density. Fractional extents, extreme stretches and insufficient
  headroom use the original raster. Filtering can change edge pixels.
  On macOS, large immutable RGBA layers can also share one IOSurface
  between presentations. Atlas animations retain their existing storage.
- For textured backgrounds, use a single repeating `drawing` pinned to all
  four edges of a plain `stack`. The drawing can set `style.color` for its
  default ink. A root drawing keeps its own canvas size. On macOS,
  integer-pixel periods can share
  one texture across Core Animation replicas. Floating materials need
  access to the original pixels, so avoid blur on an opaque paper surface.
  Windows and Linux use the shared raster and snap each repeat to pixels.
  Retained renderers can restrict a repaint to changed text, highlights
  and clips. Plane changes and incomplete frames retain the normal damage
  handling. Windows also accounts for the preceding swap-chain buffer.
- Inside an animated scene on macOS, a repeating drawing can also move
  with its parent. The compositor clips the last row and column to the
  measured drawing bounds. A resize updates this clip. Keep the local
  origin and the tile period on whole physical pixels. Fractional periods
  or origins, unsupported clips and more than 4,096 replicas across the
  scene use regular painting. A standalone full-surface tile can still
  reuse its recording across resizes.
- A standalone, unstyled full-window `particles` field can move between
  host frames using Core Animation on macOS, DirectComposition on Windows
  or hardware OpenGL on Linux. Wox samples the same seeded positions and
  velocities, including particles about to enter the window. The background
  needs a matching base fill. The foreground stays on the normal paint path
  while a panel or dialog is above it. On macOS, the host can sample
  opacity during a fade while translation continues in Core Animation.
  The combined field fades independently of its base fill. A pause freezes
  the last pose at the end of the fade. Reduced motion, a paused node or
  zero velocity uses the initial pose. Each plane can reuse one frozen set
  of positions without a renewal timer. On other platforms, translucent
  fields, transitions and paused poses use ordinary painting. Clipped
  previews and unavailable acceleration also use ordinary painting.
  If the atlas does not fit the image budget, direct
  drawing preserves each particle's size and alpha variation. Near
  the visible limit, seeded slots wrap past the ink bounds. A resize can
  redistribute the dense field. Sparse fields use world coordinates. Each native batch can hold up
  to 256 placements including future arrivals. If it cannot fit, the field
  uses ordinary painting. Both paths respect the visible `maxCount`.
  An inset keeps foreground particles inside the app outline. An inner
  shadow requires ordinary foreground painting to preserve layer order.
  See [runtime details](../runtime/README.md#moving-sprite-planes).

## Ambient events

Use `Triggers.OnInterval` for recurring effects independent of query changes.
Each entry has a finite WoxView `View` and an inclusive delay range in whole
milliseconds (1,000–86,400,000). Use equal limits for a fixed interval.
The following layer fragment places a small glint at different points on
a preview card.

```json
{
  "Triggers": {
    "OnInterval": [{
      "MinIntervalMs": 5000,
      "MaxIntervalMs": 12000,
      "RandomPosition": {"Width": 8, "Height": 8, "Left": 12, "Right": 12, "Top": 8, "Bottom": 8},
      "View": {"version": 1, "root": {"type": "view", "props": {
        "style": {"width": 8, "height": 8, "borderRadius": 4, "backgroundColor": "#FFE8AB"},
        "timeline": {"duration": 480, "keyframes": [
          {"at": 0, "opacity": 0}, {"at": 160, "opacity": 1}, {"at": 480, "opacity": 0}
        ]}
      }}}
    }]
  }
}
```

Each entry samples its first delay when the layer first paints and a new delay
from each start. Entries share the layer's single event slot. If busy, the
earliest due entry waits for the slot. Missed repeats do not accumulate.
`OnClear` can interrupt an interval. Reduced motion skips all events.

Omit `RandomPosition` to use the entire layer. Otherwise `Width` and `Height`
define the positive size of a clipped canvas in logical units. Optional
nonnegative `Left`, `Right`, `Top` and `Bottom` insets default to zero.
`CenterGap` reserves a vertical strip of that width at the surface center.
If both sides fit, each has an equal chance. `RandomFlipX` defaults to false
and enables a 50% chance of mirroring the whole canvas horizontally.
Position and direction are sampled once per occurrence. Resizing remaps
the same samples to the new bounds. An effect that cannot fit skips the
rest of that occurrence. `MinFreeWidth` applies before this placement.

## Drawing and assets

Allowed nodes are `view`, `row`, `column`, `stack`, `grid`, `spacer`,
[`drawing`](../woxview/README.md#vector-drawings), [`path` and `morph-path`](../woxview/README.md#static-and-morphing-vector-paths), [`particles`](../woxview/README.md#particles), `image` and
`sprite`. Use layout, style, timeline and node-specific drawing properties.
Handlers, focus and accessibility attributes, interaction styles, text,
input regions and executable content are rejected. These layers paint passively.

Package images with `theme.json` using relative PNG or JPEG paths. The same
source can be reused across image surfaces, sprites and ordinary image nodes.
These two examples are node fragments.

```json
{"type":"image","props":{"source":{"imageType":"asset","imageData":"images/cloud.png"},"fit":"contain","style":{"width":84,"height":32}}}
```

```json
{"type":"sprite","props":{
  "source":{"imageType":"asset","imageData":"images/strip.png"},
  "columns":4,"rows":1,"clips":[{"name":"sway","frames":[0,1,2,3,2,1],"fps":6,"loop":true}],
  "clip":"sway","style":{"width":48,"height":48}
}}
```

A 192 × 48 strip gives four 48 × 48 source cells. Cell boundaries must be
integral pixels. Network, absolute, parent-relative, SVG and inline sources
are unavailable. Standalone plugin trees cannot request theme assets.

The UTF-8 document limit is 4 MiB and 5,000 nodes across authored branches.
Each tree is at most 64 nodes deep. Sum each steady tree's `maxCount` values
and its largest single trigger total across all active layers, including
the top. The maximum is 256. Package limits of 32 MiB and 16 × 2²⁰ source
pixels apply. A loaded WoxView surface set budgets 64 MiB for decoded RGBA
and derived rasters. Platform textures, compressed input and temporary buffers
are separate. See [performance measurements](../../performance/README.md).
