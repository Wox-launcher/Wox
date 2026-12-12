package preview

import (
	"image"
	"math"
	"testing"

	"wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	"wox/ui/widget"
)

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
