package launcher

import (
	"encoding/json"
	"testing"
	"wox/common"
	ui "wox/ui/runtime"
)

// Widget defaults follow the resolved platform colors, while an authored alpha stays exact.
func TestWidgetThemeColors(t *testing.T) {
	const legacy = `{"ActionContainerBackgroundColor":"#F0F2FE80","PreviewSplitLineColor":"#13204580"}`
	const modern = `{"SchemaVersion":2,"ThemeId":"cards","ThemeName":"Cards","BaseBackgroundColor":"#111111","BaseTextColor":"#dddddd","BaseAccentColor":"#4477ee","WidgetBackgroundColor":"transparent","WidgetBorderColor":"#12345680","windows":{"WidgetBackgroundColor":null,"WidgetBorderColor":null,"ActionContainerBackgroundColor":"#F0F2FE80","PreviewSplitLineColor":"#13204580"}}`
	inheritedFill, inheritedBorder := ui.Color{R: 240, G: 242, B: 254, A: 128}, ui.Color{R: 19, G: 32, B: 69, A: 51}
	for _, tc := range []struct {
		name, document, platform string
		fill, border             ui.Color
	}{
		{"legacy", legacy, "macos", inheritedFill, inheritedBorder},
		{"explicit", modern, "macos", ui.Color{}, ui.Color{R: 18, G: 52, B: 86, A: 128}},
		{"inherited platform overrides", modern, "windows", inheritedFill, inheritedBorder},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var theme common.Theme
			if err := json.Unmarshal([]byte(tc.document), &theme); err != nil {
				t.Fatal(err)
			}
			resolved, err := theme.ResolveForTarget(tc.platform, "")
			if err != nil {
				t.Fatal(err)
			}
			got := paletteForTheme(fromCoreTheme(resolved)).componentTheme()
			if got.WidgetBackground != tc.fill || got.WidgetBorder != tc.border {
				t.Fatalf("widget fill/border = %v/%v, want %v/%v", got.WidgetBackground, got.WidgetBorder, tc.fill, tc.border)
			}
		})
	}
}

// TestV2ContentPanelReachesRenderer covers both core delivery and editor preview parsing.
func TestV2ContentPanelReachesRenderer(t *testing.T) {
	input := []byte(`{"SchemaVersion":2,"ThemeId":"content","ThemeName":"Content","BaseBackgroundColor":"#182020","BaseTextColor":"#E0F0E8","BaseAccentColor":"#70D6A6","AppContentInset":12,"AppContentBackgroundColor":"#203B4ECC","AppContentBorderRadius":8}`)
	var theme common.Theme
	if err := json.Unmarshal(input, &theme); err != nil {
		t.Fatal(err)
	}
	var preview themeData
	if err := json.Unmarshal(input, &preview); err != nil {
		t.Fatal(err)
	}
	for _, data := range []themeData{fromCoreTheme(theme), preview} {
		component := paletteForTheme(data).componentTheme()
		if component.AppContentInset != 12 || component.AppContentBorderRadius != 8 || component.AppContentBackground.A != 204 || component.AppWindowChrome {
			t.Fatalf("content panel lost in adapter: %+v", component)
		}
	}
}

