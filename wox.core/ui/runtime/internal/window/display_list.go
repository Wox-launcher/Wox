package window

import (
	"bytes"
	"fmt"
	"math"
	"runtime"
	"unicode/utf8"
)

// nativeSupportsCellWidth reports whether the platform renderer honors TextStyle.CellWidth.
var nativeSupportsCellWidth = runtime.GOOS == "windows"

// FontWeight names portable text weights without exposing platform numeric values.
type FontWeight uint8

// These bridge IDs match native_font_weight.h and do not imply weight order.
const (
	FontWeightRegular  FontWeight = 0
	FontWeightSemibold FontWeight = 1
	FontWeightMedium   FontWeight = 2
)

// normalizeFont applies the same fallback before measurement, caching and drawing.
func (style *TextStyle) normalizeFont() {
	switch style.Weight {
	case FontWeightRegular, FontWeightMedium, FontWeightSemibold:
	default:
		style.Weight = FontWeightRegular
	}
	if style.Family != FontFamilyUI && style.Family != FontFamilyMonospace {
		style.Family = FontFamilyUI
	}
}

// FontFamily selects the portable text family category used by a draw command.
type FontFamily uint8

const (
	FontFamilyUI FontFamily = iota
	FontFamilyMonospace
)

func boolByte(value bool) uint8 {
	if value {
		return 1
	}
	return 0
}

// TextStyle describes portable font traits shared by measurement and drawing.
type TextStyle struct {
	Size   float32
	Weight FontWeight
	Family FontFamily
	Italic bool
	// CenterInk centers glyph outlines in the draw rect without changing line
	// metrics. Currently supported by Core Text for standalone symbols.
	CenterInk bool
	// CellWidth, when positive, lays out every character of one DrawText command on a fixed
	// logical advance (terminal grids). Zero keeps the font's natural advances. Renderers
	// without native support receive one command per character instead (see DrawText).
	CellWidth float32
}

// TextMetrics describes one shaped line in logical pixels.
type TextMetrics struct {
	Size     Size
	Baseline float32
}

// DisplayList records the drawing commands for one frame.
type DisplayList struct {
	filter    PaintFilter
	paintRole string
	// RasterScale is the active display's physical pixels per logical unit.
	// Zero means 1 for offscreen callers without a native frame.
	RasterScale               float32
	compositorSize            Size
	layerCompositor           bool
	bitmapLayers              bool
	layers                    []layerPresentation
	backSprites, frontSprites *movingSprites
	clearColor                Color
	commands                  []displayCommand
	clipStack                 []displayClip
	transformStack            []AffineTransform
	groups                    []snapshotGroup
	snapshotScopes            []snapshotScope
	snapshotDepth             int
	frameID                   uint64
	damage                    Rect
	nativeDamage              Rect
	repaintHighlight          Color
	trackAnimation            bool
	trackDrawing              bool
	textDraws                 int
	imageDraws                int
	// overlayBegun records that later commands already target the overlay
	// surface; a second split would fail at the native renderer.
	overlayBegun bool
	// Renderer-backed platforms keep launcher chrome on the main surface until floating panels paint.
	pendingEmbeddedOverlay Rect
	// floatingMaterials lets the widget host widen damage under a blurred surface using
	// the recorded sample margin (see RenderedFloatingMaterialRects). Declared
	// surfaces are kept even when damage culling skips their command, because
	// the next frame's damage depends on them.
	floatingMaterials []Rect
	inputRegions      []displayClip
	materialMargin    float32
	caretPatch        Rect
	caretCapture      int  // One-based command index; zero disables native backdrop capture.
	caretStable       bool // Both swap-chain buffers must have seen the unchanged background.
	caretRestored     bool
}

// AddInputRegion reserves a painted-node-sized input area without changing its appearance.
func (d *DisplayList) AddInputRegion(bounds Rect) {
	clip := d.transformedClip(bounds)
	if clip.rect.Width > 0 && clip.rect.Height > 0 {
		d.inputRegions = append(d.inputRegions, clip)
	}
}

const displayListFloatTolerance = float32(1e-4)

// FrameMetricsID identifies this display list in its window's frame metrics stream.
func (d *DisplayList) FrameMetricsID() uint64 {
	if d == nil {
		return 0
	}
	return d.frameID
}

// AppendFrameMetricsID or reset? Keep maxRetainedDisplayListCommands bounded so an occasional large list does not stay pinned forever.
const maxRetainedDisplayListCommands = 4096

