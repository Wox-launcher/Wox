## Choose how to draw the theme

Default to a self-contained theme JSON. Use ordinary theme properties for
the interface and [WoxView](woxview.md) for artwork, even
when the user wants a detailed, static illustration. Treat a reference image
as guidance for composition, color and lighting unless the user wants that
image embedded. Respect requests for still artwork or a specific technique.
Preserve existing assets and motion during focused edits and format conversions
unless the user asks to change them.

| Design goal | Preferred approach |
| --- | --- |
| Minimal or Glass-style themes, palette, spacing or selection colors | Use [theme properties](schema-v3.md). Preserve native materials for Glass. |
| Ornate frames, line art or detailed illustrations | Layer WoxView paths for silhouettes, shading and highlights. |
| Wood grain, woven fabric or engraved metal | Suggest the material with a few curved bands, interlocking shapes or paired light and dark edges. |
| A landscape, holiday scene, star field, rain or a futuristic dashboard | Use WoxView layers for depth, timelines for coordinated movement and particles for dots or streaks. |
| Detailed illustration with local motion | Keep the scene in static paths and animate only the moving groups, such as a lantern flame or a dial needle. |

Recommend [image assets](assets.md) only when the user requests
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

- **Top decoration.** Aim for an `OuterDecoration.Insets.Top` of 1–1.5 times the query box height.
  Start around 64–72 logical units for a 52-unit rendered box. Treat this as a design
  default within the schema range.
- **Action Panel.** Give `ActionContainer` a detail specific to the theme, such
  as a stamp on a letter or a crystal cart on a rail. Use the frame or free
  header space. Keep artwork clear of localized titles, rows, keycaps and the
  search field. In `Components.ActionItem.States.Active`, set `BackgroundColor`,
  `FontColor` and the active hotkey colors together.
  Let any opening animation settle quickly and keep the still version
  recognizable with reduced motion.

## Compose in logical coordinates

Identify what the user means by "behind", "above" or "surface" in the annotated screenshot. Tie it to a measured edge, including any insets. The top edge of the paper is y=0 in App and y=Top in a top-only exterior. A point 12 units above the paper is y=-12 inside and y=Top-12 outside. Do not bake a Retina pixel distance into a logical offset.

Sketch back to front. For a pond, draw submerged art in App.Background, let opaque widget cards occlude it, draw the airborne part in the exterior and keep input, icons and keycaps clear. Confirm hover and focus fills also occlude the art. App sees the query state, not arbitrary card coordinates. Adapt the route to available width, preserve the subject's size and test a single row of cards. A highlight passing through a card means the surface order or alpha needs attention. Add a shadow only where a receiving surface makes sense.

## Movement that holds up over repeated use

Choose a natural resting pose and one ordinary motion before adding a surprise. As starting points, frequent input feedback can be immediate, panel details can settle in 150–350 ms, a swim or glide can take 4–15 s, and a breeze can take 6–15 s. Consider 20–60 s between minor gestures and 45–180 s between conspicuous surprises. Adapt to task frequency, subject and visible time. Do not pack every behavior into each opening.

- **Fish.** Sample the route by distance. Point the nose along the tangent and unwrap angles through 180 degrees. Integrate the spine at fixed length intervals. Delay the traveling bend toward the tail and increase its amplitude smoothly. Alternate a short push and a longer glide. Keep the markings attached to the same spine coordinates. Reuse the same size and pose clock on the homepage and in rows.
- **Cats and birds.** Eyes lead a head turn. Shoulders or wings initiate the next change of direction. Keep planted paws fixed until lift-off. Let the tail or feathers trail the turn. Blend a flight stroke into a glide.
- **Butterflies and leaves.** Separate wing beats from the slower path and vary heading gently. Anchor plants at the stem and give the tips a delayed, larger motion.
- **Rare events.** Substitute a bounded portion of a pass. Match the incoming and outgoing position, tangent, scale and speed. During a jump the vertical velocity reaches zero at the crest while forward travel continues. Anchor the splash to the contact point and let ripples outlive the impact. A routine pass should not slow down at the point where a jump could have happened.

Measure speed in logical units per second. For each segment with length d, advance time by 1000*d/speed milliseconds. Distribute rounding errors over cumulative time. Use the same reference width when comparing screens. Review time at full speed and slow motion. Look for flat sections in the distance curve, visible loop seams and perfectly synchronized secondary movement.

For complex artwork keep an editable generator beside the source. Separate shape, path, pose clock and event bindings so a tail edit cannot retime the swim. Generate deterministically, retain unrelated fields and assets, rerun to check idempotence and package only installable resources.
