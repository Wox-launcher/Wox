package launcher

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"wox/common/icons"
	widgetmodel "wox/common/widget"
	woxplugin "wox/plugin"
	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// Both catalogs count visible plugins, excluding section headings and filtered rows.
func TestPluginSearchPlaceholderUsesFilteredCount(t *testing.T) {
	app := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer app.cancel()
	app.language.translations = map[string]string{
		"ui_search_plugins":     "Search %d plugins",
		"ui_search_plugins_one": "Search %d plugin",
	}
	for _, store := range []bool{false, true} {
		snapshot := settingsSnapshot{plugins: pluginSettingsSnapshot{
			PluginsStore: store,
			Plugins: []pluginSettingsPlugin{
				{ID: "a", Name: "First", Runtime: "nodejs"},
				{ID: "b", Name: "Second", Runtime: "python"},
			},
		}}
		for _, tc := range []struct{ runtime, want string }{
			{pluginFilterAll, "Search 2 plugins"},
			{pluginFilterRuntimePython, "Search 1 plugin"},
			{pluginFilterRuntimeWasm, "Search 0 plugins"},
		} {
			snapshot.plugins.PluginFilters.runtime = tc.runtime
			props := app.pluginSettings.pluginListProps(snapshot, 260, 600, 1)
			assert.Equal(t, tc.want, props.Placeholder, "store=%t runtime=%s", store, tc.runtime)
		}
	}
}

func TestPluginListEntriesGroupInstalledAndStoreCatalogs(t *testing.T) {
	app := bindTestApp(&App{
		language: languageCatalog{
			translations: map[string]string{
				"ui_update":                          "Update",
				"ui_disabled":                        "Disabled",
				"ui_setting_plugin_section_enabled":  "Enabled",
				"ui_setting_plugin_section_disabled": "Disabled",
				"ui_plugin_store_wox":                "Wox Store",
			},
		},
	})
	installed := app.pluginSettings.pluginListEntries(settingsSnapshot{
		plugins: pluginSettingsSnapshot{
			Plugins: []pluginSettingsPlugin{
				{ID: "off", Name: "Off", Version: "1.0.0", Author: "A", IsDisable: true, IsUpgradable: true},
				{ID: "on", Name: "On", Version: "2.0.0", Author: "B"},
			},
			PluginSelected: 1,
		},
	}, []filteredPlugin{
		{index: 0, plugin: pluginSettingsPlugin{ID: "off", Name: "Off", Version: "1.0.0", Author: "A", IsDisable: true, IsUpgradable: true}},
		{index: 1, plugin: pluginSettingsPlugin{ID: "on", Name: "On", Version: "2.0.0", Author: "B"}},
	}, 1)
	if len(installed) != 4 {
		t.Fatalf("installed entries = %d, want 4", len(installed))
	}
	if installed[0].Header != "Enabled" || installed[0].ID != pluginSectionEnabled {
		t.Fatalf("enabled header = %#v", installed[0])
	}
	if installed[1].Item.ID != "on" || !installed[1].Item.Selected || installed[1].Item.Disabled || installed[1].Item.Status != "2.0.0  B" {
		t.Fatalf("enabled plugin = %#v", installed[1].Item)
	}
	if installed[2].Header != "Disabled" || installed[2].ID != pluginSectionDisabled {
		t.Fatalf("disabled header = %#v", installed[2])
	}
	if installed[3].Item.ID != "off" || !installed[3].Item.Disabled || installed[3].Item.Status != "Update  1.0.0  A" || strings.Contains(installed[3].Item.Status, "Disabled") {
		t.Fatalf("disabled status = %q, want Update prefix without Disabled", installed[3].Item.Status)
	}

	store := app.pluginSettings.pluginListEntries(settingsSnapshot{
		plugins: pluginSettingsSnapshot{
			PluginsStore: true,
			Plugins: []pluginSettingsPlugin{
				{ID: "flow-b", Name: "Beta", Version: "1.0.0", Author: "A", Store: "flow"},
				{ID: "wox-z", Name: "Zinc", Version: "2.0.0", Author: "B", Store: "wox"},
				{ID: "flow-a", Name: "Alpine", Version: "1.0.0", Author: "C", Store: "flow", IsDisable: true},
				{ID: "wox-a", Name: "Alpha", Version: "1.0.0", Author: "D"},
			},
		},
	}, []filteredPlugin{
		{index: 0, plugin: pluginSettingsPlugin{ID: "flow-b", Name: "Beta", Version: "1.0.0", Author: "A", Store: "flow"}},
		{index: 1, plugin: pluginSettingsPlugin{ID: "wox-z", Name: "Zinc", Version: "2.0.0", Author: "B", Store: "wox"}},
		{index: 2, plugin: pluginSettingsPlugin{ID: "flow-a", Name: "Alpine", Version: "1.0.0", Author: "C", Store: "flow", IsDisable: true}},
		{index: 3, plugin: pluginSettingsPlugin{ID: "wox-a", Name: "Alpha", Version: "1.0.0", Author: "D"}},
	}, 1)
	if len(store) != 6 {
		t.Fatalf("store entries = %d, want 2 headers and 4 plugins", len(store))
	}
	if store[0].Header != "Wox Store" || store[0].ID != "wox" || !store[0].HasHeaderIcon {
		t.Fatalf("wox header = %#v", store[0])
	}
	if store[1].Item.ID != "wox-a" || store[2].Item.ID != "wox-z" {
		t.Fatalf("wox plugins = %s %s", store[1].Item.ID, store[2].Item.ID)
	}
	if store[3].Header != "Flow Store" || store[3].ID != "flow" || !store[3].HasHeaderIcon {
		t.Fatalf("flow header = %#v", store[3])
	}
	if store[4].Item.ID != "flow-a" || store[4].Item.Status != "C" || strings.Contains(store[4].Item.Status, "Disabled") {
		t.Fatalf("flow status = %#v", store[4].Item)
	}
	if store[5].Item.ID != "flow-b" {
		t.Fatalf("flow plugins = %s", store[5].Item.ID)
	}
	if installed[1].Item.Icon != nil || store[1].Item.Icon != nil {
		t.Fatal("catalog rows must leave icons unresolved until the row is built")
	}
}

