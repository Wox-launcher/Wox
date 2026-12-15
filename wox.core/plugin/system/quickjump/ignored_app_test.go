package quickjump

import (
	"testing"
	"wox/common/icons"
	"wox/setting/definition"
	"wox/util/window"
)

func TestQuickJumpPluginUsesDedicatedIcon(t *testing.T) {
	icon := (&QuickJumpPlugin{}).GetMetadata().Icon
	if icon != icons.Get(icons.PluginQuickJump).String() {
		t.Fatalf("plugin icon = %q, want dedicated quick jump icon", icon)
	}
}

func TestExplorerSettingsOmitLegacyTypeToSearchToggle(t *testing.T) {
	settings := (&QuickJumpPlugin{}).GetMetadata().SettingDefinitions
	var foundTypeToSearch *definition.PluginSettingValueCheckBox
	var foundDialogHint *definition.PluginSettingValueCheckBox
	for _, item := range settings {
		if item.Value == nil {
			continue
		}
		if item.Value.GetKey() == "enableTypeToSearch" {
			t.Fatal("legacy enableTypeToSearch key must not be reused")
		}
		checkbox, ok := item.Value.(*definition.PluginSettingValueCheckBox)
		if !ok {
			continue
		}
		if checkbox.Key == typeToSearchEnabledSettingKey {
			if item.IsPlatformSpecific || len(item.DisabledInPlatforms) != 0 {
				t.Fatalf("typeToSearchEnabled should be cross-platform: %+v", item)
			}
			foundTypeToSearch = checkbox
		}
		if checkbox.Key == showDialogSearchHintSettingKey {
			if item.IsPlatformSpecific || len(item.DisabledInPlatforms) != 0 {
				t.Fatalf("showDialogSearchHint should be cross-platform: %+v", item)
			}
			foundDialogHint = checkbox
		}
	}
	if foundTypeToSearch == nil {
		t.Fatal("typeToSearchEnabled setting is missing")
	}
	if foundTypeToSearch.DefaultValue != "true" ||
		foundTypeToSearch.Label != "i18n:plugin_quickjump_setting_type_to_search" ||
		foundTypeToSearch.Tooltip != "i18n:plugin_quickjump_setting_type_to_search_tooltip" {
		t.Fatalf("unexpected typeToSearchEnabled setting: %+v", foundTypeToSearch)
	}
	if foundDialogHint == nil {
		t.Fatal("showDialogSearchHint setting is missing")
	}
	if foundDialogHint.DefaultValue != "true" ||
		foundDialogHint.Label != "i18n:plugin_quickjump_setting_show_dialog_search_hint" ||
		foundDialogHint.Tooltip != "i18n:plugin_quickjump_setting_show_dialog_search_hint_tooltip" {
		t.Fatalf("unexpected showDialogSearchHint setting: %+v", foundDialogHint)
	}
}

func TestParseBoolSettingDefaultTrue(t *testing.T) {
	cases := []struct {
		raw  string
		want bool
	}{
		{raw: "", want: true},
		{raw: "  ", want: true},
		{raw: "true", want: true},
		{raw: "TRUE", want: true},
		{raw: "false", want: false},
		{raw: "FALSE", want: false},
		{raw: "invalid", want: true},
	}
	for _, tc := range cases {
		if got := parseBoolSettingDefaultTrue(tc.raw); got != tc.want {
			t.Fatalf("parseBoolSettingDefaultTrue(%q) = %v, want %v", tc.raw, got, tc.want)
		}
	}
}

func TestQuickJumpToggleDefaultsAndMonitorState(t *testing.T) {
	t.Cleanup(func() { setTypeToSearchEnabled(true) })

	q := &QuickJumpPlugin{}
	if !q.isTypeToSearchEnabled() {
		t.Fatal("type-to-search should default to enabled")
	}
	if !q.isShowDialogSearchHintEnabled() {
		t.Fatal("show dialog search hint should default to enabled")
	}
	if !isTypeToSearchEnabled() {
		t.Fatal("monitor type-to-search should default to enabled")
	}

	setTypeToSearchEnabled(false)
	if isTypeToSearchEnabled() {
		t.Fatal("monitor type-to-search should be disabled")
	}
	setTypeToSearchEnabled(true)
	if !isTypeToSearchEnabled() {
		t.Fatal("monitor type-to-search should be re-enabled")
	}
}

