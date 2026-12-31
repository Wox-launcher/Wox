package newyear

import (
	"math"
	"testing"
	"time"

	"wox/ui/launcher/decoration"
	"wox/ui/launcher/decoration/internal/fireworks"
	"wox/ui/launcher/decoration/internal/scenetest"
	ui "wox/ui/runtime"
)

func TestNewYearCelebrationYear(t *testing.T) {
	cases := []struct {
		now  time.Time
		want int
	}{
		{time.Date(2026, time.December, 30, 18, 0, 0, 0, time.UTC), 2027},
		{time.Date(2027, time.January, 1, 0, 5, 0, 0, time.UTC), 2027},
		{time.Date(2027, time.December, 31, 23, 59, 0, 0, time.UTC), 2028},
	}
	for _, tc := range cases {
		if got := celebrationYear(tc.now); got != tc.want {
			t.Fatalf("celebrationYear(%v) = %d, want %d", tc.now, got, tc.want)
		}
	}
}

// All sky draws must use pre-rendered cached images so the transparent window
// never rasterizes translucent vector paths alongside the rounded launcher.
func TestNewYearFireworksCachedImagesOnly(t *testing.T) {
	const width, height = 750, newYearSkyHeight
	effect := newNewYearEffect()
	renderer, err := ui.NewSoftwareRenderer(width, height)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, time.December, 31, 23, 55, 0, 0, time.UTC)
	for _, elapsed := range []time.Duration{
		3500 * time.Millisecond,  // train crossing + train firework bursting + steam
		5000 * time.Millisecond,  // train on stone-arch viaduct bridge
		9000 * time.Millisecond,  // train/ambient embers bouncing
		14500 * time.Millisecond, // quiet scenic night (mountains, pines, cabins, bridge, stars, snow)
	} {
		frame := decoration.Frame{
			FrameInfo: ui.FrameInfo{Size: ui.Size{Width: width, Height: height}, Scale: 1},
			Now:       now,
			Elapsed:   elapsed,
			Density:   1,
		}
		var list ui.DisplayList
		res := scenetest.Render(effect, &list, frame)
		if !res.Animate {
			t.Fatalf("at %v expected Animate=true", elapsed)
		}
		if elapsed == 14500*time.Millisecond {
			if res.Edge != (decoration.LauncherEdge{}) {
				t.Fatalf("at %v expected empty decoration.LauncherEdge during quiet interval, got %+v", elapsed, res.Edge)
			}
			if list.TextDrawCount() != 0 || list.ImageDrawCount() == 0 || list.ImageDrawCount() != list.CommandCount() {
				t.Fatalf("at %v quiet interval must draw cached images only (images=%d, text=%d, total=%d)",
					elapsed, list.ImageDrawCount(), list.TextDrawCount(), list.CommandCount())
			}
		} else if list.ImageDrawCount() == 0 {
			t.Fatalf("at %v expected cached image draws", elapsed)
		}
		if (elapsed == 3500*time.Millisecond || elapsed == 5000*time.Millisecond) && list.TextDrawCount() != 2 {
			t.Fatalf("at %v expected 2 text draws (year car + greeting car), got %d", elapsed, list.TextDrawCount())
		}
		if err := renderer.Render(&list); err != nil {
			t.Fatal(err)
		}
		pixels := renderer.RGBA()
		lit := 0
		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				if pixels.RGBAAt(x, y).A > 0 {
					lit++
				}
			}
		}
		if lit == 0 {
			t.Fatalf("at %v expected visible pixels in sky", elapsed)
		}
	}
}