func TestPluginListEntriesOmitHeaderWhenOneStoreRemains(t *testing.T) {
	app := bindTestApp(&App{language: languageCatalog{translations: map[string]string{"ui_plugin_store_wox": "Wox Store"}}})
	entries := app.pluginSettings.pluginListEntries(settingsSnapshot{
		plugins: pluginSettingsSnapshot{PluginsStore: true},
	}, []filteredPlugin{
		{index: 0, plugin: pluginSettingsPlugin{ID: "wox-z", Name: "Zinc", Store: "wox"}},
		{index: 1, plugin: pluginSettingsPlugin{ID: "wox-a", Name: "Alpha"}},
	}, 1)
	if len(entries) != 2 || entries[0].Header != "" || entries[1].Header != "" {
		t.Fatalf("single-store entries = %#v, want plugin rows without a header", entries)
	}
	if entries[0].Item.ID != "wox-a" || entries[1].Item.ID != "wox-z" {
		t.Fatalf("single-store order = %s %s", entries[0].Item.ID, entries[1].Item.ID)
	}
}

func TestPluginListEntriesOmitScriptBadge(t *testing.T) {
	app := bindTestApp(&App{
		language: languageCatalog{
			translations: map[string]string{
				"ui_setting_plugin_script_tag": "Script",
				"ui_setting_plugin_system_tag": "System",
			},
		},
	})
	for _, store := range []bool{false, true} {
		entries := app.pluginSettings.pluginListEntries(settingsSnapshot{plugins: pluginSettingsSnapshot{PluginsStore: store}}, []filteredPlugin{
			{plugin: pluginSettingsPlugin{ID: "script", Runtime: "Script"}},
			{plugin: pluginSettingsPlugin{ID: "system", IsSystem: true}},
		}, 1)
		badges := map[string]string{}
		systemIcons := map[string]bool{}
		for _, entry := range entries {
			if entry.Header == "" {
				badges[entry.ID] = entry.Item.Badge
				systemIcons[entry.ID] = entry.Item.ShowSystemIcon
			}
		}
		// System plugins are identified by a trailing icon rather than a text badge.
		assert.Equal(t, map[string]string{"script": "", "system": ""}, badges)
		assert.Equal(t, map[string]bool{"script": false, "system": true}, systemIcons)
	}
}

