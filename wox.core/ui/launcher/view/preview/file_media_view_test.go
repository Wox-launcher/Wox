package preview

import (
	"image"
	"math"
	"testing"

	"wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	"wox/ui/widget"
)

// A pinch over the PDF page must use the same local anchor as wheel zoom and leave the footer alone.
func TestFileMediaPDFMagnify(t *testing.T) {
	page, err := woxui.NewImageFromPackedRGBA(image.NewRGBA(image.Rect(0, 0, 128, 128)))
	if err != nil {
		t.Fatal(err)
	}
	p := FileMediaProps{ID: "sample.pdf", Page: 1, Pages: 1, Width: 280, Height: 320, Frame: page}
	host := widget.NewHost(func(woxui.FrameInfo) widget.Widget {
		return widget.Container{Padding: widget.Insets{Left: 300, Top: 60}, Child: FileMedia(p)}
	})
	defer host.Dispose()
	host.AttachServices(terminalPreviewHostServices{})
	draw := func(scale float32) *woxui.DisplayList {
		list := &woxui.DisplayList{}
		host.Frame(list, woxui.FrameInfo{
			Size:      woxui.Size{Width: 580, Height: 380},
			PixelSize: woxui.PixelSize{Width: int(580 * scale), Height: int(380 * scale)},
			Scale:     scale,
		})
		return list
	}
	fit := draw(2)
	anchor := woxui.Point{X: 410, Y: 180}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMagnify, Position: anchor, Magnification: 0.25})
	enlarged := draw(2)
	if enlarged.Compare(fit) == nil {
		t.Fatal("spreading two fingers did not enlarge the PDF")
	}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMagnify, Position: woxui.Point{X: 440, Y: 360}, Magnification: 0.5})
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMagnify, Position: woxui.Point{X: 80, Y: 180}, Magnification: 0.5})
	if err := draw(2).Compare(enlarged); err != nil {
		t.Fatalf("pinching outside the page changed the zoom: %v", err)
	}
	if err := draw(1.5).Compare(enlarged); err != nil {
		t.Fatalf("changing display scale moved the zoomed page: %v", err)
	}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMagnify, Position: anchor, Magnification: -0.2})
	if err := draw(1.5).Compare(fit); err != nil {
		t.Fatalf("pinching inward did not restore the fitted page: %v", err)
	}
	// A large wheel delta is capped at 1.25x, matching the pinch above.
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerScroll, Position: anchor, Scroll: woxui.Point{Y: 80}})
	if err := draw(1.5).Compare(enlarged); err != nil {
		t.Fatalf("wheel and pinch zoom differ at the same anchor: %v", err)
	}
}

func TestFileMediaControls(t *testing.T) {
	frame, err := woxui.NewImageFromPackedRGBA(image.NewRGBA(image.Rect(0, 0, 64, 32)))
	if err != nil {
		t.Fatal(err)
	}
	for _, width := range []float32{164, 360, 512} {
		for _, density := range []float32{0.9, 1.2} {
			var position, volume float64
			var muted bool
			var toggles, page int
			p := FileMediaProps{
				ID: "test", Width: width, Height: 240, Duration: 120, Position: 10, Frame: frame,
				Theme:  component.Theme{Controls: component.ControlTheme{DensityScale: density}},
				OnSeek: func(next float64) { position = next }, OnToggle: func() { toggles++ },
				OnVolume: func(next float64) { volume = next }, OnMute: func() { muted = true },
				OnPage: func(next int) { page = next },
			}
			host := widget.NewHost(func(woxui.FrameInfo) widget.Widget { return FileMedia(p) })
			host.AttachServices(terminalPreviewHostServices{})
			draw := func() {
				host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: p.Width, Height: p.Height}, Scale: 2})
			}
			draw()
			bounds := func(key widget.Key) woxui.Rect {
				rect, ok := host.BoundsForKey(key)
				if !ok || rect.Width <= 0 || rect.X < 0 || rect.X+rect.Width > p.Width+0.01 || rect.Y+rect.Height > p.Height+0.01 {
					t.Fatalf("width=%v density=%v %v: %+v", width, density, key, rect)
				}
				return rect
			}
			tap := func(key widget.Key) {
				rect := bounds(key)
				point := woxui.Point{X: rect.X + rect.Width/2, Y: rect.Y + rect.Height/2}
				host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Button: woxui.PointerButtonPrimary, Position: point})
				host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary, Position: point})
				draw()
			}
			tap("file-preview-mute")
			if !muted {
				t.Fatal("missing mute action")
			}
			if width > 380*density {
				tap("file-preview-volume")
				if math.Abs(volume-0.5) > 0.01 {
					t.Fatalf("volume=%v", volume)
				}
			}
			tap("file-preview-toggle")
			tap("file-preview-position")
			if toggles != 1 || math.Abs(position-60) > 0.1 {
				t.Fatalf("toggle=%v, position=%v", toggles, position)
			}
			rect := bounds("file-preview-position")
			point := woxui.Point{X: rect.X + 1, Y: rect.Y + rect.Height/2}
			host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Button: woxui.PointerButtonPrimary, Position: point})
			point.X += rect.Width
			host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: point})
			host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary, Position: point})
			if position != 120 {
				t.Fatalf("drag did not seek: %v", position)
			}
			p.Page, p.Pages = 1, 2
			draw()
			tap("file-preview-previous")
			if page != 0 {
				t.Fatal("previous must be disabled on page 1")
			}
			tap("file-preview-next")
			if page != 2 {
				t.Fatalf("requested page %d", page)
			}
		}
	}
}
