# Interaction and motion

Define surfaces using the [WoxView reference](woxview.md). Motion adds event-driven orchestration. Example Motion value for a winding selected-row decoration:

```json
{"Clips":{"Orbit":{"Region":"ResultItemActive","DurationMs":3800,"View":{"version":1,"root":{"type":"view","props":{"style":{"width":8,"height":8,"backgroundColor":"$vars.Ink"}}}},"Path":{"Kind":"Helix","Turns":3,"Segments":20,"Spacing":4,"Size":8,"FrontLayer":"BelowContent"}}},"Rules":[{"On":"SelectionChanged","Interrupt":"Continue","Run":{"Repeat":"WhileVisible","Do":{"Play":"Orbit"}}}]}
```

Clips target App, QueryBox, ResultItemActive, ActionContainer, Preview or Toolbar. DurationMs is 1..600000. Each View is a version 1 WoxView document. For a stationary anchor use Layer BelowContent or AboveContent. App also accepts Layer OuterDecoration with a declared exterior. Path optionally uses Kind Contour (rounded perimeter) or Helix (segments disappear behind the row). Path.Body and Path.Tail accept separate WoxView documents. Use Turns 1..16, Segments 1..128, Spacing 0..256 (default 5), Size 0..512 (default 16). Zero spacing overlaps segments. Zero size hides the clip. FrontLayer inherits Layer, which defaults to BelowContent. Both accept Background and Foreground as aliases for BelowContent and AboveContent. If both fields are supplied they must agree. AboveContent can cover text and icons. Graphics stay clipped and decorative.

Rules take On Show, SearchStarted, Clear, SelectionChanged, SelectionCleared, ActionsOpened, ActionsClosed, PreviewOpened or PreviewClosed. Interrupt is Restart, Continue, Ignore or QueueLatest (finite runs only). Run takes one of {"Play":"name"}, {"DelayMs":100}, {"Sequence":[steps]}, {"Parallel":[steps]}, {"Repeat":3,"Do":step} {"Repeat":"WhileVisible","Do":step} or a weighted Choose as described in [WoxView](woxview.md). Multiple clips can target different regions. Use finite events for brief responses to rapid changes. Preserve a static appearance for reduced motion. Validate with the target parser before delivery. Never create new network endpoints for themes.

## Decide what continues

| Situation | Recommended owner | What to verify |
| --- | --- | --- |
| A subject travels with the selection | Motion rule on SelectionChanged with Continue and Repeat WhileVisible | The new row inherits x, heading, scale, wake and pose. Deselecting ends the run. |
| An ornament should start fresh for each row | ResultItemActive WoxView | A changed selection resets local clocks, queued intervals and placement. |
| The query occupies the subject's space | App Background States.Idle and Searching | Hide on first input or composition and resume at the paused position on Clear. |
| A leaf moves independently of input | Persistent WoxView | Preserve its base time through unrelated events. |
| Independent raindrops | OnInterval and RandomPosition | Check bounds, minimum free space and narrower windows. Each layer owns one transient slot. |
| A connected path has alternative exits | Playback | Match every join and include an exit for each destination. |
| A brief gesture modifies an existing subject | Triggers.Animations with a unique target | A new event replaces the same target. Other nodes retain their clocks. |

In [the example](../examples/continuity.json), a single initial delay precedes the repeat. Putting it inside the repeat inserts a wait on every pass. Separate a subject's natural dive from a selection reset. If a keyboard press makes the ornament disappear, compare the same seed and time with different Select events. Test a genuine gap with no selection as a separate case. When the action panel takes focus, inspect the inactive row too.

### Instant visibility changes

For an exclusive layer use these states. Preserve the underlying scene during the pause. Check the fill above it. The [example](../examples/continuity.json) uses a transparent QueryBox over App artwork. An opaque query fill would hide the marker in both states. Verify it is visible and moves before testing pause and resume.

```json
{"Idle":{"Opacity":1,"TransitionMs":0},"Searching":{"Opacity":0,"Paused":true,"TransitionMs":0}}
```

Remove conflicting entry and exit transforms from the subject and its ancestors. Check first paint after opening as well as an interruption halfway through a jump. If the exterior also contains scenery, do not hide the whole layer. List the airborne group in the relevant state’s `HiddenTargets`. This keeps the scenery visible even during long queries. Older builds with only finite triggers cannot guarantee an indefinite mask. Keep an initial still for reduced motion if the active subject would obscure text.

### Variation without accidental pauses

Vary route, lateral position, direction, interval and pose independently where useful. Make ordinary behavior common and reserve rare actions for occasional passes. Sample choices at natural boundaries. A long fixed loop repeats the same opening and should be described as deterministic. Test multiple seeds and a fixed seed across edits.

Choose reserves the longest branch. To play three different durations without dead air, choose among permutations of the same three clips, then choose between equal-duration left and right versions at each step. Put Choose inside Repeat for a new choice per iteration. Use Playback to branch at matching poses. For a persistent scene spanning layers, share a Playback.Group and reference one Segments array from Definitions. Set Playback.Target to keep unrelated siblings on their regular clock. Matching private timelines alone cannot synchronize random draws.

For event-driven crossings use one parent choice with Parallel children for App and OuterDecoration where supported. Both clips must use the same time, direction and contact coordinates. Declare App exterior insets and a steady View. Clip each part to its own canvas. If using two steady layer clocks, test accumulated skew after rapid pause/resume cycles and resize. See [WoxView](woxview.md) for transform and playback details.