// reset clears recorded frame state while retaining slice capacity within maxRetainedDisplayListCommands.
func (d *DisplayList) reset() {
	if d == nil {
		return
	}
	clear(d.layers)
	commands := d.commands
	clear(commands)
	if cap(commands) > maxRetainedDisplayListCommands {
		commands = nil
	} else {
		commands = commands[:0]
	}
	clipStack := d.clipStack
	clear(clipStack)
	clipStack = clipStack[:0]
	transformStack := d.transformStack[:0]
	groups := d.groups
	clear(groups)
	groups = groups[:0]
	snapshotScopes := d.snapshotScopes
	clear(snapshotScopes)
	snapshotScopes = snapshotScopes[:0]
	floatingMaterials := d.floatingMaterials[:0]
	inputRegions := d.inputRegions
	clear(inputRegions)
	inputRegions = inputRegions[:0]

	*d = DisplayList{
		layers:            d.layers[:0],
		commands:          commands,
		clipStack:         clipStack,
		transformStack:    transformStack,
		groups:            groups,
		snapshotScopes:    snapshotScopes,
		floatingMaterials: floatingMaterials,
		inputRegions:      inputRegions,
	}
}

// release drops retained command buffers when a window trims or tears down resources.
func (d *DisplayList) release() {
	if d == nil {
		return
	}
	*d = DisplayList{}
}

// AttachFrameMetricsID binds this display list to an already-started metrics frame.
func (d *DisplayList) AttachFrameMetricsID(frameID uint64) {
	if d != nil {
		d.frameID = frameID
	}
}

// CommandCount reports the recorded portable drawing command count.
func (d *DisplayList) CommandCount() int {
	if d == nil {
		return 0
	}
	return len(d.commands)
}

// TextDrawCount reports recorded DrawText commands.
func (d *DisplayList) TextDrawCount() int {
	if d == nil {
		return 0
	}
	return d.textDraws
}

// ImageDrawCount reports recorded DrawImage commands.
func (d *DisplayList) ImageDrawCount() int {
	if d == nil {
		return 0
	}
	return d.imageDraws
}

func (d *DisplayList) appendCommand(command displayCommand) {
	if d == nil {
		return
	}
	if d.filter != nil {
		d.filterCommand(&command)
	}
	switch command.kind {
	case displayCommandSetClipRect, displayCommandClearClip, displayCommandBeginEmbeddedSurfaceOverlay:
		// Clips and embedded-surface boundaries already use target coordinates.
	default:
		if transform := d.paintTransform(); transform != IdentityTransform() {
			command.transform, command.transformed = transform, true
		}
	}
	// Surfaces without snapshot scopes keep the ordinary allocation path.
	if len(d.snapshotScopes) > 0 {
		switch command.kind {
		case displayCommandBeginOpacity, displayCommandBeginEdgeFade:
			d.groups = append(d.groups, snapshotGroup{command: command, clip: d.snapshotClip(), identity: new(byte)})
		case displayCommandEndOpacity, displayCommandEndEdgeFade:
			if len(d.groups) > 0 {
				d.groups[len(d.groups)-1] = snapshotGroup{}
				d.groups = d.groups[:len(d.groups)-1]
			}
		}
	}
	d.appendRecordedCommand(command)
}

// appendRecordedCommand accepts a command whose matrix is already resolved.
func (d *DisplayList) appendRecordedCommand(command displayCommand) {
	d.commands = append(d.commands, command)
	switch command.kind {
	case displayCommandDrawText:
		d.textDraws++
	case displayCommandDrawImage:
		d.imageDraws++
	}
}

func (d *DisplayList) forEachCommand(visit func(displayCommand) bool) {
	for _, command := range d.commands {
		if command.caret && !command.caretVisible {
			command.color.A = 0
		}
		if !visit(command) {
			return
		}
	}
}

// EncodedRendererResources reports the current uncached encode cost of this command stream.
// Native caches later replace these baseline create/upload counts with hit/miss accounting.
func (d *DisplayList) EncodedRendererResources() FrameRendererResourceMetrics {
	if d.caretRestored {
		return FrameRendererResourceMetrics{CacheHits: 1}
	}
	text := d.TextDrawCount()
	images := d.ImageDrawCount()
	return FrameRendererResourceMetrics{
		TextRasterizations: text,
		ImageCreates:       images,
		ImageUploads:       images,
	}
}

// SetDamage limits subsequent drawing commands to one logical redraw region; zero means full frame.
func (d *DisplayList) SetDamage(rect Rect) {
	if d == nil {
		return
	}
	d.damage = rect
}

