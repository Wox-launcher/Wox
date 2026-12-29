package launcher

import (
	"encoding/json"
	"testing"
	"time"
	"wox/common"
	ui "wox/ui/runtime"
)

// The launcher may receive cards and rows asynchronously without any edit.
// Focusing a card clears the selection, not the results.
func TestThemeHomeContent(t *testing.T) {
	const src = `{"App":{"WoxView":{"Background":{
 "View":{"version":1,"root":{"type":"view","key":"badge","props":{"style":{"width":12,"height":12,"backgroundColor":"#ff0000"}}}},
 "States":{"Idle":{"Opacity":0.9},"HomeEmpty":{},"HomeWidgets":{"Opacity":0.6},
 "HomeResults":{"Opacity":0.4},"HomeMixed":{"HiddenTargets":["badge"]},"Searching":{"Paused":true}}
 }}}}`
	var defs common.ThemeSurfaces
	if err := json.Unmarshal([]byte(src), &defs); err != nil {
		t.Fatal(err)
	}
	if err := defs.Validate(); err != nil {
		t.Fatal(err)
	}
	m := newThemeMotion(loadThemeSurfaces(defs, nil), true, false, nil)
	defer m.stop()
	a := App{motion: m}
	l := m.layers[0]
	states := l.def.States
	now := time.Now()
	draw := func(widgets, results bool, selection int, ime string, want *common.ThemeViewState) {
		t.Helper()
		s := viewSnapshot{palette: uiPalette{Surfaces: m.source}, selected: selection}
		if results {
			s.results = []queryResult{{ID: "sample"}}
		}
		s.editing.Composition = ime
		a.bindThemeMotion(&s, motionLayout{widgets: widgets, query: true, width: 400, scale: 1})
		list := &ui.DisplayList{RasterScale: 1}
		l.paintAt(now, list, ui.Rect{Width: 400, Height: 100}, 0)
		if l.state != want {
			t.Fatalf("widgets=%t results=%t selected=%d ime=%q got %p want %p", widgets, results, selection, ime, l.state, want)
		}
		renderer, err := ui.NewSoftwareRenderer(400, 100)
		if err != nil {
			t.Fatal(err)
		}
		if err = renderer.Render(list); err != nil {
			t.Fatal(err)
		}
		if hidden := renderer.RGBA().RGBAAt(4, 4).A == 0; hidden != (want == states.HomeMixed) {
			t.Fatal("state mask missing or retained")
		}
	}
	draw(false, false, -1, "", states.HomeEmpty)
	draw(true, false, -1, "", states.HomeWidgets)
	draw(true, true, 0, "", states.HomeMixed)
	now = now.Add(11 * time.Minute)
	draw(true, true, -1, "", states.HomeMixed)
	draw(true, true, 0, "a", states.Searching)
	draw(false, true, 0, "", states.HomeResults)
	draw(true, true, 0, "", states.HomeMixed)
	draw(true, false, -1, "", states.HomeWidgets)
	states.HomeWidgets = nil
	draw(true, false, -1, "", states.Idle)
}
