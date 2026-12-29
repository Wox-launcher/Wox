## WoxView artwork and motion

For a v3 theme that declares `Surfaces.<region>.WoxView`,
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
`States` and `Triggers`. For artwork outside the launcher use the following format.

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

For a complete example see `wox.core/ui/launcher/testdata/glacier-rim.json`.
Anchor opposite edges inside a stack to stretch shapes across the canvas.
Even static WoxView layers suspend holiday decorations. Keep text, focus and actions in the host.

- Use `path` for fixed silhouettes. Animate a group with translation, scale,
  rotation or opacity so Wox can reuse layout and composite eligible layers
  natively. Reserve `morph-path` for actual shape changes with matching
  commands. Animate `progress` from 0 to 1 and back for a seamless loop.
- Use `particles` for dots and streaks. A standalone unstyled full-window
  field can use native motion. Budget at most 256 simultaneous particles
  across all layers. Keep documents within 4 MiB, 5000 nodes and depth 64.
- On builds with homepage states, an empty query picks `HomeEmpty`,
  `HomeWidgets` (only cards), `HomeResults` (only rows), or `HomeMixed`
  (both), independent of selection. Each replaces `Idle` in full. An
  omitted state falls back to `Idle`. Query text and IME use `Searching`.
  Add `"HiddenTargets":["spark"]` to a state to hide just those uniquely
  keyed nodes in the steady View immediately, keeping their layout and
  the rest of the scene. The mask lasts until the state changes. Test
  initial load, late results, focus returning to a card, and clear.
- Use `States.Idle` and `States.Searching` to change opacity or pause a
  persistent layer. On `ResultItemActive`, opt into `States.Inactive` to
  override the dimmed background or retain the foreground during actions.
  Use finite `OnShow` or `OnClear` timelines for explicit feedback. For
  independent events such as a shooting star, use `OnInterval` with optional
  `RandomPosition`. Use a persistent View for ambient loops. Use [Motion](interaction.md) for continuity across selected rows.
- For QueryBox and Toolbar decorations use `MinFreeWidth` to avoid controls.
  Add `PreferCenter` for fixed-width artwork that should stay centered.
  Check long text, IME, narrow widths, action-panel focus, reduced motion
  and preview behavior. Keep information legible when animation is paused.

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
- `scaleX` and `scaleY` multiply `scale` around the style pivot (normally the border-box center).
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

### Curves, gradients and event clips

Check support on the target build. Choose the incoming `curve` on the destination keyframe. Values are `linear` (default), `easeIn`, `easeOut`, `easeInOut`, `easeOutBack` and `step`. A step holds the previous pose until the exact destination time. On block styles set `transformOriginX` and `transformOriginY` in 0..1, each defaulting to 0.5. For a hanging sign use `{"transformOriginY":0}` and alternate small rotations. For a growing bar use `{"transformOriginY":1}`. Prefer uniform scale and absolute motion for native composition.

Use one fill per drawing path, circle, ellipse or arc. A linear gradient example is `{"kind":"circle","x":20,"y":20,"radius":20,"linearGradient":{"y2":40,"stops":[{"offset":0,"color":"#ffeecc"},{"offset":1,"color":"#d78444"}]}}`. For a glow replace the gradient with `"radialGradient":{"x":20,"y":20,"radius":20,"stops":[{"offset":0,"color":"#ffcd87"},{"offset":1,"color":"#ffcd8700"}]}`. Use local canvas coordinates and 2..16 strictly increasing offsets in 0..1. Omit fill and pattern. Animate the containing group to reuse its pixels.

A `Triggers.Animations` binding can add `"Clip":"alert"` to select an existing named clip on its unique sprite target. Use a finite `Timeline` even for just a clip switch. The previous clip resumes at the underlying clock's phase on expiry. Keep the atlas small.

For exterior sequences set `"Region":"App","Layer":"OuterDecoration"` on the Motion clip and declare the App exterior with insets and a steady View. A Contour follows the outer canvas inside its bounds. Keep each inset at least as wide as the moving artwork for a continuous four-sided orbit. A top-only canvas follows the header.

Use `{"Choose":[{"Weight":3,"Do":{"Play":"Wave"}},{"Weight":1,"Do":{"DelayMs":1200}}]}` inside a rule. Give 2..32 alternatives positive finite durations and integer weights 1..10000. One branch runs per visit. The longest branch sets the slot duration, leaving any shorter branch idle for the rest. Use Repeat for fresh choices, or Playback for connected segments of the same persistent scene.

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