func TestInstalledPluginDetailsOmitProcessTelemetryAndKeepProcessControlsSeparate(t *testing.T) {
	app := bindTestApp(&App{
		language: languageCatalog{
			translations: map[string]string{
				"ui_plugin_uninstall": "Uninstall",
				"ui_plugin_disable":   "Disable",
			},
		},
	})
	plugin := pluginSettingsPlugin{
		ID:          "ai-quota",
		Name:        "Limits Demo",
		Description: "Check quotas",
		IsInstalled: true,
		Process: &woxplugin.ProcessSnapshot{
			State:       woxplugin.ProcessBackground,
			PID:         90398,
			MemoryBytes: 29 << 20,
			PeakBytes:   33 << 20,
			CPUPercent:  0.1,
		},
	}
	entries := app.pluginSettings.pluginListEntries(settingsSnapshot{}, []filteredPlugin{{plugin: plugin}}, 1)
	if len(entries) != 2 || entries[1].Item.Badge != "" {
		t.Fatalf("installed list badge = %q, want empty", entries[1].Item.Badge)
	}
	for _, action := range app.pluginSettings.pluginManagementActions(settingsSnapshot{}, plugin) {
		if action.ID == "plugin-process-stop" || action.ID == "plugin-process-restart" {
			t.Fatalf("unexpected process control in detail header: %s", action.ID)
		}
	}
	meta := app.pluginSettings.pluginMetadataProps(plugin, "description")
	if meta.Description != "Check quotas" {
		t.Fatalf("description = %q, want plain metadata description", meta.Description)
	}
	onDemandDefs := pluginSettingsFormDefinitions(plugin)
	var keys []string
	for _, d := range onDemandDefs {
		keys = append(keys, d.Value.Key)
	}
	assert.Equal(t, []string{"TriggerKeywords", "wox.lifecycle.background"}, keys)
	assert.Equal(t, "i18n:ui_plugin_process_keep_resident", onDemandDefs[1].Value.Label)
	assert.Equal(t, "i18n:ui_plugin_process_keep_resident_tooltip", onDemandDefs[1].Value.Tooltip)

	scheduled := plugin
	scheduled.Process = &woxplugin.ProcessSnapshot{Mode: woxplugin.LifecycleScheduled, Reason: "Refresh feeds"}
	scheduledDefs := pluginSettingsFormDefinitions(scheduled)
	keys = nil
	for _, d := range scheduledDefs {
		keys = append(keys, d.Value.Key)
	}
	assert.Equal(t, []string{"TriggerKeywords", "wox.lifecycle.scheduled", "wox.lifecycle.background"}, keys)
	assert.Equal(t, "i18n:ui_plugin_process_allow_scheduled", scheduledDefs[1].Value.Label)
	assert.Equal(t, "Refresh feeds", scheduledDefs[1].Value.Tooltip)
	assert.Equal(t, "i18n:ui_plugin_process_keep_resident", scheduledDefs[2].Value.Label)

	bg := plugin
	bg.Process = &woxplugin.ProcessSnapshot{Mode: woxplugin.LifecycleBackground, Reason: "Listen for clipboard"}
	bgDefs := pluginSettingsFormDefinitions(bg)
	assert.Len(t, bgDefs, 2)
	assert.Equal(t, "wox.lifecycle.background", bgDefs[1].Value.Key)
	assert.Equal(t, "i18n:ui_plugin_process_allow_background", bgDefs[1].Value.Label)
	assert.Equal(t, "Listen for clipboard", bgDefs[1].Value.Tooltip)
}