// Damage returns the logical redraw region associated with this command stream.
func (d *DisplayList) Damage() Rect {
	if d == nil {
		return Rect{}
	}
	return d.damage
}

// SetRepaintHighlight requests an outline after the renderer resolves damage.
// Bitmap targets and backends without a presentation overlay use caller paint.
func (d *DisplayList) SetRepaintHighlight(color Color) bool {
	if runtime.GOOS != "darwin" || !d.layerCompositor {
		return false
	}
	d.repaintHighlight = color
	return true
}

// SetNativeDamage stores the host's logical damage before renderer refinement.
func (d *DisplayList) SetNativeDamage(rect Rect) {
	if d != nil {
		d.nativeDamage = rect
	}
}

// NativeDamage returns the host's requested redraw region. Zero means a full frame.
func (d *DisplayList) NativeDamage() Rect {
	if d == nil {
		return Rect{}
	}
	return d.nativeDamage
}

// Compare reports the first rendering difference between two portable command streams.
func (d *DisplayList) Compare(other *DisplayList) error {
	if d == nil || other == nil {
		if d == other {
			return nil
		}
		return fmt.Errorf("one display list is nil")
	}
	if d.clearColor != other.clearColor {
		return fmt.Errorf("clear colors differ: %+v != %+v", d.clearColor, other.clearColor)
	}
	if len(d.commands) != len(other.commands) {
		return fmt.Errorf("command counts differ: %d != %d", len(d.commands), len(other.commands))
	}
	for index := range d.commands {
		if !displayCommandsEqual(d.commands[index], other.commands[index]) {
			return fmt.Errorf("command %d differs", index)
		}
	}
	return nil
}

func displayCommandsEqual(left, right displayCommand) bool {
	if !displayListRectsEqual(left.imageSource, right.imageSource) || left.caret != right.caret || left.caretVisible != right.caretVisible || left.kind != right.kind || !displayListRectsEqual(left.rect, right.rect) ||
		left.transformed != right.transformed || left.transformed && !displayTransformsEqual(left.transform, right.transform) ||
		!displayListFloatsEqual(left.radius, right.radius) || !displayListFloatsEqual(left.stroke, right.stroke) ||
		!displayListFloatsEqual(left.opacity, right.opacity) ||
		left.material != right.material || left.color != right.color || left.edge != right.edge || left.text != right.text || left.style.Weight != right.style.Weight ||
		left.style.Family != right.style.Family || left.style.Italic != right.style.Italic || left.style.CenterInk != right.style.CenterInk ||
		!displayListFloatsEqual(left.style.Size, right.style.Size) || !displayListFloatsEqual(left.style.CellWidth, right.style.CellWidth) || !displayListFloatsEqual(left.rotation, right.rotation) {
		return false
	}
	if len(left.points) != len(right.points) {
		return false
	}
	for index := range left.points {
		if !displayListFloatsEqual(left.points[index].X, right.points[index].X) || !displayListFloatsEqual(left.points[index].Y, right.points[index].Y) {
			return false
		}
	}
	return imagesRenderEqual(left.image, right.image)
}

// displayListRectsEqual ignores sub-pixel float32 drift that cannot affect rendered output.
func displayListRectsEqual(left, right Rect) bool {
	return displayListFloatsEqual(left.X, right.X) && displayListFloatsEqual(left.Y, right.Y) &&
		displayListFloatsEqual(left.Width, right.Width) && displayListFloatsEqual(left.Height, right.Height)
}

func displayListFloatsEqual(left, right float32) bool {
	return float32(math.Abs(float64(left-right))) <= displayListFloatTolerance
}

func imagesRenderEqual(left, right *Image) bool {
	if left == nil || right == nil {
		return left == right
	}
	return left.Width == right.Width && left.Height == right.Height && bytes.Equal(left.NativePixels(), right.NativePixels())
}

type displayCommandKind uint8

// MaxConvexPolygonPoints is the portable vertex limit shared by every native renderer.
const MaxConvexPolygonPoints = 16

const (
	displayCommandFillRoundedRect displayCommandKind = iota
	displayCommandFillConvexPolygon
	displayCommandFillPolygon
	displayCommandStrokeRoundedRect
	displayCommandDrawText
	displayCommandDrawImage
	displayCommandBeginEmbeddedSurfaceOverlay
	displayCommandSetClipRect
	displayCommandClearClip
	displayCommandFloatingMaterial
	displayCommandBeginEdgeFade
	displayCommandEndEdgeFade
	displayCommandBeginOpacity
	displayCommandEndOpacity
	displayCommandClearRect
)

