package decoration

import (
	"image"
	"math"
	"testing"
	"time"

	ui "wox/ui/runtime"
)

func TestVectorDrawPrimitives(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	vc := newVecCanvas(img, 1.0)
	vc.fillPolygon([]vec2{{10, 10}, {30, 10}, {20, 28}}, rgbaCol{220, 40, 40, 1})
	vc.fillRotatedEllipse(44, 20, 8, 4, 0.4, rgbaCol{240, 200, 90, 1})
	curve := sampleCubicBezier(vec2{8, 46}, vec2{22, 34}, vec2{42, 58}, vec2{56, 44}, 16)
	vc.strokeVariableCurve(curve, func(t float64) float64 { return 3.0 * (1 - 0.5*t) }, func(_, _, _ float64) rgbaCol {
		return rgbaCol{200, 40, 40, 1}
	})
	lit := 0
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] > 100 {
			lit++
		}
	}
	if lit < 150 {
		t.Fatalf("expected substantial vector primitive coverage, got %d lit pixels", lit)
	}
}

func TestLunarNewYearCalendar(t *testing.T) {
	loc := time.FixedZone("UTC+8", 8*3600)
	cases := []struct {
		year        int
		wantFrom    string
		wantThrough string
	}{
		{2023, "2023-01-19", "2023-02-05"},
		{2024, "2024-02-07", "2024-02-24"},
		{2030, "2030-01-31", "2030-02-17"},
		{2033, "2033-01-28", "2033-02-14"},
		{2034, "2034-02-16", "2034-03-05"},
		{2035, "2035-02-05", "2035-02-22"},
		{2025, "2025-01-27", "2025-02-12"},
		{2026, "2026-02-15", "2026-03-03"},
		{2027, "2027-02-04", "2027-02-20"},
		{2028, "2028-01-24", "2028-02-09"},
		{2029, "2029-02-11", "2029-02-27"},
	}

	for _, tc := range cases {
		p := lunarNewYearPeriod(tc.year, loc)
		if p.From.Format(time.DateOnly) != tc.wantFrom || p.Through.Format(time.DateOnly) != tc.wantThrough {
			t.Fatalf("year %d: got %s..%s, want %s..%s",
				tc.year, p.From.Format(time.DateOnly), p.Through.Format(time.DateOnly), tc.wantFrom, tc.wantThrough)
		}

		for _, ctx := range []Context{
			{LangCode: "zh_CN", Timezone: "America/New_York"},
			{LangCode: "en_US", Timezone: "Asia/Shanghai"},
			{LangCode: "en_US", Timezone: "Asia/Taipei"},
			{LangCode: "en_US", Timezone: "Asia/Singapore"},
			{LangCode: "ko_KR", Timezone: "America/Los_Angeles"},
		} {
			if d, _ := Active(p.From, ctx); d != &lunarNewYear {
				t.Fatalf("year %d from (%v): expected lunarNewYear for %+v, got %+v", tc.year, p.From, ctx, d)
			}
			if d, _ := Active(p.Through, ctx); d != &lunarNewYear {
				t.Fatalf("year %d through (%v): expected lunarNewYear for %+v, got %+v", tc.year, p.Through, ctx, d)
			}
			if d, _ := Active(p.From.AddDate(0, 0, -1), ctx); d != nil {
				t.Fatalf("year %d before From: expected nil, got %+v", tc.year, d)
			}
			if d, _ := Active(p.Through.AddDate(0, 0, 1), ctx); d != nil {
				t.Fatalf("year %d after Through: expected nil, got %+v", tc.year, d)
			}
		}

		nonRegional := Context{LangCode: "en_US", Timezone: "America/New_York"}
		if d, _ := Active(p.From.AddDate(0, 0, 2), nonRegional); d != nil {
			t.Fatalf("year %d non-regional context: expected nil, got %+v", tc.year, d)
		}
	}

	for _, y := range []int{1999, 2105} {
		p := lunarNewYearPeriod(y, loc)
		if !p.Through.Before(p.From) {
			t.Fatalf("out-of-range year %d expected inverted empty period, got %+v", y, p)
		}
	}
}

