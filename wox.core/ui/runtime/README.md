# Runtime layout

The top-level package is the stable Go UI entry point. It contains type aliases
and small forwarding functions grouped by capability. Importers continue to use
`wox/ui/runtime`; implementation packages do not import that facade.

| Directory | Responsibility |
| --- | --- |
| `internal/input` | Portable key, pointer and IME events, hotkey adaptation, text editing, Unicode graphemes and undo history |
| `internal/graphics` | Logical geometry and physical surface sizes, immutable image buffers, decoding, animation and native packed-pixel conversion |
| `internal/capture` | Windows desktop/window capture, GDI/DXGI/WinRT resources, capture diagnostics, native bridges and capture fixtures |
| `internal/window` | Native event loops, window lifecycle, focus, DPI conversion, render submission, native surfaces, accessibility providers and GUI-thread adapters |
| `internal/webview` | Portable embedded-browser contract and lifecycle, document cache policy and browser-page actions |

Dependencies point from the facade to implementations, from `window` to the
other capability packages, and from `input` and `capture` to `graphics`.
`graphics` and `webview` have no window dependency. Platform adapters use utility
packages for hotkey syntax, clipboard publication, external links and reusable
desktop-window capabilities.

Native window rendering and surface adapters stay with the window backend because
they share its owning GUI thread, renderer, native handle and close transitions.
The display list and software reference renderer stay with that rendering
contract. They must not depend on launcher widgets or screenshot selection state.
Platform suffixes select implementations inside the owning package; platforms do
not become competing feature owners.

Move tests, fixtures and native translation units with their implementation.
The capture package has no Wox window state or native window-header dependency.
Its hardware experiments remain opt-in; pixel, crop and DPI-independent tests
run without desktop capture. Screenshot selection remains in `ui/screenshot`
and consumes generic runtime capabilities. Its native adapters use the shared
platform headers under `internal/window`, which do not include screenshot code.

Pure input and graphics tests can run independently. Run window/backend tests
on their native platform, then build the core to validate the facade and all
consumers.

## Animation damage

`DisplayList.TrackAnimationDamage` opts a complete frame into comparison
with the last submission. The caller still supplies the ordinary damage
rectangle. macOS can retain multiple regions. A stationary floating
material permits that comparison when every changed region stays outside
its blur sampling margin. A changed material or an overlap keeps the
host's expanded damage. Windows normally merges old
and new ink into one clip. If that union exceeds 65% of the window,
a top accessory can instead replay two horizontally separated regions
and submit them together. Other wide changes keep the full repaint.
Both paths repair the preceding frame's damage on the two-buffer swap chain.
With a complete Windows recording, even a full invalidation can become
a partial animation repaint when the changed commands and the two-buffer
repair miss all backdrop sampling halos. For a full invalidation, Windows
also includes both layout boxes of a replaced text run. Direct2D clips
glyphs to those boxes. A partial native update can shrink within its
existing bounds unless text changed or the host already expanded the
region for a backdrop. Changes to the material, clip or recording structure
keep the original repaint.
Linux only refines frames marked with `TrackDrawingDamage`.

A tracked window retains one submitted list of up to 4,096 commands.
Both footprints of a changed draw are expanded by two physical pixels,
then overlapping regions are merged in logical space. The macOS renderer
adds changes missed by the acquired IOSurface before aligning the clip to
physical pixels. Only leaf draws outside the resulting clip can be skipped.
An uninitialized surface or missing history requires a full repaint.
With `TrackDrawingDamage`, a complete raster stream can also compare
clipped text and selection fills across underlay moves. An unchanged
raster still submits new layers and repairs any missed surface damage.
Plane transitions, updates near a backdrop and incomplete command streams
keep their existing invalidation rules. Hiding or closing the window releases
the retained submission.

On macOS, rainbow repaint highlights outline the raster clips after
pixel alignment and IOSurface repairs. The presenter updates border
layers in the same transaction as the accepted frame. The borders stay
outside the command comparison and the surface's damage history.
An unchanged raster needs no outline. A full repaint outlines the window.
`logicalDamage` in frame metrics describes the host's earlier request
and can be larger or smaller than the final clips.

`Window.BeginRepaintTrace` counts requests, frames with layout work and
successful submissions over one interval, independently of the recent
frame ring. Stop it before resolving the retained call stacks. macOS uses
the same clips as repaint highlights even when highlights are disabled.
Windows and Linux use the damage passed to the backend, so their areas
are estimates. The [idle monitor](../idle/monitor.go) owns sampling,
source labels and per-window reporting.

