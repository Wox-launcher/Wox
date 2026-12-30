package launcher

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"wox/common"
	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
)

// The renderer can finish an old frame or skip the first newly submitted ID.
// Neither should cost the user an opening event or activate a second playback.
func TestThemeWakeWaitsForPresentation(t *testing.T) {
	m := rainMotion(t, false)
	defer m.stop()
	synctest.Test(t, func(t *testing.T) {
		queue := make(chan func(), 4)
		a := &App{visible: true, motion: m, uiPost: func(fn func()) error {
			queue <- fn
			return nil
		}}
		m.waitingForWake, m.afterFrame = true, 8
		a.pendingMotion.Store(m)
		var snapshot viewSnapshot
		snapshot.palette.Surfaces = m.source
		snapshot.editing.Composition = "n"
		a.bindThemeMotion(&snapshot, motionLayout{query: true, toolbar: true, exterior: true, width: 640, scale: 1})
		m.finishOpening()
		if snapshot.palette.Surfaces != m.source || !m.initial || !m.opening {
			t.Fatal("the plain wake frame consumed the theme opening")
		}
		a.onThemeFramePresented(8, time.Now())
		time.Sleep(2 * holidayDecorationShowDelay)
		synctest.Wait()
		if len(queue) != 0 || a.pendingMotion.Load() != m {
			t.Fatal("a previous frame started the decoration")
		}
		a.onThemeFramePresented(10, time.Now())
		a.onThemeFramePresented(11, time.Now())
		time.Sleep(holidayDecorationShowDelay - time.Millisecond)
		synctest.Wait()
		if len(queue) != 0 || !m.waitingForWake {
			t.Fatal("decoration ran inside the input grace period")
		}
		time.Sleep(2 * time.Millisecond)
		synctest.Wait()
		if len(queue) != 1 {
			t.Fatalf("expected one activation, got %d", len(queue))
		}
		(<-queue)()
		a.bindThemeMotion(&snapshot, motionLayout{query: true, toolbar: true, exterior: true, width: 640, scale: 1})
		m.finishOpening()
		if m.waitingForWake || m.opening || !m.searching || snapshot.palette.Surfaces != m.surfaces || m.exterior.event != m.exterior.show || m.exterior.event == nil {
			t.Fatal("first decorated frame lost pending input or the top OnShow")
		}
	})
}

// A posted activation from a hidden launcher must not unfreeze a later show.
func TestThemeWakeIgnoresReplacedSession(t *testing.T) {
	base := rainMotion(t, false)
	defer base.stop()
	synctest.Test(t, func(t *testing.T) {
		queue := make(chan func(), 1)
		a := &App{uiPost: func(fn func()) error {
			queue <- fn
			return nil
		}}
		a.appearance.palette.Surfaces = base.source
		a.resetThemeMotion(false)
		plan := a.motionPlan
		if plan == nil || a.motion != nil {
			t.Fatal("installing a hidden theme should only prepare documents")
		}
		a.visible = true
		a.resetThemeMotion(true)
		old := a.motion
		a.pendingMotion.Store(old)
		a.onThemeFramePresented(1, time.Now())
		time.Sleep(2 * holidayDecorationShowDelay)
		synctest.Wait()
		if len(queue) != 1 {
			t.Fatal("missing delayed activation")
		}
		a.visible = false
		a.resetThemeMotion(false)
		a.visible = true
		a.resetThemeMotion(true)
		a.pendingMotion.Store(a.motion)
		(<-queue)()
		if !old.stopped || a.motion == old || !a.motion.waitingForWake || a.pendingMotion.Load() != a.motion || a.motionPlan != plan {
			t.Fatal("stale presentation escaped its session or the theme was reparsed")
		}
		a.appearance.palette.Surfaces = nil
		a.resetThemeMotion(false)
		if a.pendingMotion.Load() != nil || a.motionPlan != nil || a.motion != nil {
			t.Fatal("switching to a plain theme retained the previous playback")
		}
	})
}

// A warm show shares the compiled documents, never interval state or raster ownership.
func TestThemeMotionPlanIsolation(t *testing.T) {
	plan := prepareThemeMotion(moonwakePalette(t).Surfaces)
	first := plan.mount(true, false, nil)
	defer first.stop()
	first.exterior.intervals[0].due = time.Now()
	second := plan.mount(true, false, nil)
	defer second.stop()
	if first.exterior.steady == nil || first.exterior.steady != second.exterior.steady || first.exterior.intervals[0].view != second.exterior.intervals[0].view {
		t.Fatal("warm show did not reuse the prepared documents")
	}
	if first.painter == second.painter || !second.exterior.intervals[0].due.IsZero() {
		t.Fatal("show inherited earlier painter or deadline")
	}
}

