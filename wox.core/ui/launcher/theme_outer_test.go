package launcher

import (
	"encoding/json"
	"testing"
	"time"
	"wox/common"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/util/screen"
)

// Check clipping against a monitor left of the primary. Density scales
// outsets once, independently of the native raster scale.
func TestOuterGeometry(t *testing.T) {
	owner := ui.Rect{X: -1580, Y: -30, Width: 400, Height: 200}
	work := screen.Rect{X: -1600, Y: -40, Width: 430, Height: 224}
	g := outerGeometry(owner, common.ThemeInsets{Left: 20, Top: 20, Right: 20, Bottom: 20}, 1.5, work)
	want := [4]ui.Rect{
		{X: -1600, Y: -40, Width: 430, Height: 10},
		{X: -1600, Y: 170, Width: 430, Height: 14},
		{X: -1600, Y: -30, Width: 20, Height: 200},
		{X: -1180, Y: -30, Width: 10, Height: 200},
	}
	if g.canvas != (ui.Rect{X: -1610, Y: -60, Width: 460, Height: 260}) || g.strips != want {
		t.Fatal(g)
	}
	single := outerGeometry(owner, common.ThemeInsets{Right: 10}, 1.25, screen.Rect{})
	if single.strips[3].Width != 12.5 || single.strips[0].Height != 0 || single.strips[1].Height != 0 || single.strips[2].Width != 0 {
		t.Fatal(single)
	}
}

// Top-only scenes keep a strip-sized coordinate space across result resizes.
// Clipping the margin must not move the artwork relative to the query box.
func TestOuterHeaderGeometry(t *testing.T) {
	insets := common.ThemeInsets{Top: 72}
	area := screen.Rect{X: -1200, Y: -30, Width: 1200, Height: 960}
	for _, height := range []float32{56, 660} {
		g := outerGeometry(ui.Rect{X: -960, Y: 30, Width: 750, Height: height}, insets, 1.25, area)
		if g.canvas != (ui.Rect{X: -960, Y: -60, Width: 750, Height: 90}) || g.strips[0] != (ui.Rect{X: -960, Y: -30, Width: 750, Height: 60}) {
			t.Fatal(g)
		}
	}
	insets.Right = 1
	if topStripOnly(insets) {
		t.Fatal("dropped right edge")
	}
}

// A translucent fill exposes double-painted corners, gaps and accidental
// writes over the launcher. Use the same recording in all four viewports.
func TestOuterDecorationPixels(t *testing.T) {
	layer := common.ThemeViewLayer{View: json.RawMessage(`{"version":1,"root":{"type":"view","props":{"style":{"width":40,"height":32,"backgroundColor":"#ff000080"}}}}`)}
	outer := &common.ThemeOuterDecoration{Insets: common.ThemeInsets{Left: 4, Right: 4, Top: 4, Bottom: 4}, ThemeViewLayer: layer}
	defs := common.ThemeSurfaces{"App": {WoxView: &common.ThemeViewLayers{OuterDecoration: outer}}}
	m := newThemeMotion(loadThemeSurfaces(defs, nil), true, false, nil)
	defer m.stop()
	m.controls.DensityScale = 1.5
	m.update(time.Now(), "", "", "", m.controls, false)
	m.accessory.invalidate = func(ui.Rect) {}
	g := outerGeometry(ui.Rect{X: 6, Y: 6, Width: 48, Height: 36}, outer.Insets, 1.5, screen.Rect{})
	snapshot := m.recordOuter(g.canvas, 1.5, 2)
	if snapshot == nil || m.accessory.timer != nil {
		t.Fatal("static layer missing or requested another frame")
	}
	list := &ui.DisplayList{RasterScale: 2}
	for _, v := range g.strips {
		drawOuterStrip(list, snapshot, g.canvas, v, 1.5)
	}
	renderer, err := ui.NewSoftwareRenderer(60, 48)
	if err != nil {
		t.Fatal(err)
	}
	if err = renderer.Render(list); err != nil {
		t.Fatal(err)
	}
	for y := range 48 {
		for x := range 60 {
			want := uint8(128)
			if x >= 6 && x < 54 && y >= 6 && y < 42 {
				want = 0
			}
			if pixel := renderer.RGBA().RGBAAt(x, y); pixel.A != want {
				t.Fatalf("pixel %d,%d = %v want alpha %d", x, y, pixel, want)
			}
		}
	}
}

