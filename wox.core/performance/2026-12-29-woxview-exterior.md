# Four-sided WoxView artwork

Keep [OuterDecoration](../ui/launcher/theme_motion.md#exterior-artwork)
on one shared clock. Record one portable drawing and present only the visible
strips. This avoids an extra native surface covering the launcher's interior.
This historical comparison predates unification of the theme fields. Top-only scenes still use the native attachment.

## Reproduction

MBP-M3Max-01 on 2026-12-29, Mac15,11, M3 Max, 36 GiB, macOS 27.3
(26C62), built-in 3456 × 2234 Retina display at 2× on AC. Build c8c5e760f
plus the local v3 and exterior changes with Go 1.26.5 arm64 and tags
`sqlite_fts5,wox_automation,wox_ghostty`. Follow the
[isolated theme switch replay](2026-12-29-dynamic-theme-switching.md#replay)
with the same heap sampling and query. Use a temporary Go overlay for counters
inside the exterior frame callback and recording step. None of the diagnostic
RPCs, counters or forced collections are included in production.

With a 750 × 561 launcher, switch in this order four times. Wait 650 ms after
each selection before sampling physical footprint. On the first cycle also
observe the static and animated four-sided cases for 2.5 s each. After each
default selection collect twice and sample the live Go heap. Use a blue-gray
translucent view with radius 18 in a stack, anchored on all four sides at zero.
The animation case substitutes one 32 × 32 square moving horizontally across
the top 680 logical units and back over 1200 ms with opacity 0.5 to 1 to 0.5.

| Case | Median process footprint in MiB, 4 observations |
| --- | ---: |
| Previous top-only field, 48 high | 100.90 |
| OuterDecoration, top 48 only | 101.22 |
| OuterDecoration, top 48, other sides 24 | 102.44 |
| Same insets, moving square | 103.79 |
| System default | 101.35 |

Only 84,384 of the 505,134 logical square units of the extended scene need
edge surfaces. The four corners belong to the horizontal strips. During the
static observation the four callbacks and single recording at initial display
did not increase. With the moving square the first implementation dispatched
604 edge frame callbacks over 151 samples. Testing both old and new ink bounds
reduced that to 151 callbacks over 151 samples. This measures native callback
count. Whole-process CPU varied with other launcher work, so the ratio cannot
be applied to CPU time. Artwork covering all four edges can still wake all
four renderers. Each renderer can hold textures used in its own viewport.

The live Go heap after each cycle was 13.87 MiB to two decimal places.
Process footprint after those collections rose from 99.03 to 101.33 MiB.
After a final show and hide, footprint was 90.97 MiB at three seconds.
This short run does not establish long-term native memory behavior.

Moving the owner to (8, 42) left 9 visible units above it and 8 on the left.
The original recording survived clipping. Shrinking height to 220 and restoring
561 produced one new sample each. Hiding removed the strips and showing
rebuilt them. Real desktop testing was on macOS. The [geometry and pixel
tests](../ui/launcher/theme_outer_test.go) cover negative monitor coordinates,
fractional density, preview scaling, occlusion and playback disposal.

## Single exterior field and installed header replay

A single `OuterDecoration` now owns exterior artwork. When only the top
inset is positive, draw directly into the header at its authored height.
Changing result height leaves the header animation intact. Multiple sides
still share a recorded scene and only allocate windows for visible strips.
The extra geometry branch keeps single-strip themes off the replay path.

Use the machine and build flags above and the
[switch replay](2026-12-29-dynamic-theme-switching.md#replay) with the compact
catalog enabled in both builds. Compare the original manifests with
Moonwake 1.6.2, Victoria Harbour 1.2.4, Paper Town 1.3.2 and Dig Deep 1.2.2.
Keep Inkleaf and the default as controls. Use a fresh profile per run,
sample 650 ms after each switch and wait four seconds after hiding.
Run 24 switches per build, then repeat in reverse build order.
The launcher was 750 × 569. Settings previews were outside this workload.

| Measurement (MiB) | Original A | Unified A | Unified B | Original B |
| --- | ---: | ---: | ---: | ---: |
| Highest sampled physical footprint | 138.02 | 137.41 | 132.72 | 139.31 |
| Footprint after cycle 4 and GC | 118.97 | 120.30 | 117.33 | 130.35 |
| Live Go heap after cycles 1 / 4 and GC | 18.55 / 18.58 | 19.84 / 18.65 | 17.99 / 18.08 | 18.20 / 18.47 |
| Hidden footprint | 101.36 | 100.83 | 100.61 | 110.81 |

| Median switch RPC in ms, four observations per column | Original A | Unified A | Unified B | Original B |
| --- | ---: | ---: | ---: | ---: |
| Paper Town | 120.0 | 129.1 | 113.4 | 100.5 |
| Dig Deep | 139.65 | 136.45 | 114.25 | 99.6 |

The live index returned 171, 170, 164 and 164 results in run order.
The two unified runs showed no consistent heap growth across cycles.
Footprint samples can miss transient spikes and cannot establish long-term
native memory behavior. Paper Town switch calls took 9–13 ms longer in
both pairs. Dig Deep changed direction between pairs. The calls include
IPC and exclude presentation. Profile the large manifests with a fixed
index before attributing latency to a particular rendering change.