// Prewarming has a fixed byte and job budget. Hidden regions must not
// displace the drawings that can appear on the first decorated frame.
func TestThemeDrawingSourcesFollowLayout(t *testing.T) {
	drawing := func() *common.ThemeViewLayer {
		return &common.ThemeViewLayer{View: []byte(`{"version":1,"root":{"type":"drawing","props":{"width":16,"height":8,"items":[{"kind":"rects","rects":[0,0,8,8]}]}}}`)}
	}
	defs := common.ThemeSurfaces{}
	for _, region := range common.ThemeRegions() {
		defs[string(region)] = &common.ThemeSurface{WoxView: &common.ThemeViewLayers{Background: drawing()}}
	}
	app := defs["App"].WoxView
	app.OuterDecoration = &common.ThemeOuterDecoration{Insets: common.ThemeInsets{Top: 8}, ThemeViewLayer: *drawing()}
	app.Foreground = drawing()
	defs["Toolbar"].WoxView.Background.MinFreeWidth = 120
	if err := defs.Validate(); err != nil {
		t.Fatal(err)
	}
	plan := prepareThemeMotion(loadThemeSurfaces(defs, nil))
	m := plan.mount(true, false, nil)
	defer m.stop()
	m.controls.DensityScale = 1.5
	s := viewSnapshot{selected: -1}
	layout := motionLayout{query: true, exterior: true, width: 400, scale: 1.25}
	check := func(want ...*common.ThemeViewLayer) {
		t.Helper()
		got := m.drawingSources(&s, layout)
		if len(got) != len(want) {
			t.Fatalf("got %d sources, want %d", len(got), len(want))
		}
		for i, def := range want {
			scale := layout.scale
			if def == &app.OuterDecoration.ThemeViewLayer {
				scale *= m.controls.DensityScale
			}
			if got[i].Decoration != plan.layers[def].steady || got[i].Props.DisplayScale != scale {
				t.Fatalf("wrong drawing or density in slot %d", i)
			}
		}
	}
	top := &app.OuterDecoration.ThemeViewLayer
	query := defs["QueryBox"].WoxView.Background
	toolbar := defs["Toolbar"].WoxView.Background
	check(app.Background, app.Foreground, top, query)
	layout.toolbar = true
	check(app.Background, app.Foreground, top, query, toolbar)
	layout.width = 100
	check(app.Background, app.Foreground, top, query)
	layout.width, layout.exterior, layout.query = 400, false, false
	s.results = []queryResult{{ID: "example", Preview: queryPreview{PreviewData: "sample"}}}
	s.selected, s.actionPanel = 0, true
	check(app.Background, app.Foreground, defs["ResultItemActive"].WoxView.Background, toolbar, defs["Preview"].WoxView.Background, defs["ActionContainer"].WoxView.Background)
	layout.fullscreen, layout.toolbar, s.actionPanel = true, false, false
	check(app.Background, defs["Preview"].WoxView.Background)
}

// A hidden launcher's retained textures belong only to the installed theme.
// Rapid reopens must neither duplicate the charge nor revive stale callbacks.
func TestThemeBatchedArtworkLifetime(t *testing.T) {
	const path = `{"type":"path","props":{"style":{"left":0,"top":0,"right":0,"bottom":0,"width":32,"height":16},
		"path":[{"op":"M","values":[0,0]},{"op":"L","values":[1,0]},{"op":"L","values":[0,1]},{"op":"Z"}]}}`
	doc := []byte(`{"version":1,"root":{"type":"stack","children":[` + path + "," + path + `]}}`)
	set := loadThemeSurfaces(common.ThemeSurfaces{
		"App": {WoxView: &common.ThemeViewLayers{Background: &common.ThemeViewLayer{View: doc}}},
	}, nil)
	a := &App{}
	a.appearance.palette.Surfaces = set
	for i := 0; i < 3; i++ {
		a.visible = true
		a.resetThemeMotion(true)
		paint := a.motion.surfaces.Get("App").Underlay
		r := ui.Rect{Width: 200 + float32(i), Height: 80}
		var list ui.DisplayList
		paint(&list, r, 0)
		if list.ImageDrawCount() != 1 || set.Budget.Used() != 64*32*4 {
			t.Fatal("texture missing or charged twice")
		}
		a.visible = false
		// Simulate pressure on the second hide so both paths run independently of machine load.
		pressure := i == 1
		a.resetThemeMotionWithPressureCheck(false, func() bool { return pressure })
		paint(&list, r, 0)
		if list.ImageDrawCount() != 1 {
			t.Fatal("hidden playback painted a stale frame")
		}
		if pressure {
			if a.motionPlan.warmPainter != nil || set.Budget.Used() != 0 {
				t.Fatal("hidden playback retained artwork under memory pressure")
			}
		} else if a.motionPlan.warmPainter == nil || set.Budget.Used() != 64*32*4 {
			t.Fatal("hidden playback lost ownership of the warm texture")
		}
	}
	a.appearance.palette.Surfaces = nil
	a.resetThemeMotion(false)
	if set.Budget.Used() != 0 {
		t.Fatal("replaced theme retained a texture")
	}
}

