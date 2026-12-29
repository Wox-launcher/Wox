package launcher

import (
	"encoding/json"
	"image"
	"image/color"
	"testing"
	"time"
	"wox/common"
	"wox/common/widget"
	"wox/ui/launcher/view"
	ui "wox/ui/runtime"
)

func TestV3PaintAndMotion(t *testing.T) {
	var theme common.Theme
	err := json.Unmarshal([]byte(`{"SchemaVersion":3,"ThemeName":"Rain","ThemeId":"test","Base":{"BackgroundColor":"#eeeeee","TextColor":"#232323","AccentColor":"#191919"},"Effects":{"Default":{"Saturation":0},"Regions":{"Preview":{"Roles":{"Image":{"Saturation":1}}}}},"Motion":{"Clips":{"orb":{"Region":"ResultItemActive","DurationMs":1000,"Path":{"Kind":"Helix","Segments":5},"View":{"version":1,"root":{"type":"view","props":{"style":{"width":8,"height":8,"backgroundColor":"#FF0000"}}}}}},"Rules":[{"On":"SelectionChanged","Interrupt":"Continue","Run":{"Repeat":"WhileVisible","Do":{"Play":"orb"}}}]}}`), &theme)
	if err != nil {
		t.Fatal(err)
	}
	data := fromCoreTheme(theme)
	p := paletteForTheme(data)
	source := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	source.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 124})
	img, err := ui.NewImage(source)
	if err != nil {
		t.Fatal(err)
	}
	home := p.effects.regions["Homepage"]
	c := home.Image("Image", img).RGBAAt(0, 0)
	if c.R != c.G || c.G != c.B || c.A != 124 || p.effects.regions["Preview"].Image("Image", img) != img || img.RGBAAt(0, 0).G != 0 {
		t.Fatal(c)
	}
	m := newThemeMotion(data.Surfaces, true, false, nil)
	defer m.stop()
	now := time.Now()
	m.advanceSequence(now, "a", false, false, false)
	m.selected = "a"
	m.initial = false
	m.advanceSequence(now.Add(80*time.Millisecond), "b", false, false, false)
	if len(m.sequence.active) != 1 || m.sequence.active[0].elapsed != 80 {
		t.Fatal("lost phase")
	}
	var list ui.DisplayList
	m.surfaces.Get("ResultItemActive").Paint(&list, ui.Rect{Width: 600, Height: 60}, 6)
	m.selected = "b"
	m.advanceSequence(now.Add(time.Second), "", false, false, false)
	if len(m.sequence.active) != 0 {
		t.Fatal("stale selection")
	}
	reduced := newThemeMotion(data.Surfaces, true, true, nil)
	defer reduced.stop()
	if reduced.sequence != nil {
		t.Fatal("reduced motion")
	}
}

func TestThemeV3CardAndNativeExceptions(t *testing.T) {
	var theme common.Theme
	err := json.Unmarshal([]byte(`{"SchemaVersion":3,"ThemeId":"sample","ThemeName":"Sample","Base":{"BackgroundColor":"#eeeeee","TextColor":"#111111","AccentColor":"#555555"},"Effects":{"Default":{"Saturation":0}},"Components":{"WidgetCharts":{"LineWidth":2,"States":{"Negative":{"LineStyle":"Dashed"}}},"Plugins":{"foo.bar":{"Widgets":{"trend":{"WidgetCharts":{"LineColor":"#212223","LineWidth":4}}}}}}}`), &theme)
	if err != nil {
		t.Fatal(err)
	}
	var card view.WidgetCardProps
	card.Declaration.Template = widget.Charts
	card.Instance.PluginId = "foo.bar"
	card.Instance.WidgetId = "trend"
	applyV3Card(theme.V3, &card)
	neg := card.ChartAppearance("$error")
	if neg.Width != 4 || neg.Dash != 6 || neg.Color == nil || neg.Color.R != 33 || card.ChartAppearance("$success").Dash != 0 {
		t.Fatal("chart override", neg)
	}
	p := paletteForTheme(fromCoreTheme(theme))
	if !p.monochromeWindow() {
		t.Fatal("native pass disabled")
	}
	theme.V3.Effects.Regions = map[string]*common.ThemeEffects{"Preview": {Roles: map[string]map[string]any{"Image": {"Saturation": float64(1)}}}}
	if p.monochromeWindow() {
		t.Fatal("global filter would erase local color")
	}
}
