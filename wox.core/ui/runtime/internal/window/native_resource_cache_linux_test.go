//go:build linux

package window

import "testing"

// Contrast a warm oversized workspace with a newly allocated one. Reading
// past the smaller active rectangle can leak red into the blue panel.
func TestLinuxBlurStorage(t *testing.T) {
	r, draw := nativeTransformTarget(t, 960, 600)
	target := r.(linuxTransformTestRenderer).target
	const frameBytes = 960 * 600 * 4
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		var large, small DisplayList
		large.Clear(Color{R: 255, A: 255})
		large.FloatingMaterial(Rect{Width: 960 / scale, Height: 600 / scale}, 0, Color{}, Color{})
		draw(&large, scale)
		warm, frame := target.storageBytes()
		if warm <= frameBytes || frame != frameBytes {
			t.Fatalf("missing blur scratch: %d frame: %d", warm, frame)
		}
		small.Clear(Color{B: 255, A: 255})
		small.FillRect(Rect{X: 61, Width: 100, Height: 150}, Color{G: 255, A: 255})
		small.FloatingMaterial(Rect{X: 19, Y: 12, Width: 125, Height: 67}, 4, Color{}, Color{})
		got := draw(&small, scale)
		if retained, _ := target.storageBytes(); retained != warm {
			t.Fatalf("workspace resized from %d to %d", warm, retained)
		}
		target.trimStorage(false)
		if used, frame := target.storageBytes(); used != 0 || frame != frameBytes {
			t.Fatalf("idle cache: %d frame: %d", used, frame)
		}
		want := draw(&small, scale)
		for i, v := range got.Pix {
			if delta := int(v) - int(want.Pix[i]); delta < -1 || delta > 1 {
				t.Fatalf("scale %g stale sample at byte %d: %d vs %d", scale, i, v, want.Pix[i])
			}
		}
		target.trimStorage(true)
		if used, frame := target.storageBytes(); used != 0 || frame != 0 {
			t.Fatalf("hidden cache: %d frame: %d", used, frame)
		}
		small.SetNativeDamage(Rect{Width: 8, Height: 8})
		if got := draw(&small, scale); got.RGBAAt(900, 550) != want.RGBAAt(900, 550) {
			t.Fatal("first frame after hide lost pixels outside damage")
		}
	}
}

func TestLinuxResourceCacheTracksGenerationAndRelease(t *testing.T) {
	if result := testLinuxResourceCacheGeneration(); result != 0 {
		t.Fatalf("Linux resource cache generation/release check failed, status=%d", result)
	}
}
