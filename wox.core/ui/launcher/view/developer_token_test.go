package view

import (
	"strings"
	"testing"

	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// Drive the retained controls through real hit testing, including a rebuild while held.
func TestDeveloperTokenRow(t *testing.T) {
	for _, scale := range []float32{1, 1.5, 2} {
		const width = 520
		token := strings.Repeat("0123456789abcdef", 4)
		var visible bool
		var copies, rotations int
		host := widget.NewHost(func(ui.FrameInfo) widget.Widget {
			p := DeveloperTokenRowProps{
				Title: "Access token", Width: width, RevealLabel: "Hold to show", CopyLabel: "Copy", RotateLabel: "Regenerate",
				OnReveal: func(held bool) { visible = held }, OnCopy: func() { copies++ }, OnRotate: func() { rotations++ },
			}
			if visible {
				p.Token = token
			}
			return DeveloperTokenRow(p)
		})
		host.AttachServices(actionSearchHostServices{})
		host.SetWindowFocused(true)
		frame := func() {
			host.Frame(&ui.DisplayList{}, ui.FrameInfo{Size: ui.Size{Width: width, Height: 160}, Scale: scale,
				PixelSize: ui.PixelSize{Width: int(width * scale), Height: int(160 * scale)}})
		}
		frame()
		bounds := func(key widget.Key) ui.Rect {
			r, ok := host.BoundsForKey(key)
			if !ok || r.Width <= 0 || r.Height <= 0 {
				t.Fatalf("missing control %s at scale %v", key, scale)
			}
			return r
		}
		eye, copyButton, rotate := bounds(DeveloperTokenRevealKey), bounds("setting-button-DeveloperAPICopy"), bounds("setting-button-DeveloperAPIRotate")
		if eye.Y != copyButton.Y || eye.Y != rotate.Y || eye.X+eye.Width > copyButton.X || copyButton.X+copyButton.Width > rotate.X || rotate.X+rotate.Width > width {
			t.Fatalf("misaligned controls at scale %v: %+v %+v %+v", scale, eye, copyButton, rotate)
		}
		pointer := func(kind ui.PointerEventKind, r ui.Rect) {
			host.Pointer(ui.PointerEvent{Kind: kind, Button: ui.PointerButtonPrimary, Position: ui.Point{X: r.X + r.Width/2, Y: r.Y + r.Height/2}})
		}
		for _, end := range []string{"release", "leave", "blur"} {
			host.SetWindowFocused(true)
			pointer(ui.PointerMove, eye)
			pointer(ui.PointerDown, eye)
			frame()
			if !visible || bounds(DeveloperTokenRevealKey) != eye {
				t.Fatalf("holding the eye must reveal the token without moving the button at scale %v", scale)
			}
			switch end {
			case "release":
				pointer(ui.PointerUp, eye)
			case "leave":
				pointer(ui.PointerMove, copyButton)
			case "blur":
				host.SetWindowFocused(false)
			}
			if visible {
				t.Fatalf("token still visible after %s", end)
			}
			pointer(ui.PointerUp, eye)
			frame()
		}
		host.SetWindowFocused(true)
		if !host.RequestFocus(DeveloperTokenRevealKey) {
			t.Fatal("cannot focus the eye")
		}
		for _, down := range []bool{true, false} {
			if !host.Key(ui.KeyEvent{Key: ui.KeySpace, Down: down}) || visible != down {
				t.Fatalf("token visibility must follow Space, down=%v", down)
			}
		}
		for _, button := range []ui.Rect{copyButton, rotate} {
			pointer(ui.PointerDown, button)
			pointer(ui.PointerUp, button)
		}
		if visible || copies != 1 || rotations != 1 {
			t.Fatalf("visible=%t copies=%d rotations=%d", visible, copies, rotations)
		}
		host.Dispose()
	}
}