// The settings card fits the entire outer canvas at half scale. The view
// intentionally has no fixed dimensions, as in the authoring example.
func TestOuterPreview(t *testing.T) {
	layer := common.ThemeViewLayer{View: json.RawMessage(`{"version":1,"root":{"type":"stack","children":[{"type":"view","props":{"style":{"left":0,"right":0,"top":0,"bottom":0,"backgroundColor":"#ff0000"}}}]}}`)}
	outer := &common.ThemeOuterDecoration{Insets: common.ThemeInsets{Left: 8, Right: 8, Top: 16, Bottom: 8}, ThemeViewLayer: layer}
	defs := common.ThemeSurfaces{"App": {WoxView: &common.ThemeViewLayers{OuterDecoration: outer}}}
	m := newThemeMotion(loadThemeSurfaces(defs, nil), true, false, nil)
	defer m.stop()
	m.update(time.Now(), "", "", "", m.controls, false)
	body := widget.Clip{Width: 80, Height: 40, Child: widget.Container{}}
	list := &ui.DisplayList{RasterScale: 1}
	widget.PaintStateless(nil, m.outerPreview(body, 80, 48, 32), list, ui.Rect{Width: 48, Height: 32})
	renderer, err := ui.NewSoftwareRenderer(48, 32)
	if err != nil {
		t.Fatal(err)
	}
	if err = renderer.Render(list); err != nil {
		t.Fatal(err)
	}
	for _, pt := range [][2]int{{1, 1}, {46, 1}, {46, 30}, {1, 30}, {2, 16}, {45, 16}, {24, 5}, {24, 30}} {
		if renderer.RGBA().RGBAAt(pt[0], pt[1]).R != 255 {
			t.Fatalf("missing exterior at %v, commands=%d ink=%v", pt, list.CommandCount(), m.recordOuter(ui.Rect{Width: 96, Height: 64}, 1, 1).InkBounds())
		}
	}
	if renderer.RGBA().RGBAAt(24, 16).A != 0 {
		t.Fatal("painted over the launcher")
	}
}

// An animation near one edge should not wake the other three strips.
func TestOuterStripDamage(t *testing.T) {
	c := outerCanvas{density: 1.5, layout: outerGeometry(ui.Rect{X: -200, Y: 300, Width: 450, Height: 180}, common.ThemeInsets{Top: 12, Left: 12, Right: 12, Bottom: 12}, 1.5, screen.Rect{})}
	for _, tc := range []struct {
		ink  ui.Rect
		want [4]bool
	}{
		{ui.Rect{X: 100, Y: 2, Width: 8, Height: 4}, [4]bool{true, false, false, false}},
		{ui.Rect{X: 3, Y: 8, Width: 8, Height: 8}, [4]bool{true, false, true, false}},
		{ui.Rect{X: 300, Y: 130, Width: 18, Height: 10}, [4]bool{false, true, false, true}},
		{ui.Rect{X: 120, Y: 18, Width: 8, Height: 8}, [4]bool{}},
	} {
		for j, want := range tc.want {
			if c.touches(j, tc.ink) != want {
				t.Fatalf("strip %d, ink %v", j, tc.ink)
			}
		}
	}
}

// Closing a canvas must drop the last recorded scene, revoke deadlines and
// prevent a queued native draw from consuming the next theme's event.
func TestOuterDecorationLifetime(t *testing.T) {
	outer := &common.ThemeOuterDecoration{Insets: common.ThemeInsets{Bottom: 8}, ThemeViewLayer: common.ThemeViewLayer{View: json.RawMessage(`{"version":1,"root":{"type":"view","props":{"style":{"width":8,"height":8,"backgroundColor":"#ffffff"},"timeline":{"duration":300,"loop":true,"keyframes":[{"at":0,"opacity":1},{"at":300,"opacity":0}]}}}}`)}}
	defs := common.ThemeSurfaces{"App": {WoxView: &common.ThemeViewLayers{OuterDecoration: outer}}}
	m := newThemeMotion(loadThemeSurfaces(defs, nil), true, false, nil)
	defer m.stop()
	c := &outerCanvas{motion: m, density: 1}
	s := holidayDecorationWindow{active: true, motion: m, outer: c}
	m.accessory.invalidate = func(ui.Rect) { c.invalidate() }
	c.snapshot = m.recordOuter(ui.Rect{Width: 16, Height: 16}, 1, 1)
	if m.accessory.timer == nil || m.main.timer != nil {
		t.Fatal("expected only an accessory deadline")
	}
	s.close()
	s.drawOuter(c, 0, &ui.DisplayList{}, ui.FrameInfo{Scale: 1})
	if c.snapshot != nil || c.motion != nil || s.outer != nil || s.motion != nil || s.active || m.accessory.timer != nil || m.accessory.invalidate != nil {
		t.Fatal("exterior survived close")
	}
}
