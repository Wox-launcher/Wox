package launcher

import (
	"encoding/json"
	"math/rand/v2"
	"testing"
	"time"
	"wox/common"
	ui "wox/ui/runtime"
)

// The accessory can paint first or skip frames. Equal time still means one
// choice, including after an IME pause or a local surface reset.
func TestThemeSharedPlayback(t *testing.T) {
	const tree = `{"version":1,"root":{"type":"stack","children":[{"type":"stack","key":"scene","children":[{"type":"view","props":{"style":{"width":5,"height":5,"backgroundColor":"#ff0000"},"timeline":{"duration":1000,"loop":true,"keyframes":[{"at":0},{"at":1000,"translateX":100}]}}}]},{"type":"view","props":{"style":{"top":12,"width":5,"height":5,"backgroundColor":"#00ff00"},"timeline":{"duration":1000,"loop":true,"keyframes":[{"at":0},{"at":1000,"translateX":100}]}}}]}}`
	layer := func() *common.ThemeViewLayer {
		return &common.ThemeViewLayer{
			View: json.RawMessage(tree), States: &common.ThemeViewStates{Searching: &common.ThemeViewState{Paused: true}},
			Playback: &common.ThemeViewPlayback{Group: "Sky", Target: "scene", Start: "a", Segments: []common.ThemeViewSegment{
				{From: "a", To: "a", StartMs: 400, EndMs: 600, Weight: 1, MinDurationMs: 220, MaxDurationMs: 300},
				{From: "a", To: "a", StartMs: 700, EndMs: 900, Weight: 1, MinDurationMs: 200, MaxDurationMs: 310},
			}},
		}
	}
	defs := common.ThemeSurfaces{"App": {WoxView: &common.ThemeViewLayers{Background: layer(), OuterDecoration: &common.ThemeOuterDecoration{ThemeViewLayer: *layer(), Insets: common.ThemeInsets{Top: 30}}}}}
	if err := defs.Validate(); err != nil {
		t.Fatal(err)
	}
	set := loadThemeSurfaces(defs, nil)
	m := newThemeMotion(set, true, false, nil)
	defer m.stop()
	start := time.Now()
	a, b := m.layers[0], m.exterior
	if a.shared == nil || a.shared != b.shared {
		t.Fatal("different clocks")
	}
	a.shared.route.random = rand.New(rand.NewPCG(31, 7))
	m.update(start, "", "", "", m.controls, false)
	draw := func(l *motionLayer, ms int) time.Duration {
		t.Helper()
		now := start.Add(time.Duration(ms) * time.Millisecond)
		list := &ui.DisplayList{RasterScale: 1}
		l.paintAt(now, list, ui.Rect{Width: 120, Height: 30}, 0)
		clock := l.poses["scene"].Clock
		if clock == nil || clock.Next == 0 {
			t.Fatal("missing subtree clock")
		}
		renderer, err := ui.NewSoftwareRenderer(120, 30)
		if err != nil {
			t.Fatal(err)
		}
		if err = renderer.Render(list); err != nil {
			t.Fatal(err)
		}
		x := int(clock.Elapsed.Milliseconds()) / 10
		real := int(l.elapsed.Milliseconds()%1000) / 10
		if renderer.RGBA().RGBAAt(x+2, 2).R < 200 || renderer.RGBA().RGBAAt(real+2, 14).G < 200 {
			t.Fatalf("wrong branch or sibling at %d: %d %d", ms, x, real)
		}
		return clock.Elapsed
	}
	draw(b, 0)
	if draw(a, 110) != draw(b, 110) {
		t.Fatal("late mount")
	}
	draw(a, 782)
	b.reset()
	if draw(b, 1300) != draw(a, 1300) {
		t.Fatal("reset restarted group")
	}
	m.update(start.Add(1310*time.Millisecond), "", "x", "", m.controls, false)
	hold := draw(a, 1310)
	if hold != draw(b, 9000) {
		t.Fatal("clock advanced while paused")
	}
	m.update(start.Add(9000*time.Millisecond), "", "", "", m.controls, false)
	if draw(b, 9000) != hold || draw(a, 11111) != draw(b, 11111) {
		t.Fatal("resume changed phase")
	}
	other := newThemeMotion(set, true, false, nil)
	defer other.stop()
	if other.exterior.shared == b.shared {
		t.Fatal("playback shared across windows")
	}
	reduced := newThemeMotion(set, true, true, nil)
	defer reduced.stop()
	if reduced.exterior.shared != nil {
		t.Fatal("mounted clock with reduced motion")
	}
}