// TestV2DetailColorsReachEditorAndRenderer verifies all optional fields survive the adapters.
func TestV2DetailColorsReachEditorAndRenderer(t *testing.T) {
	input := []byte(`{"SchemaVersion":2,"ThemeId":"details","ThemeName":"Details","BaseBackgroundColor":"#182020","BaseTextColor":"#E0F0E8","BaseAccentColor":"#70D6A6","ToolbarHotkeyBorderColor":"transparent","ToolbarPrimaryFontColor":"#10203080","ToolbarPrimaryHotkeyFontColor":"#20304090","ToolbarPrimaryHotkeyBackgroundColor":"transparent","ToolbarPrimaryHotkeyBorderColor":"#30405060"}`)
	var theme common.Theme
	if err := json.Unmarshal(input, &theme); err != nil {
		t.Fatal(err)
	}
	var preview themeData
	if err := json.Unmarshal(input, &preview); err != nil {
		t.Fatal(err)
	}
	for _, data := range []themeData{fromCoreTheme(theme), preview} {
		component := paletteForTheme(data).componentTheme()
		if component.PreviewBackgroundColor == nil || component.PreviewBorderColor == nil || component.PreviewTagFontColor == nil || component.PreviewTagBackgroundColor == nil || component.PreviewTagBorderColor == nil || component.GlanceFontColor == nil || component.GlanceIconColor == nil || component.GlanceBackgroundColor == nil || component.GlanceHoverBackgroundColor == nil || component.AttentionFontColor == nil || component.AttentionIconColor == nil || component.AttentionBackgroundColor == nil || component.AttentionBorderColor == nil || component.AttentionBorderColor.A != 0 || component.AttentionHoverBackgroundColor == nil || component.AttentionHoverBorderColor == nil || component.AttentionHoverBorderColor.A != 0 || component.ToolbarHotkeyBorderColor == nil || component.ToolbarHotkeyBorderColor.A != 0 || component.ToolbarHotkeyFontColor == nil || component.ToolbarHotkeyBackgroundColor == nil || component.ActionContainerDividerColor == nil || component.ResultItemHoverBackgroundColor == nil {
			t.Fatal("missing v2 rendering color")
		}
		if component.ToolbarPrimaryFontColor == nil || component.ToolbarPrimaryFontColor.A != 128 || component.ToolbarPrimaryFontColor.R != 16 || component.ToolbarPrimaryHotkeyFontColor == nil || component.ToolbarPrimaryHotkeyFontColor.A != 144 || component.ToolbarPrimaryHotkeyBackgroundColor == nil || component.ToolbarPrimaryHotkeyBackgroundColor.A != 0 || component.ToolbarPrimaryHotkeyBorderColor == nil || component.ToolbarPrimaryHotkeyBorderColor.A != 96 {
			t.Fatal("primary toolbar colors lost in core/editor adapters")
		}
	}
	var raw map[string]any
	if err := json.Unmarshal(input, &raw); err != nil {
		t.Fatal(err)
	}
	_, values := themeEditorForm(raw)
	for _, field := range []string{"ToolbarPrimaryFontColor", "ToolbarPrimaryHotkeyFontColor", "ToolbarPrimaryHotkeyBackgroundColor", "ToolbarPrimaryHotkeyBorderColor", "PreviewBackgroundColor", "PreviewBorderColor", "PreviewTagFontColor", "PreviewTagBackgroundColor", "PreviewTagBorderColor", "GlanceFontColor", "GlanceIconColor", "GlanceBackgroundColor", "GlanceHoverBackgroundColor", "AttentionFontColor", "AttentionIconColor", "AttentionBackgroundColor", "AttentionBorderColor", "AttentionHoverBackgroundColor", "AttentionHoverBorderColor", "ActionContainerDividerColor", "ToolbarHotkeyFontColor", "ToolbarHotkeyBackgroundColor", "ToolbarHotkeyBorderColor", "ActionItemHotkeyFontColor", "ActionItemHotkeyBackgroundColor", "ActionItemHotkeyBorderColor", "ActionItemActiveHotkeyFontColor", "ActionItemActiveHotkeyBackgroundColor", "ActionItemActiveHotkeyBorderColor", "ResultItemHoverBackgroundColor"} {
		if _, exists := values[field]; !exists {
			t.Fatalf("editor missing %s", field)
		}
		if themeEditorResolvedColors(raw, values)[field] == nil {
			t.Fatalf("missing inherited swatch %s", field)
		}
	}
}