func TestLunarNewYearCachedImagesOnlyAndActs(t *testing.T) {
	const width, height = 750, lunarNewYearSkyHeight
	effect := newLunarNewYearEffect()
	renderer, err := ui.NewSoftwareRenderer(width, height)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2027, time.February, 6, 20, 0, 0, 0, time.UTC)

	for _, tc := range []struct {
		elapsed  time.Duration
		wantText int
		wantEdge bool
		quiet    bool
	}{
		{500 * time.Millisecond, 0, false, true},   // Calm awakening on pole 0: cached images only, empty edge
		{2500 * time.Millisecond, 0, false, false}, // Ascending pole hops
		{7400 * time.Millisecond, 1, true, false},  // Center climax with unfurled 3-part scroll + fireworks + firecrackers
		{16800 * time.Millisecond, 0, true, false}, // Second bow + celebratory golden firework
		{19700 * time.Millisecond, 0, false, true}, // Calm return rest on pole 0: cached images only, empty edge
	} {
		frame := Frame{
			FrameInfo:    ui.FrameInfo{Size: ui.Size{Width: width, Height: height}, Scale: 1},
			Now:          now,
			Elapsed:      tc.elapsed,
			Density:      1,
			CornerRadius: 14,
		}
		var list ui.DisplayList
		res := effect.Draw(&list, frame)
		if !res.Animate {
			t.Fatalf("at %v expected Animate=true", tc.elapsed)
		}
		if list.TextDrawCount() != tc.wantText {
			t.Fatalf("at %v expected TextDrawCount=%d, got %d", tc.elapsed, tc.wantText, list.TextDrawCount())
		}
		if tc.quiet {
			if res.Edge != (LauncherEdge{}) {
				t.Fatalf("at %v expected empty LauncherEdge during quiet interval, got %+v", tc.elapsed, res.Edge)
			}
			if list.ImageDrawCount() == 0 || list.ImageDrawCount() != list.CommandCount() {
				t.Fatalf("at %v quiet interval must draw cached images only (images=%d, total=%d)",
					tc.elapsed, list.ImageDrawCount(), list.CommandCount())
			}
		} else if tc.wantEdge {
			detail, ok := res.Edge.Detail.(lunarEdgeDetail)
			if res.Edge.Image != nil || !ok || detail.count == 0 {
				t.Fatalf("at %v expected active lunarEdgeDetail reflections, got %+v", tc.elapsed, res.Edge)
			}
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
			t.Fatalf("at %v expected visible pixels", tc.elapsed)
		}
	}
}

