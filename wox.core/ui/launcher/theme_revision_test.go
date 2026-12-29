package launcher

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"strings"
	"testing"
	"time"
	"wox/common"
	model "wox/common/widget"
	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
)

const revisionTheme = `{"SchemaVersion":3,"ThemeId":"probe","ThemeName":"Probe","Base":{"BackgroundColor":"#eeeeee","TextColor":"#111111","AccentColor":"#555555"},"Effects":{"Default":{"Saturation":0}},"Motion":{"Clips":{"orbit":{"Region":"Preview","DurationMs":400,"View":{"version":1,"root":{"type":"view","props":{"style":{"width":8,"height":8}}}}}},"Rules":[{"On":"Show","Run":{"Repeat":"WhileVisible","Do":{"Parallel":[{"Sequence":[{"DelayMs":20},{"Play":"orbit"}]},{"Play":"orbit"}]}}}]}}`

func TestThemeRevisionHiddenLoop(t *testing.T) {
	var th common.Theme
	if err := json.Unmarshal([]byte(revisionTheme), &th); err != nil {
		t.Fatal(err)
	}
	m := newThemeMotion(fromCoreTheme(th).Surfaces, true, false, func(ui.Rect) {})
	defer m.stop()
	start := time.Now().Add(time.Hour)
	for i := 0; i < 120; i++ {
		m.advanceSequence(start.Add(time.Duration(i)*17*time.Millisecond), "", false, false, false)
		m.initial = false
		if m.main.timer != nil || len(m.sequence.active) > 0 {
			t.Fatalf("hidden preview scheduled frame %d", i)
		}
	}
	clip := m.sequence.drawings["orbit"]
	if clip.head != nil {
		t.Fatal("hidden preview decoded an unused clip")
	}
	m.advanceSequence(start.Add(2100*time.Millisecond), "", false, false, true)
	first := clip.head
	m.advanceSequence(start.Add(2110*time.Millisecond), "", false, false, true)
	if first == nil || first != clip.head {
		t.Fatal("visible preview did not reuse the selected clip")
	}
	r := ui.Rect{X: 48, Y: 72, Width: 155, Height: 83}
	m.surfaces.Get("Preview").Paint(&ui.DisplayList{RasterScale: 2}, r, 0)
	if m.main.timer == nil || m.main.damage != r {
		t.Fatalf("visible playback did not invalidate just the preview: %+v", m.main.damage)
	}
	m.stop()
	if m.sequence != nil {
		t.Fatal("stopped playback retained decoded clips")
	}
}

// A wait before visible playback should wake once at the clip boundary.
func TestThemeRevisionNextPlay(t *testing.T) {
	var th common.Theme
	if err := json.Unmarshal([]byte(revisionTheme), &th); err != nil {
		t.Fatal(err)
	}
	step := th.V3.Motion.Rules[0].Run
	step.Do.Parallel[1].Play = "other"
	matches := func(name string) bool { return name == "orbit" }
	for ms, want := range map[int64]int64{0: 20, 10: 10, 20: 0, 419: 0, 420: 20, 425: 15} {
		if got := nextMotionPlay(&step, ms, matches); got != want {
			t.Errorf("at %d: %d, want %d", ms, got, want)
		}
	}
	if got := nextMotionPlay(&step, 1, func(string) bool { return false }); got != -1 {
		t.Fatal("hidden branch woke", got)
	}
	if got := nextMotionPlay(&step.Do.Parallel[1], 401, func(string) bool { return true }); got != -1 {
		t.Fatal("finished branch woke", got)
	}
}

func TestThemeRevisionCacheBudget(t *testing.T) {
	var th common.Theme
	if err := json.Unmarshal([]byte(revisionTheme), &th); err != nil {
		t.Fatal(err)
	}
	s := paletteForTheme(fromCoreTheme(th)).effects
	src, err := ui.NewImage(image.NewRGBA(image.Rect(0, 0, 2, 2)))
	if err != nil {
		t.Fatal(err)
	}
	a, b := s.regions["App"], s.regions["Preview"]
	x := a.Image("Icon", src)
	if x == src || a.Image("Icon", src) != x || b.Image("Icon", src) == x {
		t.Fatal("cache identity or region isolation")
	}
	s.cache.bytes = effectImageBudget
	b.Image("Image", src)
	if len(s.cache.images) != 1 || s.cache.bytes != src.PixelBytes() || a.Image("Icon", src) == x {
		t.Fatal("eviction was not shared across regions")
	}
}

func TestThemeRevisionPackagedMotion(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	raw := strings.Replace(revisionTheme, `{"type":"view","props":{"style":{"width":8,"height":8}}}`, `{"type":"image","props":{"source":{"imageType":"asset","imageData":"art/pixel.png"}}}`, 1)
	var th common.Theme
	if err := json.Unmarshal([]byte(raw), &th); err != nil {
		t.Fatal(err)
	}
	th.AssetFiles = map[string][]byte{"art/pixel.png": buf.Bytes(), "art/other.png": buf.Bytes()}
	if err := th.ValidateAssets(); err != nil {
		t.Fatal(err)
	}
	set := loadProfileSurfaces(th)
	if set == nil || set.Assets["art/pixel.png"] == nil || set.Assets["art/other.png"] != nil || len(set.SourceFiles) != 2 {
		t.Fatal("decoded unused images or dropped package files")
	}
}

