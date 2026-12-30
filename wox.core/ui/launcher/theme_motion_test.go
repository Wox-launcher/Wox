package launcher

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"wox/common"
	"wox/ui/launcher/component"
	"wox/ui/launcher/view"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

const themeMotionMinVersion = "2.5.5"

// Development builds skip version gating, so check the published minimum explicitly.
func parseThemeMotionExample(t testing.TB, data []byte) common.Theme {
	t.Helper()
	theme, err := common.ParseThemeDocument(data, themeMotionMinVersion)
	if err != nil {
		t.Fatal(err)
	}
	if theme.SchemaVersion != 3 || theme.V3 == nil {
		t.Fatalf("drawing fixture %s must use schema 3", theme.ThemeName)
	}
	if theme.MinWoxVersion != themeMotionMinVersion {
		t.Fatalf("%s declares MinWoxVersion %q, want %s", theme.ThemeName, theme.MinWoxVersion, themeMotionMinVersion)
	}
	return theme
}

// Exercise the rain test fixture, including sparse v3 color inheritance.
func rainMotion(t testing.TB, reduced bool) *themeMotion {
	t.Helper()
	data, err := os.ReadFile("testdata/rain.json")
	if err != nil {
		t.Fatal(err)
	}
	theme := parseThemeMotionExample(t, data)
	raw, err := json.Marshal(theme)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte("OnClear")) {
		t.Fatal("lost trigger on round trip")
	}
	palette := paletteForTheme(fromCoreTheme(theme))
	if !palette.Surfaces.UsesWoxView() || palette.Surfaces.UsesImages() {
		t.Fatal("wrong rain classification")
	}
	m := newThemeMotion(palette.Surfaces, true, reduced, nil)
	m.controls = palette.componentTheme().Controls
	return m
}

// TestRainStatePlayback samples the two clocks independently, without sleeps.
func TestRainStatePlayback(t *testing.T) {
	m := rainMotion(t, false)
	now := time.Unix(100, 0)
	m.update(now, "", "", "one", m.controls, false)
	if len(m.layers) != 8 || m.exterior == nil || m.exterior.event == nil {
		t.Fatalf("layers %d, top %v", len(m.layers), m.exterior)
	}
	var near, far, ripple *motionLayer
	for _, l := range m.layers {
		switch {
		case l.region == "Toolbar":
			ripple = l
		case l.region == "App" && l.def.States != nil:
			near = l
		case l.region == "App" && l != m.exterior:
			far = l
		}
	}
	if far == nil || near == nil || ripple == nil {
		t.Fatal("missing rain layers")
	}
	paint := func(l *motionLayer, ms int) *ui.DisplayList {
		list := &ui.DisplayList{RasterScale: 1.25}
		l.paintAt(now.Add(time.Duration(ms)*time.Millisecond), list, ui.Rect{Width: 540, Height: 300}, 12)
		return list
	}
	if paint(far, 0).ImageDrawCount() == 0 {
		t.Fatal("no rain")
	}
	paint(near, 0)
	paint(ripple, 0)
	paint(m.exterior, 50)
	if m.exterior.triggerElapsed != 0 {
		t.Fatal("lost deferred first frame")
	}
	m.update(now.Add(100*time.Millisecond), "", "n", "one", m.controls, false)
	paint(far, 100)
	paint(near, 100)
	paint(far, 140)
	paint(near, 140)
	if far.elapsed != 140*time.Millisecond || near.fadeNext.Sub(now.Add(140*time.Millisecond)) != time.Second/60 || near.opacity >= 1 || near.opacity <= .2 {
		t.Fatalf("unexpected rates %v %.2f", far.elapsed, near.opacity)
	}
	m.update(now.Add(160*time.Millisecond), "你", "", "one", m.controls, false)
	paint(near, 220)
	if near.opacity != .2 || ripple.event != nil {
		t.Fatal("IME commit triggered clear or restarted fade")
	}
	paint(near, 340)
	paused := near.elapsed
	m.update(now.Add(400*time.Millisecond), "", "", "one", m.controls, false)
	paint(near, 400)
	paint(ripple, 400)
	if near.elapsed != paused || ripple.event == nil {
		t.Fatalf("lost phase or ripple %v %v", near.elapsed, paused)
	}
	paint(m.exterior, 530)
	if m.exterior.event != nil {
		t.Fatal("water drop did not end")
	}
	m.update(now.Add(540*time.Millisecond), "x", "", "one", m.controls, false)
	m.update(now.Add(600*time.Millisecond), "", "", "one", m.controls, false)
	paint(ripple, 600)
	if ripple.triggerElapsed != 0 {
		t.Fatal("did not replace previous trigger")
	}
	paint(ripple, 960)
	if ripple.event != nil {
		t.Fatal("trigger retained after completion")
	}
}

func TestRainReducedMotion(t *testing.T) {
	m := rainMotion(t, true)
	m.update(time.Now(), "prefilled", "", "one", m.controls, true)
	for _, l := range m.layers {
		l.paint(&ui.DisplayList{}, ui.Rect{Width: 350, Height: 50}, 10)
		if l.event != nil || l.elapsed != 0 || !l.next.IsZero() || l.fade != 0 {
			t.Fatalf("reduced motion scheduled %s", l.region)
		}
		if l.def.States != nil && l.opacity != .2 {
			t.Fatal("initial query did not select Searching")
		}
	}
}

