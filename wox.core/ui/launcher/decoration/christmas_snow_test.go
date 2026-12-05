package decoration

import (
	"math"
	"testing"
	"time"

	ui "wox/ui/runtime"
)

// Moving flakes must keep their opacity without issuing translucent path draws
// from a second window while the launcher is painting.
func TestSnowflakeSpriteFrames(t *testing.T) {
	const width, height = 64, 90
	effect := newSnowfall()
	effect.flakes = []winterFlake{{x: 0.5, phase: 0.5, period: 4, radius: 4, alpha: 0.5}}
	frame := Frame{FrameInfo: ui.FrameInfo{Size: ui.Size{Width: width, Height: height}, Scale: 1}, Density: 1}
	renderer, err := ui.NewSoftwareRenderer(width, height)
	if err != nil {
		t.Fatal(err)
	}
	for _, elapsed := range []time.Duration{0, time.Second} {
		frame.Elapsed = elapsed
		var list ui.DisplayList
		effect.Draw(&list, frame)
		if list.ImageDrawCount() == 0 || list.ImageDrawCount() != list.CommandCount() {
			t.Fatal("snow frames must draw cached images only")
		}
		if err := renderer.Render(&list); err != nil {
			t.Fatal(err)
		}
		y := 41
		if elapsed == time.Second {
			y = 63
		}
		pixels := renderer.RGBA()
		if a := pixels.RGBAAt(width/2, y).A; a < 125 || a > 131 {
			t.Fatalf("flake at %v has center alpha %d, want half opacity", elapsed, a)
		}
		if a := pixels.RGBAAt(width/2-4, y-4).A; a != 0 {
			t.Fatalf("flake at %v has a visible rectangular corner", elapsed)
		}
	}
}

// TestWinterSnowBankScale checks that the desktop scale changes the texture
// resolution while the ridge stays attached inside the same logical corners.
func TestWinterSnowBankScale(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 2} {
		key := winterBankKey{width: 750, density: 1, scale: scale, radius: 14}
		bank := winterSnowBank(key)
		if bank == nil || bank.Width != int(math.Ceil(float64(key.width*scale))) || bank.Height != int(math.Ceil(float64(maxSnowDepth*scale))) {
			t.Fatalf("incorrect snow texture size for scale %v", scale)
		}
		pixels := bank.NativePixels()
		alpha := func(x, y int) byte { return pixels[4*(y*bank.Width+x)+3] }
		for _, x := range []int{0, int(12 * scale), bank.Width - 1 - int(12*scale), bank.Width - 1} {
			if alpha(x, bank.Height-1) != 0 {
				t.Fatalf("snow over corner at scale %v", scale)
			}
		}
		if alpha(bank.Width/2, bank.Height-1) == 0 || alpha(bank.Width/2, 0) != 0 {
			t.Errorf("ridge must meet the window and leave clear sky above it at scale %v", scale)
		}
	}
}

// Measure the painted ridge at several visible ages without waiting on the frame clock.
func TestSnowBankAccumulation(t *testing.T) {
	const width, height = 260, 90
	frame := Frame{FrameInfo: ui.FrameInfo{Size: ui.Size{Width: width, Height: height}, Scale: 1.25}, Density: 1, CornerRadius: 12}
	// Isolate the deposited snow from the independently moving flakes.
	effect := snowfall{flakes: []winterFlake{{period: 4}}}
	var texture *ui.Image
	var depths []int
	for _, elapsed := range []time.Duration{0, 5 * time.Minute, 15 * time.Minute, 30 * time.Minute, 24 * time.Hour} {
		frame.Elapsed = elapsed
		var list ui.DisplayList
		effect.Draw(&list, frame)
		if texture != nil && texture != effect.bank {
			t.Fatal("accumulation replaced the cached silhouette")
		}
		texture = effect.bank
		renderer, err := ui.NewSoftwareRenderer(width, height)
		if err != nil {
			t.Fatal(err)
		}
		if err := renderer.Render(&list); err != nil {
			t.Fatal(err)
		}
		pixels := renderer.RGBA()
		depth := 0
		for depth < height && pixels.RGBAAt(width/2, height-depth-1).A > 0 {
			depth++
		}
		depths = append(depths, depth)
	}
	if depths[0] != 0 || depths[0] >= depths[1] || depths[1] >= depths[2] || depths[2] >= depths[3] ||
		depths[3] > maxSnowDepth || depths[4] != depths[3] {
		t.Fatalf("expected steady growth to a capped depth, got %v", depths)
	}
}
