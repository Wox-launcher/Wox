//go:build windows || darwin || linux

package window

import (
	"runtime"
	"testing"
)

// Some system fonts lack a medium face. The macOS system font has all three,
// so its ink coverage can also catch a swapped or silently ignored bridge ID.
func TestNativeTextWeights(t *testing.T) {
	_, draw := nativeTransformTarget(t, 320, 64)
	for _, scale := range []float32{1, 1.5, 2} {
		previous := 0
		for _, weight := range []FontWeight{FontWeightRegular, FontWeightMedium, FontWeightSemibold} {
			var list DisplayList
			list.DrawText("Medium Wox", Rect{Width: 160, Height: 32}, TextStyle{Size: 15, Weight: weight}, Color{A: 255})
			pixels := draw(&list, scale)
			ink := 0
			for i := 3; i < len(pixels.Pix); i += 4 {
				ink += int(pixels.Pix[i])
			}
			if ink == 0 || (runtime.GOOS == "darwin" && ink <= previous) {
				t.Errorf("scale %g, weight %d: ink coverage %d, previous %d", scale, weight, ink, previous)
			}
			previous = ink
		}
	}
}