// A saturated foreground makes incorrect clipping or panel ordering visible in pixels.
func TestThemeForegroundCoversInsetsBelowPanels(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 2} {
		set := &component.ThemeSurfaceSet{ContentInsets: widget.UniformInsets(12), Items: map[string]*widget.ImageSurface{
			"App": {Overlay: func(list *ui.DisplayList, r ui.Rect, radius float32) {
				list.PushClipRoundedRect(r, radius)
				list.FillRect(r, ui.Color{R: 255, A: 255})
				list.PopClipRect()
			}},
		}}
		radius := 16
		theme := component.Theme{Surfaces: set, AppWindowChrome: true, AppBorderRadius: &radius}
		panel := widget.Container{Width: 30, Height: 30, Color: ui.Color{G: 255, A: 255}}
		dialog := widget.Container{Width: 12, Height: 12, Color: ui.Color{B: 255, A: 255}}
		root := view.LauncherView(view.LauncherViewProps{Width: 100, Height: 80, Theme: theme, Floating: &view.LauncherFloatingView{Child: panel}, Overlay: dialog})
		list := &ui.DisplayList{RasterScale: scale}
		widget.PaintStateless(nil, root, list, ui.Rect{Width: 100, Height: 80})
		list.TransformScene(scale, ui.Point{})
		renderer, err := ui.NewSoftwareRenderer(int(100*scale), int(80*scale))
		if err != nil {
			t.Fatal(err)
		}
		if err = renderer.Render(list); err != nil {
			t.Fatal(err)
		}
		pixel := func(x, y float32) color.RGBA { return renderer.RGBA().RGBAAt(int(x*scale), int(y*scale)) }
		if pixel(0, 0).A != 0 || pixel(6, 40).R != 255 || pixel(50, 40).R != 255 || pixel(32, 32).G != 255 || pixel(16, 16).B != 255 {
			t.Fatalf("scale %v pixels %v %v %v %v %v", scale, pixel(0, 0), pixel(6, 40), pixel(50, 40), pixel(32, 32), pixel(16, 16))
		}
	}
}

func TestThemeViewSharedSpriteAsset(t *testing.T) {
	const ref = `{"imageType":"asset","imageData":"assets/drop.png"}`
	doc := `{"SchemaVersion":3,"ThemeId":"rain-test","ThemeName":"Rain","Base":{"BackgroundColor":"#000000","AccentColor":"#FFFFFF","TextColor":"#FFFFFF"},"Surfaces":{"App":{"WoxView":{"Foreground":{"View":{"version":1,"root":{"type":"sprite","props":{"source":` + ref + `,"columns":2,"rows":1,"clips":[{"name":"pulse","frames":[0,1],"fps":5,"loop":true}],"clip":"pulse"}}}}}}}}`
	theme, err := common.ParseThemeDocument([]byte(doc), themeMotionMinVersion)
	if err != nil {
		t.Fatal(err)
	}
	refs, err := theme.ThemeAssetSources()
	if err != nil || len(refs) != 1 || refs[0] != "assets/drop.png" || theme.CanSyncWithoutAssets() || theme.ValidateAssets() == nil {
		t.Fatalf("missing asset escaped validation %v", refs)
	}
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	img.SetRGBA(0, 0, color.RGBA{R: 255, A: 255})
	img.SetRGBA(1, 0, color.RGBA{G: 255, A: 255})
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	theme.AssetFiles = map[string][]byte{refs[0]: data.Bytes()}
	if err := theme.ValidateAssets(); err != nil {
		t.Fatal(err)
	}
	bad, err := common.ParseThemeDocument([]byte(strings.Replace(doc, `"columns":2`, `"columns":3`, 1)), themeMotionMinVersion)
	if err != nil {
		t.Fatal(err)
	}
	bad.AssetFiles = theme.AssetFiles
	if bad.ValidateAssets() == nil {
		t.Fatal("accepted non-integral sprite cells")
	}
	theme.AssetFiles["unused.png"] = data.Bytes()
	theme.Surfaces["App"].Background = &common.ThemeSurfaceImage{Source: refs[0], Mode: "stretch"}
	set := loadThemeSurfaces(theme.Surfaces, theme.AssetFiles)
	if !set.UsesImages() || len(set.Assets) != 1 || set.Budget.Used() != 8 || set.Get("App").Background.Image != set.Assets[refs[0]] {
		t.Fatal("duplicated texture")
	}
	preview := loadThemeSurfaces(theme.Surfaces, theme.AssetFiles)
	if preview != set {
		t.Fatal("preview decoded the same package twice")
	}
	img.SetRGBA(0, 0, color.RGBA{B: 255, A: 255})
	var updated bytes.Buffer
	if err := png.Encode(&updated, img); err != nil {
		t.Fatal(err)
	}
	theme.AssetFiles[refs[0]] = updated.Bytes()
	if next := loadThemeSurfaces(theme.Surfaces, theme.AssetFiles); next == set || next.Assets[refs[0]] == set.Assets[refs[0]] {
		t.Fatal("in-place asset update reused a stale raster")
	}
	m := newThemeMotion(set, true, false, nil)
	l := m.layers[0]
	for i := range 2 {
		list := &ui.DisplayList{}
		l.paintAt(time.Unix(1, int64(i)*200000000), list, ui.Rect{Width: 32, Height: 32}, 0)
		renderer, _ := ui.NewSoftwareRenderer(32, 32)
		if err := renderer.Render(list); err != nil {
			t.Fatal(err)
		}
		px := renderer.RGBA().RGBAAt(16, 16)
		if i == 0 && px.R < 200 || i == 1 && px.G < 200 {
			t.Fatalf("unexpected frame %d: %v", i, px)
		}
	}
	for _, invalid := range []string{strings.Replace(doc, "assets/drop.png", "../drop.png", 1), strings.Replace(doc, "asset\"", "absolute\"", 1), strings.Replace(doc, `"columns":2`, `"columns":1`, 1)} {
		if _, err := common.ParseThemeDocument([]byte(invalid), themeMotionMinVersion); err == nil {
			t.Fatalf("accepted %s", invalid)
		}
	}
}

// TestThemeMotionDocument verifies the standalone author example and all
// twelve independent slots, including both event and steady paint callbacks.
func TestThemeMotionDocument(t *testing.T) {
	doc, err := os.ReadFile("theme_motion.md")
	if err != nil {
		t.Fatal(err)
	}
	_, snippet, ok := strings.Cut(string(doc), "```json\n")
	if !ok {
		t.Fatal("missing example")
	}
	raw, _, _ := strings.Cut(snippet, "```")
	theme := parseThemeMotionExample(t, []byte(raw))
	layers := theme.Surfaces["App"].WoxView
	layers.Background.View = bytes.Replace(layers.Background.View, []byte(`"maxCount":80`), []byte(`"maxCount":24`), 1)
	for _, region := range []string{"QueryBox", "Toolbar", "ActionContainer", "ResultItemActive", "Preview"} {
		theme.Surfaces[region] = &common.ThemeSurface{WoxView: layers}
	}
	if err := theme.Surfaces.Validate(); err != nil {
		t.Fatal(err)
	}
	m := newThemeMotion(loadThemeSurfaces(theme.Surfaces, nil), true, false, nil)
	defer m.stop()
	if len(m.layers) != 12 {
		t.Fatal("missing slots")
	}
	m.update(time.Now(), "search", "", "one", component.ControlTheme{Accent: ui.Color{A: 255}}, false)
	for region, s := range m.surfaces.Items {
		if s.Underlay == nil || s.Overlay == nil {
			t.Fatalf("missing %s layer", region)
		}
		s.Paint(&ui.DisplayList{}, ui.Rect{Width: 600, Height: 150}, 8)
		s.Overlay(&ui.DisplayList{}, ui.Rect{Width: 600, Height: 150}, 8)
	}
	m.update(time.Now(), "", "", "one", m.controls, false)
	for _, l := range m.layers {
		if !l.active || l.steady == nil && l.event == nil {
			t.Fatalf("inactive layer in %s", l.region)
		}
	}
}