// TestNewYearMidnightTrainSceneryAndSprites verifies the 3-layer snowy mountains,
// 4-6 open stone viaduct arches, cozy mountain cabins, and 4-frame animated train
// sprites with upright 2027 signboard digits in both directions.
func TestNewYearMidnightTrainSceneryAndSprites(t *testing.T) {
	const width = 750
	for _, darkTheme := range []bool{true, false} {
		for _, scale := range []float32{1, 1.25, 2} {
			key := newYearSceneKey{width: width, scale: scale, density: 1.1, radius: 14, darkTheme: darkTheme}
			sc := buildNewYearScenery(key)
			wantW := int(math.Ceil(float64(key.width * key.scale)))
			wantH := int(math.Ceil(float64(sc.height * key.scale)))
			if sc.mountains == nil || sc.foreground == nil || sc.mountains.Width != wantW || sc.mountains.Height != wantH || sc.foreground.Width != wantW || sc.foreground.Height != wantH {
				t.Fatalf("dark=%v scale %g: unexpected scenery size m=%+v fg=%+v want=%dx%d",
					darkTheme, scale, sc.mountains, sc.foreground, wantW, wantH)
			}
			if sc.cabinCount != 2 || len(sc.snowPeaks) == 0 || len(sc.pineCrowns) == 0 {
				t.Fatalf("dark=%v scale %g: expected cabins and lighting anchors, got cabinCount=%d peaks=%d crowns=%d",
					darkTheme, scale, sc.cabinCount, len(sc.snowPeaks), len(sc.pineCrowns))
			}

			// Verify mountains have visible snow caps, non-empty center range, and transparent corner margin.
			mPx := sc.mountains.NativePixels()
			if mPx[3] != 0 {
				t.Fatalf("dark=%v scale %g: expected top-left scenery pixel transparent, got alpha=%d", darkTheme, scale, mPx[3])
			}
			snowPixels := 0
			centerMtn := 0
			for y := 0; y < wantH; y++ {
				for x := 0; x < wantW; x++ {
					off := 4 * (y*wantW + x)
					r, g, b, a := mPx[off], mPx[off+1], mPx[off+2], mPx[off+3]
					if a > 120 && r > 170 && g > 190 && b > 210 {
						snowPixels++
					}
					if x > wantW*4/10 && x < wantW*6/10 && a > 80 {
						centerMtn++
					}
				}
			}
			if snowPixels == 0 || centerMtn == 0 {
				t.Fatalf("dark=%v scale %g: expected snow caps (%d) and continuous center mountains (%d)", darkTheme, scale, snowPixels, centerMtn)
			}

			// Verify 4-6 open stone viaduct arches reveal the wallpaper beneath in the upper arch
			// and feature translucent faint-blue lake water along the bottom edge.
			trackLeft, trackRight, ok := trainTrackBounds(key.width, key.density, key.radius)
			if !ok {
				t.Fatal("expected valid track bounds")
			}
			tSpan := trackRight - trackLeft
			bridgeL, _, archCount, bayW, _, _, _ := bridgeArchParams(float64(trackLeft), float64(tSpan), float64(sc.height)-trainRailOffset*float64(key.density), float64(sc.height), float64(key.density))
			fgPx := sc.foreground.NativePixels()
			archOpenY := wantH - int(math.Round(6.5*float64(key.scale)*float64(key.density)))
			waterY := wantH - int(math.Round(1.4*float64(key.scale)*float64(key.density)))
			for bi := 0; bi < archCount; bi++ {
				archCenterX := int(math.Round((bridgeL + (float64(bi)+0.5)*bayW) * float64(key.scale)))
				if a := fgPx[4*(archOpenY*wantW+archCenterX)+3]; a != 0 {
					t.Fatalf("dark=%v scale %g bay %d: expected open foreground arch at (%d,%d), got alpha=%d",
						darkTheme, scale, bi, archCenterX, archOpenY, a)
				}
				if ma := mPx[4*(archOpenY*wantW+archCenterX)+3]; ma != 0 {
					t.Fatalf("dark=%v scale %g bay %d: expected transparent mountain cutout inside arch at (%d,%d), got alpha=%d",
						darkTheme, scale, bi, archCenterX, archOpenY, ma)
				}
				if ma := mPx[4*(waterY*wantW+archCenterX)+3]; ma != 0 {
					t.Fatalf("dark=%v scale %g bay %d: expected transparent mountain behind lake water at (%d,%d), got alpha=%d",
						darkTheme, scale, bi, archCenterX, waterY, ma)
				}
				wOff := 4 * (waterY*wantW + archCenterX)
				wr, wb, wa := fgPx[wOff], fgPx[wOff+2], fgPx[wOff+3]
				if wa < 80 || wa > 235 || wb <= wr {
					t.Fatalf("dark=%v scale %g bay %d: expected translucent blue lake water at (%d,%d), got RGBA=(%d,%d,%d,%d)",
						darkTheme, scale, bi, archCenterX, waterY, wr, fgPx[wOff+1], wb, wa)
				}
			}

			// Verify cabin warm windows are lit near cabin 1.
			cabX := int(math.Round(float64((trackLeft + 0.14*tSpan) * key.scale)))
			warmCabinPx := 0
			for y := 0; y < wantH; y++ {
				for x := max(0, cabX-int(12*key.scale)); x < min(wantW, cabX+int(12*key.scale)); x++ {
					off := 4 * (y*wantW + x)
					if fgPx[off] > 230 && fgPx[off+1] > 180 && fgPx[off+3] > 200 {
						warmCabinPx++
					}
				}
			}
			if warmCabinPx == 0 {
				t.Fatalf("dark=%v scale %g: expected warm glowing cabin window pixels", darkTheme, scale)
			}
		}
	}

	// Narrow width / edge corner radius handling.
	for _, tc := range []newYearSceneKey{
		{width: 120, scale: 1, density: 1, radius: 0},
		{width: 120, scale: 1, density: 1, radius: -7},
		{width: 50, scale: 1, density: 1, radius: 14},
	} {
		_ = buildNewYearScenery(tc)
	}

	// 4-frame animated train atlas: verify wheel/rod motion between frames 0 and 1,
	// warm windows, and two coupled marquee cars (year car + greeting car).
	for _, scale := range []float32{1, 2} {
		sprites := buildNewYearTrainSprites(scale, 1, 2027, "新年快乐", nil)
		if sprites.atlas == nil || sprites.tileW <= 0 || sprites.tileH <= 0 {
			t.Fatalf("scale %g: invalid train atlas %+v", scale, sprites)
		}
		px := sprites.atlas.NativePixels()
		atlasW := sprites.atlas.Width
		w, h := sprites.tileW, sprites.tileH

		animDiff := 0
		warmWindows := 0
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				o0 := 4 * (y*atlasW + x)
				o1 := 4 * ((y+h)*atlasW + x)
				if px[o0] != px[o1] || px[o0+1] != px[o1+1] || px[o0+2] != px[o1+2] || px[o0+3] != px[o1+3] {
					animDiff++
				}
				if px[o0] > 230 && px[o0+1] > 190 && px[o0+3] > 200 {
					warmWindows++
				}
			}
		}
		if animDiff == 0 || warmWindows == 0 {
			t.Fatalf("scale %g: expected animated wheel/rod pixels (%d) and warm windows (%d)", scale, animDiff, warmWindows)
		}
		if sprites.yearCarLogicalW < 26 || sprites.greetCarLogicalW < 32 || sprites.greetCarLogicalX <= 1.0+sprites.yearCarLogicalW {
			t.Fatalf("scale %g: expected two separate coupled marquee cars, got yearW=%g greetX=%g greetW=%g",
				scale, sprites.yearCarLogicalW, sprites.greetCarLogicalX, sprites.greetCarLogicalW)
		}
	}
}

