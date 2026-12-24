package window

import (
	"image"
	"math"
	"testing"
)

// Check the rendered outline, since a centered line box can still have asymmetric whitespace.
func TestDarwinCenteredTextInk(t *testing.T) {
	_, draw := nativeTransformTarget(t, 64, 64)
	line := Rect{X: 10.5, Y: 7, Width: 11, Height: 14}
	d := &DisplayList{}
	d.DrawText("↵", line, TextStyle{Size: 11, CenterInk: true}, Color{A: 255})
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		pixels := draw(d, scale)
		var ink image.Rectangle
		for y := 0; y < pixels.Bounds().Dy(); y++ {
			for x := 0; x < pixels.Bounds().Dx(); x++ {
				if pixels.RGBAAt(x, y).A >= 64 {
					ink = ink.Union(image.Rect(x, y, x+1, y+1))
				}
			}
		}
		dx := float64(ink.Min.X+ink.Max.X)/2 - float64((line.X+line.Width/2)*scale)
		dy := float64(ink.Min.Y+ink.Max.Y)/2 - float64((line.Y+line.Height/2)*scale)
		if ink.Empty() || math.Abs(dx) > 0.5 || math.Abs(dy) > 0.5 {
			t.Errorf("scale %g: ink %v offset (%g, %g) physical pixels", scale, ink, dx, dy)
		}
	}
}