// The built-in label follows plugin origin even when the native runtime is omitted.
func TestPluginDetailSystemBadgeAndTooltip(t *testing.T) {
	app := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer app.cancel()
	app.language.translations = map[string]string{
		"ui_plugin_privacy_builtin":      "Built-in plugin",
		"ui_plugin_system_badge_tooltip": "Updated with Wox",
		"ui_plugin_filter_runtime":       "Runtime",
		"ui_about_docs":                  "Docs",
	}
	c := app.pluginSettings
	icon := &woxui.Image{Width: 32, Height: 32}
	c.imageForSurface = func(source woxImage, size int, _ woxui.Color) *woxui.Image {
		if source == fromCoreImage(icons.Get(icons.PluginSystem)) {
			assert.Equal(t, 32, size)
			return icon
		}
		return nil
	}
	anchor := woxui.Rect{X: 20, Y: 30, Width: 100, Height: 32}
	var visible bool
	var tooltip string
	c.setSettingChoiceTooltip = func(inside bool, text string, bounds woxui.Rect) {
		visible, tooltip = inside, text
		assert.Equal(t, anchor, bounds)
	}
	for _, runtime := range []string{"go", ""} {
		item := pluginSettingsPlugin{IsSystem: true, IsInstalled: true, Runtime: runtime, Website: "https://www.woxlauncher.com/guide/plugins/system/chat.html"}
		detail := c.pluginStoreDetailProps(settingsSnapshot{}, item, 575, 2)
		assert.Equal(t, "Built-in plugin", detail.Runtime)
		assert.Same(t, icon, detail.RuntimeIcon)
		assert.Equal(t, "Docs", detail.WebsiteChipLabel)
		assert.Empty(t, detail.UnsandboxedLabel)
		if detail.OnRuntimeHover == nil {
			t.Fatal("missing system plugin tooltip")
		}
		detail.OnRuntimeHover(true, anchor)
		assert.True(t, visible)
		assert.Equal(t, "Updated with Wox", tooltip)
		detail.OnRuntimeHover(false, anchor)
		assert.False(t, visible)
	}
	for runtime, want := range map[string]string{"go": "", "nodejs": "Wox Node.js", "python": "Wox Python", "wasm": "Wox WASM"} {
		detail := c.pluginStoreDetailProps(settingsSnapshot{}, pluginSettingsPlugin{Runtime: runtime}, 575, 2)
		assert.Equal(t, want, detail.Runtime)
		assert.NotSame(t, icon, detail.RuntimeIcon)
		if want == "" {
			assert.Nil(t, detail.OnRuntimeHover)
			continue
		}
		if detail.OnRuntimeHover == nil {
			t.Fatalf("missing %s runtime tooltip", runtime)
		}
		detail.OnRuntimeHover(true, anchor)
		assert.Equal(t, "Runtime: "+want, tooltip)
	}
}

func TestPluginRuntimeLabelOmitsNativeGoHost(t *testing.T) {
	if got := pluginRuntimeLabel("Go"); got != "" {
		t.Fatalf("Go runtime label = %q, want empty so native plugins hide the chip", got)
	}
	if got := pluginRuntimeLabel("python"); got != "Wox Python" {
		t.Fatalf("python runtime label = %q, want Wox Python", got)
	}
	if got := pluginRuntimeLabel("nodejs"); got != "Wox Node.js" {
		t.Fatalf("nodejs runtime label = %q, want Wox Node.js", got)
	}
	if got := pluginRuntimeLabel("script"); got != "Wox Script" {
		t.Fatalf("script runtime label = %q, want Wox Script", got)
	}
	if got := pluginRuntimeLabel("FLOWJSONRPC"); got != "Flow JSON-RPC" {
		t.Fatalf("jsonrpc runtime label = %q, want Flow JSON-RPC", got)
	}
	if got := pluginRuntimeLabel("FLOWDOTNET"); got != "Flow .NET" {
		t.Fatalf("dotnet runtime label = %q, want Flow .NET", got)
	}
}

