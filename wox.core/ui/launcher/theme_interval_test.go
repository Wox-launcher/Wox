package launcher

import (
	"encoding/json"
	"testing"
	"time"

	"wox/common"
	ui "wox/ui/runtime"
)

// The same position samples follow the surface origin and logical width,
// including when only one side of the exclusion zone fits.
func TestThemeIntervalPosition(t *testing.T) {
	p := eventPlacement{spec: &common.ThemeViewPosition{Width: 40, Height: 30, Left: 20, Right: 30, Top: 5, Bottom: 15}, x: .25, y: .5}
	r := ui.Rect{X: -130, Y: 20, Width: 290, Height: 90}
	if b, ok := p.bounds(r); !ok || b != (ui.Rect{X: -60, Y: 45, Width: 40, Height: 30}) {
		t.Fatalf("unexpected inset position %v", b)
	}
	p.spec.CenterGap = 40
	for _, width := range []float32{160, 180, 355.5, 800} {
		r.Width = width
		for _, x := range []float32{0, .2, .499, .5, .7, 1} {
			p.x = x
			b, ok := p.bounds(r)
			center := r.X + r.Width/2
			if !ok || b.X < r.X+20 || b.X+b.Width > r.X+r.Width-30 ||
				(b.X < center+20 && b.X+b.Width > center-20) {
				t.Fatalf("width %v sample %v: out of bounds %v", width, x, b)
			}
		}
	}
	r.Width = 159
	if _, ok := p.bounds(r); ok {
		t.Fatal("placement crossed the protected center")
	}
	r.Width, r.Height = 600, 49
	if _, ok := p.bounds(r); ok {
		t.Fatal("placement overflowed vertical insets")
	}
}

// A quiet layer must wake for a single deadline. An explicit event replaces
// the current effect without inheriting its flip, placement or playback time.
func TestThemeIntervalPlayback(t *testing.T) {
	tree := json.RawMessage(`{"version":1,"root":{"type":"view","props":{"style":{"width":8,"height":8,"backgroundColor":"#ffffff"},"timeline":{"duration":300,"keyframes":[{"at":0,"opacity":1},{"at":300,"opacity":0}]}}}}`)
	spec := common.ThemeViewInterval{MinIntervalMs: 2000, MaxIntervalMs: 2000, View: tree, RandomPosition: &common.ThemeViewPosition{Width: 20, Height: 20, RandomFlipX: true}}
	triggers := &common.ThemeViewTriggers{OnInterval: []common.ThemeViewInterval{spec, spec}, OnClear: tree}
	defs := common.ThemeSurfaces{"Preview": {WoxView: &common.ThemeViewLayers{Foreground: &common.ThemeViewLayer{Triggers: triggers}}}}
	if err := defs.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, reduced := range []bool{false, true} {
		m := newThemeMotion(loadThemeSurfaces(defs, nil), true, reduced, func(ui.Rect) {})
		defer m.stop()
		l := m.layers[0]
		start := time.Now().Add(time.Hour)
		draw := func(offset time.Duration, text string) {
			now := start.Add(offset)
			m.update(now, text, "", "", m.controls, false)
			l.paintAt(now, &ui.DisplayList{RasterScale: 1.5}, ui.Rect{X: 15, Y: 12, Width: 220, Height: 110}, 0)
		}
		draw(0, "query")
		if reduced {
			draw(5*time.Second, "")
			if l.event != nil || m.main.timer != nil {
				t.Fatal("reduced motion armed a trigger")
			}
			continue
		}
		if m.main.timer == nil || m.main.due != start.Add(2*time.Second) || l.event != nil {
			t.Fatal("unexpected initial deadline")
		}
		draw(2*time.Second, "query")
		if l.event != l.intervals[0].view || l.placement.spec == nil {
			t.Fatal("first interval missed")
		}
		draw(2100*time.Millisecond, "")
		if l.event != l.clear || l.placement != (eventPlacement{}) || l.triggerElapsed != 0 {
			t.Fatal("explicit event did not replace the positioned tree")
		}
		draw(2400*time.Millisecond, "")
		if l.event != l.intervals[1].view || l.triggerElapsed != 0 {
			t.Fatal("second interval overlapped or was dropped")
		}
		draw(2700*time.Millisecond, "")
		if l.event != nil {
			t.Fatal("stale effect after completion")
		}
		m.stop()
		if m.main.timer != nil {
			t.Fatal("hidden layer retained an interval timer")
		}
	}
}