type displayCommand struct {
	// Transform data stays internal until every native encoder can consume it.
	// Untransformed commands preserve their existing coordinate and cache contract.
	transformed  bool
	transform    AffineTransform
	caret        bool
	caretVisible bool
	kind         displayCommandKind
	rect         Rect
	imageSource  Rect // Source pixels; an empty rectangle means the complete image.
	radius       float32
	stroke       float32
	opacity      float32
	color        Color
	edge         Color
	material     FloatingMaterialStyle
	text         string
	style        TextStyle
	image        *Image
	rotation     float32
	points       []Point
}

// FloatingMaterial paints a floating surface's backdrop, tint, and edge in display-list
// order. The renderer samples previously drawn content inside the current clip stack;
// unsupported platforms paint just the tint and edge. Native WebView pixels cannot be
// sampled, so surfaces above them use an opaque tint.
func (d *DisplayList) FloatingMaterial(rect Rect, radius float32, tint, edge Color, styles ...*FloatingMaterialStyle) {
	if rect.Width <= 0 || rect.Height <= 0 {
		return
	}
	var style *FloatingMaterialStyle
	if len(styles) > 0 {
		style = styles[0]
	}
	material := style.Resolved()
	switch nativeFloatingMaterialMode() {
	case floatingMaterialPainted:
		if tint.A != 0 {
			d.FillRoundedRect(rect, radius, tint)
		}
		if edge.A != 0 {
			d.StrokeRoundedRect(rect, radius, 1, edge)
		}
		return
	case floatingMaterialRendered:
		// Opaque panels hide the backdrop. Avoid clearing and reconstructing its
		// rectangle, which can leave a fringe at fractional physical-pixel edges.
		if tint.A == 255 {
			d.FillRoundedRect(rect, radius, tint)
			if edge.A != 0 {
				d.StrokeRoundedRect(rect, radius, 1, edge)
			}
			return
		}
		// WebView already moved later paint onto the overlay, which has no page
		// pixels to blur. Drop the theme's backdrop alpha so the card stays solid.
		if d.overlayBegun {
			tint = opaqueFloatingMaterialTint(tint)
		}
		if d.shouldRecord(rect) {
			d.appendCommand(displayCommand{kind: displayCommandFloatingMaterial, rect: rect, radius: max(float32(0), radius), color: tint, edge: edge, material: material})
		}
		d.floatingMaterials = append(d.floatingMaterials, d.paintTransform().Bounds(rect))
		d.materialMargin = max(d.materialMargin, 3*material.Sigma)
		return
	}
}

// RenderedFloatingMaterialRects returns the surfaces this frame backed with a renderer
// blur, in logical coordinates and without the sample halo. The host applies
// FloatingMaterialSampleMargin when widening later damage so a change under a surface
// covers that surface, without joining adjacent cards into one axis-aligned rect.
// Platforms without a renderer blur return nil.
func (d *DisplayList) RenderedFloatingMaterialRects() []Rect {
	if d == nil || len(d.floatingMaterials) == 0 || nativeFloatingMaterialMode() != floatingMaterialRendered {
		return nil
	}
	return append([]Rect(nil), d.floatingMaterials...)
}

// The launcher records a boundary for every embedded preview, even without floating UI.
// Trailing clip changes alone have no pixels to place above the native view.
func overlayHasContent(commands []displayCommand) bool {
	for _, command := range commands {
		switch command.kind {
		case displayCommandSetClipRect, displayCommandClearClip:
			continue
		default:
			return true
		}
	}
	return false
}

// A full background over transparent pixels can replace the native clear. This
// avoids blending the entire surface again, including on synchronous resizes.
func frameClear(d *DisplayList, size Size, scale float32) (Color, bool) {
	if d.clearColor.A != 0 || len(d.commands) == 0 {
		return d.clearColor, false
	}
	first := d.commands[0]
	if first.kind != displayCommandFillRoundedRect || first.radius != 0 || first.caret || first.transformed ||
		first.rect != (Rect{Width: size.Width, Height: size.Height}) {
		return d.clearColor, false
	}
	// The clear uses copy blending. A fractional edge requires the original
	// coverage mask, particularly when repainting a clipped damage region.
	width, height := float64(size.Width)*float64(scale), float64(size.Height)*float64(scale)
	if width != math.Trunc(width) || height != math.Trunc(height) {
		return d.clearColor, false
	}
	return first.color, true
}