func TestNewYearLocalizedGreeting(t *testing.T) {
	if got := formatNewYearGreeting("新年快乐"); got != "新年快乐" {
		t.Fatalf("zh_CN greeting = %q, want 新年快乐", got)
	}
	if got := formatNewYearGreeting("Happy New Year"); got != "Happy New Year" {
		t.Fatalf("en_US greeting = %q, want Happy New Year", got)
	}
	if got := formatNewYearGreeting("%s新年快乐"); got != "新年快乐" {
		t.Fatalf("legacy placeholder greeting = %q, want 新年快乐", got)
	}
	if got := formatNewYearGreeting(""); got != "Happy New Year" {
		t.Fatalf("fallback greeting = %q, want Happy New Year", got)
	}

	short := buildNewYearTrainSprites(1, 1, 2027, "新年快乐", nil)
	long := buildNewYearTrainSprites(1, 1, 2027, "Happy New Year", nil)
	if long.greetCarLogicalW <= short.greetCarLogicalW || long.width <= short.width {
		t.Fatalf("expected greeting car to expand for longer greeting (short=%g/%g, long=%g/%g)",
			short.greetCarLogicalW, short.width, long.greetCarLogicalW, long.width)
	}

	effect := newNewYearEffect()
	frame := decoration.Frame{
		FrameInfo:    ui.FrameInfo{Size: ui.Size{Width: 750, Height: newYearSkyHeight}, Scale: 1},
		Now:          time.Date(2026, time.December, 31, 23, 55, 0, 0, time.UTC),
		Elapsed:      3500 * time.Millisecond,
		Density:      1,
		CornerRadius: 14,
		Translate: func(key string) string {
			if key == newYearGreetingKey {
				return "新年快乐"
			}
			return key
		},
	}
	var list ui.DisplayList
	scenetest.Render(effect, &list, frame)
	if effect.train.yearStr != "2027" || effect.train.greeting != "新年快乐" || list.TextDrawCount() != 2 {
		t.Fatalf("expected year 2027 + greeting 新年快乐 with 2 text draws, got %q / %q / %d", effect.train.yearStr, effect.train.greeting, list.TextDrawCount())
	}

	// Switching language updates greeting cleanly while keeping the year car separate.
	frame.Translate = func(key string) string {
		if key == newYearGreetingKey {
			return "Happy New Year"
		}
		return key
	}
	list = ui.DisplayList{}
	scenetest.Render(effect, &list, frame)
	if effect.train.yearStr != "2027" || effect.train.greeting != "Happy New Year" || list.TextDrawCount() != 2 {
		t.Fatalf("expected year 2027 + greeting Happy New Year with 2 text draws, got %q / %q / %d", effect.train.yearStr, effect.train.greeting, list.TextDrawCount())
	}
}

