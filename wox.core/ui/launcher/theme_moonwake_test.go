package launcher

import (
	"bytes"
	"os"
	"testing"
	"time"

	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// Load the test fixture with the launcher's normal theme resolver.
func moonwakePalette(t testing.TB) component.Theme {
	t.Helper()
	data, err := os.ReadFile("testdata/moonwake.json")
	if err != nil {
		t.Fatal(err)
	}
	theme := parseThemeMotionExample(t, data)
	for _, platform := range []string{"darwin", "windows", "linux"} {
		resolved, err := theme.ResolveForTarget(platform, "")
		if err != nil {
			t.Fatal(err)
		}
		if !resolved.CanSyncWithoutAssets() || !resolved.Surfaces.HasViews() {
			t.Fatalf("expected a standalone dynamic theme on %s", platform)
		}
	}

	return paletteForTheme(fromCoreTheme(theme)).componentTheme()
}

// Measure steady paint preparation separately from native rasterization and window presentation.
func BenchmarkMoonwakeHarbor(b *testing.B) {
	palette := moonwakePalette(b)
	m := newThemeMotion(palette.Surfaces, false, false, nil)
	defer m.stop()
	now := time.Unix(100, 0)
	m.update(now, "harbor", "", "", palette.Controls, false)
	bounds := ui.Rect{Width: 900, Height: float32(m.outer.Insets.Top)}
	m.exterior.paintAt(now, &ui.DisplayList{RasterScale: 2}, bounds, 0)
	// Keep randomized ambient events outside the measured sequence.
	m.exterior.intervals = nil
	b.ReportAllocs()
	for b.Loop() {
		now = now.Add(themeFrameInterval)
		m.exterior.paintAt(now, &ui.DisplayList{RasterScale: 2}, bounds, 0)
	}
}

// The harbor keeps its own clock. Opening, editing and clearing do not
// launch the dolphin or alter either of the two independent deadlines.
func TestMoonwakePlayback(t *testing.T) {
	palette := moonwakePalette(t)
	m := newThemeMotion(palette.Surfaces, true, false, nil)
	defer m.stop()
	top := m.exterior
	if top == nil || top.steady == nil || top.clear != nil || top.show != nil || len(top.intervals) != 2 {
		t.Fatal("expected two ambient events over the persistent harbor")
	}
	start := time.Unix(100, 0)
	draw := func(now time.Time, text string, width float32) int {
		m.update(now, text, "", "", palette.Controls, false)
		list := &ui.DisplayList{RasterScale: 2}
		top.paintAt(now, list, ui.Rect{Width: width, Height: float32(m.outer.Insets.Top)}, 0)
		return list.ImageDrawCount()
	}
	steady := draw(start, "", 800)
	jump, star := &top.intervals[0], &top.intervals[1]
	jumpAt, starAt := jump.due, star.due
	if d := jumpAt.Sub(start); d < 15*time.Second || d > 40*time.Second {
		t.Fatalf("dolphin due after %v", d)
	}
	if d := starAt.Sub(start); d < 9*time.Second || d > 28*time.Second {
		t.Fatalf("meteor due after %v", d)
	}
	for i, text := range []string{"har", "harbor", "", "h", ""} {
		now := start.Add(time.Duration(i+1) * time.Second)
		draw(now, text, 800)
		if top.paused || top.opacity != 1 || top.elapsed != now.Sub(start) || top.next.Sub(now) != time.Second/60 ||
			top.event != nil || jump.due != jumpAt || star.due != starAt {
			t.Fatalf("query change disturbed the harbor at step %d", i)
		}
	}
	// Drive both deadlines deterministically without waiting in real time.
	jump.due, star.due = start.Add(16*time.Second), start.Add(21*time.Second)
	for _, item := range []*motionInterval{jump, star} {
		at := item.due
		draw(at, "harbor", 800)
		placement := top.placement
		if top.event != item.view || placement.spec == nil || !item.due.After(at) {
			t.Fatal("missing or unscheduled ambient effect")
		}
		if draw(at.Add(item.view.Duration/2), "", 800) <= steady || top.event != item.view || top.placement != placement || top.eventAt != at {
			t.Fatal("clear replaced or moved a running event")
		}
		draw(at.Add(item.view.Duration), "", 800)
		if top.event != nil {
			t.Fatal("expired effect retained")
		}
	}
	jump.due = start.Add(23 * time.Second)
	draw(jump.due, "", 440)
	if top.event != nil {
		t.Fatal("jump should skip a narrow harbor")
	}
	m.stop()
	if used := palette.Surfaces.Budget.Used(); used != 0 {
		t.Fatalf("closed accessory retained %d bytes", used)
	}
}

// Scene-wide fading lets desktop text show through the painted harbor.
// Check the actual composited pixels, leaving the open sky transparent.
func TestMoonwakeHarborOpacity(t *testing.T) {
	palette := moonwakePalette(t)
	m := newThemeMotion(palette.Surfaces, false, false, nil)
	defer m.stop()
	now := time.Unix(100, 0)
	const width = 800
	for _, text := range []string{"", "harbor", ""} {
		m.update(now, text, "", "", palette.Controls, false)
		now = now.Add(time.Second)
		list := &ui.DisplayList{RasterScale: 1}
		m.exterior.paintAt(now, list, ui.Rect{Width: width, Height: float32(m.outer.Insets.Top)}, 0)
		renderer, err := ui.NewSoftwareRenderer(width, m.outer.Insets.Top)
		if err != nil {
			t.Fatal(err)
		}
		if err := renderer.Render(list); err != nil {
			t.Fatal(err)
		}
		frame := renderer.RGBA()
		for _, spot := range []struct{ x, y int }{{92, 75}, {120, 99}, {width - 118, 66}, {123, 121}} {
			if a := frame.RGBAAt(spot.x, spot.y).A; a != 255 {
				t.Fatalf("query %q: harbor alpha at (%d, %d) = %d", text, spot.x, spot.y, a)
			}
		}
		if frame.RGBAAt(10, 10).A != 0 {
			t.Fatal("the harbor must retain its transparent outline")
		}
	}
}

// Render actual frames so a covered, static or empty layer cannot pass simply
// because the theme declares a timeline.
func TestMoonwakeInteriorMotion(t *testing.T) {
	palette := moonwakePalette(t)
	m := newThemeMotion(palette.Surfaces, true, false, nil)
	defer m.stop()
	now := time.Unix(100, 0)
	m.update(now, "harbor", "", "one", palette.Controls, false)
	for _, region := range []struct {
		name          string
		width, height int
	}{
		{"QueryBox", 776, 55},
		{"ResultItemActive", 776, 56},
		{"ActionContainer", 348, 280},
		{"Toolbar", 800, 40},
		{"Preview", 372, 264},
	} {
		t.Run(region.name, func(t *testing.T) {
			var background *motionLayer
			for _, layer := range m.layers {
				if string(layer.region) == region.name && layer.def == m.source.Views[region.name].WoxView.Background {
					background = layer
				}
			}
			if background == nil {
				t.Fatal("missing background")
			}
			frame := func(elapsed time.Duration) []byte {
				t.Helper()
				list := &ui.DisplayList{RasterScale: 1}
				background.paintAt(now.Add(elapsed), list, ui.Rect{Width: float32(region.width), Height: float32(region.height)}, 0)
				renderer, err := ui.NewSoftwareRenderer(region.width, region.height)
				if err != nil {
					t.Fatal(err)
				}
				if err := renderer.Render(list); err != nil {
					t.Fatal(err)
				}
				pixels := renderer.RGBA().Pix
				if bytes.Equal(pixels, make([]byte, len(pixels))) {
					t.Fatal("empty frame")
				}
				return pixels
			}
			start, moving := frame(0), frame(220*time.Millisecond)
			if bytes.Equal(start, moving) {
				t.Fatal("interior was static")
			}
			switch region.name {
			case "QueryBox":
				// Track visible pixels during search so a short entrance followed
				// by a static turtle cannot pass as a continuous patrol.
				center := func(elapsed time.Duration) int {
					t.Helper()
					pixels := frame(elapsed)
					var weight, sum int
					for i := 3; i < len(pixels); i += 4 {
						alpha := int(pixels[i])
						x := (i/4)%region.width - (region.width - 140)
						if alpha > 0 && x < 0 {
							t.Fatalf("patrol escaped the free span at %v", elapsed)
						}
						weight += alpha
						sum += x * alpha
					}
					if weight == 0 {
						t.Fatalf("turtle disappeared at %v", elapsed)
					}
					return sum / weight
				}
				out, left := center(2*time.Second), center(6*time.Second)
				back, right := center(10*time.Second), center(14*time.Second)
				if out-left < 25 || right-back < 25 {
					t.Fatalf("expected travel in both directions, got %d → %d and %d → %d", out, left, back, right)
				}
				if !bytes.Equal(start, frame(16*time.Second)) {
					t.Fatal("turtle did not return to its starting pose")
				}
				// Compare the same pose after each transition has settled.
				for i, composition := range []string{"", "hai"} {
					at := time.Duration(i+1) * 16 * time.Second
					m.update(now.Add(at), "", composition, "one", palette.Controls, false)
					if !bytes.Equal(start, frame(at+16*time.Second)) {
						t.Fatalf("turtle changed appearance with composition %q", composition)
					}
				}
			case "ActionContainer":
				if !bytes.Equal(frame(600*time.Millisecond), frame(2*time.Second)) {
					t.Fatal("submarine should settle while commands are being read")
				}
			case "ResultItemActive":
				// Repeated arrow presses must leave the text area still and
				// must not launch any foreground animation over the next row.
				labelEnd := (region.height - 8) * region.width * 4
				if !bytes.Equal(start[:labelEnd], moving[:labelEnd]) || m.surfaces.SelectedResult(true).Overlay != nil {
					t.Fatal("selection motion escaped the bottom edge")
				}
				if !bytes.Equal(moving, frame(time.Second)) {
					t.Fatal("selection reflection kept animating after navigation")
				}
				muted := m.surfaces.SelectedResult(false)
				if muted == nil || muted.Underlay == nil || muted.Overlay != nil || muted == m.surfaces.SelectedResult(true) {
					t.Fatal("expected only the muted background while the panel has focus")
				}
				list := &ui.DisplayList{RasterScale: 1}
				muted.Underlay(list, ui.Rect{Width: 776, Height: 56}, 8)
				if list.ImageDrawCount() == 0 || background.start != now {
					t.Fatal("opening the panel removed or restarted the selection")
				}
				m.update(now.Add(time.Second), "harbor", "", "two", palette.Controls, false)
				if background.active {
					t.Fatal("new selection should start a fresh timeline")
				}
			}
		})
	}
}

// A long query removes the turtle entirely until the editor frees enough room.
func TestMoonwakeTurtleYieldsToQuery(t *testing.T) {
	palette := moonwakePalette(t)
	m := newThemeMotion(palette.Surfaces, false, false, nil)
	defer m.stop()
	now := time.Now()
	m.update(now, "harbor", "", "", palette.Controls, false)
	bounds := ui.Rect{Width: 600, Height: 55}
	draw := func(free float32) int {
		surface := m.surfaces.SurfaceWithFreeSpace("QueryBox", widget.Insets{Left: bounds.Width - free - 60, Right: 60})
		list := &ui.DisplayList{RasterScale: 1.5}
		surface.Paint(list, bounds, 10)
		return list.ImageDrawCount()
	}
	if draw(140) == 0 || draw(139.5) != 0 || draw(0) != 0 {
		t.Fatal("turtle should only appear when its footprint fits")
	}
	m.update(now.Add(time.Second), "", "", "", palette.Controls, false)
	if draw(520) == 0 {
		t.Fatal("turtle did not return after clearing the query")
	}
}

// Action labels can change on every selection. Keep the entire reef, including
// its interval animation, anchored until a control reaches its safe margin.
func TestMoonwakeToolbarKeepsReefCentered(t *testing.T) {
	m := newThemeMotion(moonwakePalette(t).Surfaces, false, false, nil)
	defer m.stop()
	bounds := ui.Rect{X: -270, Y: 30, Width: 800, Height: 40}
	var got ui.Rect
	m.surfaces.Get("Toolbar").Underlay = func(_ *ui.DisplayList, r ui.Rect, _ float32) { got = r }
	for _, tc := range []struct{ left, right, wantX float32 }{
		{32, 100, 292},
		{32, 260, 292},
		{90, 292, 292},
		{32, 305.5, 278.5},
		{320, 100, 320},
		{32, 150, 292},
	} {
		surface := m.surfaces.SurfaceWithFreeSpace("Toolbar", widget.Insets{Left: tc.left, Right: tc.right})
		surface.Underlay(&ui.DisplayList{RasterScale: 1.5}, bounds, 0)
		want := ui.Rect{X: bounds.X + tc.wantX, Y: bounds.Y, Width: 216, Height: bounds.Height}
		if got != want {
			t.Errorf("occupied %v/%v: reef canvas %+v, want %+v", tc.left, tc.right, got, want)
		}
	}
}

// A status can occupy the footer during a dart. The transient fish must
// disappear together with the reef and must not replay when space returns.
func TestMoonwakeToolbarYieldsToControls(t *testing.T) {
	palette := moonwakePalette(t)
	m := newThemeMotion(palette.Surfaces, false, false, nil)
	defer m.stop()
	now := time.Now()
	m.update(now, "harbor", "", "", palette.Controls, false)
	var reef *motionLayer
	for _, layer := range m.layers {
		if layer.region == "Toolbar" && layer.def == m.source.Views["Toolbar"].WoxView.Background {
			reef = layer
		}
	}
	if reef == nil || len(reef.intervals) != 1 || reef.clear != nil || reef.def.MinFreeWidth == 0 {
		t.Fatal("reef and dart must share the fitted layer")
	}
	bounds := ui.Rect{Width: 800, Height: 40}
	paint := func(free float32) int {
		surface := m.surfaces.SurfaceWithFreeSpace("Toolbar", widget.Insets{Left: bounds.Width - free - 24, Right: 24})
		list := &ui.DisplayList{RasterScale: 2}
		surface.Underlay(list, bounds, 0)
		return list.ImageDrawCount()
	}
	minimum := float32(reef.def.MinFreeWidth)
	if paint(minimum) == 0 || !reef.active {
		t.Fatal("reef missing at the exact width threshold")
	}
	m.update(now.Add(time.Millisecond), "", "", "", palette.Controls, false)
	if reef.event != nil {
		t.Fatal("clearing started a dart")
	}
	reef.intervals[0].due = now.Add(-time.Second)
	paint(minimum)
	if reef.event == nil {
		t.Fatal("missing scheduled dart")
	}
	if paint(minimum-.5) != 0 || reef.active || reef.event != nil || !reef.intervals[0].due.IsZero() {
		t.Fatal("crowded toolbar kept a decoration or pending event")
	}
	if paint(minimum+50) == 0 || !reef.active || reef.event != nil {
		t.Fatal("the shoal did not resume cleanly")
	}
}