// TestRainPreviewLifecycle exercises real widget mounting and preview disposal.
func TestRainPreviewLifecycle(t *testing.T) {
	data, err := os.ReadFile("testdata/rain.json")
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	raw["Base"].(map[string]any)["BackgroundColor"] = "#0F2444"
	encoded, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	var draft themeData
	if err := json.Unmarshal(encoded, &draft); err != nil {
		t.Fatal(err)
	}
	theme := paletteForTheme(draft).componentTheme()
	if theme.Background.R != 15 || !theme.Surfaces.UsesWoxView() {
		t.Fatalf("draft background %v", theme.Background)
	}
	parseThemeMotionExample(t, encoded)
	host := widget.NewHost(func(frame ui.FrameInfo) widget.Widget {
		return component.LauncherDemoWindow(component.LauncherDemoProps{
			Width: frame.Size.Width, Height: frame.Size.Height, Theme: theme, Opacity: 1,
			ShowQuery: true, ShowToolbar: true, Query: "demo", Results: []component.LauncherDemoResult{{Title: "Document", Selected: true}},
		})
	})
	host.AttachServices(formTableHostServices{})
	for _, scale := range []float32{1, 1.5, 2, 1} {
		list := &ui.DisplayList{}
		host.Frame(list, ui.FrameInfo{Size: ui.Size{Width: 480, Height: 280}, Scale: scale})
		if list.ImageDrawCount() == 0 || theme.Surfaces.Budget.Used() == 0 {
			t.Fatalf("no preview at %v", scale)
		}
	}
	host.Dispose()
	if used := theme.Surfaces.Budget.Used(); used != 0 {
		t.Fatalf("preview retained %d bytes", used)
	}
}

// Trigger duration no longer determines whether input slows an animation.
func TestThemeEventAndFieldKeepFrameRateOnClear(t *testing.T) {
	for _, ms := range []int{500, 501} {
		name := strconv.Itoa(ms)
		t.Run(name, func(t *testing.T) {
			trigger := json.RawMessage(`{"version":1,"root":{"type":"view","props":{"timeline":{"duration":` + name + `,"keyframes":[{"at":0,"opacity":1},{"at":` + name + `,"opacity":0}]}}}}`)
			steady := json.RawMessage(`{"version":1,"root":{"type":"particles","props":{"velocity":{"y":10},"color":"#ffffff"}}}`)
			layer := &common.ThemeViewLayer{View: steady, Triggers: &common.ThemeViewTriggers{OnClear: trigger}}
			defs := common.ThemeSurfaces{"App": {WoxView: &common.ThemeViewLayers{Background: layer}}}
			if err := defs.Validate(); err != nil {
				t.Fatal(err)
			}
			m := newThemeMotion(loadThemeSurfaces(defs, nil), true, false, nil)
			defer m.stop()
			l := m.layers[0]
			start := time.Unix(1, 0)
			draw := func(ms int) {
				l.paintAt(start.Add(time.Duration(ms)*time.Millisecond), &ui.DisplayList{}, ui.Rect{Width: 160, Height: 100}, 0)
			}
			m.update(start, "q", "", "", m.controls, false)
			draw(0)
			m.update(start.Add(100*time.Millisecond), "", "", "", m.controls, false)
			draw(100)
			draw(117)
			if l.elapsed != 117*time.Millisecond || l.triggerElapsed != 17*time.Millisecond {
				t.Fatalf("field %s event %s", l.elapsed, l.triggerElapsed)
			}
			m.update(start.Add(150*time.Millisecond), "", "a", "", m.controls, false)
			m.update(start.Add(200*time.Millisecond), "", "", "", m.controls, false)
			draw(200)
			if l.triggerElapsed != 0 || l.elapsed != 200*time.Millisecond {
				t.Fatal("a restart sought the underlying field")
			}
		})
	}
}

// The bead stays at the lower edge while an independent drop falls from above.
func TestRainTopPixels(t *testing.T) {
	m := rainMotion(t, false)
	defer m.stop()
	start := time.Unix(1, 0)
	m.update(start, "", "", "", m.controls, false)
	render := func(ms int, height int) *image.RGBA {
		list := &ui.DisplayList{RasterScale: 1}
		list.PushClipRect(ui.Rect{Width: 180, Height: float32(height)})
		list.PushTransform(ui.TranslationTransform(0, float32(height)-float32(m.outer.Insets.Top)))
		m.exterior.paintAt(start.Add(time.Duration(ms)*time.Millisecond), list, ui.Rect{Width: 180, Height: float32(m.outer.Insets.Top)}, 0)
		list.PopTransform()
		list.PopClipRect()
		renderer, _ := ui.NewSoftwareRenderer(180, height)
		if err := renderer.Render(list); err != nil {
			t.Fatal(err)
		}
		return renderer.RGBA()
	}
	first := render(0, 48)
	falling := render(150, 48)
	clipped := render(150, 8)
	if first.RGBAAt(74, 8).A != 0 || falling.RGBAAt(74, 8).A == 0 || first.RGBAAt(73, 46).A == 0 || clipped.RGBAAt(73, 6) != first.RGBAAt(73, 46) {
		t.Fatalf("first=%v falling=%v lower=%v cropped=%v", first.RGBAAt(74, 8), falling.RGBAAt(74, 8), first.RGBAAt(73, 46), clipped.RGBAAt(73, 6))
	}
}

