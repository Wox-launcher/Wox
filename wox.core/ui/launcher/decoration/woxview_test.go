package decoration_test

import (
	"bytes"
	"testing"
	"time"

	"wox/ui/launcher/decoration"
	"wox/ui/launcher/decoration/calendar"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/ui/woxview"
)

// Reusing layout must refresh both surfaces, including after an idle trim.
func TestSeasonalRetainedPlayback(t *testing.T) {
	for _, def := range calendar.All() {
		t.Run(def.ID, func(t *testing.T) {
			scene := def.New()
			art, err := scene.Compile()
			if err != nil {
				t.Fatal(err)
			}
			painter := woxview.NewDecorationPainter(nil, &widget.ImageBudget{Limit: 16 << 20})
			defer painter.Close()
			for i := range 4 {
				if i == 2 {
					scene.ReleaseImages()
				}
				frame := decoration.Frame{FrameInfo: ui.FrameInfo{Size: ui.Size{Width: 640, Height: def.Height}, Scale: 1.5}, Density: 1.1, Elapsed: time.Duration(i+1) * time.Minute, LauncherHeight: 190, ReducedMotion: i == 3}
				edge := scene.Update(frame)
				var list ui.DisplayList
				wait := painter.Paint(art.Outer, woxview.BuildProps{DisplayScale: frame.Scale}, &list, ui.Rect{Width: 640, Height: def.Height}, frame.Elapsed, time.Second/60, 1)
				if list.ImageDrawCount() == 0 || (wait > 0) == frame.ReducedMotion {
					t.Fatalf("frame %d: images=%d, delay=%v", i, list.ImageDrawCount(), wait)
				}
				var inner ui.DisplayList
				if next := painter.Paint(art.Foreground, woxview.BuildProps{DisplayScale: frame.Scale}, &inner, ui.Rect{Width: 640, Height: 190}, frame.Elapsed, time.Second/60, 1); next != 0 {
					t.Fatal("foreground requested an independent tick")
				}
				if (edge != (decoration.LauncherEdge{})) != (inner.CommandCount() > 0) {
					t.Fatalf("frame %d: foreground did not match outer pose", i)
				}
			}
		})
	}
}

// After the initial scene update, the painter alone must advance the actors.
// Reduced motion must keep the same pixels, even as the host clock continues.
func TestCelebrationClockPlayback(t *testing.T) {
	for _, id := range []string{"new_year", "lunar_new_year"} {
		t.Run(id, func(t *testing.T) {
			def := calendar.ByID(id)
			scene := def.New()
			art, err := scene.Compile()
			if err != nil {
				t.Fatal(err)
			}
			painter := woxview.NewDecorationPainter(nil, nil)
			defer painter.Close()
			frame := decoration.Frame{FrameInfo: ui.FrameInfo{Size: ui.Size{Width: 640, Height: def.Height}, Scale: 1.5}, Density: 1, CornerRadius: 14, Elapsed: 3 * time.Second, Now: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)}
			paint := func(at time.Duration) []byte {
				var list ui.DisplayList
				painter.Paint(art.Outer, woxview.BuildProps{DisplayScale: frame.Scale}, &list, ui.Rect{Width: frame.Size.Width, Height: frame.Size.Height}, at, time.Second/60, 1)
				r, _ := ui.NewSoftwareRenderer(int(frame.Size.Width), int(frame.Size.Height))
				if err := r.Render(&list); err != nil {
					t.Fatal(err)
				}
				return r.RGBA().Pix
			}
			scene.Update(frame)
			first := paint(frame.Elapsed)
			if bytes.Equal(first, paint(7*time.Second)) || !bytes.Equal(first, paint(frame.Elapsed)) {
				t.Fatal("clock did not advance and rewind deterministically")
			}
			frame.ReducedMotion = true
			scene.Update(frame)
			if !bytes.Equal(paint(0), paint(7*time.Second)) {
				t.Fatal("still composition advanced")
			}
			frame.ReducedMotion = false
			scene.Update(frame)
			if !bytes.Equal(first, paint(frame.Elapsed)) {
				t.Fatal("animation did not resume at the host time")
			}
		})
	}
}