func TestThemeRevisionPluginTargets(t *testing.T) {
	var th common.Theme
	if err := json.Unmarshal([]byte(strings.TrimSuffix(revisionTheme, "}")+`,"Components":{"Plugins":{"plugin.test":{"ResultItem":{"TitleColor":"#123456","States":{"ActiveHover":{"BackgroundColor":"#abcdef"}}},"Widgets":{"test":{"WidgetCharts":{"TextColor":"#102030","LineWidth":0.75}}}}}}}`), &th); err != nil {
		t.Fatal(err)
	}
	title, _, bg := resultThemeColors(th.V3, "plugin.test", true, true)
	if !th.V3.HasPluginResultStyle("plugin.test") || th.V3.HasPluginResultStyle("another") || title == nil || title.R != 18 || bg == nil || bg.B != 239 {
		t.Fatal(title, bg)
	}
	app := &App{}
	app.widgets.focused = "one"
	card := widgetCard{Instance: model.Instance{Id: "one", PluginId: "plugin.test", WidgetId: "test"}, declaration: model.Declaration{Template: model.Charts}}
	props := app.widgetCardProps(card, component.Theme{}, nil, 1, th.V3, true)
	if !props.Preview || props.Selected || props.Theme.Text.G != 32 || props.ChartAppearance("").Width != .75 {
		t.Fatal("widget preview lost its style or inherited launcher focus")
	}
}

type revisionRoleLog []string

func (log *revisionRoleLog) Color(role string, c ui.Color) ui.Color {
	*log = append(*log, role)
	return c
}
func (log *revisionRoleLog) Image(role string, i *ui.Image) *ui.Image {
	*log = append(*log, role)
	return i
}

func TestThemeRevisionDecorationScope(t *testing.T) {
	doc := json.RawMessage(`{"version":1,"root":{"type":"view","props":{"style":{"width":12,"height":12,"backgroundColor":"#ff0000"}}}}`)
	defs := common.ThemeSurfaces{"App": {WoxView: &common.ThemeViewLayers{Background: &common.ThemeViewLayer{View: doc}}}}
	m := newThemeMotion(loadThemeSurfaces(defs, nil), true, false, func(ui.Rect) {})
	defer m.stop()
	var roles revisionRoleLog
	list := &ui.DisplayList{RasterScale: 1}
	list.SetPaintFilter(&roles)
	list.SetPaintRole("Icon")
	rect := ui.Rect{Width: 150, Height: 80}
	m.surfaces.Get("App").Underlay(list, rect, 0)
	list.FillRect(rect, ui.Color{A: 255})
	if len(roles) < 2 || roles[0] != "Decoration" || roles[len(roles)-1] != "Icon" {
		t.Fatal(roles)
	}
}

// A long delay should start one bounded decode near playback. A blocked
// worker must leave the animation clock running without stalling paint.
func TestDelayedMotionPreparation(t *testing.T) {
	var th common.Theme
	if err := json.Unmarshal([]byte(revisionTheme), &th); err != nil {
		t.Fatal(err)
	}
	spec := th.V3.Motion
	clip := spec.Clips["orbit"]
	clip.View = append(clip.View, bytes.Repeat([]byte(" "), motionPrefetchBytes)...)
	spec.Clips["orbit"] = clip
	spec.Rules[0].Run = common.MotionStep{Duration: 1400, Sequence: []common.MotionStep{{Duration: 1000}, {Duration: 400, Play: "orbit"}}}
	start := time.Now()
	for _, live := range []bool{false, true} {
		var invalidate func(ui.Rect)
		if live {
			invalidate = func(ui.Rect) {}
		}
		m := newThemeMotion(fromCoreTheme(th).Surfaces, true, false, invalidate)
		defer m.stop()
		q := m.sequence
		q.fire(common.MotionShow, start)
		d := q.drawings["orbit"]
		q.sample(start, "", false, false, true)
		due := start.Add(time.Second)
		if live {
			due = due.Add(-5 * themeFrameInterval)
		}
		if q.pending != nil || q.wake[clip.Region] != due {
			t.Fatal("unexpected preparation deadline", q.wake[clip.Region].Sub(start))
		}
		q.sample(start.Add(930*time.Millisecond), "", false, false, false)
		if q.pending != nil {
			t.Fatal("hidden region started work")
		}
		q.sample(start.Add(940*time.Millisecond), "", false, false, true)
		if !live {
			if q.pending != nil {
				t.Fatal("offline preview started a worker")
			}
			q.sample(start.Add(time.Second), "", false, false, true)
			if d.head == nil {
				t.Fatal("offline preview missed its first pose")
			}
			continue
		}
		if q.pending == nil || q.pending.target != d || d.head != nil {
			t.Fatal("expected one pending decode")
		}
		var result *motionDrawing
		select {
		case result = <-q.pending.ready:
			if result == nil || result.head == nil {
				t.Fatal("failed to prepare delayed clip")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("decode timed out")
		}
		ready := make(chan *motionDrawing, 1)
		q.pending.ready = ready
		q.sample(start.Add(time.Second), "", false, false, true)
		if q.pending == nil || len(q.active) != 0 || q.wake[clip.Region].After(q.now) || q.wake[clip.Region].IsZero() {
			t.Fatal("unfinished decode did not request another frame")
		}
		ready <- result
		q.sample(start.Add(1017*time.Millisecond), "", false, false, true)
		if q.pending != nil || d.head != result.head || len(q.active) != 1 || q.active[0].elapsed != 17 {
			t.Fatal("late pose did not join the live clock")
		}
		q.pending = &motionDecode{target: d, ready: ready}
		ready <- result
		q.sample(start.Add(1034*time.Millisecond), "", false, false, false)
		if q.pending != nil || len(q.active) != 0 {
			t.Fatal("hidden region retained a stale decode")
		}
	}
}
