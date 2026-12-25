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
	for _, kind := range []flakeSpriteKind{flakeSpriteSoft, flakeSpriteBokeh} {
		effect := newSnowfall()
		effect.flakes = []winterFlake{{x: 0.5, phase: 0.5, period: 4, radius: 5, alpha: 0.5, sprite: kind}}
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
			y := 40
			if elapsed == time.Second {
				y = 62
			}
			pixels := renderer.RGBA()
			centerA := pixels.RGBAAt(width/2, y).A
			if kind == flakeSpriteSoft && (centerA < 123 || centerA > 132) {
				t.Fatalf("soft flake at %v has center alpha %d, want half opacity", elapsed, centerA)
			}
			if kind == flakeSpriteBokeh && centerA < 110 {
				t.Fatalf("bokeh flake at %v has unexpectedly dim center alpha %d", elapsed, centerA)
			}
			edgeA := pixels.RGBAAt(width/2+3, y).A
			if edgeA == 0 || edgeA >= centerA {
				t.Fatalf("flake kind %d at %v lacks soft radial falloff (center=%d, edge=%d)", kind, elapsed, centerA, edgeA)
			}
			if a := pixels.RGBAAt(width/2-5, y-5).A; a != 0 {
				t.Fatalf("flake kind %d at %v has a visible rectangular corner (alpha=%d)", kind, elapsed, a)
			}
		}
	}
}

// Measure the overhang lip, contact shadow, and crystal icicles in backing pixels,
// including fractional display and UI scales.
func TestIcicleGrowthAlongWindowEdge(t *testing.T) {
	const width = 750
	if n := len(icicleClusters); n < 3 || n > 7 {
		t.Fatalf("got %d icicle clusters, want 3 to 7", n)
	}
	var wantTips, falling int
	for i, cluster := range icicleClusters {
		if n := len(cluster.tips); n < 1 || n > 4 {
			t.Fatalf("cluster %d has %d tips, want 1 to 4", i, n)
		}
		wantTips += len(cluster.tips)
		for _, tip := range cluster.tips {
			if tip.length == maxIcicleLength {
				falling++
			}
		}
	}
	if falling != 1 {
		t.Fatalf("got %d full-length tips, want one to fall", falling)
	}
	var rootX float32
	for _, scale := range []float32{1, 1.25, 2} {
		frame := Frame{FrameInfo: ui.FrameInfo{Size: ui.Size{Width: width, Height: 90}, Scale: scale}, Density: 1.2, CornerRadius: 14}
		effect := newSnowfall()
		var sky ui.DisplayList
		if effect.Draw(&sky, frame).Edge.Image != nil {
			t.Fatal("icicles visible before snow started accumulating")
		}
		var full LauncherEdge
		for _, elapsed := range []time.Duration{snowFillTime / 2, snowFillTime, 2 * snowFillTime} {
			frame.Elapsed = elapsed
			sky = ui.DisplayList{}
			edge := effect.Draw(&sky, frame).Edge
			if edge.Image == nil || (full.Image != nil && edge.Image != full.Image) {
				t.Fatal("expected a single cached icicle texture")
			}
			if elapsed > snowFillTime && edge != full {
				t.Fatal("ice continued changing after snow fill time")
			}
			full = edge
			growth := float32(min(1, elapsed.Seconds()/snowFillTime.Seconds()))
			want := maxIcicleLength * frame.Density * scale * growth
			w, h := edge.Image.Width, edge.Image.Height+1
			renderer, err := ui.NewSoftwareRenderer(w, h)
			if err != nil {
				t.Fatal(err)
			}
			var inside ui.DisplayList
			edge.Draw(&inside)
			inside.TransformScene(scale, ui.Point{})
			if err := renderer.Render(&inside); err != nil {
				t.Fatal(err)
			}
			pixels := renderer.RGBA()
			var longest, overhangRuns, tipRuns int
			probeY := min(h-1, int(math.Ceil(float64((maxOverhangDepth+5.6)*frame.Density*scale*growth))))
			for x := 0; x < w; x++ {
				root := pixels.RGBAAt(x, 0).A
				if root > 0 && (x == 0 || pixels.RGBAAt(x-1, 0).A == 0) {
					overhangRuns++
				}
				if pixels.RGBAAt(x, probeY).A > 10 && (x == 0 || pixels.RGBAAt(x-1, probeY).A <= 10) {
					tipRuns++
				}
				for y := 0; y < h; y++ {
					if pixels.RGBAAt(x, y).A <= 1 {
						continue
					}
					if root == 0 || x < int(frame.CornerRadius*scale) || x >= w-int(frame.CornerRadius*scale) {
						t.Fatalf("detached tip or ice over rounded corner at x=%d (scale=%g)", x, scale)
					}
					longest = max(longest, y+1)
				}
			}
			if overhangRuns != 1 {
				t.Fatalf("at %v and scale %g expected 1 continuous snow overhang, got %d", elapsed, scale, overhangRuns)
			}
			if tipRuns != wantTips {
				t.Fatalf("at %v and scale %g expected %d icicle tips below overhang (y=%d), got %d", elapsed, scale, wantTips, probeY, tipRuns)
			}
			if math.Abs(float64(longest)-float64(want)) > 2.5 {
				t.Fatalf("at %v and scale %g longest tip %d px, want %.1f px", elapsed, scale, longest, want)
			}
		}
		if effect.tip == nil {
			t.Fatal("missing detachable icicle")
		}
		x := effect.tip.rect.X + effect.tip.rect.Width/2
		if rootX != 0 && math.Abs(float64(x-rootX)) > 1 {
			t.Fatalf("rebuilding at scale %g moved the longest tip from %g to %g", scale, rootX, x)
		}
		rootX = x
	}
}