// DeferEmbeddedSurfaceOverlay keeps launcher chrome on the main surface, where
// its material can sample the backdrop, until floating panels cover the WebView.
func (d *DisplayList) DeferEmbeddedSurfaceOverlay(rect Rect) {
	if d == nil || rect.Width <= 0 || rect.Height <= 0 {
		return
	}
	d.pendingEmbeddedOverlay = rect
}

// FlushEmbeddedSurfaceOverlay starts the upper layer after launcher chrome and
// before floating panels, which must cover the native page.
func (d *DisplayList) FlushEmbeddedSurfaceOverlay() {
	if d != nil {
		d.BeginEmbeddedSurfaceOverlay(d.pendingEmbeddedOverlay)
		d.pendingEmbeddedOverlay = Rect{}
	}
}

// BeginEmbeddedSurfaceOverlay splits portable drawing around a platform-owned composition surface.
// The split happens once per frame: every later command already lands on the overlay, so a
// second caller (for example a floating panel drawn after a WebView preview) is a no-op.
func (d *DisplayList) BeginEmbeddedSurfaceOverlay(rect Rect) {
	if d == nil || d.overlayBegun || rect.Width <= 0 || rect.Height <= 0 {
		return
	}
	d.overlayBegun = true
	d.appendCommand(displayCommand{kind: displayCommandBeginEmbeddedSurfaceOverlay, rect: rect})
}

// FillConvexPolygon fills 3 to MaxConvexPolygonPoints ordered vertices with portable edge antialiasing.
func (d *DisplayList) FillConvexPolygon(points []Point, color Color) {
	if len(points) < 3 || len(points) > MaxConvexPolygonPoints {
		return
	}
	minX, maxX := points[0].X, points[0].X
	minY, maxY := points[0].Y, points[0].Y
	turn := float32(0)
	for index, current := range points {
		next := points[(index+1)%len(points)]
		after := points[(index+2)%len(points)]
		if current == next {
			return
		}
		cross := (next.X-current.X)*(after.Y-next.Y) - (next.Y-current.Y)*(after.X-next.X)
		if cross != 0 {
			if turn != 0 && turn*cross < 0 {
				return
			}
			turn = cross
		}
		minX = min(minX, current.X)
		maxX = max(maxX, current.X)
		minY = min(minY, current.Y)
		maxY = max(maxY, current.Y)
	}
	if turn == 0 || maxX <= minX || maxY <= minY {
		return
	}
	bounds := Rect{X: minX, Y: minY, Width: maxX - minX, Height: maxY - minY}
	if !d.shouldRecord(bounds) {
		return
	}
	immutablePoints := append([]Point(nil), points...)
	d.appendCommand(displayCommand{
		kind: displayCommandFillConvexPolygon, rect: bounds, color: color, points: immutablePoints,
	})
}

// FillPolygon fills an arbitrary closed polygon with at least three vertices using the
// non-zero winding rule and portable edge antialiasing, avoiding seams from tessellation.
func (d *DisplayList) FillPolygon(points []Point, color Color) {
	if len(points) < 3 || color.A == 0 {
		return
	}
	cleaned := make([]Point, 0, len(points))
	for _, point := range points {
		if math.IsNaN(float64(point.X)) || math.IsInf(float64(point.X), 0) || math.IsNaN(float64(point.Y)) || math.IsInf(float64(point.Y), 0) {
			return
		}
		if len(cleaned) > 0 && cleaned[len(cleaned)-1] == point {
			continue
		}
		cleaned = append(cleaned, point)
	}
	for len(cleaned) > 1 && cleaned[len(cleaned)-1] == cleaned[0] {
		cleaned = cleaned[:len(cleaned)-1]
	}
	if len(cleaned) < 3 {
		return
	}
	minX, maxX := cleaned[0].X, cleaned[0].X
	minY, maxY := cleaned[0].Y, cleaned[0].Y
	for _, current := range cleaned[1:] {
		minX = min(minX, current.X)
		maxX = max(maxX, current.X)
		minY = min(minY, current.Y)
		maxY = max(maxY, current.Y)
	}
	if maxX <= minX || maxY <= minY {
		return
	}
	bounds := Rect{X: minX, Y: minY, Width: maxX - minX, Height: maxY - minY}
	if !d.shouldRecord(bounds) {
		return
	}
	d.appendCommand(displayCommand{
		kind: displayCommandFillPolygon, rect: bounds, color: color, points: cleaned,
	})
}

