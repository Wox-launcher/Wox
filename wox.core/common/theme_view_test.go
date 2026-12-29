package common

import (
	"encoding/json"
	"strings"
	"testing"
)

const sampleDecoration = `{"version":1,"root":{"type":"particles","props":{"maxCount":128}}}`

// TestThemeViewLimits counts all definitions, but only simultaneous particles.
func TestThemeViewLimits(t *testing.T) {
	parse := func(layers string, extra string) error {
		doc := v3Fixture + `,"Surfaces":{"App":{"WoxView":` + layers + `}}` + extra + "}"
		var theme Theme
		return json.Unmarshal([]byte(doc), &theme)
	}
	good := `{"Background":{"View":` + sampleDecoration + `},"Foreground":{"View":` + sampleDecoration + `}}`
	if err := parse(good, ""); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		`{}`, `{"LeftDecoration":{"Height":42}}`, `{"OuterDecoration":{"Insets":{"Top":257},"View":` + sampleDecoration + `}}`,
		`{"Foreground":{"Triggers":{"OnClear":` + sampleDecoration + `}}}`,
		`{"Background":{"States":{"Idle":{}}}}`,
		strings.Replace(good, "128", "129", 1),
		strings.Replace(good, `"maxCount":128`, `"onPress":{"$handler":"handle"}`, 1),
		strings.Replace(good, `"maxCount":128`, `"hoverStyle":{}`, 1),
		strings.Replace(good, `"particles"`, `"text"`, 1),
		strings.Replace(good, `"maxCount":128`, `"maxCount":0`, 1),
		strings.Replace(good, `"View":`, `"States":{"Idle":{"Opacity":2}},"View":`, 1),
	} {
		if err := parse(bad, ""); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	if err := parse(good, `,"linux":{"Surfaces":{"Toolbar":{"WoxView":{"Background":{"View":`+sampleDecoration+`}}}}}`); err == nil {
		t.Fatal("ignored inactive platform particle budget")
	}
	if err := parse(good, `,"Description":"`+strings.Repeat("x", ThemeViewMaxBytes)+`"`); err == nil {
		t.Fatal("unbounded document")
	}
	many := `{"Background":{"View":{"version":1,"root":{"type":"row","children":[` + strings.Repeat(`{"type":"view"},`, 2499) + `{"type":"view"}]}}}}`
	if err := parse(many, `,"macos":{"Surfaces":{"App":{"WoxView":`+many+`}}}`); err == nil {
		t.Fatal("accepted more than 5000 authored nodes")
	}
}

// Only surfaces with measured content can fit a decoration into a free span.
func TestThemeViewMinFreeWidth(t *testing.T) {
	badge := &ThemeViewLayer{MinFreeWidth: 80, PreferCenter: true, View: json.RawMessage(sampleDecoration)}
	surface := &ThemeSurface{WoxView: &ThemeViewLayers{Foreground: badge}}
	for _, region := range []string{"Toolbar", "QueryBox"} {
		if err := (ThemeSurfaces{region: surface}).Validate(); err != nil {
			t.Fatal(err)
		}
	}
	if err := (ThemeSurfaces{"App": surface}).Validate(); err == nil {
		t.Fatal("allowed a minimum free width on the app")
	}
	badge.MinFreeWidth = -1
	if err := (ThemeSurfaces{"QueryBox": surface}).Validate(); err == nil {
		t.Fatal("negative free width")
	}
	badge.MinFreeWidth = 0
	if err := (ThemeSurfaces{"Toolbar": surface}).Validate(); err == nil {
		t.Fatal("centered canvas without a positive width")
	}
	badge.PreferCenter = false
	if err := (ThemeSurfaces{"App": surface}).Validate(); err != nil {
		t.Fatal(err)
	}
}