func TestLunarNewYearSceneryAndSprites(t *testing.T) {
	const width = 750
	for _, darkTheme := range []bool{true, false} {
		for _, scale := range []float32{1, 1.25, 2} {
			key := lunarSceneKey{width: width, scale: scale, density: 1.1, radius: 14, darkTheme: darkTheme}
			sc := buildLunarScenery(key)
			wantW := int(math.Ceil(float64(key.width * key.scale)))
			wantH := int(math.Ceil(float64(sc.height * key.scale)))
			if sc.backdrop == nil || sc.foreground == nil || sc.backdrop.Width != wantW || sc.backdrop.Height != wantH || sc.foreground.Width != wantW || sc.foreground.Height != wantH {
				t.Fatalf("dark=%v scale %g: unexpected scenery dimensions", darkTheme, scale)
			}
			if sc.lanternCount != 4 || sc.chimneyCount != 2 || sc.leftDrumPos.X == 0 || sc.rightDrumPos.X == 0 {
				t.Fatalf("dark=%v scale %g: missing temple fair anchors (lanterns=%d chimneys=%d drums=%+v/%+v)",
					darkTheme, scale, sc.lanternCount, sc.chimneyCount, sc.leftDrumPos, sc.rightDrumPos)
			}
			bgPx := sc.backdrop.NativePixels()
			if bgPx[3] != 0 {
				t.Fatalf("dark=%v scale %g: expected top-left pixel transparent, got alpha=%d", darkTheme, scale, bgPx[3])
			}

			// Verify 7 poles match [7, 12, 17, 23, 17, 12, 7] layout.
			wantHts := [7]float32{7, 12, 17, 23, 17, 12, 7}
			for i, wh := range wantHts {
				if math.Abs(float64(sc.poleHeights[i]-wh*key.density)) > 0.01 {
					t.Fatalf("pole %d height = %g, want %g", i, sc.poleHeights[i], wh*key.density)
				}
			}

			// Verify bluestone plaza has visible pixels along bottom strip.
			fgPx := sc.foreground.NativePixels()
			plazaPy := wantH - int(math.Round(3.0*float64(key.scale)*float64(key.density)))
			plazaLit := 0
			for px := wantW / 4; px < wantW*3/4; px++ {
				if fgPx[4*(plazaPy*wantW+px)+3] > 180 {
					plazaLit++
				}
			}
			if plazaLit == 0 {
				t.Fatalf("dark=%v scale %g: expected solid bluestone plaza pixels", darkTheme, scale)
			}

			lanterns := buildLunarLanternSprites(scale, 1)
			if lanterns.eaveAtlas == nil || lanterns.strAtlas == nil ||
				lanterns.eaveAtlas.Width != lunarLanternFrames*lanterns.eaveTileW ||
				lanterns.strAtlas.Width != lunarLanternFrames*lanterns.strTileW {
				t.Fatalf("scale %g: invalid lantern atlases %+v", scale, lanterns)
			}
			drums := buildLunarDrumSprites(scale, 1)
			if drums.atlas == nil || drums.atlas.Width != 2*drums.tileW || drums.atlas.Height != lunarDrumVibrFrames*drums.tileH {
				t.Fatalf("scale %g: invalid drum atlas %+v", scale, drums)
			}
			// Verify animated drummer swings drumsticks distinctly across idle (0), wind-up (1), strike (2), and rebound (3).
			drPx := drums.atlas.NativePixels()
			drStride := drums.atlas.Width * 4
			drDiff01, drDiff02, drDiff03 := 0, 0, 0
			for py := 0; py < drums.tileH; py++ {
				for px := 0; px < drums.tileW; px++ {
					o0 := py*drStride + px*4
					o1 := (drums.tileH+py)*drStride + px*4
					o2 := (2*drums.tileH+py)*drStride + px*4
					o3 := (3*drums.tileH+py)*drStride + px*4
					if drPx[o0] != drPx[o1] || drPx[o0+3] != drPx[o1+3] {
						drDiff01++
					}
					if drPx[o0] != drPx[o2] || drPx[o0+3] != drPx[o2+3] {
						drDiff02++
					}
					if drPx[o0] != drPx[o3] || drPx[o0+3] != drPx[o3+3] {
						drDiff03++
					}
				}
			}
			if drDiff01 < 15 || drDiff02 < 15 || drDiff03 < 15 {
				t.Fatalf("scale %g: expected distinct drummer wind-up/strike/rebound frames, got diffs (%d, %d, %d)", scale, drDiff01, drDiff02, drDiff03)
			}
			fc := buildLunarFirecrackerSprites(scale, 1)
			if fc.atlas == nil || fc.atlas.Width != lunarFirecrackerFrames*fc.tileW {
				t.Fatalf("scale %g: invalid firecracker atlas %+v", scale, fc)
			}
			poles := buildLunarPoleSprites(scale, 1)
			if poles.img == nil || poles.width < 15 {
				t.Fatalf("scale %g: expected widened pole cap >= 15 logical px, got %+v", scale, poles)
			}
			lion := buildLunarLionSprites(scale, 1)
			if lion.atlas == nil || lion.headAtlas == nil || lion.scrollLeft == nil || lion.scrollMid == nil || lion.scrollRight == nil ||
				lion.atlas.Height != lunarLionBodyFrames*lion.tileH ||
				lion.headAtlas.Width != lunarLionHeadCols*lion.headTilePx ||
				lion.headAtlas.Height != lunarLionHeadRows*lion.headTilePx {
				t.Fatalf("scale %g: invalid lion/head/scroll atlas %+v", scale, lion)
			}
			// Verify true anatomical deformation across the 18-pose atlas:
			// - rearUp (11) neck is visibly higher (>= 8 logical px) than stand (8)
			// - frontDeepBow (16) neck dips visibly lower (>= 4 logical px) than frontStand (14)
			// - apex (3) tucked feet are visibly higher than stand (8) groundY
			if lion.neckAnchors[8].y-lion.neckAnchors[11].y < 8.0 {
				t.Fatalf("scale %g: expected rearUp neck significantly higher than stand (stand=%g, rearUp=%g)",
					scale, lion.neckAnchors[8].y, lion.neckAnchors[11].y)
			}
			if lion.neckAnchors[16].y-lion.neckAnchors[14].y < 4.0 {
				t.Fatalf("scale %g: expected frontDeepBow neck noticeably lower than frontStand (stand=%g, bow=%g)",
					scale, lion.neckAnchors[14].y, lion.neckAnchors[16].y)
			}
			if lion.footAnchors[8].y-lion.footAnchors[3].y < 5.0 {
				t.Fatalf("scale %g: expected apex tucked feet higher than stand (stand=%g, apex=%g)",
					scale, lion.footAnchors[8].y, lion.footAnchors[3].y)
			}
			hPx := lion.headAtlas.NativePixels()
			hStride := lion.headAtlas.Width * 4
			headDiff := 0
			for py := 0; py < lion.headTilePx; py++ {
				for px := 0; px < lion.headTilePx; px++ {
					o0 := py*hStride + px*4
					o3 := py*hStride + (3*lion.headTilePx+px)*4
					if hPx[o0] != hPx[o3] || hPx[o0+3] != hPx[o3+3] {
						headDiff++
					}
				}
			}
			if headDiff < 20 {
				t.Fatalf("scale %g: expected distinct front vs side lion head tiles, got %d diff pixels", scale, headDiff)
			}
		}
	}
}