// StrokeRoundedRect draws an inset border without filling the interior.
func (d *DisplayList) StrokeRoundedRect(rect Rect, radius, width float32, color Color) {
	if rect.Width <= 0 || rect.Height <= 0 || width <= 0 || !d.shouldRecord(rect) {
		return
	}
	d.appendCommand(displayCommand{
		kind:   displayCommandStrokeRoundedRect,
		rect:   rect,
		radius: max(float32(0), radius),
		stroke: min(width, min(rect.Width, rect.Height)/2),
		color:  color,
	})
}

// PushClipRect fixes rect in the current drawing coordinates and intersects it
// with the enclosing clip. Later transforms do not move an established clip.
func (d *DisplayList) PushClipRect(rect Rect) {
	clip := d.transformedClip(rect)
	d.clipStack = append(d.clipStack, clip)
	d.appendClip(clip)
}

// PopClipRect restores the previous clip rectangle.
func (d *DisplayList) PopClipRect() {
	if len(d.clipStack) == 0 {
		return
	}
	d.clipStack = d.clipStack[:len(d.clipStack)-1]
	if len(d.clipStack) == 0 {
		d.appendCommand(displayCommand{kind: displayCommandClearClip})
		return
	}
	d.appendClip(d.clipStack[len(d.clipStack)-1])
}

// ClipRect returns a conservative clip envelope in current drawing coordinates.
// Native rendering retains the exact polygon even when this envelope is larger.
func (d *DisplayList) ClipRect() (Rect, bool) {
	if len(d.clipStack) == 0 {
		return Rect{}, false
	}
	clip := d.clipStack[len(d.clipStack)-1]
	if transform := d.paintTransform(); transform != IdentityTransform() {
		inverse, ok := transform.Inverse()
		if !ok {
			return Rect{}, true
		}
		return inverse.Bounds(clip.rect), true
	}
	return clip.rect, true
}

func intersectRects(left, right Rect) Rect {
	x := max(left.X, right.X)
	y := max(left.Y, right.Y)
	rightEdge := min(left.X+left.Width, right.X+right.Width)
	bottomEdge := min(left.Y+left.Height, right.Y+right.Height)
	return Rect{X: x, Y: y, Width: max(float32(0), rightEdge-x), Height: max(float32(0), bottomEdge-y)}
}

// Clear replaces the entire frame. The host clears to transparent before
// widget scopes. An explicit opaque clear can also target a filtered list.
func (d *DisplayList) Clear(color Color) {
	if color.A != 0 && d.filter != nil {
		color = d.filter.Color("Background", color)
	}
	d.clearColor = color
}

// FillRect fills an axis-aligned rectangle.
func (d *DisplayList) FillRect(rect Rect, color Color) {
	d.FillRoundedRect(rect, 0, color)
}

// DrawCaret retains the hidden phase too, so a blink can reuse the pixels beneath the caret.
func (d *DisplayList) DrawCaret(rect Rect, color Color, visible bool) {
	if clip, ok := d.ClipRect(); ok {
		rect = intersectRects(rect, clip)
	}
	if rect.Width <= 0 || rect.Height <= 0 || !d.shouldRecord(rect) {
		return
	}
	d.appendCommand(displayCommand{kind: displayCommandFillRoundedRect, rect: rect, color: color, caret: true, caretVisible: visible})
}

// FillRoundedRect fills an axis-aligned rectangle with a uniform corner radius.
func (d *DisplayList) FillRoundedRect(rect Rect, radius float32, color Color) {
	if rect.Width <= 0 || rect.Height <= 0 || !d.shouldRecord(rect) {
		return
	}
	if radius < 0 {
		radius = 0
	}
	d.appendCommand(displayCommand{
		kind:   displayCommandFillRoundedRect,
		rect:   rect,
		radius: radius,
		color:  color,
	})
}

// DrawText draws one non-wrapping line using the platform UI font.
func (d *DisplayList) DrawText(text string, rect Rect, style TextStyle, color Color) {
	if text == "" || rect.Width <= 0 || rect.Height <= 0 || style.Size <= 0 || !d.shouldRecord(rect) {
		return
	}
	style.normalizeFont()
	if style.CellWidth < 0 {
		style.CellWidth = 0
	}
	if style.CellWidth > 0 && !nativeSupportsCellWidth && utf8.RuneCountInString(text) > 1 {
		// Only the Windows renderer lays a run out on a fixed advance. Other renderers draw each
		// character in its own cell slot so terminal columns stay aligned.
		slot := style
		slot.CellWidth = 0
		x := rect.X
		for _, r := range text {
			if r != ' ' {
				d.DrawText(string(r), Rect{X: x, Y: rect.Y, Width: style.CellWidth, Height: rect.Height}, slot, color)
			}
			x += style.CellWidth
		}
		return
	}
	d.appendCommand(displayCommand{
		kind:  displayCommandDrawText,
		rect:  rect,
		color: color,
		text:  text,
		style: style,
	})
}