## Keyframed backdrops

Use `DisplayList.DrawLayerScene` for an isolated passive backdrop or
`DisplayList.DrawLayerUnderlay` for a decoration above a solid surface.
The latter checks earlier commands before requesting the recorded tree.
Both retain playback time across foreground redraws. Keep a normal paint
path for unsupported scenes and later effects that sample the background.
Only macOS currently advertises this capability.
See [eligibility and ownership](internal/window/README.md#composited-backdrops).

## Offscreen frames

`RenderOffscreen` takes physical bitmap dimensions and a logical-to-physical
scale. Its synchronous callback receives a temporary window for text metrics
and a display list in logical units. Keep both within the callback. Native
targets use the window command encoder and return premultiplied RGBA without
presenting a window. macOS uses a bitmap context, Windows a WARP target and
Linux a private GTK GL area on the running GTK thread. Desktop materials and
embedded native surfaces require a live window.

## Independent animation on Windows

Windows accepts bitmap-backed `LayerScene` trees on composited windows.
The renderer retains the unchanged prefix of the scene list across host
frames. Changing display scale rebuilds physical bounds, clips and pivots.
Each scene uses one playback origin so an upload or resize preserves phase.
The renderer counts uploaded RGBA surfaces in its resident byte estimate.

Background scenes sit below the swap chain. If an opaque surface covered
earlier content, `displayCommandClearRect` clears the same area of that
chain before later controls draw. Foreground artwork can use a reserved
gap. Hide, fallback and device teardown release the native trees. A failed
composition retries the frame through the ordinary renderer.

## Moving sprite planes

`DisplayList.DrawMovingSprites` accepts up to one plane behind the window
content and one above it. The caller supplies an immutable RGBA atlas,
placements and a bounded linear translation. Atlas rectangles are in physical
pixels. Destinations, corner radius, foreground clip inset and displacement
are in logical units. A foreground inset protects the window outline without
moving the particle origins. Each batch holds up to 256 placements, including
particles that will enter during the segment.
The window backend accounts for elapsed time since sampling. The caller must
renew the segment before it ends and paint normally if the list rejects it.

On macOS, `DisplayList.DrawMovingSpritesWithOpacity` can apply a sampled
group opacity while a field is moving. `DisplayList.DrawStationarySprites` accepts a fixed set of
placements with group opacity. The adapter removes any unfinished
translation on the reused layer. Overlapping sprites blend together before
opacity applies, and the underlying fill stays independent. A stationary
batch needs no renewal. Reuse the immutable placement slice to reuse its
native packet. The renderer retains at most one stationary packet per
plane and releases it on replacement, hide or close. Other backends decline
stationary and translucent batches before consuming the fill.

The back plane takes over a matching base fill. The caller must keep floating
controls above the front plane by falling back to ordinary paint when needed.
A change in active planes requires a full repaint on the switching frame.
macOS compares the encoded list to the last submitted plane mask after
coalescing, so a discarded list cannot advance the IOSurface damage history.
Hiding a window releases the animation resources.

- macOS uses Core Animation layers.
- Windows stages a DirectComposition visual tree around the retained swap
  chain. Each plane shares one atlas surface across its children and animates
  the parent. The existing renderer and its device recovery policy stay in
  charge of the swap chain.
- Linux uses a GTK frame clock callback capped at 60 Hz. A sprite refresh
  composites instanced quads and the retained UI texture into the drawable.
  Pending host damage, size changes and GL context changes take precedence.
  Software GL keeps the ordinary paint path.

Run the tests from `wox.core` on each target. Windows requires a desktop
session. The Linux offscreen test also runs with Mesa under Xvfb.

```powershell
$env:WOX_WINDOW_NATIVE_TEST = "1"
go test -tags sqlite_fts5 ./ui/runtime/internal/window -run 'TestWindows(LayerScene|MovingSprite)Lifecycle' -count=1 -v
```

```sh
xvfb-run -a go test -tags sqlite_fts5 ./ui/runtime/internal/window -run 'TestLinuxRetainedSpritePlanes' -count=1 -v
```

For smoothness and CPU measurements, use a visible launcher on real hardware.
Compare the same scene with and without promotion at the same size and scale.
Track presentation intervals, host redraws, Wox CPU, compositor CPU and GPU use
while idle, typing, opening a panel and hiding the launcher.