// A narrow bank without room for tunnels still clips both passes at the pines.
func TestNewYearTrainBankEnds(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 2} {
		key := newYearSceneKey{width: 240, scale: scale, density: 1, radius: 28}
		sc := buildNewYearScenery(key)
		if sc.trackPine == nil {
			t.Fatal("missing pine cover at the train entrances")
		}
		left, right, _ := trainTrackBounds(key.width, key.density, key.radius)
		for _, x := range []float32{left + 2, right - 2} {
			alpha := func(img *ui.Image, aboveRim float32) byte {
				px, py := int(x*scale), int((sc.height-aboveRim)*scale)
				return img.NativePixels()[4*(py*img.Width+px)+3]
			}
			// On a narrow bank the clustered pines reach above the slope.
			if alpha(sc.foreground, 1) < 180 || alpha(sc.foreground, 17) != 0 || alpha(sc.mountains, 10) != 0 {
				t.Fatalf("scale %g at x=%g: expected a low bank with clear space above it", scale, x)
			}
		}

		frame := decoration.Frame{
			FrameInfo: ui.FrameInfo{Size: ui.Size{Width: key.width, Height: newYearSkyHeight}, Scale: scale},
			Density:   key.density, CornerRadius: key.radius,
		}
		e := newNewYearEffect()
		e.train = buildNewYearTrainSprites(scale, key.density, 2027, "Happy New Year", nil)
		lo, hi := trainVisibleBounds(left, right, key.density)
		for _, at := range []float64{0, 10, 18, 28} {
			clip := e.trainAt(frame, at).car.Clip
			if clip.Width <= 0 || clip.X < lo || clip.X+clip.Width > hi+0.001 {
				t.Fatalf("scale %g at %gs: train clip %+v outside bank crests [%g,%g]", scale, at, clip, lo, hi)
			}
		}
	}
}

// TestNewYearTrainTraversalSteamAndFireworks verifies alternating left/right train passes,
// smokestack steam emission, train-triggered fireworks, and quiet-interval edge behavior.
func TestNewYearTrainTraversalSteamAndFireworks(t *testing.T) {
	const width, height = 750, newYearSkyHeight
	effect := newNewYearEffect()

	_, right1, _, _, x1, _, _, _ := trainState(2.0, width, 1, 14, float32(trainLogicalW), float32(trainChimneyX))
	_, right2, _, _, x2, _, _, _ := trainState(6.0, width, 1, 14, float32(trainLogicalW), float32(trainChimneyX))
	if !right1 || !right2 || x2 <= x1 {
		t.Fatalf("expected rightward traversal on even cycle (right1=%v x1=%g, right2=%v x2=%g)", right1, x1, right2, x2)
	}

	_, left1, _, _, lx1, _, _, _ := trainState(20.0, width, 1, 14, float32(trainLogicalW), float32(trainChimneyX))
	_, left2, _, _, lx2, _, _, _ := trainState(24.0, width, 1, 14, float32(trainLogicalW), float32(trainChimneyX))
	if left1 || left2 || lx2 >= lx1 {
		t.Fatalf("expected leftward traversal on odd cycle (left1=%v lx1=%g, left2=%v lx2=%g)", left1, lx1, left2, lx2)
	}

	// During train pass + train-triggered firework (t=3.4s): train, steam, firework, and edge reflection are active.
	frame := decoration.Frame{
		FrameInfo:    ui.FrameInfo{Size: ui.Size{Width: width, Height: height}, Scale: 1},
		Now:          time.Date(2026, time.December, 31, 23, 55, 0, 0, time.UTC),
		Elapsed:      3400 * time.Millisecond,
		Density:      1,
		CornerRadius: 14,
	}
	var list ui.DisplayList
	res := scenetest.Render(effect, &list, frame)
	detail, ok := res.Edge.Detail.(fireworks.Edge)
	if res.Edge.Image != nil || !ok || detail.Count == 0 {
		t.Fatalf("expected active train/firework top-edge reflection with Image==nil, got %+v", res.Edge)
	}
	if list.ImageDrawCount() <= 4 {
		t.Fatalf("expected scenery, stars, fireworks, train, and steam draws, got %d", list.ImageDrawCount())
	}

	// Quiet interval (t=14.5s): train off-screen, no bursts, no reflections.
	quiet := frame
	quiet.Elapsed = 14500 * time.Millisecond
	if qEdge := effect.Update(quiet); qEdge != (decoration.LauncherEdge{}) {
		t.Fatalf("expected empty decoration.LauncherEdge during quiet interval, got %+v", qEdge)
	}
}

