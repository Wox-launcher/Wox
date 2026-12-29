package launcher

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"wox/common"
	"wox/ui/launcher/component"
)

// TestBuiltinThemesPreserveLegacyStyles preserves legacy styles except for intentional theme updates.
func TestBuiltinThemesPreserveLegacyStyles(t *testing.T) {
	for _, name := range []string{"auto", "dark", "light", "glass"} {
		data, err := os.ReadFile("../../resource/themes/" + name + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var theme common.Theme
		if err := json.Unmarshal(data, &theme); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		version, minimum := 3, ""
		if name == "auto" {
			version, minimum = 2, "2.4.3"
		}
		if theme.SchemaVersion != version || !theme.HasAuthoredStyles() || theme.MinWoxVersion != minimum {
			t.Fatalf("%s has wrong schema or version floor", name)
		}
		oldData, err := os.ReadFile("../../common/testdata/theme_v1/" + name + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var old common.Theme
		if err := json.Unmarshal(oldData, &old); err != nil {
			t.Fatal(err)
		}
		if name == "auto" {
			if !theme.IsAutoAppearance || theme.LightThemeId != old.LightThemeId || theme.DarkThemeId != old.DarkThemeId {
				t.Fatal("auto appearance routing changed")
			}
			continue
		}
		for _, target := range [][2]string{{"windows", ""}, {"windows", "win10"}, {"macos", ""}, {"linux", ""}, {"linux", "hyprland"}} {
			before, err := old.ResolveForTarget(target[0], target[1])
			if err != nil {
				t.Fatal(err)
			}
			after, err := theme.ResolveForTarget(target[0], target[1])
			if err != nil {
				t.Fatal(err)
			}
			expected := fromCoreTheme(before)
			wantIndicator := paletteForTheme(expected).componentTheme().ResultIndicator()
			if name == "light" || name == "dark" {
				applyDefaultThemeExpectations(&expected, name, target[0], target[1])
				accent, ok := decodeThemeColor(expected.QueryBoxCursorColor)
				if !ok {
					t.Fatal("invalid expected accent")
				}
				wantIndicator = component.ResultIndicatorStyle{
					Width: 3, Left: 2, Top: 12, Bottom: 12, Radius: 2, Color: accent,
				}
			}
			newIndicator := paletteForTheme(fromCoreTheme(after)).componentTheme().ResultIndicator()
			if wantIndicator != newIndicator {
				t.Fatalf("%s/%v: indicator = %+v, want %+v", name, target, newIndicator, wantIndicator)
			}
			// Built-in themes now use symmetric result gutters instead of the legacy spacing.
			expected.ResultContainerPaddingTop = 8
			expected.ResultContainerPaddingBottom = 8
			radius := 4
			expected.PreviewTagBorderRadius = &radius
			tailRadius, horizontal, vertical := 5, 6, 2
			expected.ResultItemTailBorderRadius = &tailRadius
			expected.ResultItemTailPaddingHorizontal = &horizontal
			expected.ResultItemTailPaddingVertical = &vertical
			if name == "glass" {
				if target[0] == "macos" {
					expected.AppBackgroundColor = "#16161A94"
				}
				expected.ResultItemBorderRadius = 10
				expected.ResultItemActiveBackgroundColor = "#FFFFFF16"
				expected.ToolbarHotkeyBackgroundColor = "#FFFFFF09"
				expected.ToolbarHotkeyBorderColor = "#A3A3A326"
				expected.ToolbarPrimaryHotkeyBackgroundColor = expected.ToolbarHotkeyBackgroundColor
				expected.ToolbarPrimaryHotkeyBorderColor = expected.ToolbarHotkeyBorderColor
				width := 0
				expected.ToolbarBorderWidth = &width
			}
			if target[0] == "linux" && (target[1] == "" || name == "glass") {
				// Glass keeps its rounded outline on Hyprland now that Linux blur follows it.
				radius := 8
				expected.AppWindowChrome = true
				expected.AppBorderRadius = &radius
			}
			left, right := reflect.ValueOf(expected), reflect.ValueOf(fromCoreTheme(after))
			for i := 0; i < left.NumField(); i++ {
				field := left.Type().Field(i).Name
				if field == "V3" || strings.HasPrefix(field, "ResultItemActiveIndicator") || strings.HasPrefix(field, "ResultItemActiveBorderLeft") {
					continue
				}
				if left.Field(i).Kind() == reflect.String && left.Field(i).String() == "" {
					continue
				}
				if strings.HasSuffix(field, "Color") {
					expected := left.Field(i).String()
					// Compact metadata tags replace the old outlined pills.
					if name == "light" {
						switch field {
						case "PreviewTagFontColor":
							expected = "#454545CC"
						case "PreviewTagBackgroundColor":
							expected = "#0000000D"
						case "PreviewTagBorderColor":
							expected = "#00000000"
						}
					} else if name == "dark" {
						switch field {
						case "PreviewTagFontColor":
							expected = "#E2E8F0CC"
						case "PreviewTagBackgroundColor":
							expected = "#FFFFFF0D"
						case "PreviewTagBorderColor":
							expected = "#FFFFFF00"
						}
					}
					// Glass material and selection updates supersede the legacy fixture.
					if name == "glass" && field == "ToolbarBackgroundColor" {
						expected = "#16161A04"
						if target[0] == "windows" {
							expected = "#12121604"
						} else if target[0] == "linux" {
							expected = "#0D0D0DA5"
							if target[1] == "hyprland" {
								expected = "#15151AB3"
							}
						}
					}
					if name == "glass" && field == "ActionContainerBackgroundColor" {
						expected = "#1A1A1A3E"
						if target[0] == "linux" {
							expected = "#131518B2"
						}
					}
					if name == "glass" && field == "ToolbarFontColor" {
						expected = "#A3A3A3FF"
					}
					want, ok := decodeThemeColor(expected)
					got, valid := decodeThemeColor(right.Field(i).String())
					if !ok || !valid || want != got {
						t.Errorf("%s/%v: %s = %q, want %q", name, target, field, right.Field(i).String(), expected)
					}
				} else if !reflect.DeepEqual(left.Field(i).Interface(), right.Field(i).Interface()) {
					t.Errorf("%s/%v: %s = %v, want %v", name, target, field, right.Field(i).Interface(), left.Field(i).Interface())
				}
			}
		}
	}
}

// Light and Dark share geometry and interaction states, with different contrast on each surface.
func applyDefaultThemeExpectations(expected *themeData, name, platform, variant string) {
	background, alpha := "#F9FBFF", "E8"
	text, secondary, active := "#202124", "#596273FF", "#202124FF"
	accent, selection := "#3478F6", "#3478F61A"
	if name == "dark" {
		background, alpha = "#1B1E25", "E0"
		text, secondary, active = "#F1F4F9", "#A5ADBCFF", "#FFFFFFFF"
		accent, selection = "#659FFF", "#659FFF2E"
		expected.ResultItemActiveSubTitleColor = "#C5D4EBFF"
		expected.ResultItemActiveTailTextColor = "#C0DBFFFF"
		expected.ResultItemActiveTailBackgroundColor = "#659FFF24"
		expected.ResultItemHoverBackgroundColor = "#659FFF16"
		expected.QueryBoxTextSelectionBackgroundColor = "#315A96FF"
		expected.ActionQueryBoxBackgroundColor = "#FFFFFF0D"
		expected.ActionContainerBackgroundColor = "#242831C9"
		if platform == "windows" || platform == "linux" {
			expected.ActionContainerBackgroundColor = "#242831E5"
		}
		expected.WidgetBackgroundColor = expected.ActionContainerBackgroundColor
	} else {
		expected.ResultItemActiveSubTitleColor = "#424E63FF"
		expected.ResultItemActiveTailTextColor = "#1553A5FF"
		expected.ResultItemActiveTailBackgroundColor = selection
		expected.ResultItemHoverBackgroundColor = "#3478F60D"
		expected.QueryBoxTextSelectionBackgroundColor = "#BCD6FFFF"
		expected.ActionQueryBoxBackgroundColor = "#2021240A"
	}
	switch {
	case platform == "windows" && variant == "win10":
		alpha = "BF"
	case platform == "linux" && variant == "hyprland":
		alpha = "F9"
	case platform == "linux":
		alpha = "FF"
	}
	title := text + "FF"
	expected.AppBackgroundColor = background + alpha
	expected.ResultItemBorderRadius = 8
	expected.ResultItemPaddingLeft, expected.ResultItemPaddingRight = 8, 8
	expected.ResultItemTitleColor, expected.ResultItemSubTitleColor = title, secondary
	expected.ResultItemTailTextColor = secondary
	expected.ResultItemActiveBackgroundColor = selection
	expected.ResultItemActiveTitleColor = active
	expected.QueryBoxBackgroundColor = "#FFFFFF00"
	expected.QueryBoxCursorColor = accent + "FF"
	expected.QueryBoxFontColor, expected.QueryBoxTextSelectionColor = title, active
	expected.ActionItemBorderRadius = new(8)
	expected.ActionContainerHeaderFontColor = secondary
	expected.ActionItemActiveBackgroundColor = selection
	expected.ActionItemActiveFontColor, expected.ActionItemFontColor = active, title
	expected.ActionQueryBoxFontColor = title
	expected.ActionItemActiveHotkeyFontColor, expected.ActionItemActiveHotkeyBorderColor = active, accent+"66"
	expected.PreviewFontColor = title
	expected.PreviewPropertyTitleColor, expected.PreviewPropertyContentColor = secondary, title
	expected.GlanceFontColor, expected.GlanceIconColor = text+"E6", text+"A6"
	expected.ToolbarBackgroundColor, expected.ToolbarBorderColor = background+"04", text+"14"
	expected.ToolbarPrimaryFontColor, expected.ToolbarPrimaryHotkeyFontColor = active, active
	expected.ToolbarHotkeyBackgroundColor = text + "06"
	expected.ToolbarPrimaryHotkeyBackgroundColor = expected.ToolbarHotkeyBackgroundColor
}

// TestBuiltinResultTailStyle keeps compact geometry opt-in across all bundled palettes.
func TestBuiltinResultTailStyle(t *testing.T) {
	for _, name := range []string{"light", "dark", "glass", "jade"} {
		data, err := os.ReadFile("../../resource/themes/" + name + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var theme common.Theme
		if err := json.Unmarshal(data, &theme); err != nil {
			t.Fatal(err)
		}
		for _, platform := range []string{"macos", "linux", "windows"} {
			resolved, err := theme.ResolveForTarget(platform, "")
			if err != nil {
				t.Fatal(err)
			}
			got := paletteForTheme(fromCoreTheme(resolved)).componentTheme()
			m := got.ResultTailMetrics(1)
			if m.Height != 18 || m.Radius != 5 || m.HorizontalPadding != 6 || got.ResultItemTailBackgroundColor == nil || got.ResultItemActiveTailBackgroundColor == nil {
				t.Errorf("%s/%s: missing compact tail styling", name, platform)
			}
		}
	}
}
