# Dynamic theme layers

Dynamic themes use WoxView layers or motion clips and require Theme Schema 3. Set the root
`MinWoxVersion` to at least `"2.5.5"` even for static artwork or a layer
defined only in a platform override. Keep any higher minimum.

[Wox Moonwake](testdata/moonwake.json) is a test-only Theme v3 fixture.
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

The reflection in `App.WoxView.OuterDecoration`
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
  "SchemaVersion": 3,
  "MinWoxVersion": "2.5.5",
  "ThemeId": "example.blue-drift",
  "ThemeName": "Blue Drift",
  "Base": {
    "BackgroundColor": "#102130",
    "TextColor": "#EAF5FF",
    "AccentColor": "#8EDCEC"
  },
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

## Exterior artwork

[Glacier Rim](testdata/glacier-rim.json) is a complete four-sided example. Anchor both ends of each axis inside a stack so a frame stretches with the launcher.

Use `Surfaces.App.WoxView.OuterDecoration` for one continuous canvas
around the launcher, including the corners. It accepts the same `View`,
`States` and `Triggers` as the other layers. For a draggable header, set
`"Insets": {"Top": 72}, "Draggable": true` alongside `View`. When only
Top is positive, the canvas is exactly the launcher width by 72 logical
units in this example. Its bottom edge follows the launcher's top edge.
Changing result height leaves the header and its animations untouched.
For a scene across multiple edges, use one drawing as shown below.

```json
{
  "OuterDecoration": {
    "Insets": { "Top": 32, "Right": 12, "Bottom": 16, "Left": 12 },
    "View": {
      "version": 1,
      "root": {
        "type": "stack",
        "children": [{
          "type": "view",
          "props": { "style": {
            "left": 0, "top": 0, "right": 0, "bottom": 0,
            "backgroundColor": "#6298B333", "borderRadius": 18
          } }
        }]
      }
    }
  }
}
```

Each inset is an integer from 0 to 256 logical units. Omitted sides use zero.
At least one must be positive. Except for a top-only strip, the canvas for a launcher of size W × H is
(W + Left + Right) × (H + Top + Bottom). The upper-left corner is (0, 0).
The launcher rectangle starting at (Left, Top) hides the interior. Place
interior art on the regular background or foreground. Layout follows launcher
resizes. Work-area clipping preserves the original drawing coordinates.

The exterior is click-through by default. Set `Draggable` to true to let a
primary-button press anywhere on the visible strips drag the launcher.
The launcher samples a single animation clock
and records one shared drawing for the visible edge windows. Horizontal
strips include the corners. Empty and fully clipped strips need no window.
The preview uses the same masks inside its card. Keep insets tight to the
artwork and use a compact animated subtree where possible.

Built-in seasonal effects enable `Draggable` on their top strip, including
in reduced motion. The first visible frame starts the
animation. An active dynamic theme suspends seasonal decorations even if
all its layers are static. The saved preference is preserved.

Built-in holidays construct Go node trees for `App.OuterDecoration` and
`App.Foreground` and mount them through the same theme playback plan.
The accessory samples both poses once per frame. The launcher paints the
last foreground pose after its contents and invalidates only changed bounds.
There is no second foreground clock. Hiding the launcher preserves the
season's elapsed time but pauses visible-only events such as the falling icicle.

Each [built-in scene](decoration/) owns its schedule, localized text, artwork,
animation state and tests in `christmas`, `newyear` or `lunarnewyear`.
[The calendar](decoration/calendar/calendar.go) lists the definitions in
picker order and selects one by date and audience. Scene packages depend
on the shared contract and internal artwork helpers, never on each other.

Christmas uses three `particles` fields, each with a looping wind timeline.
The snowbank and icicles are `image` nodes backed by generated textures.
The foreground uses an image timeline for the falling tip and seven two-tone
`drawing` nodes with independent rotation, translation and fade tracks for
the fragments. Its playhead follows visible time on the accessory. A display
change recomputes the geometry at the current phase. Snow accumulation and
regrowth use elapsed wall time, including time spent hidden.

New Year and Lunar New Year use bottom-aligned scenery images, atlas sprites,
clipped labels and particle fields. The launcher keeps both documents mounted.
A geometry, artwork or localization change replaces their node trees. Normal
playback advances the WoxView clock. Lanterns use looping sprite clips. The
train and lion share a sampled pose across their respective parts, including
the translated lettering. Snow and petals use drift fields. The same particle
trail primitive animates the rays in both celebrations.