// DrawImage scales one immutable raster image into the destination rectangle.
func (d *DisplayList) DrawImage(image *Image, rect Rect) {
	d.DrawRotatedImage(image, rect, 0)
}

// DrawRotatedImage scales an image into rect and rotates it around the destination center.
func (d *DisplayList) DrawRotatedImage(image *Image, rect Rect, radians float32) {
	d.DrawRotatedRoundedImage(image, rect, radians, 0)
}

// Resolve only visible draws. Region draws need the pixel dimensions of the full image.
func (d *DisplayList) rasterAtDestination(img *Image, width, height float32) *Image {
	scale := d.RasterScale
	if scale <= 0 {
		scale = 1
	}
	return img.RasterAt(int(math.Ceil(float64(width*scale))), int(math.Ceil(float64(height*scale))))
}

// DrawRotatedRoundedImage scales, clips, and rotates an image around the destination center.
func (d *DisplayList) DrawRotatedRoundedImage(image *Image, rect Rect, radians, radius float32) {
	if image == nil || image.Width <= 0 || image.Height <= 0 || rect.Width <= 0 || rect.Height <= 0 || !d.shouldRecord(rotatedRectBounds(rect, radians)) {
		return
	}
	if image.IsScalable() {
		image = d.rasterAtDestination(image, rect.Width, rect.Height)
	}
	if image == nil || len(image.NativePixels()) == 0 {
		return
	}
	d.appendCommand(displayCommand{kind: displayCommandDrawImage, rect: rect, image: image, rotation: radians, radius: min(max(float32(0), radius), min(rect.Width, rect.Height)/2)})
}

func (d *DisplayList) shouldRecord(rect Rect) bool {
	if d == nil || d.snapshotDepth > 0 || d.damage.Width <= 0 || d.damage.Height <= 0 {
		return true
	}
	transform := d.paintTransform()
	if !transform.Finite() {
		// Preserve invalid commands so native/reference encoders report the error.
		return true
	}
	rect = transform.Bounds(rect)
	if !rectsOverlap(rect, d.damage) {
		return false
	}
	if len(d.clipStack) > 0 && !rectsOverlap(rect, d.clipStack[len(d.clipStack)-1].rect) {
		return false
	}
	return true
}

func rectsOverlap(left, right Rect) bool {
	return left.Width > 0 && left.Height > 0 && right.Width > 0 && right.Height > 0 && left.X < right.X+right.Width && right.X < left.X+left.Width && left.Y < right.Y+right.Height && right.Y < left.Y+left.Height
}

func rotatedRectBounds(rect Rect, radians float32) Rect {
	if radians == 0 {
		return rect
	}
	sine := math.Abs(math.Sin(float64(radians)))
	cosine := math.Abs(math.Cos(float64(radians)))
	width := float32(float64(rect.Width)*cosine + float64(rect.Height)*sine)
	height := float32(float64(rect.Width)*sine + float64(rect.Height)*cosine)
	centerX := rect.X + rect.Width/2
	centerY := rect.Y + rect.Height/2
	return Rect{X: centerX - width/2, Y: centerY - height/2, Width: width, Height: height}
}

// BeginEdgeFade isolates content so its alpha can fade without covering glass behind it.
// Top and bottom are logical distances, clamped to keep the ramps from overlapping.
func (d *DisplayList) BeginEdgeFade(rect Rect, top, bottom float32) {
	d.recordEdgeFade(displayCommandBeginEdgeFade, rect, top, bottom)
}

// EndEdgeFade composites the isolated content back onto the window.
func (d *DisplayList) EndEdgeFade(rect Rect, top, bottom float32) {
	d.recordEdgeFade(displayCommandEndEdgeFade, rect, top, bottom)
}

// BeginHorizontalEdgeFade isolates content with left and right alpha ramps in logical units.
func (d *DisplayList) BeginHorizontalEdgeFade(rect Rect, left, right float32) {
	d.recordHorizontalEdgeFade(displayCommandBeginEdgeFade, rect, left, right)
}

