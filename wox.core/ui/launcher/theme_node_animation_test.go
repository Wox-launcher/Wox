package launcher

import (
	"encoding/json"
	"testing"
	"time"
	"wox/common"
	ui "wox/ui/runtime"
)

func TestNodeAnimationClock(t *testing.T) {
	const src = `{"App":{"WoxView":{"OuterDecoration":{"Insets":{"Top":40},"View":{"version":1,"root":{"type":"stack","children":[{"key":"beacon","type":"view","props":{"style":{"width":6,"height":6,"backgroundColor":"#f00"},"timeline":{"duration":1000,"loop":true,"keyframes":[{"at":0},{"at":1000,"translateX":100}]}}}]}},"Triggers":{"Animations":[{"On":"Clear","Target":"beacon","Timeline":{"duration":200,"keyframes":[{"at":0},{"at":100,"translateY":12},{"at":200,"translateY":0}]}}]}}}}}`
	var defs common.ThemeSurfaces
	if err := json.Unmarshal([]byte(src), &defs); err != nil {
		t.Fatal(err)
	}
	if err := defs.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, reduced := range []bool{false, true} {
		m := newThemeMotion(loadThemeSurfaces(defs, nil), true, reduced, nil)
		defer m.stop()
		l := m.exterior
		start := time.Now()
		draw := func(ms int, text string, x, y int) {
			now := start.Add(time.Duration(ms) * time.Millisecond)
			m.advanceSequence(now, "", text != "", false, false)
			m.update(now, text, "", "", m.controls, false)
			list := &ui.DisplayList{RasterScale: 1}
			l.paintAt(now, list, ui.Rect{Width: 160, Height: 40}, 0)
			renderer, err := ui.NewSoftwareRenderer(160, 40)
			if err != nil {
				t.Fatal(err)
			}
			if err = renderer.Render(list); err != nil {
				t.Fatal(err)
			}
			if reduced {
				x, y = 0, 0
			}
			if renderer.RGBA().RGBAAt(x+2, y+2).R < 240 {
				t.Fatalf("missing marker at %d,%d after %dms, reduced=%t", x, y, ms, reduced)
			}
		}
		draw(0, "q", 0, 0)
		draw(300, "", 30, 0)
		draw(400, "", 40, 12)
		draw(500, "", 50, 0)
		if len(l.animations) != 0 || l.start != start {
			t.Fatal("residual animation or lost base phase")
		}
		draw(550, "q", 55, 0)
		draw(600, "", 60, 0)
		draw(650, "q", 65, 6)
		draw(700, "", 70, 0)
		draw(800, "", 80, 12)
		l.reset()
		if len(l.animations) != 0 {
			t.Fatal("leaked animation on unmount")
		}
	}
}

func TestVisibleIntervalPlacement(t *testing.T) {
	m := &themeMotion{outer: &common.ThemeOuterDecoration{Insets: common.ThemeInsets{Top: 40, Left: 20, Right: 30, Bottom: 10}}}
	s := &common.ThemeViewPosition{Width: 15, Height: 15, Edge: common.ThemeEdgeTop}
	l := &motionLayer{owner: m, placement: eventPlacement{spec: s, x: .5, y: 1}}
	m.exterior = l
	r := ui.Rect{X: -70, Y: -30, Width: 250, Height: 120}
	if b, ok := l.eventBounds(r); !ok || b.Y != -5 || b.X != 47.5 {
		t.Fatal(b)
	}
	s.Edge = common.ThemeEdgeRight
	if b, ok := l.eventBounds(r); !ok || b.X != 157.5 || b.Y != 65 {
		t.Fatal(b)
	}
	s.Edge = common.ThemeEdgeBottom
	if _, ok := l.eventBounds(r); ok {
		t.Fatal("should not fit")
	}
	s.Edge = common.ThemeEdgeVisible
	l.visibleStrips = &[4]ui.Rect{{Width: 100, Height: 10}, {}, {X: 3, Y: 50, Width: 20, Height: 45}, {}}
	if b, ok := l.eventBounds(r); !ok || b.X != 5.5 || b.Y != 80 {
		t.Fatal(b)
	}
	l.visibleStrips[2].Height = 1
	if _, ok := l.eventBounds(r); ok {
		t.Fatal("clipped viewport must skip")
	}
}