// TestNewYearTrainNoDroppedFramesAcrossTraversal sweeps the train across the
// entire track in both directions and across multiple scales/densities, ensuring
// float32 rounding never causes DisplayList.DrawImageRegion to drop a train frame.
func TestNewYearTrainNoDroppedFramesAcrossTraversal(t *testing.T) {
	const width, height = 750, newYearSkyHeight
	effect := newNewYearEffect()
	effect.buildSpriteSheets()

	for _, scale := range []float32{1, 1.25, 2} {
		for _, density := range []float32{1, 1.1, 1.2} {
			effect.train = buildNewYearTrainSprites(scale, density, 2027, "新年快乐", nil)
			frame := decoration.Frame{
				FrameInfo:    ui.FrameInfo{Size: ui.Size{Width: width, Height: height}, Scale: scale},
				Density:      density,
				CornerRadius: 14,
			}
			render := scenetest.Actor(t, effect.trainNode(frame), frame.Size)
			for _, cycleBase := range []float64{0, trainCyclePeriod} {
				for step := 0; step < 200; step++ {
					u := 0.05 + 0.90*float64(step)/199.0
					elapsed := cycleBase + u*trainCrossDur - trainCycleOffset
					var list ui.DisplayList
					render(&list, elapsed)
					if list.ImageDrawCount() == 0 {
						t.Fatalf("scale=%g density=%g u=%g: dropped all draws", scale, density, u)
					}
					if scale == 1 && density == 1.2 {
						renderer, err := ui.NewSoftwareRenderer(width, height)
						if err != nil {
							t.Fatal(err)
						}
						if err := renderer.Render(&list); err != nil {
							t.Fatal(err)
						}
						px := renderer.RGBA()
						bandLit := 0
						yStart := height - int(math.Ceil(float64(trainRailOffset*density+14*density)))
						yEnd := height - int(math.Floor(float64(trainRailOffset*density)))
						for y := max(0, yStart); y <= min(height-1, yEnd); y++ {
							for x := 0; x < width; x++ {
								if px.RGBAAt(x, y).A > 40 {
									bandLit++
								}
							}
						}
						if bandLit == 0 {
							t.Fatalf("scale=%g density=%g u=%g (t=%g): train body missing from rendered frame", scale, density, u, elapsed)
						}
					}
				}
			}
		}
	}
}

