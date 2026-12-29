package launcher

import (
	"encoding/json"
	"testing"
	"time"

	"wox/common"
	ui "wox/ui/runtime"
)

func TestLayerPlaybackWeights(t *testing.T) {
	spec := &common.ThemeViewPlayback{Start: "low", Segments: []common.ThemeViewSegment{
		{From: "high", To: "low", StartMs: 900, EndMs: 1200, Weight: 8},
		{From: "low", To: "high", StartMs: 400, EndMs: 900, Weight: 2, MinDurationMs: 400, MaxDurationMs: 700},
		{From: "low", To: "low", StartMs: 0, EndMs: 400, Weight: 1},
	}}
	for ticket := 0; ticket < 3; ticket++ {
		var p layerPlayback
		p.choose(spec, spec.Start, func(n int) int {
			if n == 3 {
				return ticket
			}
			return n - 1
		})
		if ticket == 2 {
			if p.current != &spec.Segments[2] {
				t.Fatal("last ticket missed")
			}
			continue
		}
		if p.duration != 700*time.Millisecond {
			t.Fatal(p.duration)
		}
		for i := 0; i < 4; i++ {
			if got := p.sample(spec, 350*time.Millisecond); got != 650*time.Millisecond {
				t.Fatal(got)
			}
		}
		if got := p.sample(spec, 725*time.Millisecond); got != 925*time.Millisecond {
			t.Fatal(got)
		}
		if got := p.nextWake(725*time.Millisecond, 0); got != 275*time.Millisecond {
			t.Fatal(got)
		}
		if got := p.sample(spec, 24*time.Hour); got < 0 || got >= 1200*time.Millisecond {
			t.Fatal(got)
		}
	}
}

func TestLayerPlaybackPauseAndReset(t *testing.T) {
	tree := json.RawMessage(`{"version":1,"root":{"type":"view","props":{"style":{"width":8,"height":8,"backgroundColor":"#ffffff"},"timeline":{"duration":1000,"keyframes":[{"at":0,"translateX":0},{"at":1000,"translateX":10}]}}}}`)
	spec := &common.ThemeViewPlayback{Start: "left", Segments: []common.ThemeViewSegment{
		{From: "left", To: "right", StartMs: 0, EndMs: 500, Weight: 1},
		{From: "right", To: "left", StartMs: 500, EndMs: 1000, Weight: 1},
	}}
	layer := &common.ThemeViewLayer{View: tree, Playback: spec, States: &common.ThemeViewStates{Searching: &common.ThemeViewState{Paused: true}}}
	defs := common.ThemeSurfaces{"App": {WoxView: &common.ThemeViewLayers{Background: layer}}}
	if err := defs.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, reduced := range []bool{false, true} {
		m := newThemeMotion(loadThemeSurfaces(defs, nil), true, reduced, func(ui.Rect) {})
		defer m.stop()
		l := m.layers[0]
		start := time.Now().Add(time.Hour)
		draw := func(ms int, q string) {
			now := start.Add(time.Duration(ms) * time.Millisecond)
			m.update(now, q, "", "", m.controls, false)
			l.paintAt(now, &ui.DisplayList{RasterScale: 1}, ui.Rect{Width: 120, Height: 40}, 0)
		}
		draw(0, "")
		draw(300, "")
		draw(310, "x")
		draw(2500, "x")
		if reduced {
			if l.playback.current != nil || m.main.timer != nil {
				t.Fatal("reduced motion advanced")
			}
			continue
		}
		if l.playback.current.From != "left" {
			t.Fatal("advanced while paused")
		}
		draw(2600, "")
		draw(2900, "")
		if l.playback.current.From != "right" {
			t.Fatal("resume lost position")
		}
		l.reset()
		draw(3000, "")
		if l.playback.current.From != "left" {
			t.Fatal("stale route after reset")
		}
	}
}