// Measure playback setup without including installation, native rendering or animation.
func BenchmarkThemeWarmShow(b *testing.B) {
	for _, name := range []string{"moonwake", "rain", "motion-clips"} {
		b.Run(name, func(b *testing.B) {
			a := &App{}
			switch name {
			case "moonwake":
				a.appearance.palette.Surfaces = moonwakePalette(b).Surfaces
			case "rain":
				rain := rainMotion(b, false)
				a.appearance.palette.Surfaces = rain.source
				rain.stop()
			case "motion-clips":
				a.appearance.palette.Surfaces = syntheticMotionClipsSet(b)
			}
			a.resetThemeMotion(false)
			a.visible = true
			b.ReportAllocs()
			for b.Loop() {
				a.resetThemeMotion(true)
			}
			a.motion.stop()
		})
	}
}

func syntheticMotionClipsSet(tb testing.TB) *component.ThemeSurfaceSet {
	tb.Helper()
	var items []string
	for i := 0; i < 64; i++ {
		items = append(items, fmt.Sprintf(`{"kind":"path","fill":"#123456","path":[{"op":"M","values":[0,0]},{"op":"Q","values":[12,6,24,%d]},{"op":"Z","values":[]}]}`, i%16+1))
	}
	clipView := json.RawMessage(`{"version":1,"root":{"type":"drawing","props":{"width":32,"height":32,"items":[` + strings.Join(items, ",") + `]}}}`)
	bodyView := json.RawMessage(`{"version":1,"root":{"type":"drawing","props":{"width":20,"height":20,"items":[` + strings.Join(items[:16], ",") + `]}}}`)
	tailView := json.RawMessage(`{"version":1,"root":{"type":"drawing","props":{"width":16,"height":16,"items":[` + strings.Join(items[:8], ",") + `]}}}`)
	motion := &common.ThemeMotion{
		Clips: map[string]common.MotionClip{
			"pulse": {
				Region:     common.ThemeRegionApp,
				Layer:      common.MotionBelow,
				DurationMs: 600,
				View:       clipView,
			},
			"runner": {
				Region:     common.ThemeRegionResultItemActive,
				Layer:      common.MotionBelow,
				DurationMs: 2400,
				View:       clipView,
				Path: &common.MotionPath{
					Kind:     common.MotionHelix,
					Turns:    2,
					Segments: 3,
					Size:     18,
					Body:     bodyView,
					Tail:     tailView,
				},
			},
		},
		Rules: []common.MotionRule{
			{On: common.MotionShow, Run: common.MotionStep{Play: "pulse"}},
			{On: common.MotionSelect, Run: common.MotionStep{Play: "runner"}},
		},
	}
	if err := motion.Validate(); err != nil {
		tb.Fatal(err)
	}
	appView := json.RawMessage(`{"version":1,"root":{"type":"view","props":{"style":{"width":8,"height":8,"backgroundColor":"#101010"}}}}`)
	defs := common.ThemeSurfaces{
		"App":              {WoxView: &common.ThemeViewLayers{Background: &common.ThemeViewLayer{View: appView}}},
		"ResultItemActive": {WoxView: &common.ThemeViewLayers{}},
	}
	set := component.LoadThemeSurfaces(defs, nil, motion)
	set.Motion = motion
	return set
}

// Motion clip decorations are immutable and must be shared across mounts
// while keeping per-mount rule playback and curve caches isolated.
func TestThemeMotionPlanReusesMotionClips(t *testing.T) {
	set := syntheticMotionClipsSet(t)
	plan := prepareThemeMotion(set)
	first := plan.mount(true, false, nil)
	defer first.stop()
	second := plan.mount(true, false, nil)
	defer second.stop()

	for _, name := range []string{"pulse", "runner"} {
		d1 := first.sequence.drawings[name]
		d2 := second.sequence.drawings[name]
		if d1 == nil || d2 == nil || d1 == d2 {
			t.Fatalf("clip %q missing or aliased drawing struct across mounts", name)
		}
		if d1.head == nil || d1.head != d2.head {
			t.Fatalf("clip %q did not reuse parsed head decoration", name)
		}
		if name == "runner" {
			if d1.body == nil || d1.body != d2.body || d1.tail == nil || d1.tail != d2.tail {
				t.Fatalf("clip %q did not reuse parsed body/tail decorations", name)
			}
		}
	}
}
