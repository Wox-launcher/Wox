package common

import (
	"encoding/json"
	"strings"
	"testing"
)

const v3Fixture = `{"SchemaVersion":3,"ThemeId":"test-v3","ThemeName":"Paper","Vars":{"Ink":"#252622","Pad":0},"Base":{"BackgroundColor":"#f0efe8","TextColor":"$vars.Ink","AccentColor":"#112233"}`

func readV3(t *testing.T, extra string) Theme {
	t.Helper()
	var result Theme
	if err := json.Unmarshal([]byte(v3Fixture+extra+"}"), &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestV3Resolution(t *testing.T) {
	theme := readV3(t, `,"Components":{"ResultItem":{"PaddingLeft":"$vars.Pad","States":{"Active":{"TitleColor":"$vars.Ink"}}},"App":{"BorderWidth":0}},"windows":{"Components":{"App":{"BorderWidth":null}},"variants":{"modern":{"backgroundBlur":{"Vars":{"Pad":9}}}}},"ResultItemPaddingLeft":42`)
	if !theme.UsesCustomWindowChrome() || theme.ResultItemPaddingLeft != 0 {
		t.Fatal("zero or legacy field handling")
	}
	resolved, err := theme.ResolveForTarget("windows", "modern", "backgroundBlur")
	if err != nil || resolved.ResultItemPaddingLeft != 9 || resolved.UsesCustomWindowChrome() {
		t.Fatalf("branch %v %v", err, resolved.ResultItemPaddingLeft)
	}
	withoutBlur, err := resolved.ResolveForTarget("windows", "modern")
	if err != nil || withoutBlur.ResultItemPaddingLeft != 0 {
		t.Fatal("stale backgroundBlur override", err)
	}
	resolved.ThemeName = "Renamed"
	b, err := json.Marshal(resolved)
	if err != nil || !strings.Contains(string(b), "$vars.Ink") || !strings.Contains(string(b), "Renamed") || !strings.Contains(string(b), "backgroundBlur") {
		t.Fatal(string(b), err)
	}
	var round Theme
	if err = json.Unmarshal(b, &round); err != nil || round.ResultItemPaddingLeft != 0 {
		t.Fatal(err)
	}
}

// An unmodified display must not compile a second copy of a large drawing.
func TestV3ReuseAndRetarget(t *testing.T) {
	theme := readV3(t, `,"Surfaces":{"App":{"WoxView":{"Background":{"View":`+sampleDecoration+`}}}},"windows":{"Vars":{"Ink":"#aabbcc"},"Surfaces":{"Toolbar":{"Background":{"Source":"tile.png","Mode":"tile"}}}}`)
	theme.ThemeName = "Renamed"
	for range 3 {
		resolved, err := theme.ResolveForTarget("darwin", "", "backgroundBlur")
		if err != nil || resolved.V3 != theme.V3 || resolved.Surfaces["App"] != theme.Surfaces["App"] {
			t.Fatal("recompiled base drawing", err)
		}
	}
	sources, err := theme.ThemeAssetSources()
	if err != nil || !theme.HasImageAssets() || len(sources) != 1 || sources[0] != "tile.png" {
		t.Fatal(sources, err)
	}
	sources[0] = "modified"
	win, err := theme.ResolveForTarget("windows", "")
	if err != nil || win.Surfaces["Toolbar"] == nil || win.QueryBoxFontColor == theme.QueryBoxFontColor {
		t.Fatal("missing override", err)
	}
	again, err := win.ResolveForTarget("windows", "")
	if err != nil || again.V3 != win.V3 {
		t.Fatal("recompiled unchanged override", err)
	}
	base, err := win.ResolveForTarget("linux", "")
	if err != nil || base.Surfaces["Toolbar"] != nil || base.QueryBoxFontColor != theme.QueryBoxFontColor || base.ThemeName != "Renamed" {
		t.Fatal("base not restored", err)
	}
	sources, err = base.ThemeAssetSources()
	if err != nil || len(sources) != 1 || sources[0] != "tile.png" {
		t.Fatal(sources, err)
	}
}

func TestV3Validation(t *testing.T) {
	for _, bad := range []string{`,"Effects":{"Default":{"Saturation":-1}}`, `,"Effects":{"Default":{"Palette":["#ff00ff"]}}`, `,"linux":{"Vars":{"Ink":12}}`, `,"Components":{"App":{"BorderWidth":-1}}`, `,"macos":{"ThemeName":"changed"}`, `,"Motion":{"Rules":[{"On":"Show","Run":{"Play":"absent"}}]}`, `,"Effects":{"Default":{"Contrast":"$vars.Missing"}}`} {
		var result Theme
		if err := json.Unmarshal([]byte(v3Fixture+bad+"}"), &result); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	readV3(t, `,"Future":1,"Effects":{"Default":{"Future":5,"Saturation":0}}`)
}
func TestV3Effects(t *testing.T) {
	p := readV3(t, `,"Effects":{"Default":{"Saturation":0},"Roles":{"Icon":{"Contrast":1.2}},"Regions":{"Preview":{"Default":{"Saturation":1},"Roles":{"Icon":{"Contrast":1}}}}}`).V3
	if !p.Effects.Transform("Preview", "Icon").Identity() {
		t.Fatal("region")
	}
	tr := p.Effects.Transform("Homepage", "Icon")
	r, g, b := tr.RGB(197, 23, 16, 0, 0)
	if r != g || r != b || tr.Contrast != 1.2 {
		t.Fatal(r, g, b, tr)
	}
	p = readV3(t, `,"Effects":{"Default":{"Palette":["#000000","#ffffff"],"Posterize":4,"Dither":1,"Brightness":1.1,"Sepia":0.2,"Invert":0.7,"HueRotate":12}}`).V3
	tr = p.Effects.Transform("App", "Image")
	seen := map[byte]bool{}
	for i := 0; i < 16; i++ {
		r, g, b := tr.RGB(120, 120, 120, i%4, i/4)
		if r != g || g != b || r != 0 && r != 255 {
			t.Fatal(r, g, b)
		}
		seen[r] = true
	}
	if len(seen) != 2 {
		t.Fatal(seen)
	}
}
func TestV3PluginStates(t *testing.T) {
	p := readV3(t, `,"Components":{"WidgetCharts":{"LineWidth":1,"LineStyle":"Solid"},"Plugins":{"sample.id":{"Widgets":{"trend":{"WidgetCharts":{"LineWidth":2,"States":{"Negative":{"LineStyle":"Dashed"}}}}}}}}`).V3
	if p.ComponentsFor("WidgetCharts", "sample.id", "trend", "Negative")["LineStyle"] != "Dashed" || p.ComponentsFor("WidgetCharts", "other", "trend", "Negative")["LineStyle"] != "Solid" {
		t.Fatal("widget isolation")
	}
}
func TestV3AnimationSteps(t *testing.T) {
	m := readV3(t, `,"Motion":{"Clips":{"pulse":{"Region":"Toolbar","DurationMs":240,"View":{"version":1,"root":{"type":"view","props":{"style":{"width":4,"height":5}}}}}},"Rules":[{"On":"SelectionChanged","Run":{"Parallel":[{"Play":"pulse"},{"Sequence":[{"DelayMs":120},{"Repeat":2,"Do":{"Play":"pulse"}}]}]}}]}`).V3.Motion
	for ms, want := range map[int64]int{0: 1, 120: 2, 360: 1, 600: 0} {
		count := 0
		m.Rules[0].Run.Sample(ms, func(name string, local int64) {
			count++
			if local < 0 || local >= 240 {
				t.Fatal(local)
			}
		})
		if count != want {
			t.Fatalf("t=%d count=%d", ms, count)
		}
	}
}

func TestV3Migration(t *testing.T) {
	for _, source := range []string{
		`{"SchemaVersion":2,"ThemeId":"synthetic","ThemeName":"Paper","BaseBackgroundColor":"#ffffff","BaseTextColor":"#111111","BaseAccentColor":"#888888","ResultItemIconGrayscale":true,"AppBorderWidth":0,"macos":{"AppBorderWidth":null},"ResultItemActiveTitleColor":"#101010"}`,
		`{"ThemeId":"legacy","ThemeName":"Old","AppBackgroundColor":"#111111","ResultItemTitleColor":"#dddddd","ResultItemActiveBackgroundColor":"#ffffff","ResultItemActiveBorderLeft":3}`,
	} {
		data, err := ConvertThemeToV3([]byte(source))
		if err != nil {
			t.Fatal(err)
		}
		var migrated Theme
		if err = json.Unmarshal(data, &migrated); err != nil {
			t.Fatal(err)
		}
		if migrated.SchemaVersion != 3 {
			t.Fatal("wrong version")
		}
		if migrated.ThemeId == "synthetic" {
			target, err := migrated.ResolveForTarget("darwin", "")
			if err != nil || target.UsesCustomWindowChrome() || !migrated.UsesCustomWindowChrome() {
				t.Fatal("chrome", err)
			}
			if !target.V3.Effects.Transform("Results", "Icon").Identity() || !target.V3.Effects.Transform("Homepage", "Icon").Identity() {
				t.Fatal("a formerly unknown v2 extension must not turn into an active effect")
			}
		}
	}
}

func TestThemeV3ProjectionCoverage(t *testing.T) {
	owners := map[string]string{}
	for name := range themeV2StyleFields {
		if name == "Surfaces" {
			continue
		}
		path := themeV3Fields[name]
		if path == "" || owners[path] != "" {
			t.Errorf("projection %s -> %q conflicts with %s", name, path, owners[path])
		}
		owners[path] = name
	}
	if len(owners) != 145 {
		t.Errorf("expected 145 v2 scalar paths, got %d", len(owners))
	}
}
func TestThemeV3ForwardCompatible(t *testing.T) {
	p := readV3(t, `,"Components":{"ResultItem":{"FutureColor":"$vars.NotYetDefined","States":{"NewState":true}}},"Effects":{"Default":{"Unknown":"$vars.Future"}}`)
	data, err := json.Marshal(p)
	if err != nil || !strings.Contains(string(data), "NotYetDefined") {
		t.Fatal("lost future fields", err)
	}
}

func TestV3TargetedValidation(t *testing.T) {
	for _, item := range []string{`"ResultItem":{"BorderRadius":-2}`, `"ResultItem":{"States":{"Active":{"PaddingLeft":2.3}}}`, `"Toolbar":{"BlurBrightness":2.5}`, `"ActionQueryBox":{"BorderRadius":"1"}`} {
		var th Theme
		err := json.Unmarshal([]byte(v3Fixture+`,"Components":{"Plugins":{"test":{`+item+`}}}}`), &th)
		if err == nil || !strings.Contains(err.Error(), "Components.Plugins.test.") {
			t.Errorf("%s: %v", item, err)
		}
	}
	readV3(t, `,"Components":{"Plugins":{"test":{"Toolbar":{"BlurBrightness":1.4},"ResultItem":{"Palette":"$vars.Future","PaddingLeft":"$vars.Pad"}}}},"Effects":{"Default":{"Palette":["$vars.Ink","#ffffff"]}}`)
}
func TestV3RootNullMigration(t *testing.T) {
	b, err := ConvertThemeToV3([]byte(`{"SchemaVersion":2,"ThemeId":"test","ThemeName":"One","BaseBackgroundColor":"#ffffff","BaseTextColor":"#111111","BaseAccentColor":"#888888","QueryBoxBorderRadius":null,"AppBorderWidth":2,"linux":{"AppBorderWidth":null}}`))
	if err != nil || strings.Contains(string(b), "QueryBox") || !strings.Contains(string(b), `"BorderWidth":null`) {
		t.Fatal(string(b), err)
	}
}
func TestV3MotionPathDefaults(t *testing.T) {
	const prefix = `,"Motion":{"Clips":{"test":{"Region":"App","DurationMs":200,"View":{"version":1,"root":{"type":"view"}},`
	const suffix = `}}}}`
	get := func(s string) MotionClip { return readV3(t, prefix+s+suffix).V3.Motion.Clips["test"] }
	a := get(`"Layer":"Foreground","Path":{"Kind":"Helix","Spacing":0,"Size":0`)
	b := get(`"Path":{"Kind":"Helix","FrontLayer":"Background"`)
	if a.Layer != MotionAbove || a.Path.FrontLayer != MotionAbove || a.Path.Size != 0 || a.Path.Spacing != 0 || b.Layer != MotionBelow || b.Path.Size != 16 || b.Path.Spacing != 5 {
		t.Fatal(a.Path, b.Path)
	}
	var th Theme
	if json.Unmarshal([]byte(v3Fixture+prefix+`"Layer":"Background","Path":{"Kind":"Helix","FrontLayer":"Foreground"`+suffix+"}"), &th) == nil {
		t.Fatal("ambiguous layer")
	}
}

// Packing is private to the loaded source. Export must preserve authored
// values and switching displays must still start from the original theme.
func TestV3LargeSourceRoundTrip(t *testing.T) {
	payload := strings.Repeat("0123456789abcdef", 5000)
	theme := readV3(t, `,"Definitions":{"Sample":{"data":"`+payload+`"}},"windows":{"Vars":{"Ink":"#aabbcc"}}`)
	sections := theme.V3.source.document
	if section := sections["Definitions"]; !section.packed || cap(section.data) >= len(payload) {
		t.Fatal("large definition retained its full source buffer")
	}
	if sections["Base"].packed {
		t.Fatal("small section was compressed")
	}
	override, err := theme.ResolveForTarget("windows", "")
	if err != nil || override.QueryBoxFontColor == theme.QueryBoxFontColor {
		t.Fatal("could not apply platform override", err)
	}
	base, err := override.ResolveForTarget("darwin", "")
	if err != nil || base.QueryBoxFontColor != theme.QueryBoxFontColor {
		t.Fatal("could not restore base", err)
	}
	base.ThemeName = "Modified"
	data, err := json.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	var exported struct {
		ThemeName   string
		Definitions map[string]map[string]string
	}
	if err := json.Unmarshal(data, &exported); err != nil || exported.ThemeName != "Modified" || exported.Definitions["Sample"]["data"] != payload {
		t.Fatal("lost metadata or definition on export", err)
	}
}
