package system

import (
	"testing"
	"wox/common"
	"wox/plugin"
	"wox/util"
)

// Verify filters compose across the local catalog and store, including mixed artwork.
func TestThemeQueryFilters(t *testing.T) {
	local := common.Theme{Version: "1.0.0", Surfaces: common.ThemeSurfaces{string(common.ThemeRegionApp): {
		Background: &common.ThemeSurfaceImage{Source: "tile.png"}, WoxView: &common.ThemeViewLayers{},
	}}}
	motion := common.Theme{V3: &common.ThemeV3{Motion: &common.ThemeMotion{Clips: map[string]common.MotionClip{"test": {}}}}}
	if !newThemeQueryFilter(map[string]string{themeTypeKey: "dynamic"}, true).matchesInstalled(motion, "") || (themeQueryFilter{kind: themeStandard}).matchesInstalled(motion, "") {
		t.Fatal("motion-only theme misclassified")
	}
	store := common.StoreThemeManifest{ImageTheme: true, DynamicTheme: true}
	for _, tc := range []struct {
		kind, source, status string
		local, store         bool
	}{
		{"all", "all", "all", true, true},
		{"standard", "", "", false, false},
		{"image", "third-party", "", true, true},
		{"dynamic", "", "installed", true, false},
		{"dynamic", "", "uninstalled", false, true},
		{"image", "system", "uninstalled", false, false},
		{"", "", "upgradable", true, false},
		{"auto", "", "", false, false},
	} {
		filter := newThemeQueryFilter(map[string]string{themeTypeKey: tc.kind, themeSourceKey: tc.source, themeStatusKey: tc.status}, true)
		if filter.matchesInstalled(local, "1.1.0") != tc.local || filter.matchesStore(store) != tc.store {
			t.Errorf("unexpected matches for %+v", tc)
		}
	}
	if (themeQueryFilter{status: themeUpgradable}).matchesInstalled(local, "1.0.0") {
		t.Fatal("matching versions should not count as updates")
	}
	auto := common.Theme{IsSystem: true, IsAutoAppearance: true}
	if !(themeQueryFilter{kind: themeAuto, source: themeSystem}).matchesInstalled(auto, "") || (themeQueryFilter{kind: themeStandard}).matchesInstalled(auto, "") {
		t.Fatal("system auto theme should match Auto only")
	}
	offline := newThemeQueryFilter(map[string]string{themeStatusKey: "uninstalled", themeTypeKey: "standard"}, false)
	if !offline.matchesInstalled(common.Theme{}, "") || offline.matchesInstalled(local, "") {
		t.Fatal("offline search should ignore only the unavailable status filter")
	}
}

// Refinements stay query-scoped and each has a distinct platform shortcut.
func TestThemeQueryRefinements(t *testing.T) {
	fields := themeQueryRefinements(true)
	if len(fields) != 3 || len(themeQueryRefinements(false)) != 2 {
		t.Fatal("unexpected theme filters")
	}
	for i, key := range []string{"t", "shift+s", "s"} {
		f := fields[i]
		if f.Hotkey != util.PrimaryHotkey(key) || f.Persist || f.Type != plugin.QueryRefinementTypeSingleSelect || len(f.DefaultValue) != 1 || f.DefaultValue[0] != "all" || f.Options[0].Value != "all" {
			t.Errorf("invalid refinement %s", f.Id)
		}
	}
}