// TestNewYearLeapingLakeFish verifies the pre-rendered fish atlas, occasional
// parabolic leap inside an open bridge arch, re-entry water splash, and quiet intervals.
func TestNewYearLeapingLakeFish(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		fish := buildNewYearFishSprites(scale, 1)
		if fish.atlas == nil || fish.tilePx <= 0 {
			t.Fatalf("scale %g: invalid fish atlas %+v", scale, fish)
		}
		px := fish.atlas.NativePixels()
		w := fish.atlas.Width
		rightLit, leftLit := 0, 0
		for y := 0; y < fish.tilePx; y++ {
			for x := 0; x < fish.tilePx; x++ {
				ro := 4 * (y*w + x)
				lo := 4 * ((y+fish.tilePx)*w + x)
				if px[ro+3] > 120 && px[ro+2] > px[ro] {
					rightLit++
				}
				if px[lo+3] > 120 && px[lo+2] > px[lo] {
					leftLit++
				}
			}
		}
		if rightLit == 0 || leftLit == 0 {
			t.Fatalf("scale %g: expected visible silver-blue fish pixels in both rows (right=%d, left=%d)", scale, rightLit, leftLit)
		}
	}

	const width, height = 750, newYearSkyHeight
	effect := newNewYearEffect()
	effect.buildSpriteSheets()
	effect.scenery = buildNewYearScenery(newYearSceneKey{width: width, scale: 1, density: 1, radius: 14, darkTheme: true})
	effect.fish = buildNewYearFishSprites(1, 1)
	frame := decoration.Frame{
		FrameInfo:    ui.FrameInfo{Size: ui.Size{Width: width, Height: height}, Scale: 1},
		Density:      1,
		CornerRadius: 14,
	}

	// Mid-leap (t = 8.8s -> cyclePos = 0.30s): draws cached fish & exit splash inside arch.
	render := scenetest.Actor(t, effect.fishNode(frame), frame.Size)
	var leapList ui.DisplayList
	render(&leapList, 8.8)
	if leapList.ImageDrawCount() == 0 || leapList.ImageDrawCount() != leapList.CommandCount() {
		t.Fatalf("mid-leap must emit cached image draws only (images=%d, total=%d)", leapList.ImageDrawCount(), leapList.CommandCount())
	}
	renderer, err := ui.NewSoftwareRenderer(width, height)
	if err != nil {
		t.Fatal(err)
	}
	if err := renderer.Render(&leapList); err != nil {
		t.Fatal(err)
	}
	rgba := renderer.RGBA()
	archLit := 0
	for y := height - 11; y <= height-3; y++ {
		for x := 0; x < width; x++ {
			if rgba.RGBAAt(x, y).A > 80 {
				archLit++
			}
		}
	}
	if archLit == 0 {
		t.Fatal("expected visible leaping fish pixels inside open arch above waterline")
	}

	// Re-entry splash (t = 9.45s -> cyclePos = 0.95s): draws splash droplets.
	var splashList ui.DisplayList
	render(&splashList, 9.45)
	if splashList.ImageDrawCount() == 0 {
		t.Fatal("expected re-entry water splash draws at t=9.45s")
	}

	// Quiet interval (t = 14.5s -> cyclePos = 6.0s): no fish or splash draws.
	var quietList ui.DisplayList
	render(&quietList, 14.5)
	if quietList.ImageDrawCount() != 0 {
		t.Fatalf("expected zero fish draws during quiet interval, got %d", quietList.ImageDrawCount())
	}
}

// TestNewYearTopEdgeReflections verifies that quiet frames leave the launcher
// edge untouched and firework bursts produce spreading top-edge glass reflections
// with Image == nil.
func TestNewYearTopEdgeReflections(t *testing.T) {
	const width, height = 750, newYearSkyHeight
	effect := newNewYearEffect()
	base := decoration.Frame{
		FrameInfo:    ui.FrameInfo{Size: ui.Size{Width: width, Height: height}, Scale: 2},
		Now:          time.Date(2026, time.December, 31, 23, 55, 0, 0, time.UTC),
		Density:      1.2,
		CornerRadius: 14,
	}

	if _, err := effect.Compile(); err != nil {
		t.Fatal(err)
	}
	// Quiet interval must return empty LauncherEdge.
	q := base
	q.Elapsed = 14500 * time.Millisecond
	if edge := effect.Update(q); edge != (decoration.LauncherEdge{}) {
		t.Fatalf("expected empty decoration.LauncherEdge during quiet interval, got %+v", edge)
	}

	// Active train-triggered firework burst illuminates the top edge and spreads outward.
	b1 := base
	b1.Elapsed = 2200 * time.Millisecond
	b2 := base
	b2.Elapsed = 2800 * time.Millisecond
	e1 := effect.Update(b1)
	e2 := effect.Update(b2)
	if e1.Image != nil || e2.Image != nil {
		t.Fatalf("expected no static border image (Image == nil), got %v / %v", e1.Image, e2.Image)
	}
	d1, ok1 := e1.Detail.(fireworks.Edge)
	d2, ok2 := e2.Detail.(fireworks.Edge)
	if !ok1 || !ok2 || d1.Count == 0 || d2.Count == 0 {
		t.Fatalf("expected firework top-edge reflections, got %+v / %+v", d1, d2)
	}

	bounds := d2.Bounds()
	if bounds.X < b2.CornerRadius || bounds.X+bounds.Width > width-b2.CornerRadius || bounds.Height > fireworks.MaxReflectionHeight*b2.Density+0.01 {
		t.Fatalf("reflection bounds escaped safe area: %+v", bounds)
	}

	var edgeList ui.DisplayList
	b2.LauncherHeight = fireworks.MaxReflectionHeight * b2.Density
	scenetest.RenderForeground(effect, &edgeList, b2)
	edgeList.TransformScene(b2.Scale, ui.Point{})
	edgeRenderer, err := ui.NewSoftwareRenderer(int(width*b2.Scale), int(math.Ceil(float64(fireworks.MaxReflectionHeight*b2.Density*b2.Scale)))+2)
	if err != nil {
		t.Fatal(err)
	}
	if err := edgeRenderer.Render(&edgeList); err != nil {
		t.Fatal(err)
	}
	edgePixels := edgeRenderer.RGBA()
	edgeLit := 0
	for y := 0; y < edgePixels.Bounds().Dy(); y++ {
		for x := 0; x < edgePixels.Bounds().Dx(); x++ {
			if edgePixels.RGBAAt(x, y).A > 20 {
				edgeLit++
			}
		}
	}
	if edgeLit == 0 {
		t.Fatal("expected visible top-edge reflection pixels during firework burst")
	}
}