// TestResultTailTheme checks the inherited colors and dimensions seen by both the picker and the list.
func TestResultTailTheme(t *testing.T) {
	const document = `{"SchemaVersion":2,"ThemeId":"tail","ThemeName":"Tail","BaseBackgroundColor":"#182020","BaseTextColor":"#E0F0E8","BaseAccentColor":"#70D6A6","ResultItemTailTextColor":"#12345680","ResultItemActiveTailTextColor":"#654321"}`
	var raw map[string]any
	if err := json.Unmarshal([]byte(document), &raw); err != nil {
		t.Fatal(err)
	}
	_, values := themeEditorForm(raw)
	fields := map[string]string{
		"ResultItemTailBackgroundColor": "#1234560D", "ResultItemActiveTailBackgroundColor": "#65432118",
		"ResultItemTailPaddingHorizontal": "7", "ResultItemTailPaddingVertical": "4", "ResultItemTailBorderRadius": "4",
	}
	resolved := themeEditorResolvedColors(raw, values)
	for key, want := range fields {
		if value, ok := values[key]; !ok || value != "" || themeMapString(resolved, key) != want {
			t.Errorf("%s = %q (present %v), effective %v, want missing override and %s", key, value, ok, resolved[key], want)
		}
	}
	values["ResultItemTailBackgroundColor"] = "transparent"
	values["ResultItemTailPaddingHorizontal"] = "0"
	values["ResultItemTailPaddingVertical"] = "0"
	values["ResultItemTailBorderRadius"] = "0"
	preview := themeEditorDraftPalette(raw, values).componentTheme()
	if preview.ResultTailBackground(preview.ResultTail, false).A != 0 || preview.ResultTailBackground(preview.SelectedTail, true).A != 24 {
		t.Fatal("a transparent normal background changed the inherited selection fill")
	}
	if m := preview.ResultTailMetrics(1); m.Height != 14 || m.HorizontalPadding != 0 || m.Radius != 0 {
		t.Fatalf("zero geometry reverted to defaults: %+v", m)
	}
	saved := mergeThemeEditorDraft(raw, values)
	if _, ok := saved["ResultItemActiveTailBackgroundColor"]; ok {
		t.Fatal("editor materialized the missing selection fill")
	}
	for key := range fields {
		values[key] = ""
	}
	cleared := mergeThemeEditorDraft(saved, values)
	for key := range fields {
		if _, ok := cleared[key]; ok {
			t.Fatalf("clearing %s did not restore inheritance", key)
		}
	}
}

// TestResultTailPlatformOverrides verifies that saving a resolved theme keeps the original variant rules.
func TestResultTailPlatformOverrides(t *testing.T) {
	const input = `{"SchemaVersion":2,"ThemeId":"tail","ThemeName":"Tail","BaseBackgroundColor":"#182020","BaseTextColor":"#E0F0E8","BaseAccentColor":"#70D6A6","ResultItemTailBackgroundColor":"#11223344","ResultItemTailPaddingHorizontal":6,"macos":{"ResultItemTailBackgroundColor":null,"ResultItemActiveTailBackgroundColor":"#ABCDEF10","ResultItemTailPaddingVertical":2,"ResultItemTailBorderRadius":5}}`
	var theme common.Theme
	if err := json.Unmarshal([]byte(input), &theme); err != nil {
		t.Fatal(err)
	}
	mac, err := theme.ResolveForTarget("macos", "")
	if err != nil {
		t.Fatal(err)
	}
	got := paletteForTheme(fromCoreTheme(mac)).componentTheme()
	if got.ResultTailBackground(got.ResultTail, false).A != 13 || got.ResultTailBackground(got.SelectedTail, true) != (ui.Color{R: 171, G: 205, B: 239, A: 16}) {
		t.Fatal("platform fill overrides lost")
	}
	if m := got.ResultTailMetrics(1); m.Height != 18 || m.HorizontalPadding != 6 || m.Radius != 5 {
		t.Fatalf("unexpected platform geometry: %+v", m)
	}
	saved, err := json.Marshal(mac)
	if err != nil {
		t.Fatal(err)
	}
	var restored common.Theme
	if err := json.Unmarshal(saved, &restored); err != nil {
		t.Fatal(err)
	}
	root := paletteForTheme(fromCoreTheme(restored)).componentTheme()
	if m := root.ResultTailMetrics(1); m.Height != 22 || m.Radius != 4 || m.HorizontalPadding != 6 || root.ResultTailBackground(root.ResultTail, false).A != 68 {
		t.Fatalf("saving flattened the override: %s", saved)
	}
}
