package component

import (
	"testing"
	"time"

	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// The badge fades in without moving the image or taking clicks away from it.
func TestImageZoomHintHover(t *testing.T) {
	for _, theme := range []ControlTheme{
		{DensityScale: 0.9, Surface: ui.Color{R: 255, G: 255, B: 255, A: 255}, Text: ui.Color{A: 255}},
		{DensityScale: 1.2, Dark: true, Surface: ui.Color{A: 255}, Text: ui.Color{R: 255, G: 255, B: 255, A: 255}},
	} {
		taps := 0
		var zoomAt ui.Point
		bounds := ui.Rect{X: 20, Y: 10, Width: 120, Height: 80}
		gesture := WoxImageZoomHint("preview", widget.Gesture{
			ID: "preview", Child: widget.Container{Width: 160, Height: 100},
			OnTap: func() { taps++ },
			OnPointer: func(e ui.PointerEvent) bool {
				if e.Kind != ui.PointerMagnify {
					return false
				}
				zoomAt = e.Position
				return true
			},
		}, bounds, theme, "Click to enlarge")
		tip := gesture.Child.(widget.Stack).Children[1].Child.(widget.Stateful).Widget.(TooltipProps)
		if tip.Delay != 500*time.Millisecond || tip.Message != "Click to enlarge" {
			t.Fatalf("unexpected hint: %+v", tip)
		}
		host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return gesture })
		services := &chipHoverHostServices{}
		host.AttachServices(services)
		defer host.Dispose()
		now := time.Unix(1, 0)
		host.SetAnimationClock(func() time.Time { return now })
		// Sample the badge background inside the inset, away from the glyph.
		point := ui.Point{X: bounds.X + bounds.Width - theme.Scaled(13), Y: bounds.Y + theme.Scaled(13)}
		if pixel := controlTransitionPixel(t, host, point, 1); pixel.A != 0 {
			t.Fatalf("idle badge: %+v", pixel)
		}
		host.Pointer(ui.PointerEvent{Kind: ui.PointerMove, Position: point})
		if services.lastCursor != ui.PointerCursorZoomIn {
			t.Fatalf("image cursor = %v", services.lastCursor)
		}
		controlTransitionPixel(t, host, point, 1)
		now = now.Add(60 * time.Millisecond)
		mid := controlTransitionPixel(t, host, point, 1.5)
		now = now.Add(60 * time.Millisecond)
		end := controlTransitionPixel(t, host, point, 2)
		if mid.A == 0 || mid.A >= end.A || end.A == 255 {
			t.Fatalf("badge fade: mid=%+v end=%+v", mid, end)
		}
		clickHostAt(host, point)
		host.Pointer(ui.PointerEvent{Kind: ui.PointerMagnify, Position: point, Magnification: 0.5})
		if taps != 1 || zoomAt != point {
			t.Fatalf("taps=%d zoom at %+v, want one tap and %+v", taps, zoomAt, point)
		}
		host.Pointer(ui.PointerEvent{Kind: ui.PointerMove, Position: ui.Point{X: 5, Y: 5}})
		if pixel := controlTransitionPixel(t, host, point, 2); pixel.A != 0 || services.lastCursor != ui.PointerCursorDefault || host.OverlayOwner() != "" {
			t.Fatalf("hint remained over padding: %+v cursor=%v", pixel, services.lastCursor)
		}
	}
}

// Markdown keeps its accessible image label and only advertises an available action.
func TestMarkdownImageZoomHint(t *testing.T) {
	block := ParseMarkdown("![](/cover.png)").blocks[0]
	props := MarkdownProps{ID: "markdown", EnlargeImageLabel: "Click to enlarge", ResolveImage: func(string) (*ui.Image, string) { return &ui.Image{Width: 120, Height: 60}, "" }}
	plain, _ := markdownImageFrame(block, props, 120, true, 0, 1)
	if _, ok := plain.(widget.Align); !ok {
		t.Fatalf("noninteractive image = %T", plain)
	}
	var opened string
	props.OnOpenImage = func(path string) { opened = path }
	view, _ := markdownImageFrame(block, props, 120, true, 0, 1)
	semantics := view.(widget.Semantics)
	if semantics.Label != props.EnlargeImageLabel {
		t.Fatalf("image label = %q", semantics.Label)
	}
	host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return view })
	defer host.Dispose()
	services := &chipHoverHostServices{}
	host.AttachServices(services)
	host.Frame(&ui.DisplayList{}, ui.FrameInfo{Size: ui.Size{Width: 120, Height: 60}, Scale: 2})
	point := ui.Point{X: 60, Y: 30}
	host.Pointer(ui.PointerEvent{Kind: ui.PointerMove, Position: point})
	clickHostAt(host, point)
	if services.lastCursor != ui.PointerCursorZoomIn || opened != "/cover.png" {
		t.Fatalf("cursor=%v opened=%q", services.lastCursor, opened)
	}
}