// Exercise the opening ritual (launch -> twin blooms with top-edge reflections),
// hide/reopen continuity, clean completion, and 30-minute cooldown.
func TestNewYearOpeningRitualTimeline(t *testing.T) {
	effect := newNewYearEffect()
	frame := decoration.Frame{
		FrameInfo:      ui.FrameInfo{Size: ui.Size{Width: 750, Height: newYearSkyHeight}, Scale: 1.25},
		Now:            time.Date(2026, time.December, 31, 23, 55, 0, 0, time.UTC),
		Elapsed:        14000 * time.Millisecond, // keep ambient channels & train quiet during initial phase
		Density:        1.2,
		CornerRadius:   14,
		LauncherHeight: 200,
	}
	draw := func(step time.Duration, first bool) decoration.LauncherEdge {
		frame.Elapsed += step
		frame.JustOpened = first
		frame.VisibleDelta = step
		if first {
			frame.VisibleDelta = 0
		}
		return effect.Update(frame)
	}

	draw(0, true)
	if !effect.salute.Active || effect.salute.Age != 0 {
		t.Fatalf("unexpected initial ritual state: active=%v age=%v", effect.salute.Active, effect.salute.Age)
	}

	for effect.salute.Age < 240*time.Millisecond {
		draw(40*time.Millisecond, false)
	}
	launchRes := draw(0, false)
	launchDetail, ok := launchRes.Detail.(fireworks.Edge)
	if launchRes.Image != nil || !ok || launchDetail.Count == 0 {
		t.Fatalf("expected launch-trail top-edge reflection with Image==nil in Phase 1, got edge=%+v", launchRes)
	}

	savedAge := effect.salute.Age
	draw(24*time.Hour, true)
	if effect.salute.Age != savedAge {
		t.Fatalf("reopening mid-ritual altered progress: got age=%v want=%v", effect.salute.Age, savedAge)
	}

	for effect.salute.Active {
		draw(50*time.Millisecond, false)
	}
	if !effect.salute.HasShown {
		t.Fatal("completed ritual should record hasShown")
	}

	for range 10 {
		draw(time.Minute, true)
		if effect.salute.Active {
			t.Fatal("repeated opens bypassed ritual cooldown")
		}
	}

	draw(effect.salute.LastShown+fireworks.SaluteCooldown-frame.Elapsed, false)
	if effect.salute.Active {
		t.Fatal("cooldown expiry alone triggered ritual without JustOpened")
	}

	draw(time.Second, true)
	if !effect.salute.Active || effect.salute.Age != 0 {
		t.Fatal("next eligible open after cooldown failed to start a new ritual")
	}
}

func TestNewYearQueryActiveDimming(t *testing.T) {
	const width, height = 750, newYearSkyHeight
	effect := newNewYearEffect()
	frame := decoration.Frame{
		FrameInfo:    ui.FrameInfo{Size: ui.Size{Width: width, Height: height}, Scale: 1},
		Now:          time.Date(2026, time.December, 31, 23, 55, 0, 0, time.UTC),
		Elapsed:      3400 * time.Millisecond, // train firework bursting
		VisibleDelta: 50 * time.Millisecond,
		Density:      1,
	}

	brightSum := func(f decoration.Frame) int {
		var list ui.DisplayList
		scenetest.Render(effect, &list, f)
		renderer, err := ui.NewSoftwareRenderer(width, height)
		if err != nil {
			t.Fatal(err)
		}
		if err := renderer.Render(&list); err != nil {
			t.Fatal(err)
		}
		pixels := renderer.RGBA()
		total := 0
		for y := 0; y < height-int(trainSceneHeight)-2; y++ {
			for x := 0; x < width; x++ {
				total += int(pixels.RGBAAt(x, y).A)
			}
		}
		return total
	}

	normalAlpha := brightSum(frame)
	frame.QueryActive = true
	for range 10 {
		effect.Update(frame)
	}
	if effect.quietMix > 0.32 {
		t.Fatalf("quietMix = %g, expected <= 0.32 while QueryActive", effect.quietMix)
	}
	dimmedAlpha := brightSum(frame)
	if dimmedAlpha >= normalAlpha/2 {
		t.Fatalf("expected sky alpha to dim during QueryActive (normal=%d, dimmed=%d)", normalAlpha, dimmedAlpha)
	}

	frame.QueryActive = false
	for range 15 {
		effect.Update(frame)
	}
	if effect.quietMix < 0.98 {
		t.Fatalf("quietMix = %g, expected recovery near 1.0 after QueryActive cleared", effect.quietMix)
	}
}