// A large raster field should keep its deadline even when an edit arrives
// between frames. Blur only changes eligibility for native compositing.
func TestThemeMotionFrameDeadlines(t *testing.T) {
	m := rainMotion(t, false)
	defer m.stop()
	m.main.invalidate = func(ui.Rect) {}
	start := time.Now().Add(time.Minute)
	var field *motionLayer
	for _, l := range m.layers {
		if l.region == "App" && l != m.exterior && l.def.States == nil {
			field = l
		}
	}
	if field == nil {
		t.Fatal("missing background")
	}
	const frame = time.Second / 60
	for i, step := range []struct {
		text, composition string
		blur              bool
	}{
		{"", "", false},
		{"a", "", false},
		{"a", "ni", true},
		{"a你", "", true},
		{"", "", false},
	} {
		now := start.Add(time.Duration(i) * frame)
		m.update(now, step.text, step.composition, "", m.controls, step.blur)
		field.paintAt(now, &ui.DisplayList{RasterScale: 2}, ui.Rect{Width: 800, Height: 400}, 0)
		due := now.Add(frame)
		if field.elapsed != now.Sub(start) || field.next != due || m.main.due != due {
			t.Fatalf("step %d: elapsed %v, field due %v, window due %v, want %v", i, field.elapsed, field.next, m.main.due, due)
		}
		m.update(now.Add(frame/2), step.text+"x", step.composition, "", m.controls, step.blur)
		if m.main.due != due {
			t.Fatal("editing postponed the pending repaint")
		}
		m.main.timer.Stop()
		m.main.timer = nil
	}
}

// TestRainUnmountAndReplay checks the distinct lifetime of hidden and delayed layers.
func TestRainUnmountAndReplay(t *testing.T) {
	m := rainMotion(t, false)
	now := time.Now()
	m.main.invalidate = func(ui.Rect) { t.Error("stale main invalidation") }
	m.accessory.invalidate = m.main.invalidate
	m.update(now, "query", "", "selected", m.controls, true)
	for _, l := range m.layers {
		if l != m.exterior {
			l.event = m.exterior.show
		}
	}
	m.finishOpening()
	for _, l := range m.layers {
		if (l == m.exterior) != (l.event != nil) {
			t.Fatal("stale OnShow mounted after opening")
		}
	}
	r := ui.Rect{Width: 600, Height: 210}
	for _, l := range m.layers {
		l.paintAt(now.Add(time.Second), &ui.DisplayList{}, r, 10)
	}
	if m.main.timer == nil || m.accessory.timer == nil {
		t.Fatal("missing frame requests")
	}
	m.stop()
	m.stop()
	if m.main.timer != nil || m.accessory.timer != nil || m.source.Budget.Used() != 0 {
		t.Fatal("timers or textures survived hide")
	}
	m.surfaces.Get("App").Underlay(&ui.DisplayList{}, r, 0)
	if m.source.Budget.Used() != 0 {
		t.Fatal("an old paint callback resurrected the cache")
	}
}

