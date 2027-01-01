# Native window backend

## Anchored popups

A managed Wayland toplevel exposes its `PopupParentID` for non-grabbing overlays.
Pass the trigger rectangle in logical content coordinates. GTK 3 needs a transient
parent and `gdk_window_move_to_rect` before mapping to create an `xdg_popup`.
Moving the window in desktop coordinates would discard the positioner. Dismiss
the popup before hiding its parent and recreate it when the anchor changes.
Layer-shell and X11 windows retain independent overlay placement.

## Composited backdrops

The [layer recorder](layer_scene.go) preserves paint order for fills, inset
strokes, full images, integral atlas cells, [compatible outlines](layer_path.go) and nested groups
with keyframed transform and opacity. Pivots use logical scene coordinates.
The adapter maps geometry through uniform density and translation. Source
images keep their physical pixel dimensions. Each scene is limited to 256
items, 2,048 group keys, 8,192 expanded path segments and 16 MiB of source
pixels. A fixed path costs one set of segments and has no animation keys
of its own. A morph costs one set per keyframe. Both use normalized control
points in the measured local box, clipped at its edges. A collapsed child
consumes no path capacity, whether its outline is fixed or interpolated.
Unsupported commands reject the scene as a unit.

On macOS a host-controlled timeline can also move cached pictures in
front of a transparent window background. The [frame encoder](window_darwin.go)
looks for a leading sequence of full, non-transient supersampled images
with at least one off-axis transform. It accepts whole-window clips and
stops at the first incompatible command, 12 images or 1 MiB of source pixels.
Another active plane, a material that reads the backdrop or a later clear
keeps the window on its existing path.

Each accepted frame updates the [image layers](layer_scene_darwin.m)
with the host's current transforms in logical units. They share the
presentation transaction with the raster surface and have no independent
clock. Compare only the remaining commands for raster damage. Switching
the split point requires a full repair. Repaint highlights and Idle Monitor
measure raster repairs, so a layer can move without lighting up its bounds.

Incoming cubic segments use the same two control ordinates as the host
sampler, with abscissas 1/3 and 2/3. Linear-only groups allocate no timing
function array. A stepped segment adds a held key just before its destination
and counts against the normal key and morph budgets. Overshoot that might
exceed the opacity, scale or path domain falls back to host sampling.
Pivots include the measured border-box origin and exclude margins.

Atlas clips retain one texture. A discrete `contentsRect` animation selects
cells at the original step interval, independently of parent transforms.
Cell indices count toward the key limit. A fractional source grid falls
back to the normal renderer.

An isolated backdrop uses an empty transparent window. A [local underlay](layer_underlay.go)
moves a solid surface and its decoration below the raster plane together.
The surface keeps its own tint and corner radius, independent of the local
animation clip and opacity. Earlier overlapping pixels can only be replaced
by an opaque rectangle aligned to physical pixels. Its original fill becomes
a clear at the same position in the raster stream. Translucent overlap,
partial command recording, snapshots and enclosing effects use normal paint.
Callers must keep decorations in the raster stream when a later material
needs to sample them. A foreground sprite plane can coexist with underlays.

A scene with no animation keys can carry one static image. This keeps a
background and its base fill underneath a second, translucent animated
surface. A single image underlay enables retained drawing damage for the
raster content, including when the image uses an IOSurface. On a complete
submission with the same planes, a changed underlay can reuse pixels
outside the old and new raster footprints. The comparison skips empty fill
placeholders and follows clip changes through single-leaf insertions and
removals. Clears still count as paint. The surface history distinguishes
a layer-only submission from a full repaint so a returning surface always
repairs missed rows. Only full tiles can reuse their placement across
viewport changes.

An exclusive overlay can instead occupy a caller-reserved rectangle above
the raster plane. The caller must rule out later overlapping text, surfaces
or material sampling. The recorder checks the clip and rejects transformed
or grouped content, snapshots and conflicting planes. An inset visible
rectangle keeps border pixels clear without shifting the scene's origin.

The macOS render worker owns up to four immutable packets per window, keyed
by scene, playback start and placement. The ordinary frame queue retains
its source scenes through surface retries. Closing a scene prevents new
readers and releases images after the last frame encodes or is discarded.
Each queued native presentation retains its packets. Only an accepted sequence in the active window generation
updates the layer tree. A display scale change reinstalls shape layers at
the new backing scale even for a reused packet, preserving its playback
start. A changed surface invalidates the full raster when a complete
comparison is unavailable. Other surfaces keep their clocks. Hide and
close release all packets and remove the
layers. Renderers without this capability use normal paint.