func TestLunarNewYearHopPhysicsNoSliding(t *testing.T) {
	fromX, fromY := float32(100), float32(60)
	toX, toY := float32(140), float32(45)

	// Crouch phase (0..15%) must keep x strictly locked on fromX.
	for _, u := range []float64{0.0, 0.07, 0.14} {
		r := evaluateLionHop(u, fromX, fromY, toX, toY, 12, 1, 1, false)
		if r.x != fromX || r.y != fromY || r.bodyPose != 0 {
			t.Fatalf("at crouch u=%g expected locked (%g,%g) pose=0, got (%g,%g) pose=%d", u, fromX, fromY, r.x, r.y, r.bodyPose)
		}
	}
	// Apex (0.48) must rise above both poles, and only glance at viewer when glanceAtViewer=true.
	apexQuiet := evaluateLionHop(0.48, fromX, fromY, toX, toY, 14, 1, 1, false)
	if apexQuiet.y >= min(fromY, toY) || apexQuiet.headCol != 0 {
		t.Fatalf("expected non-glancing apex y < %g with side headCol=0, got y=%g headCol=%d", min(fromY, toY), apexQuiet.y, apexQuiet.headCol)
	}
	apexGlance := evaluateLionHop(0.48, fromX, fromY, toX, toY, 14, 1, 1, true)
	if apexGlance.headCol != 2 {
		t.Fatalf("expected glancing apex headCol=2, got %d", apexGlance.headCol)
	}
	// Landing phase (0.80..1.0) must keep x strictly locked on toX.
	for _, u := range []float64{0.81, 0.88, 0.96} {
		r := evaluateLionHop(u, fromX, fromY, toX, toY, 12, 1, 1, false)
		if r.x != toX || r.y != toY {
			t.Fatalf("at landing u=%g expected locked (%g,%g), got (%g,%g)", u, toX, toY, r.x, r.y)
		}
	}
}