// BenchmarkRainScene compares identical source pixels, frozen particles and
// live sampling in the portable renderer, independent of user settings.
func BenchmarkRainScene(b *testing.B) {
	const width, height = 800, 400
	for _, mode := range []string{"image", "frozen", "animated"} {
		b.Run(mode, func(b *testing.B) {
			m := rainMotion(b, mode != "animated")
			start := time.Unix(1, 0)
			m.update(start, "", "", "row", m.controls, false)
			renderer, err := ui.NewSoftwareRenderer(width, height)
			if err != nil {
				b.Fatal(err)
			}
			bounds := ui.Rect{Width: width, Height: height}
			list := &ui.DisplayList{RasterScale: 1}
			render := func(i int) {
				list.Clear(ui.Color{R: 16, G: 33, B: 48, A: 255})
				for _, layer := range m.layers {
					if layer.region == "App" && layer != m.exterior {
						layer.paintAt(start.Add(time.Duration(i)*themeFrameInterval), list, bounds, 20)
					}
				}
			}
			render(0)
			if err := renderer.Render(list); err != nil {
				b.Fatal(err)
			}
			var still *ui.Image
			if mode == "image" {
				still, err = ui.NewImage(renderer.RGBA())
				if err != nil {
					b.Fatal(err)
				}
			}
			pixels := m.source.Budget.Used()
			if still != nil {
				pixels = still.Width * still.Height * 4
				m.stop()
			}
			b.ReportAllocs()
			b.ResetTimer()
			b.ReportMetric(float64(pixels), "raster-B")
			for i := range b.N {
				list = &ui.DisplayList{RasterScale: 1}
				if still != nil {
					list.Clear(ui.Color{R: 16, G: 33, B: 48, A: 255})
					list.DrawImage(still, bounds)
				} else {
					render(i)
				}
				if err := renderer.Render(list); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// A shared renewal lives until the last promoted layer leaves or unmounts.
func TestSpriteRenewalLifetime(t *testing.T) {
	m := rainMotion(t, false)
	defer m.stop()
	m.main.invalidate = func(ui.Rect) { t.Error("stale renewal") }
	var planes []*motionLayer
	for _, l := range m.layers {
		if l.region == "App" && l != m.exterior {
			l.translated = true
			planes = append(planes, l)
		}
	}
	if len(planes) != 2 {
		t.Fatal("missing rain planes")
	}
	m.renewTranslation(time.Now().Add(time.Minute), ui.Rect{Width: 480, Height: 300})
	planes[0].leaveSpritePlane()
	if m.renewal.timer == nil {
		t.Fatal("remaining plane lost renewal")
	}
	planes[1].reset()
	if m.renewal.timer != nil || !m.renewal.due.IsZero() {
		t.Fatal("unmounted plane retained renewal")
	}
}

// Two instances of one asset set under the same state parent must not alias.
func TestThemeMotionPreviewIdentity(t *testing.T) {
	m := rainMotion(t, false)
	defer m.stop()
	p := component.LauncherDemoProps{Theme: component.Theme{Surfaces: m.source}}
	p.PreviewKey = "light"
	light := themeMotionPreview(p).Child.(widget.Stateful)
	p.PreviewKey = "dark"
	dark := themeMotionPreview(p).Child.(widget.Stateful)
	if light.Key == dark.Key || dark.Key != themeMotionPreview(p).Child.(widget.Stateful).Key {
		t.Fatal("unstable or duplicate preview keys")
	}
}

// A signal trace uses separate focus policies on the two selected-row layers.
func TestSignalThemeFocus(t *testing.T) {
	data, err := os.ReadFile("testdata/signal-theme.json")
	if err != nil {
		t.Fatal(err)
	}
	theme := parseThemeMotionExample(t, data)
	m := newThemeMotion(loadThemeSurfaces(theme.Surfaces, nil), true, false, nil)
	defer m.stop()
	now := time.Unix(50, 0)
	m.update(now, "query", "", "one", component.ControlTheme{}, false)
	inactive := m.surfaces.SelectedResult(false)
	if inactive == nil || inactive.Overlay == nil || inactive.Underlay == nil {
		t.Fatal("missing inactive layer")
	}
	rect := ui.Rect{Width: 280, Height: 56}
	for _, l := range m.layers {
		frame := func(ms int, inactive bool) int {
			list := &ui.DisplayList{RasterScale: 1}
			l.paintFocus(now.Add(time.Duration(ms)*time.Millisecond), inactive, list, rect, 6)
			return list.ImageDrawCount()
		}
		if frame(0, false) != 1 || frame(400, false) != 1 {
			t.Fatal("missing signal")
		}
		frame(410, true)
		count := frame(460, true)
		background := l.def == theme.Surfaces["ResultItemActive"].WoxView.Background
		if l.underlay != background {
			t.Fatal("only the selected background can move below the row's content")
		}
		if background {
			if l.opacity != .5 || frame(520, true) != 0 {
				t.Fatal("inactive underlay transition")
			}
		} else {
			if count != 1 || !l.paused || l.opacity != .35 || l.elapsed != 400*time.Millisecond {
				t.Fatalf("trace did not freeze %v", l.elapsed)
			}
			frame(750, false)
			if l.paused || l.opacity != .8 || l.elapsed != 400*time.Millisecond {
				t.Fatal("lost search state or phase")
			}
		}
	}
}

// Preview playback samples the visible query and connects the pane after binding.
func TestThemeDemoSearchAndClear(t *testing.T) {
	m := rainMotion(t, false)
	defer m.stop()
	s := motionDemoState{motion: m}
	bound := false
	p := component.LauncherDemoProps{Theme: component.Theme{Surfaces: m.source, Controls: m.controls}, Query: "demo", Width: 600, Height: 360, ShowQuery: true, ShowToolbar: true, ResultWidth: 300, Opacity: 1,
		BuildPreview: func(theme component.Theme, w, h float32) widget.Widget {
			surface := theme.Surfaces.Get("Preview")
			bound = w > 0 && h > 0 && surface != nil && surface.Underlay != nil
			return widget.Container{Width: w, Height: h, Surface: surface}
		}}
	s.Build(widget.StateContext{}, p)
	if !bound || !m.searching {
		t.Fatal("preview missing playback or query state")
	}
	var ripple *motionLayer
	for _, l := range m.layers {
		if l.region == "Toolbar" && l.clear != nil {
			ripple = l
		}
	}
	if ripple == nil {
		t.Fatal("missing toolbar trigger")
	}
	ripple.paint(&ui.DisplayList{}, ui.Rect{Width: 420, Height: 40}, 0)
	p.QueryParts = []component.LauncherDemoQueryPart{{Caret: true}}
	s.Build(widget.StateContext{}, p)
	if m.searching || ripple.event != ripple.clear {
		t.Fatal("clearing preview did not fire OnClear")
	}
}

// A newly mounted layer shares the existing wakeup, even during an edit.
// Both layers still sample their own elapsed time and stop independently.
func TestThemeMotionCoalescesStaggeredLayers(t *testing.T) {
	m := rainMotion(t, false)
	defer m.stop()
	start := time.Now().Add(time.Minute)
	m.update(start, "", "", "row", m.controls, false)
	var layers []*motionLayer
	for _, l := range m.layers {
		if l.region == "App" && l != m.exterior && l.steady != nil {
			layers = append(layers, l)
		}
	}
	if len(layers) != 2 {
		t.Fatal("expected two particle layers")
	}
	draw := func(layer *motionLayer, at time.Time) {
		layer.paintAt(at, &ui.DisplayList{}, ui.Rect{Width: 500, Height: 200}, 0)
	}
	offset := 6 * time.Millisecond
	draw(layers[0], start)
	draw(layers[1], start.Add(offset))
	if layers[0].next != layers[1].next || layers[0].next != start.Add(themeFrameInterval) {
		t.Fatal("created staggered repaint series")
	}
	for _, l := range layers {
		draw(l, start.Add(themeFrameInterval))
	}
	if layers[0].elapsed != themeFrameInterval || layers[1].elapsed != themeFrameInterval-offset {
		t.Fatal("coalescing changed local elapsed times")
	}
	if m.main.nextTick(start.Add(2*themeFrameInterval+time.Millisecond)) != start.Add(3*themeFrameInterval) {
		t.Fatal("timer jitter shifted the following deadline")
	}
	resume := start.Add(time.Second)
	if m.main.nextTick(resume) != resume.Add(themeFrameInterval) {
		t.Fatal("tried to catch up after a stall")
	}
	if m.accessory.nextTick(start.Add(offset)) != start.Add(offset+themeFrameInterval) {
		t.Fatal("accessory inherited the main clock")
	}
}

// Local widget damage and theme damage must survive a shared wakeup.
func TestLocalAnimationJoinsMainClock(t *testing.T) {
	m := &themeMotion{}
	m.main.invalidate = func(ui.Rect) {}
	defer m.main.stop()
	a := &App{visible: true, motion: m}
	start := time.Now().Add(time.Minute)
	due := m.main.nextTick(start)
	m.main.request(due, ui.Rect{X: 10, Y: 5, Width: 20, Height: 10})
	timer := m.main.timer
	if !a.scheduleLocalAnimation(start.Add(4*time.Millisecond), ui.Rect{X: 5, Y: 10, Width: 15, Height: 30}) {
		t.Fatal("declined local frame")
	}
	if m.main.timer != timer || m.main.due != due || m.main.damage != (ui.Rect{X: 5, Y: 5, Width: 25, Height: 35}) || m.accessory.timer != nil {
		t.Fatal("lost damage or introduced another deadline")
	}
	m.waitingForWake = true
	if a.scheduleLocalAnimation(start, ui.Rect{}) {
		t.Fatal("scheduled before wake")
	}
	m.waitingForWake = false
	m.main.stop()
	if a.scheduleLocalAnimation(start, ui.Rect{}) {
		t.Fatal("accepted a stale clock")
	}
}

// The native clock can run without a paint between activation and pause.
// Resume at the visible position rather than the last host sample.
func TestThemeTopPauseBetweenPresentations(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		composed, translated bool
		running              time.Duration
	}{
		{"top", false, false, 3 * time.Second},
		{"underlay", true, false, 3 * time.Second},
		{"sprites", false, true, 300 * time.Millisecond},
	} {
		start := time.Unix(200, 0)
		m := &themeMotion{searching: true}
		l := &motionLayer{owner: m, active: true, start: start, opacity: 1, def: &common.ThemeViewLayer{States: &common.ThemeViewStates{Searching: &common.ThemeViewState{Paused: true}}}}
		l.composed, l.translated = tc.composed, tc.translated
		if !tc.composed && !tc.translated {
			m.exterior = l
		}
		l.transition(start.Add(tc.running))
		if !l.paused || l.elapsed != tc.running {
			t.Fatalf("%s: wrong compositor freeze time %v", tc.name, l.elapsed)
		}
		m.searching = false
		resume := start.Add(8 * time.Second)
		l.transition(resume)
		if l.paused || !l.pausedAt.IsZero() || resume.Sub(l.start) != tc.running {
			t.Fatalf("%s: resume included the paused interval or restarted playback", tc.name)
		}
	}
}

// A static background needs a separate plane only if it enables a second
// animated underlay. Otherwise the toolbar can still use its foreground gap.
func TestThemeStaticBackgroundWithSelection(t *testing.T) {
	const art = `{"version":1,"root":{"type":"stack","children":[{"type":"drawing","props":{
		"width":24,"height":24,"items":[{"kind":"circle","x":10,"y":12,"radius":5}]}}]}}`
	const pulse = `{"version":1,"root":{"type":"view","props":{"timeline":{"duration":200,"keyframes":[{"at":0,"opacity":0},{"at":200,"opacity":1}]}}}}`
	for _, row := range []string{"", art, pulse} {
		defs := common.ThemeSurfaces{
			"App": {WoxView: &common.ThemeViewLayers{Background: &common.ThemeViewLayer{View: json.RawMessage(art)}}},
		}
		if row != "" {
			defs["ResultItemActive"] = &common.ThemeSurface{WoxView: &common.ThemeViewLayers{Background: &common.ThemeViewLayer{View: json.RawMessage(row)}}}
		}
		m := newThemeMotion(loadThemeSurfaces(defs, nil), true, false, nil)
		if m.layers[0].underlay != (row == pulse) {
			t.Errorf("unexpected background promotion for %q", row)
		}
		m.stop()
	}
}

// A static field uses the initial pose even when a surrounding state
// transition has elapsed. Neither clock should keep the host awake.
func TestThemeStaticParticleClock(t *testing.T) {
	for _, raw := range []string{
		`{"version":1,"root":{"type":"particles","props":{"density":3,"color":"#ff8020"}}}`,
		`{"version":1,"root":{"type":"particles","props":{"paused":true,"velocity":{"x":12},"density":3,"color":"#ff8020"}}}`,
	} {
		defs := common.ThemeSurfaces{"App": {WoxView: &common.ThemeViewLayers{Foreground: &common.ThemeViewLayer{View: json.RawMessage(raw)}}}}
		if err := defs.Validate(); err != nil {
			t.Fatal(err)
		}
		m := newThemeMotion(loadThemeSurfaces(defs, nil), true, false, nil)
		l := m.layers[0]
		now := time.Unix(100, 0)
		for _, at := range []time.Time{now, now.Add(time.Second)} {
			list := &ui.DisplayList{RasterScale: 1.5}
			l.paintAt(at, list, ui.Rect{Width: 480, Height: 320}, 12)
			if list.ImageDrawCount() == 0 || l.elapsed != 0 || !l.next.IsZero() || l.translated || m.renewal.timer != nil {
				t.Fatal("static particle field advanced or scheduled a renewal")
			}
		}
		m.stop()
	}
}

// Background sprites take the base fill out of the raster, so even a
// tone-only material needs the host to keep painting the background.
func TestThemePlaneSampling(t *testing.T) {
	const field = `{"version":1,"root":{"type":"particles","props":{"velocity":{"x":20},"density":3,"color":"#ffc986"}}}`
	defs := common.ThemeSurfaces{
		"App": {WoxView: &common.ThemeViewLayers{
			Background: &common.ThemeViewLayer{View: json.RawMessage(field)},
			Foreground: &common.ThemeViewLayer{View: json.RawMessage(field)},
		}},
		"QueryBox": {WoxView: &common.ThemeViewLayers{
			Foreground: &common.ThemeViewLayer{View: json.RawMessage(`{"version":1,"root":{"type":"stack","children":[{"type":"view","props":{"style":{"floating":true,"backgroundColor":"#66889977","width":80,"height":30}}}]}}`)},
		}},
	}
	if err := defs.Validate(); err != nil {
		t.Fatal(err)
	}
	m := newThemeMotion(loadThemeSurfaces(defs, nil), true, false, nil)
	defer m.stop()
	a := &App{motion: m}
	for _, tc := range []struct {
		name                               string
		alpha                              uint8
		material                           *ui.FloatingMaterialStyle
		hidden, panel, wantBack, wantFront bool
	}{
		{"opaque", 255, nil, false, false, true, true},
		{"hidden", 80, nil, true, false, true, true},
		{"blur", 80, nil, false, false, false, true},
		{"tint only", 80, &ui.FloatingMaterialStyle{Brightness: 1, Saturation: 1}, false, false, true, true},
		{"desaturate", 80, &ui.FloatingMaterialStyle{Brightness: 1}, false, false, false, true},
		{"darken", 80, &ui.FloatingMaterialStyle{Brightness: .6, Saturation: 1}, false, false, false, true},
		{"floating panel", 255, nil, false, true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := viewSnapshot{palette: uiPalette{Surfaces: m.source, toolbarBackground: ui.Color{A: tc.alpha}, toolbarMaterial: tc.material}}
			a.bindThemeMotion(&s, motionLayout{toolbar: !tc.hidden, width: 480, scale: 1.25})
			m.configurePlanes(ui.Size{Width: 480, Height: 320}, &s.palette, tc.panel)
			back, backOK := m.layers[0].spritePlane()
			front, frontOK := m.layers[1].spritePlane()
			if backOK != tc.wantBack || frontOK != tc.wantFront || backOK && back != ui.SpriteBehindContent || frontOK && front != ui.SpriteAboveContent {
				t.Fatalf("background=%v, foreground=%v", backOK, frontOK)
			}
		})
	}
	s := viewSnapshot{palette: uiPalette{Surfaces: m.source}}
	a.bindThemeMotion(&s, motionLayout{query: true, width: 480, scale: 1.25})
	m.configurePlanes(ui.Size{Width: 480, Height: 320}, &s.palette, false)
	if _, ok := m.layers[0].spritePlane(); ok {
		t.Error("visible floating child lost access to the window background")
	}
	width := 2
	s.palette = uiPalette{Surfaces: m.source, AppBorderWidth: &width, AppBorderColor: &ui.Color{A: 80}}
	a.bindThemeMotion(&s, motionLayout{width: 480, scale: 1.25})
	m.configurePlanes(ui.Size{Width: 480, Height: 320}, &s.palette, false)
	if _, ok := m.layers[0].spritePlane(); !ok {
		t.Error("hidden floating child still blocks the background")
	}
	if _, ok := m.layers[1].spritePlane(); ok {
		t.Error("foreground needs to show through the translucent outline")
	}
}

// The visible clip is in logical window coordinates. A content inset may
// already clear all or part of the outline before the toolbar is painted.
func TestThemeToolbarGapClip(t *testing.T) {
	width := 4
	size := ui.Size{Width: 480, Height: 320}
	for _, tc := range []struct {
		name             string
		inset, extra     float32
		outline, divider uint8
		wantHeight       float32
	}{
		{"flush", 0, 0, 255, 0, 36},
		{"separated", 8, 0, 255, 0, 40},
		{"partial overlap", 1, 1.5, 255, 0, 38.5},
		{"packaged inset", 0, 6, 255, 255, 38},
		{"transparent outline", 0, 0, 0, 255, 38},
		{"translucent outline", 0, 0, 120, 0, 0},
		{"clear of translucent outline", 5, 0, 120, 0, 40},
		{"translucent divider", 8, 0, 255, 60, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			surfaces := &component.ThemeSurfaceSet{ContentInsets: widget.Insets{Bottom: tc.extra}}
			m := themeMotion{surfaces: surfaces}
			p := uiPalette{AppBorderWidth: &width, AppBorderColor: &ui.Color{A: tc.outline}, toolbarBorderWidth: 2, toolbarBorder: ui.Color{A: tc.divider}}
			m.configurePlanes(size, &p, false)
			content := component.LauncherContentBounds(size.Width, size.Height, tc.inset, surfaces)
			gap := ui.Rect{X: 200, Y: content.Y + content.Height - 40, Width: 80, Height: 40}
			got, ok := m.borders.toolbarGap(gap)
			wantY := gap.Y
			if tc.divider == 255 {
				wantY += 2
			}
			if ok != (tc.wantHeight > 0) || ok && got != (ui.Rect{X: gap.X, Y: wantY, Width: gap.Width, Height: tc.wantHeight}) {
				t.Fatalf("gap %v became %v, composable=%v", gap, got, ok)
			}
		})
	}
}

// Replay the same artwork under unrelated catalog identities. The three
// samples cover opening, searching and clearing before any random interval.
func TestThemeMotionIgnoresIdentity(t *testing.T) {
	for _, path := range []string{"testdata/rain.json", "testdata/moonwake.json", "testdata/signal-theme.json"} {
		t.Run(path, func(t *testing.T) {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var doc map[string]json.RawMessage
			if err := json.Unmarshal(data, &doc); err != nil {
				t.Fatal(err)
			}
			doc["ThemeId"] = json.RawMessage(`"example.alternate"`)
			doc["ThemeName"] = json.RawMessage(`"Alternate"`)
			doc["ThemeAuthor"] = json.RawMessage(`"Example"`)
			renamed, err := json.Marshal(doc)
			if err != nil {
				t.Fatal(err)
			}
			mount := func(raw []byte) *themeMotion {
				p := paletteForTheme(fromCoreTheme(parseThemeMotionExample(t, raw))).componentTheme()
				m := newThemeMotion(p.Surfaces, true, false, nil)
				m.controls = p.Controls
				t.Cleanup(m.stop)
				return m
			}
			original, alternate := mount(data), mount(renamed)
			if len(original.layers) == 0 || len(original.layers) != len(alternate.layers) {
				t.Fatal("catalog metadata changed the layer count")
			}
			for i, query := range []string{"", "edit", ""} {
				now := time.Unix(100, 0).Add(time.Duration(i) * 223 * time.Millisecond)
				original.update(now, query, "", "one", original.controls, false)
				alternate.update(now, query, "", "one", alternate.controls, false)
				for j, l := range original.layers {
					other := alternate.layers[j]
					if l.region != other.region || !bytes.Equal(renderThemeLayer(t, l, now), renderThemeLayer(t, other, now)) {
						t.Fatalf("catalog metadata changed %s layer %d at frame %d", l.region, j, i)
					}
				}
			}
		})
	}
}

// Rasterize independently at fractional scale so overlapping layers cannot
// mask differences in one another's coverage or palette.
func renderThemeLayer(t *testing.T, layer *motionLayer, now time.Time) []byte {
	t.Helper()
	r := ui.Rect{Width: 680, Height: 64}
	if layer == layer.owner.exterior {
		r.Height = float32(layer.owner.outer.Insets.Top)
	} else if layer.region == common.ThemeRegionApp {
		r.Height = 240
	}
	const scale = 1.25
	list := &ui.DisplayList{RasterScale: scale}
	layer.paintAt(now, list, r, 0)
	list.TransformScene(scale, ui.Point{})
	renderer, err := ui.NewSoftwareRenderer(int(r.Width*scale), int(r.Height*scale))
	if err != nil {
		t.Fatal(err)
	}
	if err := renderer.Render(list); err != nil {
		t.Fatal(err)
	}
	return renderer.RGBA().Pix
}

// Resolving identical asset-free artwork should preserve the active motion
// plan, but a palette edit in a drawing must select a new definition.
func TestThemeMotionStandaloneReuse(t *testing.T) {
	load := func(fill string) *component.ThemeSurfaceSet {
		doc := json.RawMessage(`{"version":1,"root":{"type":"drawing","props":{"width":4,"height":4,"items":[{"kind":"rects","rects":[1,1,2,2],"fill":"` + fill + `"}]}}}`)
		return loadThemeSurfaces(common.ThemeSurfaces{"App": {WoxView: &common.ThemeViewLayers{Background: &common.ThemeViewLayer{View: doc}}}}, nil)
	}
	set := load("#898989")
	other := load("#898989")
	if set.Budget == other.Budget {
		t.Fatal("standalone previews must not share a raster budget")
	}
	a := &App{}
	a.appearance.palette.Surfaces = set
	a.resetThemeMotion(false)
	plan := a.motionPlan
	a.appearance.palette.Surfaces = other
	a.resetThemeMotion(false)
	if plan == nil || a.motionPlan != plan || a.appearance.palette.Surfaces != set {
		t.Fatal("identical standalone refresh recompiled the plan")
	}
	a.appearance.palette.Surfaces = load("#888888")
	a.resetThemeMotion(false)
	if a.motionPlan == plan {
		t.Fatal("drawing edit reused a stale plan")
	}
}

// Identical asset-free v3 themes with Motion.Clips must also reuse the active
// motionPlan, while edits to a clip or rule must recompile it.
func TestThemeMotionStandaloneReuseWithMotion(t *testing.T) {
	load := func(fill string, durationMs int64) *component.ThemeSurfaceSet {
		doc := json.RawMessage(`{"version":1,"root":{"type":"drawing","props":{"width":4,"height":4,"items":[{"kind":"rects","rects":[1,1,2,2],"fill":"` + fill + `"}]}}}`)
		motion := &common.ThemeMotion{
			Clips: map[string]common.MotionClip{
				"pulse": {Region: common.ThemeRegionApp, Layer: common.MotionBelow, DurationMs: durationMs, View: doc},
			},
			Rules: []common.MotionRule{
				{On: common.MotionShow, Run: common.MotionStep{Play: "pulse"}},
			},
		}
		if err := motion.Validate(); err != nil {
			t.Fatal(err)
		}
		set := loadThemeSurfaces(common.ThemeSurfaces{"App": {WoxView: &common.ThemeViewLayers{Background: &common.ThemeViewLayer{View: doc}}}}, nil)
		set.Motion = motion
		return set
	}
	set := load("#898989", 300)
	other := load("#898989", 300)
	a := &App{}
	a.appearance.palette.Surfaces = set
	a.resetThemeMotion(false)
	plan := a.motionPlan
	a.appearance.palette.Surfaces = other
	a.resetThemeMotion(false)
	if plan == nil || a.motionPlan != plan || a.appearance.palette.Surfaces != set {
		t.Fatal("identical standalone v3 motion refresh recompiled the plan")
	}
	a.appearance.palette.Surfaces = load("#898989", 450)
	a.resetThemeMotion(false)
	if a.motionPlan == plan {
		t.Fatal("motion edit reused a stale plan")
	}
}

// The sequence must follow the same playhead on a retained row and on a
// complete frame, including a delayed start and the final clearing paint.
func TestThemeRepaintAdvancesSelection(t *testing.T) {
	const document = `{"SchemaVersion":3,"ThemeName":"Test","ThemeId":"paint","Base":{"BackgroundColor":"#eeeeee","TextColor":"#232323","AccentColor":"#191919"},
		"Motion":{"Clips":{"marker":{"Region":"ResultItemActive","DurationMs":400,"View":{"version":1,"root":{"type":"view","props":{"style":{"width":8,"height":8,"backgroundColor":"#ff0000"},"timeline":{"duration":400,"keyframes":[{"at":0},{"at":400,"translateX":80}]}}}}}},
		"Rules":[{"On":"SelectionChanged","Run":{"Sequence":[{"DelayMs":50},{"Play":"marker"}]}}]}}`
	var theme common.Theme
	if err := json.Unmarshal([]byte(document), &theme); err != nil {
		t.Fatal(err)
	}
	m := newThemeMotion(fromCoreTheme(theme).Surfaces, false, false, nil)
	defer m.stop()
	start := time.Unix(100, 0)
	m.sampleTime = start
	builds := 0
	host := widget.NewHost(func(frame ui.FrameInfo) widget.Widget {
		builds++
		m.advanceSequence(m.now(), "row", true, false, false)
		m.update(m.now(), "abc", "", "row", m.controls, false)
		return widget.PaintOverlay{Child: widget.Container{Width: 200, Height: 50}, Paint: func(list *ui.DisplayList, bounds ui.Rect) {
			m.surfaces.Get("ResultItemActive").Paint(list, bounds, 0)
		}}
	})
	host.AttachServices(formTableHostServices{})
	defer host.Dispose()
	frame := ui.FrameInfo{Size: ui.Size{Width: 200, Height: 50}, Scale: 2, Damage: ui.Rect{Width: 200, Height: 50}}
	first := &ui.DisplayList{}
	host.Frame(first, frame)
	for i, ms := range []int{100, 200, 451} {
		m.sampleTime = start.Add(time.Duration(ms) * time.Millisecond)
		m.repaintPending = true
		got := &ui.DisplayList{}
		if !m.repaint(host, got, frame) || builds != i+1 || m.repaint(host, got, frame) {
			t.Fatalf("expected one retained paint at %d ms", ms)
		}
		if (first.Compare(got) == nil) != (ms == 451) {
			t.Fatalf("incorrect marker visibility at %d ms", ms)
		}
		want := &ui.DisplayList{}
		host.Frame(want, frame)
		if err := got.Compare(want); err != nil {
			t.Fatalf("playback at %d ms: %v", ms, err)
		}
	}
	m.repaintPending = true
	m.stop()
	if m.repaint(host, &ui.DisplayList{}, frame) {
		t.Fatal("a stopped session reused the previous row")
	}
}
