package newyear

import (
	"math"
	"testing"

	"wox/ui/launcher/decoration"
	ui "wox/ui/runtime"
)

// The track's corner padding must not leave transparent holes under either hill.
func TestTunnelSlopesReachLauncherRim(t *testing.T) {
	for _, key := range []newYearSceneKey{
		{width: 800, scale: 2.5, density: 1, radius: 16, darkTheme: true},
		{width: 359, scale: 1.25, density: 1.2, radius: 20},
		{width: 750, scale: 1, density: 1, radius: 0},
	} {
		sc := buildNewYearScenery(key)
		img := sc.foreground
		left, right, _ := trainTrackBounds(key.width, key.density, key.radius)
		portal := left + tunnelInset(right-left, key.density)
		corner := int(math.Ceil(float64(key.radius * key.scale)))
		if corner > 1 && (img.RGBAAt(corner-2, img.Height-1).A != 0 || img.RGBAAt(img.Width-corner+1, img.Height-1).A != 0) {
			t.Fatalf("mountain extends over a rounded corner for %+v", key)
		}
		for x := corner; x < int(portal*key.scale); x++ {
			// Follow a conservative line inside the slope from the rim to the portal.
			height := min(float64(x-corner+1), float64(trainRailOffset*key.density*key.scale))
			for y := img.Height - int(math.Ceil(height)); y < img.Height; y++ {
				for _, px := range []int{x, img.Width - 1 - x} {
					if a := img.RGBAAt(px, y).A; a < 250 {
						t.Fatalf("gap below tunnel at (%d, %d), alpha=%d for %+v", px, y, a, key)
					}
				}
			}
		}
	}
}

// Both passes must clear the portal before the animation switches to the quiet scene.
func TestTrainClearsTunnel(t *testing.T) {
	for _, key := range []newYearSceneKey{
		{width: 750, scale: 2, density: 1, radius: 14, darkTheme: true},
		{width: 360, scale: 1.25, density: 1.2, radius: 16},
	} {
		frame := decoration.Frame{
			FrameInfo: ui.FrameInfo{Size: ui.Size{Width: key.width, Height: newYearSkyHeight}, Scale: key.scale},
			Density:   key.density, CornerRadius: key.radius,
		}
		e := newNewYearEffect()
		e.train = buildNewYearTrainSprites(key.scale, key.density, 2027, "Happy New Year", nil)
		sc := buildNewYearScenery(key)
		shade := sc.tunnelShade
		if shade == nil || shade.RGBAAt(0, shade.Height/2).A < 240 || shade.RGBAAt(shade.Width-1, shade.Height/2).A < 240 ||
			shade.RGBAAt(shade.Width/2, shade.Height/2).A > 20 {
			t.Fatalf("both shadows should darken toward the outside of the track for %+v", key)
		}
		left, right, _ := trainTrackBounds(key.width, key.density, key.radius)
		for _, cycle := range []float64{0, trainCyclePeriod} {
			start := cycle - trainCycleOffset
			end := start + trainCrossDur
			for _, at := range []float64{start + 0.001, end - 0.001} {
				p := e.trainAt(frame, at)
				if p.span <= 0 || p.span > 0.15*key.density || p.year.Clip.Width > 0 || p.greeting.Clip.Width > 0 {
					t.Fatalf("width %g at %g: expected a subpixel sliver without text, got %+v", key.width, at, p)
				}
			}
			p := e.trainAt(frame, end-0.22)
			car, year := p.car.Clip, p.year.Clip
			if year.Width <= 0 || car.X <= left || car.X+car.Width >= right ||
				year.X < car.X || year.X+year.Width > car.X+car.Width+0.001 {
				t.Fatalf("width %g at %g: tail and year must share the portal clip, got %+v", key.width, end-0.22, p)
			}
			if p := e.trainAt(frame, end); p.span != 0 {
				t.Fatalf("train still visible at %g", end)
			}
		}
	}
}