func TestPluginPrivacyAccessesIncludesFolderOnlyDialogState(t *testing.T) {
	features := []pluginFeature{
		{
			Name: "queryEnv",
			Params: map[string]any{
				"requireActiveWindowIsOpenSaveDialog":             true,
				"requireActiveWindowIsOpenSaveDialogSelectFolder": true,
			},
		},
	}

	assert.Equal(t, []string{
		"requireActiveWindowIsOpenSaveDialog",
		"requireActiveWindowIsOpenSaveDialogSelectFolder",
	}, pluginPrivacyAccesses(features))
}

// A global trigger that cannot run because background running is off must say so beside the table.
func TestPluginGlobalTriggerInactiveNotice(t *testing.T) {
	build := func(process *woxplugin.ProcessSnapshot, values map[string]string) *launcherview.PluginFormProps {
		controller := newPluginSettingsController(CommonDeps{})
		p := pluginSettingsPlugin{
			ID: "workspace", Name: "Workspace Demo", IsInstalled: true, TriggerKeywords: []string{"proj", "*"},
			Setting: pluginSettingsData{TriggerKeywords: []string{"proj", "*"}}, Process: process,
		}
		controller.SetPlugins([]pluginSettingsPlugin{p})
		controller.SetSelected(0)
		formValues := map[string]string{"TriggerKeywords": encodePluginTriggerKeywordRows([]string{"proj", "*"})}
		for key, value := range values {
			formValues[key] = value
		}
		controller.SetForm(&pluginSettingsFormState{formFieldsState: newFormFieldsState(pluginSettingsFormDefinitions(p), formValues, true)})
		a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
		t.Cleanup(a.cancel)
		a.uiCall = func(callback func()) error { callback(); return nil }
		a.pluginSettings = controller
		a.bindPluginSettings()
		a.language.translations = map[string]string{
			"ui_plugin_trigger_keyword_global":                        "Global trigger",
			"ui_plugin_trigger_keyword_global_inactive_keep_resident": "Needs keep running",
			"ui_plugin_trigger_keyword_global_inactive_background":    "Needs background",
		}
		props := controller.pluginDetailProps(settingsSnapshot{plugins: controller.Snapshot()}, 800, 600, 1)
		assert.NotNil(t, props.Editor)
		assert.NotNil(t, props.Editor.Keywords)
		return props.Editor.Keywords
	}
	hasNotice := func(form *launcherview.PluginFormProps) bool {
		for _, row := range form.Rows {
			if keyed, ok := row.(woxwidget.Keyed); ok && keyed.Key == "plugin-global-trigger-inactive-notice" {
				return true
			}
		}
		return false
	}

	assert.True(t, hasNotice(build(&woxplugin.ProcessSnapshot{}, nil)))
	assert.True(t, hasNotice(build(&woxplugin.ProcessSnapshot{Mode: woxplugin.LifecycleBackground}, nil)))
	assert.False(t, hasNotice(build(&woxplugin.ProcessSnapshot{}, map[string]string{"wox.lifecycle.background": "true"})))
	assert.False(t, hasNotice(build(nil, nil)))
}

func TestPluginGlobalTriggerInactiveReasonText(t *testing.T) {
	lang := &languageCatalog{translations: map[string]string{
		"ui_plugin_trigger_keyword_global_inactive_keep_resident": "keep",
		"ui_plugin_trigger_keyword_global_inactive_background":    "bg",
	}}
	assert.Equal(t, "keep", pluginGlobalTriggerInactiveReason(lang, pluginSettingsPlugin{Process: &woxplugin.ProcessSnapshot{}}, nil))
	assert.Equal(t, "bg", pluginGlobalTriggerInactiveReason(lang, pluginSettingsPlugin{Process: &woxplugin.ProcessSnapshot{Mode: woxplugin.LifecycleBackground}}, nil))
	assert.Empty(t, pluginGlobalTriggerInactiveReason(lang, pluginSettingsPlugin{Process: &woxplugin.ProcessSnapshot{Policy: woxplugin.ProcessPolicy{Background: true}}}, nil))
	assert.Empty(t, pluginGlobalTriggerInactiveReason(lang, pluginSettingsPlugin{}, nil))
}

