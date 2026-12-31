package system

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"wox/common"
	"wox/common/icons"
	"wox/plugin"
)

// Local results must work without a store manifest or loaded image bytes.
func TestInstalledThemeArtworkBadges(t *testing.T) {
	const document = `{"SchemaVersion":2,"ThemeId":"sample","ThemeName":"Sample","MinWoxVersion":"2.5.5","BaseBackgroundColor":"#123456","BaseTextColor":"#FFFFFF","BaseAccentColor":"#AAFFEE","Surfaces":`
	const v3 = `{"SchemaVersion":3,"ThemeId":"sample","ThemeName":"Sample","MinWoxVersion":"2.5.5","Base":{"BackgroundColor":"#123456","TextColor":"#FFFFFF","AccentColor":"#AAFFEE"},"Surfaces":`
	const view = `{"Toolbar":{"WoxView":{"Foreground":{"View":{"version":1,"root":`
	const path = `{"type":"path","props":{"path":[{"op":"M","values":[0,0]},{"op":"L","values":[1,0]},{"op":"L","values":[1,1]},{"op":"Z"}]}}`
	const tile = `{"type":"image","props":{"source":{"imageType":"asset","imageData":"tile.png"}}}`
	ctx := context.Background()
	imageBadge := plugin.QueryResultTail{Type: plugin.QueryResultTailTypeImage, Image: icons.Get(icons.ThemeImage), Tooltip: "i18n:ui_setting_theme_image_memory"}
	dynamicBadge := plugin.QueryResultTail{Type: plugin.QueryResultTailTypeImage, Image: icons.Get(icons.ThemeDynamic), Tooltip: "i18n:plugin_theme_dynamic_memory_hint"}
	systemBadge := plugin.QueryResultTail{Type: plugin.QueryResultTailTypeImage, Image: icons.Get(icons.PluginSystem), Tooltip: "i18n:ui_setting_theme_system_tooltip"}
	for _, tc := range []struct {
		name, surfaces, description string
		system                      bool
		tails                       []plugin.QueryResultTail
	}{
		{"plain", `{}`, "Simple", false, nil},
		{"system", `{}`, "Built in", true, []plugin.QueryResultTail{systemBadge}},
		{"image", `{"App":{"Background":{"Source":"tile.png","Mode":"stretch"}}}`, "", false, []plugin.QueryResultTail{imageBadge}},
		{"system dynamic theme", view + path + `}}}}}`, "Vector", true, []plugin.QueryResultTail{dynamicBadge, systemBadge}},
		{"mixed", view + tile + `}}}}}`, "Both", false, []plugin.QueryResultTail{imageBadge, dynamicBadge}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prefix := document
			if strings.HasPrefix(tc.surfaces, view) {
				prefix = v3
			}
			theme, err := common.ParseThemeDocument([]byte(prefix+tc.surfaces+"}"), "2.5.5")
			if err != nil {
				t.Fatal(err)
			}
			theme.IsSystem, theme.Description = tc.system, tc.description
			result := installedThemeResult(ctx, nil, theme, nil)
			if result.SubTitle != tc.description {
				t.Errorf("subtitle = %q, want original description %q", result.SubTitle, tc.description)
			}
			if !reflect.DeepEqual(result.Tails, tc.tails) {
				t.Errorf("unexpected theme icons or tooltips: got %d tails, want %d", len(result.Tails), len(tc.tails))
			}
		})
	}
}

func TestInstalledThemeListGroupOrdersSystemBelowCurrent(t *testing.T) {
	currentGroup, currentScore := installedThemeListGroup(true, true, "current", "system", "available")
	if currentGroup != "current" || currentScore != 100 {
		t.Fatalf("current system theme: group=%q score=%d", currentGroup, currentScore)
	}

	systemGroup, systemScore := installedThemeListGroup(false, true, "current", "system", "available")
	if systemGroup != "system" || systemScore != 75 {
		t.Fatalf("other system theme: group=%q score=%d", systemGroup, systemScore)
	}

	availableGroup, availableScore := installedThemeListGroup(false, false, "current", "system", "available")
	if availableGroup != "available" || availableScore != 50 {
		t.Fatalf("user theme: group=%q score=%d", availableGroup, availableScore)
	}

	if !(currentScore > systemScore && systemScore > availableScore) {
		t.Fatalf("group order scores: current=%d system=%d available=%d", currentScore, systemScore, availableScore)
	}
}

func TestThemeResultIconReusesSettingsSwatch(t *testing.T) {
	regular := common.Theme{
		ThemeId:                         "dark",
		AppBackgroundColor:              "#112233",
		QueryBoxBackgroundColor:         "#445566",
		ResultItemActiveBackgroundColor: "#778899",
	}
	icon := themeResultIcon(regular, nil)
	if icon.ImageType != common.WoxImageTypeSvg || !strings.Contains(icon.ImageData, `rx="8"`) {
		t.Fatalf("regular icon = %+v, want the Settings rounded swatch", icon)
	}

	auto := common.Theme{ThemeId: "auto", IsAutoAppearance: true, LightThemeId: "light", DarkThemeId: "dark"}
	light := common.Theme{ThemeId: "light", AppBackgroundColor: "#F5F5F5"}
	icon = themeResultIcon(auto, []common.Theme{light, regular})
	if !strings.Contains(icon.ImageData, `id="theme-auto-swatch"`) || !strings.Contains(icon.ImageData, `fill="#F5F5F5"`) || !strings.Contains(icon.ImageData, `fill="#112233"`) {
		t.Fatalf("auto icon = %s, want the Settings diagonal catalog swatch", icon.ImageData)
	}
}
