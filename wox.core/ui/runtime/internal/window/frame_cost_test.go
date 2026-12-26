//go:build windows || linux

package window

import "testing"

// Read back each frame to include completed renderer work, not just queued draws.
func BenchmarkNativeFrame(b *testing.B) {
	for _, scene := range []string{"Background", "Panels"} {
		b.Run(scene, func(b *testing.B) {
			_, draw := nativeTransformTarget(b, 960, 600)
			var d DisplayList
			d.FillRect(Rect{Width: 960, Height: 600}, Color{R: 30, G: 90, B: 180, A: 192})
			if scene == "Panels" {
				for _, bounds := range []Rect{
					{Y: 550, Width: 960, Height: 50},
					{X: 520, Y: 110, Width: 400, Height: 420},
					{X: 330, Y: 220, Width: 160, Height: 44},
				} {
					d.FloatingMaterial(bounds, 8, Color{R: 90, B: 80, A: 80}, Color{})
				}
			}
			draw(&d, 1)
			for b.Loop() {
				draw(&d, 1)
			}
		})
	}
}