// A trigger replaces the previous event at one position. It still coexists
// with that position's steady field and with the independent accessory.
func TestThemeViewTriggerBudget(t *testing.T) {
	event := json.RawMessage(`{"version":1,"root":{"type":"particles","props":{"maxCount":64,"timeline":{"duration":200,"keyframes":[{"at":0,"opacity":1},{"at":200,"opacity":0}]}}}}`)
	layers := &ThemeViewLayers{
		Background:      &ThemeViewLayer{View: json.RawMessage(sampleDecoration), Triggers: &ThemeViewTriggers{OnShow: event, OnClear: event}},
		OuterDecoration: &ThemeOuterDecoration{Insets: ThemeInsets{Top: 48}, ThemeViewLayer: ThemeViewLayer{Triggers: &ThemeViewTriggers{OnShow: event}}},
	}
	surfaces := ThemeSurfaces{"App": {WoxView: layers}}
	if err := surfaces.Validate(); err != nil {
		t.Fatal(err)
	}
	layers.OuterDecoration.Triggers.OnClear = json.RawMessage(strings.Replace(string(event), `"maxCount":64`, `"maxCount":65`, 1))
	if err := surfaces.Validate(); err == nil {
		t.Fatal("missed peak particle count in the top clear event")
	}
	layers.OuterDecoration.Triggers.OnClear = nil
	interval := ThemeViewInterval{MinIntervalMs: 1000, MaxIntervalMs: 2000, View: event}
	layers.OuterDecoration.Triggers.OnInterval = []ThemeViewInterval{interval, interval}
	if err := surfaces.Validate(); err != nil {
		t.Fatalf("mutually exclusive intervals exceeded the budget: %v", err)
	}
	layers.OuterDecoration.Triggers.OnInterval[1].View = json.RawMessage(strings.Replace(string(event), `"maxCount":64`, `"maxCount":65`, 1))
	if err := surfaces.Validate(); err == nil {
		t.Fatal("missed peak particle count in the second interval")
	}
	layers.OuterDecoration.Triggers.OnInterval = nil
	surfaces = ThemeSurfaces{"Preview": {WoxView: layers}}
	if err := surfaces.Validate(); err == nil {
		t.Fatal("accepted top decoration on a local surface")
	}
}

// Interval-only layers must obey the same finite timeline and asset rules
// as explicit events, even without a steady tree.
func TestThemeViewIntervalContract(t *testing.T) {
	const event = `{"version":1,"root":{"type":"view","props":{"timeline":{"duration":250,"keyframes":[{"at":0,"opacity":1},{"at":250,"opacity":0}]}}}}`
	good := `{"MinIntervalMs":2000,"MaxIntervalMs":2000,"RandomPosition":{"Width":30,"Height":20,"Top":2,"CenterGap":12,"RandomFlipX":true},"View":` + event + `}`
	parse := func(entry string) error {
		doc := v3Fixture + `,"Surfaces":{"Preview":{"WoxView":{"Foreground":{"Triggers":{"OnInterval":[` + entry + `]}}}}}}`
		var theme Theme
		return json.Unmarshal([]byte(doc), &theme)
	}
	if err := parse(good); err != nil {
		t.Fatal(err)
	}
	for _, entry := range []string{
		"", `null`, `{"MinIntervalMs":1000,"MaxIntervalMs":2000}`,
		strings.Replace(good, "2000", "0", 1),
		strings.Replace(good, "2000", "3000", 1),
		strings.Replace(good, "2000", "86400001", 2),
		strings.Replace(good, `"Width":30`, `"Width":0`, 1),
		strings.Replace(good, `"Top":2`, `"Top":-1`, 1),
		strings.Replace(good, "CenterGap", "CentreGap", 1),
		strings.Replace(good, `"duration"`, `"loop":true,"duration"`, 1),
		strings.Replace(good, event, sampleDecoration, 1),
	} {
		if err := parse(entry); err == nil {
			t.Fatalf("accepted invalid interval %s", entry)
		}
	}
}

// TestThemeViewInactiveAssets includes images used exclusively inside event trees.
func TestThemeViewInactiveAssets(t *testing.T) {
	trigger := `{"version":1,"root":{"type":"image","props":{"source":{"imageType":"asset","imageData":"img/cloud.png"},"timeline":{"duration":80,"keyframes":[{"at":0},{"at":80}]}}}}`
	extra := `,"windows":{"Surfaces":{"App":{"WoxView":{"OuterDecoration":{"Insets":{"Top":30},"Triggers":{"OnShow":` + trigger + `,"OnClear":` + trigger + `}}}}}}}`
	var theme Theme
	if err := json.Unmarshal([]byte(v3Fixture+extra), &theme); err != nil {
		t.Fatal(err)
	}
	sources, err := theme.ThemeAssetSources()
	if err != nil || len(sources) != 1 || sources[0] != "img/cloud.png" || theme.CanSyncWithoutAssets() {
		t.Fatalf("wrong sources %v %v", sources, err)
	}
	resolved, err := theme.ResolveForTarget("windows", "")
	if err != nil || !resolved.Surfaces.HasViews() {
		t.Fatalf("lost top override %v", err)
	}
	if theme.Surfaces.HasViews() {
		t.Fatal("inactive variant changed current surface")
	}
}