func TestLunarNewYearTimelineAndSeamlessLoop(t *testing.T) {
	effect := newLunarNewYearEffect()
	frame := Frame{
		FrameInfo:    ui.FrameInfo{Size: ui.Size{Width: 750, Height: lunarNewYearSkyHeight}, Scale: 1},
		Now:          time.Date(2027, time.February, 6, 20, 0, 0, 0, time.UTC),
		Density:      1,
		CornerRadius: 14,
	}
	effect.ensureCaches(frame)

	var polesList ui.DisplayList
	effect.drawLunarPoles(&polesList, frame, 0)
	if polesList.ImageDrawCount() != 7 {
		t.Fatalf("expected 7 poles on bluestone plaza, got %d", polesList.ImageDrawCount())
	}

	// Verify 3 full cycles (0..60s) always render decoupled lion body + head + shadow.
	for step := 0; step < 240; step++ {
		ts := float64(step) * 0.25
		var list ui.DisplayList
		detail := lunarEdgeDetail{sheet: effect.reflections, height: maxReflectionHeight}
		effect.drawLunarLionDance(&list, &detail, frame, ts, nil)
		if list.ImageDrawCount() < 2 {
			t.Fatalf("at t=%.2fs expected lion body + head drawn, got %d", ts, list.ImageDrawCount())
		}
	}

	// Verify left-side turnaround (19.0..19.6s) passes smoothly through front pose 14 without snapping.
	pose, flip, _, _ := evaluateTurnaround(0.50, false)
	if pose != 14 || flip {
		t.Fatalf("expected left turnaround midpoint to pass through frontStand pose 14, got pose=%d flip=%v", pose, flip)
	}

	// Verify 4-state drum animation: wind-up (1) before hit, strike (2) at hit, rebound (3) after hit, idle (0) at rest.
	if wl, wr := drumVibrationAt(3.66); wl != 1 || wr != 1 {
		t.Fatalf("expected wind-up (1,1) before 3.72s strike, got (%d,%d)", wl, wr)
	}
	if sl, sr := drumVibrationAt(3.75); sl != 2 || sr != 2 {
		t.Fatalf("expected strike (2,2) at 3.75s, got (%d,%d)", sl, sr)
	}
	if rl, rr := drumVibrationAt(3.86); rl != 3 || rr != 3 {
		t.Fatalf("expected rebound (3,3) at 3.86s, got (%d,%d)", rl, rr)
	}
	ql, qr := drumVibrationAt(19.8)
	if ql != 0 || qr != 0 {
		t.Fatalf("expected drums at rest at 19.8s, got (%d,%d)", ql, qr)
	}

	// Verify deterministic per-cycle variety is reproducible across identical calls.
	v0a, v0b := lunarCycleVariety(0), lunarCycleVariety(0)
	if v0a != v0b || v0a.jumpScale < 0.89 || v0a.jumpScale > 1.11 {
		t.Fatalf("unexpected lunarCycleVariety(0): %+v vs %+v", v0a, v0b)
	}
}

func TestLunarNewYearLocalizedScrollGreeting(t *testing.T) {
	if got := formatLunarGreeting("新春快乐"); got != "新春快乐" {
		t.Fatalf("zh_CN greeting = %q, want 新春快乐", got)
	}
	if got := formatLunarGreeting(""); got != "Happy Lunar New Year" {
		t.Fatalf("fallback greeting = %q, want Happy Lunar New Year", got)
	}

	effect := newLunarNewYearEffect()
	frame := Frame{
		FrameInfo:    ui.FrameInfo{Size: ui.Size{Width: 750, Height: lunarNewYearSkyHeight}, Scale: 1},
		Now:          time.Date(2027, time.February, 6, 20, 0, 0, 0, time.UTC),
		Elapsed:      7200 * time.Millisecond,
		Density:      1,
		CornerRadius: 14,
		Translate: func(key string) string {
			if key == lunarGreetingKey {
				return "新春快乐"
			}
			return key
		},
	}
	var list ui.DisplayList
	effect.Draw(&list, frame)
	if effect.greeting != "新春快乐" || list.TextDrawCount() != 1 {
		t.Fatalf("expected greeting 新春快乐 with 1 text draw, got %q / %d", effect.greeting, list.TextDrawCount())
	}

	frame.Translate = func(key string) string {
		if key == lunarGreetingKey {
			return "Happy Lunar New Year"
		}
		return key
	}
	list = ui.DisplayList{}
	effect.Draw(&list, frame)
	if effect.greeting != "Happy Lunar New Year" || list.TextDrawCount() != 1 {
		t.Fatalf("expected updated greeting Happy Lunar New Year, got %q / %d", effect.greeting, list.TextDrawCount())
	}
}