On macOS 12 and later, long keyframe loops and one-shot opacity-only
fades suggest 60 Hz to Core Animation with a 60–120 Hz range. This leaves
the system free to align refreshes with other animations. A loop shorter than a second, a translation over
one logical point per 60 Hz frame on any keyframe segment, or a one-shot
change of geometry keeps the system default. This test uses keyframe translations,
without estimating the speed of rotated or scaled edges. Moving sprites
keep their own scheduling. The preference is set on installation, outside
the launcher wake path. See the [WindowServer measurements](../../../../performance/2026-12-27-dynamic-themes.md#windowserver-cpu).

## Frame surfaces

On Windows, `AsyncHeightExpansion` lets the launcher keep accepting input
while the HWND clips a taller frame to its old bounds. A single-plane WARP
swap chain can signal readiness directly through its DXGI frame latency
handle. The renderer consumes the initial signal and tracks outstanding
presents so an earlier frame cannot authorize a resize. Only the worker
waits on a duplicate handle. Multiple outstanding frames, plane transitions,
unavailable signals and timeouts fall back to `DwmFlush`. The UI thread
coalesces paints during this wait and invalidates the full client when
the wait ends. A newer target replaces the pending request and requires
a fresh wait. Moves, scale changes, hide and close cancel the pending
expansion. A return to the original height
can skip `WM_SIZE`, so the next paint also checks the swap chain dimensions.
Upward growth, width changes and interactive sizing stay synchronous.

On a waitable WARP chain, an ordinary `WM_PAINT` can arrive while two
single-plane presents are still outstanding. Poll the signal without
waiting. If both are pending, request the existing DWM animation wake and
reset damage history so a partial update cannot lose the consumed paint.
Allow a submission after 50 ms even if a signal went missing. A prepared
show or resize bypasses this check. An expansion worker has exclusive use
of its signal until it returns.

On macOS, ordinary frames allocate only the background IOSurface pool. A WebView boundary followed only by clip commands does not allocate an overlay. When floating content disappears, the background submission records the last overlay sequence it supersedes. AppKit clears the old layer in the same transaction as the accepted background. Earlier queued overlays cannot restore stale content, and a later overlay survives an out-of-order clear.

The render worker trims both pools after 250 ms of inactivity. Old pixel sizes are never reusable spares, even in a two-surface pool. A retired overlay has a target of zero. Queued and compositor-owned surfaces stay protected and follow the existing bounded retries. AppKit blur teardown shares the worker's renderer lock to prevent release during drawing.

If the macOS renderer reports busy surfaces before asynchronous encoding starts, the worker puts the unencoded display list back in the single pending slot. It retries after 2, 4 and 8 ms without holding the renderer lock between attempts. A new edit or synchronous resize takes priority and inherits the damage. Hiding or closing retires the slot. Synchronous frames, exhausted retries and misses after encoding begins still use damage restoration and a fresh redraw. See the [wake measurements](../../../../performance/2026-12-26-macos-wake-frames.md).

When all three matching IOSurfaces are busy and WindowServer still holds a superseded surface after 32 ms, the renderer can replay the frame into an independent Core Graphics bitmap. Each renderer queues at most one such image. It follows the same sequence and visibility checks as a normal frame. Every draw tries the pool first, so a released surface immediately becomes eligible for reuse. A queue full of pending AppKit presentations still applies backpressure.

Each macOS window reuses at most 64 shaped Core Text lines of up to 128 UTF-16 code units each. The resolved font, exact text and foreground RGBA must match. The draw context still supplies positioning, clipping and scale. Explicit hide and AppKit hide on focus loss clear these lines, pending frames and the spare Go display list.

On macOS a large rounded background can occupy the renderer while the next
result frame waits. For opaque fills, use a rectangular center and draw the
original Quartz path in two edge strips. For borders, draw the path in four
disjoint strips. Use the unsplit path for fractional device edges, fractional
stroke widths in pixels, nonintegral scales, transforms, clips, damage and
composites. See the [input and submission measurements](../../../../performance/2026-12-26-macos-input-submission.md).

When the first command fills the entire transparent frame, all three native encoders can use its color for the native clear and skip the redundant blend. This requires an untransformed, square-cornered fill covering whole device pixels. The clear still follows the surface's effective damage clip. The original display list and command indices remain intact for overlays and composite groups.

Windows keeps the original blend for partial Direct2D redraws. Linux also keeps it for translucent fills on forced-opaque windows. The launcher records the WebView boundary after the toolbar so a page without floating UI needs no overlay draw.

Windows and Linux trim blur storage and unused overlays after two seconds without frames. A large cached preview becomes eligible only when omitted from a full replay. Using it again during a partial repaint cancels retirement. Windows submits one transparent frame when the overlay disappears, then detaches its idle swap chain while preserving the visual. Linux retains the GTK widget, grows blur textures to fit the largest physical extents and limits sampling to the active rectangle. Hiding releases both retained framebuffers. The first frame after recreation reconstructs the entire surface.

On macOS, floating materials reuse one anonymous mapping per window across consecutive draws. It holds the sampled pixels and one temporary area shared by scaling and all three box passes. For sampled BGRA buffers up to 128 KiB, the box passes disable vImage tiling to [reduce scheduling and scratch storage](../../../../performance/2026-12-26-macos-search-input.md). Tone-only draws use just one pixel buffer. Idle trimming, hiding and closing release the mapping so large transient allocations do not accumulate in the malloc heap.

Small CGImages share an 8 MiB per-window cache with 64 slots. Full images and larger tiles use two slots each. Packed atlas tiles of at most 4 KiB use one slot, so an animation can reuse more than 32 small sprites without evicting frequently drawn images every frame. The oversized preview slot uses an anonymous mapping owned by its CGDataProvider. A complete redraw that omits the preview makes the slot eligible for idle release. A partial redraw alone cannot prove the preview disappeared. Hiding or closing the window releases both caches.

Quartz may resample a whole atlas before clipping to a single sprite. Integer source rectangles up to a quarter of the image area and at most 1 MiB use tightly packed, full-resolution pixels in the same cache, keyed by image ID and source rectangle. Interpolation stops at the sprite boundary, as it does for a standalone image. Destination size and display scale do not affect the key. Fractional and larger source regions continue to sample the original image.

Drawing-transform work is in progress. Internal display commands, the software
reference renderer and the Windows/Linux encoders support affine geometry and exact convex clipping; scene/DPI
conversion composes onto the matrix without also scaling local text/image geometry.
The reference path covers rotated clips, opacity groups, local-direction edge fades,
retained damage, and singular/nonfinite maps. Transformed scenes conservatively
disable caret backdrop patches. `DisplayList.PushTransform` / `PopTransform`
compose local logical maps inside their parents. Clip rectangles are captured
in target coordinates at push time and intersect as exact convex polygons;
later transforms cannot move an established clip. `ClipRect` returns a conservative
envelope in current drawing coordinates for text culling. Damage and material
metadata use target envelopes; scene/DPI conversion also maps material bounds.
The recording API, `widget.Transform`, and WoxView style mapping are implemented;
macOS native compilation and execution remain an outstanding verification gate.

`BeginSnapshotScope` anchors portable paint captures in logical coordinates and
separates live outer groups from frozen internal groups. `BeginSnapshot` /
`EndSnapshot` retain a balanced subtree's commands, clips, ancestor opacity/fades,
and immutable images. Recording culls are suspended during capture so a partial
frame cannot overwrite a complete snapshot with missing paint. Native damage
scissors remain active. Captures exclude native embedded surfaces and freeze
the visible caret phase; they retain no widget state or input callbacks.
`DrawSnapshot` rebases the commands into the current scope and drawing transform,
intersects frozen clips with the current parent clip, restores clip state, and
re-registers backdrop-material damage metadata. Backdrop materials retain their
recorded style and sample the replay backdrop through the ordinary renderer.
`DrawSnapshots` replays ordered fragments under their shared captured ancestor
groups once; distinct sibling groups retain separate identities even when their
opacity and bounds match. `BeginSnapshotRegion` retains only a clipped portion
of shared paint without changing live rendering. Its boundary uses the renderer's
normal clip antialiasing, so callers should omit it when retaining all that paint.
Snapshot storage and lifetime belong to the caller; `RetainedBytes` supplies a
conservative command/image estimate for caller budgets. Shared renderers keep
their existing image/resource cache ownership.

WARP may refill a matching texture for an immutable supersampled animation
frame. Only uploads from prior draws that have not been used since BeginDraw
are candidates. Earlier display lists still own their CPU pixels and can
replay them after replacement. Static artwork keeps its usual ID-based cache.
The upload and bitmap creation counters therefore measure different work.

When two moving ends of a Windows accessory would force a full repaint,
keep their footprints separate across two consecutive complete recordings.
Each clip covers both frames of damage for its end. Use a full paint if
the pair is new, the gap cannot survive pixel rounding or the two repairs
together exceed 65% of the surface. A return to one clip still includes
both previous footprints. Direct2D clears and replays both clips inside
one draw and passes the same physical rectangles to a single Present1.
No intermediate texture or extra command snapshot is needed.

A visible Windows top accessory can try a nonblocking WARP presentation
for a partial animation. A busy swap chain keeps the old front buffer.
Record backpressure, invalidate the buffer history and use the existing
DWM wake to repaint the current pose. The next full submission must make
progress even if it runs before the wake. Main-window edits, prepared
resizes, first frames, hit masks and compositor plane transitions keep
their synchronous presentation path.

Windows image edges snap only when axis aligned, in physical target coordinates.
Rotated/skewed geometry stays unsnapped. This preserves equivalent image draws
when geometry is rebased into a snapshot or moved into a drawing transform.
For axis-aligned full images at native resolution, WARP uses linear sampling.
An axis of at least 32 source pixels allows one physical pixel of rounding
between the raster and the snapped destination. Other ordinary images retain
high-quality cubic sampling. See the [dense list replay](../../../../performance/2026-12-30-windows-scroll.md).

Windows applies each command's logical matrix before the display scale. Convex
clip paths remain in target logical coordinates and have no small vertex limit.
Floating materials sample the transformed physical envelope and replace pixels
through the exact rounded mask. Sampling temporarily flushes and restores the
current clip so it includes earlier clipped content. During partial updates
an untransformed panel outside the native clip can skip that work when it
is outside any compositing group. Its halo affects sampling, while only the
panel and hairline write pixels.

Groups containing backdrop materials use readable bitmap targets; ordinary
groups continue to use native D2D layers. Readable groups retain the background
and interpolate premultiplied before/after pixels, including alpha, through the
opacity/fade mask. This avoids both missing pending layer content and applying
the backdrop alpha twice. Their targets are reusable after EndDraw, with a
16 MiB retained pool released on resize, trim, cache clearing and destruction.
The pool is included in renderer resident-byte accounting.

`transform_native_test.go` and its Windows adapter replay the production Go encoder and frame lifecycle
on an offscreen WARP bitmap without a window. It covers rotated clips, group
alpha, edge fades, actual text/image drawing, material replacement and nested
backdrops, retained damage, display-scale changes, invalid-frame recovery,
singular matrices, clip replacement, and bounded resource reuse/clearing.

The macOS source now keeps each command's matrix in a separate top graphics state.
Clip and composite scopes stay in target logical coordinates, so restoring them
cannot restore a stale child's matrix. Singular maps skip drawing without
concatenating a singular CoreGraphics CTM. Exact clip paths survive overlay
handoff, and frame teardown unwinds clips, transforms and unfinished groups.
Floating-material sampling uses the transformed physical envelope. Groups that
contain materials draw into the readable bitmap context and interpolate captured
before/after premultiplied pixels over that envelope; ordinary groups retain
CoreGraphics transparency layers. Snapshot storage is released at group exit.

The macOS bitmap adapter reuses `encodeDarwinCommands` with the same shared
transform/backdrop pixel cases as Windows. This implementation still requires
compilation and execution on macOS; Windows/WSL test results do not validate its
Objective-C/CoreGraphics path. Scheduled native-backend tests now include macOS
and Windows, and PR compilation includes the backend test package.

Linux applies command matrices in its shape and texture vertex shaders. Target-space
convex clips and transformed composite bounds contribute inward half-planes in a GL
texture buffer, with scissor retaining the coarse damage bound. The GL buffer limit
is checked explicitly; the polygon-fill primitive's small vertex limit does not apply
to clips. Group entry retains its own matrix so child paints cannot alter its bounds
or fade direction. Material snapshots cover the transformed physical envelope and
sample in target axes through the exact local rounded mask. Clip resources and group
snapshots are included in resident-byte accounting and released with renderer caches.

The Linux adapter runs the shared transform/backdrop suite through `encodeLinuxCommands`
on an unmapped GTK/GL target. It releases the current context between calls so test
subtests can change OS threads. Only this fixture enables blur on CPU GL rasterizers;
production retains its software-renderer fallback policy. Run with
`GDK_BACKEND=x11 xvfb-run -a go test ./ui/runtime/internal/window` from `wox.core`.
This verifies native GL pixels without launching Wox or exercising desktop policies.

Display-list opacity isolates a complete painted group. Windows uses a D2D
layer, macOS uses a CoreGraphics transparency layer, and Linux interpolates
premultiplied before/after framebuffer snapshots using the shared composite
shader. Group boundaries restore enclosing clips; opacity is dimensionless and
does not scale with scene coordinates. Composite layers disable standalone caret
backdrop patches because the caret belongs to the completed group.

`opacity_test.go` checks reference pixels and damage-scoped replay. Native
`opacity_*_test.go` fixtures check opaque overlap, nested groups, glass alpha,
and following drawing at 1x/1.25x/1.5x/2x. Windows uses offscreen WARP and macOS
uses a bitmap context; neither opens a window. Linux uses an unmapped GTK/GL
fixture and skips when no display is available.

This package owns the event loop, native window lifetime, focus and visibility
transitions, display-coordinate conversion, rendering pipeline and native child
surfaces. Window methods use the owning GUI thread for native work. Native
renderers and embedded surfaces share the window's close and resource-release
sequence, so their adapters and tests remain together here.

On macOS, an inactive app's launcher panel can take key focus before the app activates.
Set the input source and first responder before requesting app activation so workspace
observers can identify the key panel. Secure Input and accessory transitions keep their
existing activation guards. See the [focus measurements](../../../../performance/2026-12-26-macos-launcher-focus.md).

On macOS, attached passive panels can appear after their owner. On hide,
the owner and its attached Wox panels become transparent in one transaction
before the owner flushes its cleared surfaces. AppKit then orders the group
out and the runtime restores each window's alpha for reuse. The child still
releases its renderer independently. From `wox.core`, check the cleanup
flush and a second show with real AppKit panels.

```sh
WOX_TEST_NATIVE_PANELS=1 go test -tags=sqlite_fts5 ./ui/runtime/internal/window -run TestDarwinHideAttachedPanels -count=1
```

The runtime facade aliases public types and forwards free functions. Input
events/editing, immutable images, capture resources and WebView lifecycle are
owned by sibling packages. Local `api_*` files adapt those contracts without
importing the facade or adding a second implementation.

Native headers are owned here with their translation units and platform
fixtures. Shared platform declarations can be used by screenshot native adapters;
they never include screenshot headers or retain screenshot sessions. Clipboard
and external-link methods only supply native owner handles and thread dispatch
to their utility packages.

Linux synchronous UI calls and deferred posts use GLib's normal event priority,
ahead of GTK redraw sources, so continuous rendering cannot starve them. Posts
still attach a source rather than executing inline on the owning thread.

Linux desktop policies are selected in `window_linux_desktop.go`, using the actual
GTK display backend rather than assuming a Wayland session implies a Wayland
window. COSMIC, KDE, GNOME, Hyprland, wlroots and X11 policies live in their own
`window_linux_<desktop>.go` files. COSMIC keeps its shared utility session detector;
the other layer-shell policies preserve the legacy first-nonempty desktop-variable
order and aliases such as `plasmawayland`. GTK still probes protocol support and
excludes application windows before enabling layer-shell.

KDE uses the `utility` layer namespace so KWin classifies Wox's floating surfaces
as utility windows. The normal-window default would animate both show and hide,
retaining launcher pixels after unmap and allowing screenshots to capture them.
Other desktops keep the app-id namespace for their compositor window rules.

`native_linux.c` owns shared GTK lifecycle, rendering and layer-shell protocol
operations. It calls the narrow `native_linux_desktop.h` capability interface for
desktop window operations. `native_linux_x11.c` owns X11 activation, taskbar hints,
resize synchronization, native corner shapes and compositor queries.
X11 and XWayland use GTK shape regions. Native Wayland relies on the GL alpha
mask so GTK can clear the full surface on each buffer swap. X11 focus history
belongs to the GTK object and is cleared on blur, hide and destruction. The adapter borrows a GTK
widget, never the renderer's `WoxLinuxWindow` state. X11 root-image capture remains
a generic capture primitive in the shared backend, separate from window policy.

Deepin X11 can present an empty second GtkGLArea as opaque black. The
`native_linux_deepin.c` policy selects a single GL surface for this session.
The X11 adapter gives the WebView a dedicated GtkEventBox and clips its visual
and input regions to expose Wox panels without changing WebKit acceleration.
GTK takes logical rectangles and converts to XShape pixels. The launcher
reports bottom-anchored forms after layout. Other desktops keep the second
GL surface. The render trace records the choice as `singleOverlaySurface`.

Linux UI-call diagnostics track the current native stage, continuous synchronous
call backlog, and completed calls per watchdog sample. Stage changes alone do not
prove calls are being serviced: GTK rendering can keep idle-priority callbacks
waiting. A persistent backlog with no completed calls and fresh stages points to
dispatch starvation; an old stage helps locate a native stall. These are diagnostic
signals, not a replacement for a native stack when identifying the cause.

Linux text textures retain their raster's physical dimensions when painted; rounding
the allocation must not squeeze glyphs into a smaller fractional layout slot. Text
under translation-only transforms snaps to target physical pixels after the display
scale and drawing translation, avoiding a second filtering pass. Rotation, skew and
scale transforms keep continuous positioning. Portable text metrics remain unchanged.
`native_text_sampling_linux_test.go` compares actual GL glyph pixels across layout
padding, fractional positions, cached draws and display-scale changes.

For font rendering reports, start Wox with `WOX_LINUX_RENDER_TRACE=1`. Besides the
GTK backend and GL renderer, `event=text_raster` records the first run's resolved
font, Cairo font options, logical bounds, physical raster size and drawing transform.
It also counts non-gray raster pixels: Fontconfig can supply LCD subpixel coverage
even when Cairo's options retain DEFAULT; color glyphs can also contribute to this
count. It omits text contents and samples at most eight new rasters per renderer
between cache resets (including display-scale changes). The existing trace callback
writes through `util.GetLogger()` to the normal Wox log.

On Linux, `InvalidateInteractive` queues the normal GTK redraw and coalesces edits
and result updates into one prompt request per window. The idle callback checks
the GL area's logical size after pending GTK layout. If the allocation still
differs from the requested body size, the normal redraw takes over. Animation
ticks and ordinary invalidations keep their existing frame clock scheduling.

Run `python3 testdata/test_linux_startup.py` on Linux with GLib development files
to exercise native startup, interactive redraw scheduling, deferred dispatch,
backlog accounting, and both call and post dispatch during continuous redraw
without a display. The scheduled UI workflow runs this fixture and the smoke
runner's Unix socket relaunch regression
alongside the UI contracts.

Run `go test ./ui/runtime/internal/window` from `wox.core` for desktop policy tests.
Run `python3 testdata/test_linux_desktop.py` from this directory with GTK 3/X11
development files, `xvfb-run` and `xauth` installed for native adapter regression
tests. They replay GNOME move and activation events, then exercise real X11
EWMH messages, focus restoration after foreign windows
disappear, per-window state, remapping, native resize and object release at GTK
scales 1 and 2. They do not emulate a full Wayland compositor or window manager.

Run `python3 testdata/test_linux_pointer_passthrough.py` from this directory in a
live Hyprland session to verify input-region changes on the actual native backend.
It builds a toolbar and border window, verifies that releasing exclusive keyboard
focus lets the border receive input, then checks repeated restoration and removal
of pointer input without application redraws.
It briefly moves the pointer without clicking and restores its position afterward.

On macOS, embedded HTML hover uses the native callback's event, not the global
`NSApp.currentEvent`, which can differ for synthesized tracking callbacks.
WebKit suppresses buttonless DOM motion in non-key windows. The adapter sends
motion through its drag responder without sending a press or activating the
window; the DOM pressed-button mask still comes from the actual input state.
Leaving uses an outside point in WebView coordinates and the same responder,
so WebKit tracking-area ownership cannot keep CSS hover stuck. Plugin-window
native smoke coverage checks this nonactivating interaction contract.