func TestPluginKeepResidentTooltipMentionsGlobalTrigger(t *testing.T) {
	p := pluginSettingsPlugin{ID: "a", Process: &woxplugin.ProcessSnapshot{}, TriggerKeywords: []string{"a", "*"}}
	defs := pluginSettingsFormDefinitions(p)
	assert.Equal(t, "i18n:ui_plugin_process_keep_resident_global_tooltip", defs[len(defs)-1].Value.Tooltip)

	p.TriggerKeywords = []string{"a"}
	defs = pluginSettingsFormDefinitions(p)
	assert.Equal(t, "i18n:ui_plugin_process_keep_resident_tooltip", defs[len(defs)-1].Value.Tooltip)
}

func TestPluginProcessSettingsShowsScheduleIntervalTag(t *testing.T) {
	controller := newPluginSettingsController(CommonDeps{})
	p := pluginSettingsPlugin{
		ID:          "sample-archive",
		Name:        "Sample Directory",
		IsInstalled: true,
		Process: &woxplugin.ProcessSnapshot{
			Mode:            woxplugin.LifecycleScheduled,
			Reason:          "Sync folders",
			IntervalSeconds: 60,
		},
	}
	controller.SetPlugins([]pluginSettingsPlugin{p})
	controller.SetSelected(0)
	controller.SetForm(&pluginSettingsFormState{
		formFieldsState: newFormFieldsState(pluginSettingsFormDefinitions(p), map[string]string{}, true),
		pluginID:        p.ID,
	})
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	t.Cleanup(a.cancel)
	a.uiCall = func(callback func()) error { callback(); return nil }
	a.pluginSettings = controller
	a.bindPluginSettings()
	a.language.translations = map[string]string{
		"ui_plugin_tab_process":                    "Process",
		"ui_plugin_process_group_requested":        "Requested by plugin",
		"ui_plugin_process_group_user":             "User preference",
		"ui_plugin_process_allow_scheduled":        "Allow scheduled runs",
		"ui_plugin_process_schedule_every_minutes": "Every %d min",
	}
	props := controller.pluginDetailProps(settingsSnapshot{plugins: controller.Snapshot()}, 800, 600, 1)
	assert.NotNil(t, props.Editor)
	assert.NotNil(t, props.Editor.Process)

	// Find the scheduled switch row and confirm its suffix tag displays "Every 1 min".
	var foundTag string
	for _, row := range props.Editor.Process.Rows {
		keyed, ok := row.(woxwidget.Keyed)
		if !ok {
			continue
		}
		target, ok := keyed.Child.(woxwidget.Container)
		if !ok {
			continue
		}
		outerRow, ok := target.Child.(woxwidget.Container)
		if !ok {
			continue
		}
		flex, ok := outerRow.Child.(woxwidget.Flex)
		if !ok || len(flex.Children) < 2 {
			continue
		}
		exp, ok := flex.Children[1].(woxwidget.Expanded)
		if !ok {
			continue
		}
		col, ok := exp.Child.(woxwidget.Flex)
		if !ok || len(col.Children) == 0 {
			continue
		}
		switchRow, ok := col.Children[0].(woxwidget.Flex)
		if !ok || len(switchRow.Children) != 2 {
			continue
		}
		if tagContainer, ok := switchRow.Children[1].(woxwidget.Container); ok {
			if tagText, ok := tagContainer.Child.(woxwidget.TextBlock); ok {
				foundTag = tagText.Value
				break
			}
		}
	}
	assert.Equal(t, "Every 1 min", foundTag)
}