func TestLunarNewYearOpeningSaluteAndQueryDimming(t *testing.T) {
	effect := newLunarNewYearEffect()
	base := Frame{
		FrameInfo:    ui.FrameInfo{Size: ui.Size{Width: 750, Height: lunarNewYearSkyHeight}, Scale: 1},
		Now:          time.Date(2027, time.February, 6, 20, 0, 0, 0, time.UTC),
		Elapsed:      500 * time.Millisecond,
		VisibleDelta: 16 * time.Millisecond,
		JustOpened:   true,
		Density:      1,
		CornerRadius: 14,
	}
	effect.Draw(&ui.DisplayList{}, base)
	if !effect.salute.active {
		t.Fatal("expected opening salute to activate on JustOpened")
	}

	qFrame := base
	qFrame.JustOpened = false
	qFrame.QueryActive = true
	qFrame.VisibleDelta = 500 * time.Millisecond
	effect.Draw(&ui.DisplayList{}, qFrame)
	if effect.quietMix >= 0.9 {
		t.Fatalf("expected quietMix to dim when QueryActive=true, got %g", effect.quietMix)
	}

	// Verify firework top-edge headroom clamping across densities.
	for _, d := range []float32{1.0, 1.25} {
		spread := 33 * d
		clamped := clampLunarFireworkY(12*d, spread, d)
		wantMin := spread*1.18 + 6*d
		if clamped < wantMin {
			t.Fatalf("density %g: clampLunarFireworkY = %g < wantMin %g", d, clamped, wantMin)
		}
	}

	// Verify drummer trousers & cream shin bindings above shoes have clear contrast.
	drums := buildLunarDrumSprites(1, 1)
	dPx := drums.atlas.NativePixels()
	dStride := drums.atlas.Width * 4
	brightLegPx := 0
	for py := 20; py < 26; py++ {
		for px := 7; px < 14; px++ {
			o := py*dStride + px*4
			if dPx[o+3] > 200 && (int(dPx[o])+int(dPx[o+1])+int(dPx[o+2])) > 260 {
				brightLegPx++
			}
		}
	}
	if brightLegPx < 10 {
		t.Fatalf("expected legible bright indigo/cream drummer leg pixels, got %d", brightLegPx)
	}
}

// Include the one-time atlas allocations excluded from steady-state drawing.
func BenchmarkLunarNewYearColdStart(b *testing.B) {
	frame := Frame{
		FrameInfo: ui.FrameInfo{Size: ui.Size{Width: 1000, Height: lunarNewYearSkyHeight}, Scale: 2},
		Density:   1, CornerRadius: 14, DarkTheme: true,
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		effect := newLunarNewYearEffect()
		effect.ensureCaches(frame)
	}
}

func BenchmarkLunarNewYearDrawActive(b *testing.B) {
	effect := newLunarNewYearEffect()
	frame := Frame{
		FrameInfo:    ui.FrameInfo{Size: ui.Size{Width: 750, Height: lunarNewYearSkyHeight}, Scale: 2},
		Now:          time.Date(2027, time.February, 6, 20, 0, 0, 0, time.UTC),
		Elapsed:      7000 * time.Millisecond,
		VisibleDelta: 16 * time.Millisecond,
		Density:      1,
		CornerRadius: 14,
	}
	var list ui.DisplayList
	effect.Draw(&list, frame)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		list.Clear(ui.Color{})
		frame.Elapsed += 16 * time.Millisecond
		effect.Draw(&list, frame)
	}
}

func BenchmarkLunarNewYearDrawQuiet(b *testing.B) {
	effect := newLunarNewYearEffect()
	frame := Frame{
		FrameInfo:    ui.FrameInfo{Size: ui.Size{Width: 750, Height: lunarNewYearSkyHeight}, Scale: 2},
		Now:          time.Date(2027, time.February, 6, 20, 0, 0, 0, time.UTC),
		Elapsed:      500 * time.Millisecond,
		VisibleDelta: 16 * time.Millisecond,
		Density:      1,
		CornerRadius: 14,
	}
	var list ui.DisplayList
	effect.Draw(&list, frame)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		list.Clear(ui.Color{})
		effect.Draw(&list, frame)
	}
}

func BenchmarkLunarNewYearSceneryBuild(b *testing.B) {
	key := lunarSceneKey{width: 750, scale: 2, density: 1, radius: 14, darkTheme: true}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = buildLunarScenery(key)
	}
}