func TestQuickJumpPathsSettingIsPlatformSpecific(t *testing.T) {
	var found bool
	for _, item := range (&QuickJumpPlugin{}).GetMetadata().SettingDefinitions {
		value, ok := item.Value.(*definition.PluginSettingValueTable)
		if !ok || value.Key != quickJumpPathsSettingKey {
			continue
		}
		found = true
		if !item.IsPlatformSpecific {
			t.Fatal("quick jump paths must be platform specific")
		}
	}
	if !found {
		t.Fatal("quick jump paths setting is missing")
	}
}

func TestExplorerIgnoredApplicationsSettingUsesSharedAppPicker(t *testing.T) {
	settings := (&QuickJumpPlugin{}).GetMetadata().SettingDefinitions
	var ignoredAppsFound bool
	for _, item := range settings {
		value, ok := item.Value.(*definition.PluginSettingValueTable)
		if !ok || value.Key != ignoredApplicationsSettingKey {
			continue
		}
		ignoredAppsFound = true
		if !value.InlineTable || value.DefaultValue != "[]" || len(value.Columns) != 1 {
			t.Fatalf("ignored applications table = %+v", value)
		}
		if value.Columns[0].Type != definition.PluginSettingValueTableColumnTypeApp {
			t.Fatalf("ignored applications column type = %q, want app", value.Columns[0].Type)
		}
		if !item.IsPlatformSpecific {
			t.Fatal("ignored applications must be platform specific")
		}
	}
	if !ignoredAppsFound {
		t.Fatal("ignored applications setting is missing")
	}
}

func TestIgnoredExplorerApplicationMatching(t *testing.T) {
	rows, err := parseIgnoredExplorerApplications(`[{"App":{"Name":"TextEdit","Identity":"com.apple.TextEdit","Path":"/System/Applications/TextEdit.app"}}]`)
	if err != nil {
		t.Fatalf("parse ignored applications: %v", err)
	}
	if !isIgnoredExplorerApplication(rows, " COM.APPLE.TEXTEDIT ") {
		t.Fatal("expected identity to match case-insensitively")
	}
	if isIgnoredExplorerApplication(rows, "com.apple.Safari") {
		t.Fatal("unexpected identity match")
	}
}

func TestParseIgnoredExplorerApplicationsRejectsMalformedJSON(t *testing.T) {
	if _, err := parseIgnoredExplorerApplications("["); err == nil {
		t.Fatal("expected malformed setting to fail")
	}
}

func TestIgnoredApplicationPidFailClosed(t *testing.T) {
	plugin := &QuickJumpPlugin{}
	plugin.ignoredApps.failClosed = true
	if !plugin.isIgnoredApplicationPid(1) {
		t.Fatal("corrupt ignore list must fail closed")
	}

	plugin.ignoredApps.failClosed = false
	if plugin.isIgnoredApplicationPid(1) {
		t.Fatal("empty ignore list should not ignore")
	}
}

func TestParseIgnoredExplorerApplicationsTreatsEmptyAsNone(t *testing.T) {
	rows, err := parseIgnoredExplorerApplications("   ")
	if err != nil {
		t.Fatalf("empty setting should parse: %v", err)
	}
	if len(rows) != 0 {
		t.Fatalf("empty setting rows = %+v", rows)
	}
}

func TestIsMonitoredAppIgnoredUsesInstalledChecker(t *testing.T) {
	t.Cleanup(func() { setIgnoreMonitoredApp(nil) })

	if isMonitoredAppIgnored() {
		t.Fatal("empty checker should not ignore")
	}

	called := false
	setIgnoreMonitoredApp(func(pid int) bool {
		called = true
		return pid > 0
	})
	ignored := isMonitoredAppIgnored()
	if window.GetActiveWindowPid() <= 0 {
		if called || ignored {
			t.Fatal("missing foreground pid should not consult checker")
		}
		return
	}
	if !called || !ignored {
		t.Fatal("expected foreground pid to be ignored")
	}

	setIgnoreMonitoredApp(func(int) bool { return false })
	if isMonitoredAppIgnored() {
		t.Fatal("checker that rejects all pids should not ignore")
	}
}