func TestPluginSettingsExposesWidgetsFilterAndStorePreview(t *testing.T) {
	app := bindTestApp(&App{
		language: languageCatalog{
			translations: map[string]string{
				"ui_all":                        "All",
				"ui_plugin_filter_widgets":      "Widgets",
				"ui_plugin_filter_has_widgets":  "Supported",
				"ui_plugin_filter_no_widgets":   "Not Supported",
				"ui_widget_title":               "Widgets",
				"ui_plugin_widgets_tip":         "Add widgets from UI settings",
				"ui_plugin_widgets_install_tip": "Install first",
				"ui_plugin_tool_name_column":    "Name",
				"ui_plugin_tool_desc_column":    "Description",
			},
		},
	})

	for _, store := range []bool{false, true} {
		fields := app.pluginSettings.pluginFilterFields(pluginFilterState{widgets: pluginFilterHasWidgets}, store)
		last := fields[len(fields)-1]
		assert.Equal(t, "widgets", last.ID)
		assert.Equal(t, "Widgets", last.Label)
		assert.Equal(t, "Supported", last.Value)
	}
	choices := app.pluginSettings.pluginFilterChoices("widgets")
	assert.Equal(t, []settingChoice{
		{value: pluginFilterAll, label: "All"},
		{value: pluginFilterHasWidgets, label: "Supported"},
		{value: pluginFilterNoWidgets, label: "Not Supported"},
	}, choices)

	withWidget := pluginSettingsPlugin{
		ID:      "clock",
		Name:    "Clock",
		Runtime: "WASM",
		Widgets: []widgetmodel.Declaration{{Name: "World Clock", Description: "Show time zones", Template: widgetmodel.Stats}},
	}
	withoutWidget := pluginSettingsPlugin{ID: "plain", Name: "Plain", Runtime: "nodejs"}
	entries := app.pluginSettings.pluginListEntries(settingsSnapshot{plugins: pluginSettingsSnapshot{PluginsStore: true}}, []filteredPlugin{
		{index: 0, plugin: withWidget},
		{index: 1, plugin: withoutWidget},
	}, 1)
	assert.Equal(t, true, entries[0].Item.ShowWidgetsIcon)
	assert.Equal(t, false, entries[1].Item.ShowWidgetsIcon)

	app.pluginSettings.imageForSurface = func(woxImage, int, woxui.Color) *woxui.Image { return &woxui.Image{Width: 16, Height: 16} }
	detail := app.pluginSettings.pluginStoreDetailProps(settingsSnapshot{
		plugins: pluginSettingsSnapshot{PluginsStore: true, PluginSelected: 0, Plugins: []pluginSettingsPlugin{withWidget}},
	}, withWidget, 640, 1)
	if detail.Widgets == nil || detail.Widgets.SectionLabel != "Widgets" || len(detail.Widgets.Rows) != 1 {
		t.Fatalf("store detail widgets = %+v, want rendered Widgets section", detail.Widgets)
	}
	for _, installed := range []bool{false, true} {
		withWidget.IsInstalled = installed
		props := app.pluginSettings.pluginStoreDetailProps(settingsSnapshot{plugins: pluginSettingsSnapshot{PluginsStore: true}}, withWidget, 640, 1)
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return props.Widgets.Rows[0] })
		host.AttachServices(formTableHostServices{})
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 640, Height: 400}, Scale: 1})
		_, ok := host.BoundsForKey("plugin-widgets-row-0-thumbnail")
		host.Dispose()
		assert.True(t, ok)
		content := props.Widgets.Rows[0].(woxwidget.Keyed).Child.(woxwidget.Container).Child.(woxwidget.Flex)
		want := "Install first"
		if installed {
			want = "Add widgets from UI settings"
		}
		assert.Equal(t, want, content.Children[0].(woxwidget.TextBlock).Value)
	}
	if detail.WidgetsIcon == nil || detail.OnWidgetsHover == nil {
		t.Fatal("store detail must attach widget icon and tooltip hover handler when widgets exist")
	}
}