The scenes own choreography, launch schedules, query dimming and the visible
time of the opening salute. The outer update samples illumination and both
halves of each reflection. Only a change in the quantized lower reflections
invalidates the launcher. The foreground clock stays held. Reduced motion
holds a separate still composition and clears the reflections. These
[Go bindings](../woxview/README.md#built-in-go-artwork) use host playback.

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
- For an empty query, the exact content combination selects `HomeEmpty`
  (neither), `HomeWidgets` (cards only), `HomeResults` (results only) or
  `HomeMixed` (both). Each optional state replaces `Idle` in full and falls
  back to `Idle` when omitted. Content changes take effect without a query
  event. Scrolling or moving focus to a card does not remove results.
  The theme receives no titles, card identifiers or text.
- A state may set `"HiddenTargets":["banner"]` to hide specific nodes in
  its steady View immediately. Each key must be unique within that tree.
  Layout and event clocks are preserved. The mask takes precedence over
  transient poses and ends with the state. Only whole-layer opacity fades.
  For example, a background can hide a banner on results pages while a
  selected-row highlight continues on `SelectionChanged`. Use the same
  mask on `Searching` when it should also hide during composition.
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
- A bounded theme tick can repaint the launcher's mounted widget tree.
  The sequence advances using the last selection and visibility state.
  The host records current paint without rebuilding result rows, reconciling
  focus or publishing a new accessibility generation. Widget invalidation,
  active layout animations, full redraws, size or scale changes and
  boundary counts or verification take the regular frame path. Rainbow
  highlights follow paint ticks without forcing layout. A tick belongs to
  one playback and cannot advance a replacement theme.
- Host playback reuses layout while transforms, opacity and morph progress
  change. A routed subtree samples its own clock and reports its own next
  deadline. Temporary animations can update a target without rebuilding
  its layout. Changing the set of targets or their clock bindings rebuilds
  the scene, as do changes to size, display scale or control theme.
  The painter expires retained layouts before sweeping unused images.
  Particle fields and sprite clips still use time-dependent builders.
- The host rasterizes sparse animated outlines inside a fixed crop covering
  every keyframe. Each path keeps its original layout box and sampling scale.
  The painter keeps up to 64 KiB of coverage scratch across frames. Larger
  buffers are local to one paint pass. Finished images remain immutable and
  the image budget counts the cropped pixels. On macOS, a new pose skips
  the native image cache until the painter reuses it. This keeps moving
  outlines from evicting static images while still caching held poses.
- Installation validates all Motion clips. The plan shares immutable drawings
  for direct launcher show and selection clips across mounts. Playback decodes
  other clips only for visible, selected branches and reuses them until stop. For a delayed
  view of at least 64 KiB, each live window can prepare one upcoming clip
  in the background starting five frame intervals before playback. A late
  result joins the current pose on the next tick. Immediate playback and
  offline previews still resolve missing drawings synchronously.
  See the [memory comparison](../../performance/2026-12-29-woxview-morph-memory.md).
- On macOS, top-only `OuterDecoration` and the backgrounds of `App`, `QueryBox`,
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
- On Windows, DirectComposition plays eligible isolated decorations and
  background timelines using retained bitmap surfaces. Translation, rotation,
  uniform scale, opacity and sprite crops run independently of host painting.
  A two-outline morph up to 16 seconds can use a strip of at most 64 poses,
  4096 pixels high and 2 MiB. Progress is sampled at about 60 Hz and rounded
  to the nearest pose within half a source pixel of control-point travel.
  Oversized strips, repeating drawings and unsupported scenes use host painting.
- A static `App` background can also move below the raster plane on macOS and Windows
  when the selected row has a compositable background. This allows a
  translucent selection to animate over the window artwork without
  redrawing the entire list. Use one non-repeating `drawing` in a plain
  `stack`. Its placement follows the window size. An eligible repeating
  background can use its own plane even without an animated selection.
- Each eligible surface retains its own layout, playback start and image
  reservation. A query or toolbar decoration still follows its measured
  free space. Text, controls and in-window triggers paint above it. Pauses,
  state fades, overlapping translucent surfaces, floating panels, sampled backgrounds,
  previews and unsupported commands use normal painting. Linux uses normal
  painting for these timelines. Switching paths keeps elapsed time.
  Texture filtering and outline antialiasing can change edge pixels.
- Translucent toolbars that blur, brighten, darken or change saturation
  need the earlier artwork in the same raster plane. This also applies
  to floating panels and visible decorations with `style.floating`.
  On macOS and Windows an unobstructed rectangular gap between toolbar controls can
  play its decoration above that plane. Only the portion covered by an
  opaque divider or window outline is clipped. Content insets can already
  clear the outline. Overlapping translucent strokes, active triggers
  and overlapping artwork restore normal painting. Sprite clips with
  integral source cells can animate the atlas crop independently of the
  parent's motion. Flipped or paused sprites use the host renderer.
- On macOS a plain `path` in a composited scene stays vector even when its parent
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
- A [timeline motion path](../woxview/README.md#sprite-timeline-and-timer)
  moves a block or subtree along arbitrary waypoints. It also works on a
  temporary node animation. For independent playback, Wox resolves the
  curve against the logical canvas and records transform keys at about
  60 Hz, preserving authored key times, steps and turns. Resizing rebuilds
  the recording. Routed clocks, temporary overrides and scenes that exceed
  the key budget use host sampling. Existing
  `Motion.Clips.Path` still owns contour and helix traversal across layers.
- Use [`path-deform`](../woxview/README.md#bending-several-fills-along-a-spine)
  when several fills bend together. For example, give a leaf and its veins
  separate colors in `layers`, then animate one set of spine points with
  `timeline.keyframes[].progress`. Short, independently playable timelines
  can use a [bounded image atlas](../woxview/README.md#bending-several-fills-along-a-spine).
  Use a tight logical box and place rigid parts in separate nodes.
- In a retained `stack`, adjacent unkeyed `morph-path` and `path-deform`
  children can share one image and progress sample in any drawing order.
  Give them the same explicit width, height, initial progress and
  progress-only timeline. Each child keeps its own geometry, keyframes
  and colors. For example, animate a cloth strip along a spine and use
  separate morph outlines for its fluttering ends. Apply positioning,
  transforms, opacity and routed clocks to the parent. A key or a
  different clock keeps a child independent.
  A deformation uses the full box because its fills can extend beyond
  the spine. Sparse groups that would need a larger combined raster
  keep independent images. Blending and filtering the combined colors
  can slightly change antialiasing along overlapping edges. During host
  playback a group containing a deformation can reuse its last raster
  while every bent vertex and morph control point stays within half a
  source pixel of that raster. The clock and parent transforms keep moving.
- During host playback, a hidden or fully clipped animated `morph-path`
  can advance its timeline without generating a bitmap. If the outline
  occupies a small part of its box, Wox keeps the same sampling grid but
  backs only the area covered by the union of all keyframe control points
  plus a small filtering margin. This crop stays fixed as the shape changes.
- On Windows, WARP uses linear sampling for the supersampled outlines
  of passive decorations, including batched paths, and for non-repeating
  `drawing` canvases rasterized at or above authored density. It uses multisample
  linear filtering when either axis shrinks to half size or less in
  physical pixels. Fine edges can differ from high-quality cubic filtering.
  Ordinary images and hardware rendering keep their previous filter.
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

### Responsive motion and event transforms

These fields require a build with the extended WoxView transform channels and
theme node animations. Verify support in the target parser. Keep the v3 minimum
of 2.5.5 or any higher minimum already declared.

- Use numeric `translateXPercent` and `translateYPercent` on a style or timeline.
  A value of 100 spans the WoxView canvas on that axis. Pixel offsets add to it
  in logical units. The exterior includes both insets in the canvas width.
  For example, to move a 20-unit marker from the left to the right edge,
  animate from zero to `{"translateXPercent":100,"translateX":-20}`.
  Resizing preserves the current phase.
- `scaleX` and `scaleY` multiply `scale` around the style pivot (center by default).
  Use values from 0 to 100, default 1. Boolean `flipX` and `flipY` mirror before
  rotation and switch at their keyframe time. Use a single keyed group for
  the whole illustration and animate a child for a local effect.
- To animate an existing node, add `Animations` inside the layer's `Triggers`.
  Give the target a nonempty `key` unique in that layer's persistent `View`.
  Each binding uses one of the nine Motion events and a finite WoxView
  `Timeline`. For example, this complete layer moves a marker with the
  window and pulses it when the user clears the query.

```json
{
  "View": {"version":1,"root":{"type":"stack","children":[
    {"type":"view","key":"marker","props":{
      "style":{"width":20,"height":8,"top":12,"backgroundColor":"#E27D3B"},
      "timeline":{"duration":6000,"loop":true,"keyframes":[
        {"at":0},{"at":3000,"translateXPercent":100,"translateX":-20},
        {"at":6000,"translateXPercent":0,"translateX":0}
      ]}
    }}
  ]}},
  "Triggers": {"Animations":[{"On":"Clear","Target":"marker","Timeline":{
    "duration":360,"keyframes":[
      {"at":0},{"at":140,"translateY":-6,"scaleY":1.4},
      {"at":360,"translateY":0,"scaleY":1}
    ]
  }}]}
}
```

The events are `Show`, `SearchStarted`, `Clear`, `SelectionChanged`,
`SelectionCleared`, `ActionsOpened`, `ActionsClosed`, `PreviewOpened` and
`PreviewClosed`. Use at most 128 bindings per layer, one per event and target.
Translations and rotation add to the current pose. Scale and opacity multiply.
Mirrors toggle the base reflection. End at identity for a smooth return.
Omit playbackId, progress, loop, elapsed and paused. A new event replaces the
temporary pose on that target. Other targets, the steady clock and the overlay
slot keep playing. Reduced motion skips all event transforms.

On an exterior interval set `RandomPosition.Edge` to `Top`, `Bottom`, `Left`,
`Right` or `Visible`. For example, `{"Edge":"Top","Width":48,"Height":20,
"CenterGap":80,"RandomFlipX":true}` keeps a glint above the launcher.
Horizontal strips own the corners. Margins and CenterGap apply within each
clipped strip. Visible chooses uniformly among strips that fit. Resize remaps
the same samples. If no strip fits, the occurrence ends. Omitting Edge keeps
whole-canvas placement, which may land inside the masked launcher rectangle.

### Reusable drawing and animation data

On builds with v3 `Definitions`, declare objects or arrays once at the
document root. Use a single-field `{"$ref":"Name"}` in `Surfaces` or
`Motion`, including their platform and variant overrides. It replaces the
whole value. To vary placement or mirror the same artwork, put the reference
under a separate parent transform. Each instance has independent state.
Nested references work. External files, cycles, field overrides on a reference
and scalar definitions are invalid. Keep colors and numbers in `Vars`.
The engine resolves variables for each target and preserves references on
export. Up to 512 names may use letters, digits and underscores, starting
with a letter (64 ASCII characters maximum). The expanded drawing still
counts toward the 4 MiB document and 5000 node limits.

### Branching playback

On builds with theme layer `Playback`, use weighted segments for a persistent
scene that can change course. Place `Playback` beside `View` on a Background,
Foreground or OuterDecoration layer. By default all timelines in that
View sample one source time. Event animations, motion clips
and interval effects still use their own clocks. For example, a light can
pulse gently several times or sweep across a sign before settling.

```json
{
  "Playback": {
    "Start": "still",
    "Segments": [
      {"From":"still","To":"still","StartMs":0,"EndMs":2400,"Weight":3,"MinDurationMs":1800,"MaxDurationMs":3400},
      {"From":"still","To":"bright","StartMs":2400,"EndMs":3300,"Weight":1},
      {"From":"bright","To":"still","StartMs":3300,"EndMs":5000,"Weight":1}
    ]
  }
}
```

- The mount begins at Start. On entry to a label, choose once among its
  outgoing segments in proportion to Weight (1..10000). All destinations
  and Start must have exits. Use 1..128 segments and nonblank labels of at
  most 64 bytes. Use separate labels to prevent immediate repeats.
- Play [StartMs, EndMs) forward, within 0..600000 and at least 100 ms long.
  By default real time matches the source. Set both MinDurationMs and
  MaxDurationMs (100..600000, in order) to sample an inclusive uniform
  duration on each visit. Matching endpoints give a fixed duration.
- Match the drawn pose across every join, including nested transforms and
  secondary objects. The host does no crossfade. Keep the source timelines
  long enough to cover all ranges. Check each exit at narrow and wide sizes.
- Pausing preserves the current choice. Reduced motion shows source time
  zero. This mode uses host sampling. Omit Playback for linear playback and
  native compositor eligibility.

### Shared playback across layers

On supporting builds, put the same `Playback.Group` on the participating
layers. Each mounted window draws a single random branch and duration per
visit, even if the layers paint at different rates. Give every member the
same Start, ordered Segments and effective pause states. Omit row-local
Inactive. Opacity, HiddenTargets and the optional Target may differ.
Group names follow the same rules as definition names.

For example, declare this route at the root.

```json
{"Definitions":{"Routes":[
  {"From":"rest","To":"rest","StartMs":0,"EndMs":2000,"Weight":4},
  {"From":"rest","To":"rest","StartMs":2000,"EndMs":5000,"Weight":1}
]}}
```

Use `"Playback":{"Group":"Bay","Start":"rest","Segments":{"$ref":"Routes"},"Target":"wave"}`
beside a layer's View. In a second layer, change Target to the key of the
corresponding subtree. Each target must be unique within its steady View.
Only that node and its descendants use the routed time. Siblings keep
playing on the layer clock. Omit Target to route the whole View. Omit Group
to keep choices private to the layer. Check both sides of a crossing with
a fixed preview seed, then vary the seed and test pause, resume and resize.

## Curves and sprite events

The [WoxView timeline](../woxview/README.md#sprite-timeline-and-timer)
accepts a destination `curve`. Use `step` to hold a pose or `easeOut` for a
quick start. Set `transformOriginX` and `transformOriginY` on the style in
[0, 1]. For artwork see [gradient fills](../woxview/README.md#vector-drawings).

A binding can select a named clip on its persistent sprite for the duration of
the finite timeline. For example, with an atlas containing `idle` and `alert`:

```json
{"Animations":[{"Target":"beacon","On":"SearchStarted","Clip":"alert",
  "Timeline":{"duration":600,"keyframes":[{"at":0},{"at":150,"curve":"easeOut","translateY":-4},{"at":600,"curve":"easeInOut","translateY":0}]}}]}
```

The event starts from frame zero and respects the clip's fps and loop setting.
A finished clip holds its final frame. The base clock continues and becomes
visible at expiry. A replacement on the same key starts a new event. Use two
empty poses for a clip-only event. Reduced motion suppresses the override.

## Weighted motion and exterior paths

Specify `Region: "App"` and `Layer: "OuterDecoration"` for a Motion clip on
the existing App exterior. Declare the insets and a steady view or triggers
there first. Exterior clips draw above the ordinary exterior layer. They
share event origins with internal clips and use the accessory wake deadline.
A top-only canvas follows the top strip. A four-sided Contour follows the
outer canvas perimeter inset by half the segment size. Keep the insets wide
enough for the whole segment. The launcher masks the interior. Missing sides
and offscreen areas clip the path. A resize recomputes geometry at the current
phase. The same rules apply in the catalog and local PNG preview.

```json
{"Clips":{"Orbit":{"Region":"App","Layer":"OuterDecoration","DurationMs":4000,
  "Path":{"Kind":"Contour","Size":8},
  "View":{"version":1,"root":{"type":"view","props":{"style":{"width":8,"height":8,"borderRadius":4,"backgroundColor":"#6efadd"}}}}}},
 "Rules":[{"On":"Show","Run":{"Repeat":"WhileVisible","Do":{"Choose":[
   {"Weight":2,"Do":{"Play":"Orbit"}},{"Weight":1,"Do":{"DelayMs":4000}}
 ]}}}]}
```

`Choose` takes 2..32 alternatives. Each has an integer `Weight` of 1..10000
and one finite positive-duration `Do` step, including groups. Reserve the
longest duration. Shorter alternatives leave the remainder idle. Only the
maximum branch particle count is charged. Choices are stable per run and
repeat iteration across regions, redraws and frame rates. Use layer
`Playback` when independent sections of one persistent timeline need to
join continuously. Use `Choose` to select among different clips or groups.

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
[`drawing`](../woxview/README.md#vector-drawings), [`path` and `morph-path`](../woxview/README.md#static-and-morphing-vector-paths), [`path-deform`](../woxview/README.md#bending-several-fills-along-a-spine), [`particles`](../woxview/README.md#particles), `image` and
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