// Inactive is meaningful only for an existing selected-row view.
func TestThemeInactiveContract(t *testing.T) {
	for _, tc := range []struct {
		region  string
		opacity float32
		valid   bool
	}{{"App", 1, false}, {"QueryBox", 0, false}, {"ResultItemActive", 1.1, false}, {"ResultItemActive", 0, true}} {
		def := ThemeViewLayer{View: json.RawMessage(`{"version":1,"root":{"type":"view"}}`), States: &ThemeViewStates{Inactive: &ThemeViewState{Opacity: &tc.opacity}}}
		surfaces := ThemeSurfaces{tc.region: {WoxView: &ThemeViewLayers{Foreground: &def}}}
		if err := surfaces.Validate(); (err == nil) != tc.valid {
			t.Fatalf("%s: %v", tc.region, err)
		}
	}
}

// The portable theme reader allows declarative drawing data only.
func TestThemeDrawing(t *testing.T) {
	const doc = `{"version":1,"root":{"type":"drawing","props":{"width":8,"height":8,"repeat":true,"items":[{"kind":"circle","x":4,"y":4,"radius":2}]}}}`
	if _, err := inspectThemeTree([]byte(doc), false); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{strings.Replace(doc, `"width":8`, `"onPress":{"$handler":"go"},"width":8`, 1), strings.Replace(doc, `"props":`, `"children":[{"type":"view"}],"props":`, 1)} {
		if _, err := inspectThemeTree([]byte(bad), false); err == nil {
			t.Fatal("accepted interactive drawing", bad)
		}
	}
}

// Passive shapes may deform on a timeline but cannot own interactive content.
func TestThemePathDeform(t *testing.T) {
	const shape = `{"version":1,"root":{"type":"path-deform","props":{
        "layers":[{"path":[{"op":"M","values":[0,0.5]},{"op":"Q","values":[0.5,0.2,1,0.5]}]}],
        "keyframes":[{"at":0,"points":[{"x":0},{"x":1}]},{"at":1,"points":[{"x":0},{"x":1,"y":0.5}]}],
        "progress":0,"timeline":{"duration":500,"keyframes":[{"at":0,"progress":0},{"at":500,"progress":1}]}
    }}}`
	if _, err := inspectThemeTree([]byte(shape), true); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		strings.Replace(shape, `"props":`, `"children":[{"type":"view"}],"props":`, 1),
		strings.Replace(shape, `"layers":`, `"onPress":{},"layers":`, 1),
	} {
		if _, err := inspectThemeTree([]byte(bad), false); err == nil {
			t.Fatal("accepted interactive path-deform", bad)
		}
	}
}

// Escaped JSON keys in a raw view or an inactive platform still affect
// the document budget and must never hide a packaged dependency.
func TestThemeViewEscapedKeys(t *testing.T) {
	doc := []byte(`{"linux":{"Surfaces":{"App":{"Wox\u0056iew":[` +
		strings.Repeat(`{"\u0074ype":"view"},`, ThemeViewMaxNodes) + `{"type":"view"}]}}}}`)
	if err := checkThemeViewDocument(doc); err == nil {
		t.Fatal("escaped keys bypassed node limit")
	}
	view := json.RawMessage(`{"version":1,"root":{"type":"image","props":{"sour\u0063e":{"imageType":"asset","imageData":"art/badge.png"}}}}`)
	surfaces := ThemeSurfaces{"Toolbar": {WoxView: &ThemeViewLayers{Foreground: &ThemeViewLayer{View: view}}}}
	refs, err := surfaces.AssetSources()
	if err != nil || len(refs) != 1 || refs[0] != "art/badge.png" {
		t.Fatalf("escaped dependency: %v %v", refs, err)
	}
}

// A resolved variant can hide an image. Packaging still needs the original
// resource, including after the selected surface has been replaced.
func TestThemeViewAuthoredImages(t *testing.T) {
	doc := strings.TrimSuffix(minimalV2Theme, "}") + `,"Surfaces":{"App":{"Background":{"Source":"art/surface.png","Mode":"stretch"}}},"windows":{"Surfaces":{"App":null}}}`
	var base Theme
	if err := json.Unmarshal([]byte(doc), &base); err != nil {
		t.Fatal(err)
	}
	resolved, err := base.ResolveForTarget("windows", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(resolved.Surfaces) != 0 {
		t.Fatal("surface still active")
	}
	refs, err := resolved.ThemeAssetSources()
	if err != nil || len(refs) != 1 || refs[0] != "art/surface.png" {
		t.Fatalf("lost base asset: %v %v", refs, err)
	}
}
