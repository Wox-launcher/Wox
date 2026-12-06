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

// Measure the painted tips in backing pixels, including fractional display and UI scales.
func TestIcicleGrowthAlongWindowEdge(t *testing.T) {
	const width = 750
	for _, scale := range []float32{1, 1.25, 2} {
		frame := Frame{FrameInfo: ui.FrameInfo{Size: ui.Size{Width: width, Height: 90}, Scale: scale}, Density: 1.2, CornerRadius: 14}
		effect := newSnowfall()
		var sky ui.DisplayList
		if effect.Draw(&sky, frame).Edge.Image != nil {
			t.Fatal("icicles visible before snow started accumulating")
		}
		var full LauncherEdge
		for _, minutes := range []int{5, 10, 20} {
			frame.Elapsed = time.Duration(minutes) * time.Minute
			sky = ui.DisplayList{}
			edge := effect.Draw(&sky, frame).Edge
			if edge.Image == nil || (full.Image != nil && edge.Image != full.Image) {
				t.Fatal("expected a single cached icicle texture")
			}
			if minutes == 20 && edge != full {
				t.Fatal("ice continued changing after ten minutes")
			}
			full = edge
			want := maxIcicleLength * frame.Density * scale * float32(min(minutes, 10)) / 10
			w, h := edge.Image.Width, edge.Image.Height+1
			renderer, err := ui.NewSoftwareRenderer(w, h)
			if err != nil {
				t.Fatal(err)
			}
			var inside ui.DisplayList
			inside.DrawImage(edge.Image, ui.Rect{Width: edge.Size.Width * scale, Height: edge.Size.Height * scale})
			if err := renderer.Render(&inside); err != nil {
				t.Fatal(err)
			}
			pixels := renderer.RGBA()
			var longest, roots int
			for x := 0; x < w; x++ {
				root := pixels.RGBAAt(x, 0).A
				if root > 0 && pixels.RGBAAt(x-1, 0).A == 0 {
					roots++
				}
				for y := 0; y < h; y++ {
					if pixels.RGBAAt(x, y).A <= 1 {
						continue
					}
					if root == 0 || x < int(frame.CornerRadius*scale) || x >= w-int(frame.CornerRadius*scale) {
						t.Fatalf("detached tip or ice over rounded corner at x=%d", x)
					}
					longest = max(longest, y+1)
				}
			}
			if roots != 13 || math.Abs(float64(longest)-float64(want)) > 2 {
				t.Fatalf("at %d minutes and scale %g found %d roots, longest %d px, want 13 roots and %.1f px", minutes, scale, roots, longest, want)
			}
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
	for _, elapsed := range []time.Duration{0, 2 * time.Minute, 5 * time.Minute, 10 * time.Minute, 24 * time.Hour} {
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
	if math.Abs(float64(depths[2])-float64(depths[3])/2) > 1 {
		t.Fatalf("expected half the final depth after five minutes, got %v", depths)
	}
}