// Measure first-frame allocations separately from the pixels retained for playback.
func BenchmarkNewYearEffectColdStart(b *testing.B) {
	frame := decoration.Frame{
		FrameInfo: ui.FrameInfo{Size: ui.Size{Width: 1000, Height: newYearSkyHeight}, Scale: 2},
		Now:       time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC),
		Density:   1, CornerRadius: 14, DarkTheme: true,
	}
	b.ReportAllocs()
	var effect *newYearEffect
	for i := 0; i < b.N; i++ {
		effect = newNewYearEffect()
		var list ui.DisplayList
		scenetest.Render(effect, &list, frame)
	}
	pixels := effect.sprites.PixelBytes() + effect.reflections.PixelBytes() +
		effect.scenery.mountains.PixelBytes() + effect.scenery.foreground.PixelBytes() +
		effect.scenery.tunnelShade.PixelBytes() + effect.scenery.trackPine.PixelBytes() +
		effect.train.atlas.PixelBytes() + effect.fish.atlas.PixelBytes()
	b.ReportMetric(float64(pixels), "cached-B")
}

func BenchmarkNewYearEffectDrawActive(b *testing.B) {
	effect := newNewYearEffect()
	frame := decoration.Frame{
		FrameInfo:    ui.FrameInfo{Size: ui.Size{Width: 750, Height: newYearSkyHeight}, Scale: 2},
		Now:          time.Date(2026, time.December, 31, 23, 55, 0, 0, time.UTC),
		Elapsed:      3500 * time.Millisecond,
		VisibleDelta: 16 * time.Millisecond,
		Density:      1,
		CornerRadius: 14,
		DarkTheme:    true,
	}
	var list ui.DisplayList
	draw := scenetest.BenchmarkPlayer(b, effect)
	draw(&list, frame)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		list.Clear(ui.Color{})
		draw(&list, frame)
	}
}

func BenchmarkNewYearEffectDrawQuiet(b *testing.B) {
	effect := newNewYearEffect()
	frame := decoration.Frame{
		FrameInfo:    ui.FrameInfo{Size: ui.Size{Width: 750, Height: newYearSkyHeight}, Scale: 2},
		Now:          time.Date(2026, time.December, 31, 23, 55, 0, 0, time.UTC),
		Elapsed:      14500 * time.Millisecond,
		VisibleDelta: 16 * time.Millisecond,
		Density:      1,
		CornerRadius: 14,
		DarkTheme:    true,
	}
	var list ui.DisplayList
	draw := scenetest.BenchmarkPlayer(b, effect)
	draw(&list, frame)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		list.Clear(ui.Color{})
		draw(&list, frame)
	}
}

func BenchmarkNewYearSceneryBuild(b *testing.B) {
	key := newYearSceneKey{width: 750, scale: 2, density: 1, radius: 14, darkTheme: true}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = buildNewYearScenery(key)
	}
}

func BenchmarkNewYearTrainSpritesBuild(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = buildNewYearTrainSprites(2, 1, 2027, "新年快乐", nil)
	}
}

// Releasing twice must drop every generated image while the scene stays alive.
func TestReleaseImages(t *testing.T) {
	e := newNewYearEffect()
	e.Update(decoration.Frame{FrameInfo: ui.FrameInfo{Size: ui.Size{Width: 500, Height: Definition.Height}, Scale: 2}, Density: 1, CornerRadius: 14, Elapsed: 11 * time.Minute})
	e.ReleaseImages()
	e.ReleaseImages()

	if e.sprites != nil || e.reflections != nil || e.train.atlas != nil || e.fish.atlas != nil ||
		e.scenery.mountains != nil || e.scenery.foreground != nil || e.scenery.tunnelShade != nil || e.scenery.trackPine != nil {
		t.Fatal("new year textures retained")
	}
}