// The source filter follows the full installed catalog, not the current
// search, enabled state, number of hosts, or registered integrations.
func TestPluginSourceFilterFollowsInstalledCatalog(t *testing.T) {
	app := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer app.cancel()
	c := app.pluginSettings
	one := woxplugin.CompatibilitySource{ID: "alpha", Name: "Alpha"}
	two := woxplugin.CompatibilitySource{ID: "beta", Name: "Beta"}
	first := pluginSettingsPlugin{ID: "one", Runtime: "example-script", IsInstalled: true, source: one}
	second := pluginSettingsPlugin{ID: "two", Runtime: "example-native", IsInstalled: true, IsDisable: true, source: one}
	other := pluginSettingsPlugin{ID: "three", Runtime: "other", IsInstalled: true, source: two}
	native := pluginSettingsPlugin{ID: "four", Runtime: "nodejs", IsInstalled: true}
	sources := func() []string {
		var names []string
		for _, option := range c.pluginFilterChoices("runtime") {
			if strings.HasPrefix(option.value, pluginFilterSourcePrefix) {
				names = append(names, option.label)
			}
		}
		return names
	}
	c.SetPlugins([]pluginSettingsPlugin{native})
	assert.Empty(t, sources())
	c.SetPlugins([]pluginSettingsPlugin{other, first, second, native})
	c.SetSearchEditor(woxui.NewTextEditor("not-a-match"))
	assert.Equal(t, []string{"Alpha", "Beta"}, sources())
	c.SetSearchEditor(nil)
	c.SetFilters(pluginFilterState{runtime: "source:alpha"})
	assert.Len(t, c.filteredPluginCatalog(), 2)
	assert.Equal(t, "Alpha", c.pluginFilterChoiceLabel("runtime", c.Filters().runtime))
	c.SetFilters(pluginFilterState{runtime: "source:alpha", enabledStatus: pluginFilterDisabled})
	c.SetPlugins([]pluginSettingsPlugin{other, second, native})
	assert.Equal(t, []string{"Alpha", "Beta"}, sources())
	filtered := c.filteredPluginCatalog()
	if len(filtered) != 1 || filtered[0].plugin.ID != second.ID {
		t.Fatal("disabled imported plugin not matched")
	}
	c.applyInstalledRuntimeStateLocked([]pluginSettingsPlugin{other, native})
	assert.Equal(t, []string{"Beta"}, sources())
	assert.Equal(t, pluginFilterState{enabledStatus: pluginFilterDisabled}, c.Filters())
	c.SetPluginsStore(true)
	assert.Empty(t, sources())
}

// A layer mark is independent of the plugin's artwork and shared by its rows.
func TestPluginSourceBadgeAndTooltip(t *testing.T) {
	app := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer app.cancel()
	app.language.translations = map[string]string{"ui_plugin_source_badge_tooltip": "%s plugin"}
	c := app.pluginSettings
	source := woxplugin.CompatibilitySource{ID: "example", Name: "Example", Icon: icons.Get(icons.ActionSearch)}
	icon := &woxui.Image{Width: 32, Height: 32}
	loads := 0
	c.imageForSurface = func(image woxImage, size int, _ woxui.Color) *woxui.Image {
		assert.Equal(t, fromCoreImage(source.Icon), image)
		assert.Equal(t, 32, size)
		loads++
		return icon
	}
	var hint string
	c.setSettingChoiceTooltip = func(_ bool, label string, _ woxui.Rect) { hint = label }
	items := []pluginSettingsPlugin{
		{ID: "a", Name: "A", IsInstalled: true, source: source},
		{ID: "b", Name: "B", IsInstalled: true, source: source},
		{ID: "c", Name: "C", IsInstalled: true, IsSystem: true},
	}
	rows := c.pluginListEntries(settingsSnapshot{}, filterPlugins(items, "", pluginFilterState{}, false, false), 2)
	assert.Equal(t, 1, loads)
	for _, row := range rows {
		switch row.ID {
		case "a", "b":
			assert.Same(t, icon, row.Item.SourceIcon)
			if row.Item.OnSourceHover == nil {
				t.Fatal("missing source hover")
			}
			row.Item.OnSourceHover(true, woxui.Rect{})
			assert.Equal(t, "Example plugin", hint)
		case "c":
			assert.Nil(t, row.Item.SourceIcon)
			assert.Nil(t, row.Item.OnSourceHover)
		}
	}
}