// EndHorizontalEdgeFade composites the content with the same horizontal mask.
func (d *DisplayList) EndHorizontalEdgeFade(rect Rect, left, right float32) {
	d.recordHorizontalEdgeFade(displayCommandEndEdgeFade, rect, left, right)
}

// recordHorizontalEdgeFade rotates the mask's local axes while leaving the content in place.
func (d *DisplayList) recordHorizontalEdgeFade(kind displayCommandKind, rect Rect, left, right float32) {
	d.PushTransform(AffineTransform{B: -1, C: 1})
	d.recordEdgeFade(kind, Rect{X: -rect.Y - rect.Height, Y: rect.X, Width: rect.Height, Height: rect.Width}, left, right)
	d.PopTransform()
}

func (d *DisplayList) recordEdgeFade(kind displayCommandKind, rect Rect, top, bottom float32) {
	d.appendCommand(displayCommand{kind: kind, rect: rect,
		radius: min(max(float32(0), top), rect.Height/2), stroke: min(max(float32(0), bottom), rect.Height/2)})
	// Native layer boundaries clear the current clip; restore the portable clip state.
	if len(d.clipStack) > 0 {
		d.appendClip(d.clipStack[len(d.clipStack)-1])
	}
}

func (d *DisplayList) FloatingMaterialSampleMargin() float32 { return d.materialMargin }

// BeginOpacity isolates a subtree before applying alpha to the combined result.
// Bounds are logical paint bounds, including overflow; callers must pair EndOpacity.
func (d *DisplayList) BeginOpacity(bounds Rect, opacity float32) {
	if math.IsNaN(float64(opacity)) {
		opacity = 1
	}
	d.appendCommand(displayCommand{kind: displayCommandBeginOpacity, rect: bounds, opacity: min(float32(1), max(float32(0), opacity))})
	// Native layer entry clears the active clip. Replay it inside the layer as
	// well as at exit, so nested groups cannot paint outside an ancestor clip.
	if len(d.clipStack) > 0 {
		d.appendClip(d.clipStack[len(d.clipStack)-1])
	}
}

// EndOpacity composites a completed group and restores its enclosing clip.
func (d *DisplayList) EndOpacity(bounds Rect, opacity float32) {
	if math.IsNaN(float64(opacity)) {
		opacity = 1
	}
	d.appendCommand(displayCommand{kind: displayCommandEndOpacity, rect: bounds, opacity: min(float32(1), max(float32(0), opacity))})
	if len(d.clipStack) > 0 {
		d.appendClip(d.clipStack[len(d.clipStack)-1])
	}
}

// DrawImageRegion samples a source-pixel rectangle from a shared immutable atlas.
// Destination geometry stays logical; source coordinates never follow display DPI.
func (d *DisplayList) DrawImageRegion(image *Image, source, destination Rect) {
	d.DrawRoundedImageRegion(image, source, destination, 0)
}

// DrawRoundedImageRegion clips the destination in logical units while sampling the source in pixels.
func (d *DisplayList) DrawRoundedImageRegion(image *Image, source, destination Rect, radius float32) {
	if image == nil || (math.IsNaN(float64(source.X+source.Y+source.Width+source.Height)) || math.IsInf(float64(source.X+source.Y+source.Width+source.Height), 0)) || source.X < 0 || source.Y < 0 || source.Width <= 0 || source.Height <= 0 || source.X+source.Width > float32(image.Width) || source.Y+source.Height > float32(image.Height) || destination.Width <= 0 || destination.Height <= 0 || !d.shouldRecord(destination) {
		return
	}
	if image.IsScalable() {
		width, height := float32(image.Width), float32(image.Height)
		image = d.rasterAtDestination(image, destination.Width*(width/source.Width), destination.Height*(height/source.Height))
		if image == nil {
			return
		}
		sx, sy := float32(image.Width)/width, float32(image.Height)/height
		source = Rect{X: source.X * sx, Y: source.Y * sy, Width: source.Width * sx, Height: source.Height * sy}
	}
	if len(image.NativePixels()) == 0 {
		return
	}
	d.appendCommand(displayCommand{kind: displayCommandDrawImage, rect: destination, image: image, imageSource: source, radius: min(max(0, radius), min(destination.Width, destination.Height)/2)})
}

// sourceRect resolves the backward-compatible full-image default at encoder boundaries.
func (c displayCommand) sourceRect() Rect {
	if c.imageSource.Width > 0 && c.imageSource.Height > 0 {
		return c.imageSource
	}
	return Rect{Width: float32(c.image.Width), Height: float32(c.image.Height)}
}