// TestWinterSnowBankScale checks that the desktop scale changes the texture
// resolution while the sculpted ridge stays inside rounded corners and has volumetric shading.
func TestWinterSnowBankScale(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 2} {
		key := winterBankKey{width: 750, density: 1, scale: scale, radius: 14}
		bank := winterSnowBank(key)
		if bank == nil || bank.Width != int(math.Ceil(float64(key.width*scale))) || bank.Height != int(math.Ceil(float64(maxSnowDepth*scale))) {
			t.Fatalf("incorrect snow texture size for scale %v", scale)
		}
		pixels := bank.NativePixels()
		rgba := func(x, y int) (r, g, b, a byte) {
			off := 4 * (y*bank.Width + x)
			return pixels[off], pixels[off+1], pixels[off+2], pixels[off+3]
		}
		for _, x := range []int{0, int(12 * scale), bank.Width - 1 - int(12*scale), bank.Width - 1} {
			if _, _, _, a := rgba(x, bank.Height-1); a != 0 {
				t.Fatalf("snow over corner at scale %v", scale)
			}
		}
		_, _, _, baseA := rgba(bank.Width/2, bank.Height-1)
		_, _, _, skyA := rgba(bank.Width/2, 0)
		if baseA == 0 || skyA != 0 {
			t.Errorf("ridge must meet the window and leave clear sky above it at scale %v (baseA=%d, skyA=%d)", scale, baseA, skyA)
		}
		// Verify volumetric shading: sunlit upper snow is brighter than base AO shadow.
		topRow := bank.Height - 1
		for y := 0; y < bank.Height; y++ {
			if _, _, _, a := rgba(bank.Width/2, y); a > 200 {
				topRow = y
				break
			}
		}
		topR, _, _, _ := rgba(bank.Width/2, topRow+1)
		baseR, _, _, _ := rgba(bank.Width/2, bank.Height-1)
		if topR <= baseR {
			t.Errorf("expected sunlit snow ridge (R=%d) brighter than base shadow (R=%d) at scale %v", topR, baseR, scale)
		}
		// Verify organic uneven relief across the interior (distinct depth variation and multiple peaks).
		minDepth, maxDepth, peaks := bank.Height, 0, 0
		prevDepth, rising := 0, false
		for x := bank.Width / 4; x <= bank.Width*3/4; x++ {
			colDepth := 0
			for y := 0; y < bank.Height; y++ {
				if _, _, _, a := rgba(x, y); a > 0 {
					colDepth = bank.Height - y
					break
				}
			}
			minDepth = min(minDepth, colDepth)
			maxDepth = max(maxDepth, colDepth)
			if colDepth > prevDepth {
				rising = true
			} else if rising && colDepth < prevDepth {
				peaks++
				rising = false
			}
			prevDepth = colDepth
		}
		if minDepth == 0 || maxDepth-minDepth < int(5*scale) || peaks < 4 {
			t.Errorf("expected uneven multi-peak snowdrift relief (max=%d, min=%d, peaks=%d) at scale %v", maxDepth, minDepth, peaks, scale)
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
	for _, elapsed := range []time.Duration{0, snowFillTime / 5, snowFillTime / 2, snowFillTime, 24 * time.Hour} {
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

func TestWinterIciclesHandlesZeroAndNegativeRadius(t *testing.T) {
	for _, radius := range []float32{-7, 0} {
		layer, tip := winterIcicles(winterBankKey{width: 750, scale: 1, density: 1, radius: radius})
		if layer == nil {
			t.Fatalf("winterIcicles(radius=%v) returned nil layer", radius)
		}
		_ = tip
	}
}

// Measure the one-frame cost of restoring all snow textures after a hidden trim.
func BenchmarkSnowfallAfterIdle(b *testing.B) {
	frame := Frame{
		FrameInfo: ui.FrameInfo{Size: ui.Size{Width: 750, Height: winterSnowHeight}, Scale: 2},
		Elapsed:   snowFillTime, Density: 1, CornerRadius: 14,
	}
	effect := newSnowfall()
	b.ReportAllocs()
	for b.Loop() {
		effect.ReleaseImages()
		effect.Draw(&ui.DisplayList{}, frame)
	}
}
