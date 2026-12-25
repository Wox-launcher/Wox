package launcher

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
	"wox/setting/definition"

	widgetmodel "wox/common/widget"
	"wox/plugin"
	"wox/ui/contract"
	woxcomponent "wox/ui/launcher/component"
	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// TestPluginMultiChoiceRetainsSelections covers toggling multiple values and replacing a single value.
func TestPluginMultiChoiceRetainsSelections(t *testing.T) {
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.uiCall = nil
	for _, multi := range []bool{true, false} {
		field := formDefinition{Type: "select", Value: formDefinitionValue{Key: "providers", IsMulti: multi, Options: []formOption{{Value: "a"}, {Value: "b"}}}}
		// Suppress async saves; this test checks selection state.
		form := &pluginSettingsFormState{pluginID: "test", saving: true, formFieldsState: newFormFieldsState([]formDefinition{field}, map[string]string{"providers": "a"}, true)}
		a.pluginSettings.SetForm(form)
		a.pluginSettings.openPluginFormChoice(0, woxui.Rect{Width: 200, Height: 32})
		a.generalSettings.chooseSettingChoice(1)
		want := "b"
		if multi {
			want = "a,b"
		}
		if got := form.values["providers"]; got != want {
			t.Fatalf("multi=%v: got %q, want %q", multi, got, want)
		}
		if !multi {
			continue
		}
		a.pluginSettings.openPluginFormChoice(0, woxui.Rect{Width: 200, Height: 32})
		a.generalSettings.chooseSettingChoice(0)
		if got := form.values["providers"]; got != "b" {
			t.Fatalf("deselect: %q", got)
		}
		a.pluginSettings.openPluginFormChoice(0, woxui.Rect{Width: 200, Height: 32})
		a.generalSettings.chooseSettingChoice(1)
		if got := form.values["providers"]; got != "" {
			t.Fatalf("clear: %q", got)
		}
	}
}

// TestPluginMultiChoiceSelectAllIsExclusive keeps a select-all sentinel from sticking to individual choices.
func TestPluginMultiChoiceSelectAllIsExclusive(t *testing.T) {
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.uiCall = nil
	var item definition.PluginSettingDefinitionItem
	raw := `{"Type":"select","Value":{"Key":"browsers","IsMulti":true,"Options":[{"Label":"All","Value":"everything","IsSelectAll":true},{"Label":"Chrome","Value":"chrome"},{"Label":"Edge","Value":"edge"}]}}`
	if err := json.Unmarshal([]byte(raw), &item); err != nil {
		t.Fatal(err)
	}
	field, ok := fromCoreFormDefinition(item)
	if !ok || !field.Value.Options[0].IsSelectAll || field.Value.Options[1].IsSelectAll {
		t.Fatalf("IsSelectAll was dropped: %#v", field.Value.Options)
	}
	form := &pluginSettingsFormState{pluginID: "test", saving: true, formFieldsState: newFormFieldsState([]formDefinition{field}, map[string]string{"browsers": "everything"}, true)}
	a.pluginSettings.SetForm(form)
	choose := func(index int) {
		a.pluginSettings.openPluginFormChoice(0, woxui.Rect{Width: 200, Height: 32})
		a.generalSettings.chooseSettingChoice(index)
	}
	choose(1)
	if got := form.values["browsers"]; got != "chrome" {
		t.Fatalf("narrow: %q", got)
	}
	choose(2)
	if got := form.values["browsers"]; got != "chrome,edge" {
		t.Fatalf("add: %q", got)
	}
	choose(0)
	if got := form.values["browsers"]; got != "everything" {
		t.Fatalf("select all: %q", got)
	}
	choose(0)
	if got := form.values["browsers"]; got != "" {
		t.Fatalf("clear select all: %q", got)
	}
	form.values["browsers"] = "everything,chrome"
	choose(2)
	if got := form.values["browsers"]; got != "chrome,edge" {
		t.Fatalf("legacy mix: %q", got)
	}
}

// TestPluginChoiceSearch checks that dropdown search is opt-in for any list size.
func TestPluginChoiceSearch(t *testing.T) {
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.uiCall = nil
	for _, count := range []int{1, 157} {
		for flag, want := range map[string]bool{"": false, `,"Filterable":false`: false, `,"Filterable":true`: true} {
			t.Run(fmt.Sprintf("%d/%s", count, flag), func(t *testing.T) {
				var item definition.PluginSettingDefinitionItem
				if err := json.Unmarshal([]byte(`{"Type":"select","Value":{"Key":"currency"`+flag+`}}`), &item); err != nil {
					t.Fatal(err)
				}
				options := make([]formOption, count)
				for i := range options {
					options[i] = formOption{Label: "USD", Value: "USD"}
				}
				converted, ok := fromCoreFormDefinition(item)
				if !ok || converted.Value.Filterable != want {
					t.Fatal("search flag was not carried to the form")
				}
				converted.Value.Options = options
				a.pluginSettings.SetForm(&pluginSettingsFormState{
					pluginID:        "test",
					formFieldsState: newFormFieldsState([]formDefinition{converted}, map[string]string{"currency": "USD"}, true),
				})
				a.pluginSettings.openPluginFormChoice(0, woxui.Rect{Width: 200, Height: 32})
				picker := a.generalSettings.ChoicePicker()
				if picker == nil || picker.item.filterable != want {
					t.Fatal("wrong search state")
				}
				if picker.item.value != "USD" || len(picker.item.choices) != count {
					t.Fatal("opening the list changed its value or options")
				}
			})
		}
	}
}

func TestPluginMatchesFiltersExclusiveDropdowns(t *testing.T) {
	enabled := pluginSettingsPlugin{ID: "a", Runtime: "nodejs"}
	disabled := pluginSettingsPlugin{ID: "b", Runtime: "python", IsDisable: true}
	upgradable := pluginSettingsPlugin{ID: "c", Runtime: "nodejs", IsUpgradable: true}
	system := pluginSettingsPlugin{ID: "d", Runtime: "go", IsSystem: true}
	script := pluginSettingsPlugin{ID: "e", Runtime: "script", Entry: "main.js"}
	storeInstalled := pluginSettingsPlugin{ID: "f", Runtime: "python", IsInstalled: true}
	withWidgets := pluginSettingsPlugin{ID: "g", Runtime: "wasm", Widgets: []widgetmodel.Declaration{{Name: "World Clock", Description: "Time zones"}}}

	if got := pluginMatchesFilters(disabled, pluginFilterState{enabledStatus: pluginFilterEnabled}, false); got {
		t.Fatal("disabled plugin must not match enabled status")
	}
	if got := pluginMatchesFilters(enabled, pluginFilterState{enabledStatus: pluginFilterDisabled}, false); got {
		t.Fatal("enabled plugin must not match disabled status")
	}
	if got := pluginMatchesFilters(enabled, pluginFilterState{upgradeStatus: pluginFilterUpgradable}, false); got {
		t.Fatal("non-upgradable plugin must not match upgradable status")
	}
	if got := pluginMatchesFilters(upgradable, pluginFilterState{upgradeStatus: pluginFilterNotUpgradable}, false); got {
		t.Fatal("upgradable plugin must not match not-upgradable status")
	}
	if got := pluginMatchesFilters(system, pluginFilterState{pluginType: pluginFilterThirdParty}, false); got {
		t.Fatal("system plugin must not match third-party type")
	}
	if got := pluginMatchesFilters(enabled, pluginFilterState{pluginType: pluginFilterSystem}, false); got {
		t.Fatal("third-party plugin must not match system type")
	}
	if got := pluginMatchesFilters(script, pluginFilterState{runtime: pluginFilterRuntimeScript}, false); !got {
		t.Fatal("javascript script plugin must match the script runtime")
	}
	pythonScript := pluginSettingsPlugin{ID: "py-script", Runtime: "script", Entry: "main.py"}
	if got := pluginMatchesFilters(pythonScript, pluginFilterState{runtime: pluginFilterRuntimeScript}, false); !got {
		t.Fatal("python script plugin must match the same script runtime")
	}
	if got := pluginMatchesFilters(script, pluginFilterState{runtime: pluginFilterRuntimePython}, false); got {
		t.Fatal("javascript script plugin must not match the Python runtime")
	}
	if got := pluginMatchesFilters(storeInstalled, pluginFilterState{installStatus: pluginFilterUninstalled}, true); got {
		t.Fatal("installed store plugin must not match uninstalled status")
	}
	if got := pluginMatchesFilters(withWidgets, pluginFilterState{widgets: pluginFilterHasWidgets}, true); !got {
		t.Fatal("plugin with widgets must match has-widgets filter in store")
	}
	if got := pluginMatchesFilters(enabled, pluginFilterState{widgets: pluginFilterHasWidgets}, true); got {
		t.Fatal("plugin without widgets must not match has-widgets filter in store")
	}
	if got := pluginMatchesFilters(withWidgets, pluginFilterState{widgets: pluginFilterNoWidgets}, false); got {
		t.Fatal("plugin with widgets must not match no-widgets filter")
	}
	if got := pluginMatchesFilters(enabled, pluginFilterState{widgets: pluginFilterNoWidgets}, false); !got {
		t.Fatal("plugin without widgets must match no-widgets filter")
	}
	if !(pluginFilterState{widgets: pluginFilterHasWidgets}).applied(true) || !(pluginFilterState{widgets: pluginFilterHasWidgets}).applied(false) {
		t.Fatal("widgets filter must mark filter state as applied in both store and installed catalogs")
	}
	if got := pluginMatchesQuery(withWidgets, "World Clock", false); !got {
		t.Fatal("searching by widget name must match the plugin")
	}
	if got := pluginMatchesFilters(enabled, pluginFilterState{}, false); !got {
		t.Fatal("empty filters must keep every plugin visible")
	}
}

func TestPluginRuntimeFilterMatchesThirdPartyHost(t *testing.T) {
	dotnet := pluginSettingsPlugin{ID: "cs", Runtime: "FLOWDOTNET"}
	script := pluginSettingsPlugin{ID: "py", Runtime: "FLOWJSONRPC"}
	if !pluginMatchesRuntimeFilter(dotnet, "FLOWDOTNET") {
		t.Fatal("dotnet plugin must match its host runtime")
	}
	if pluginMatchesRuntimeFilter(script, "FLOWDOTNET") || pluginMatchesRuntimeFilter(dotnet, pluginFilterRuntimePython) {
		t.Fatal("a third-party host filter must not keep other runtimes")
	}
}

func TestThirdPartyRuntimeFilterValuesSkipBuiltinHosts(t *testing.T) {
	previous := plugin.AllHosts
	t.Cleanup(func() { plugin.AllHosts = previous })
	plugin.AllHosts = []plugin.Host{
		runtimeFilterHost{runtime: plugin.PLUGIN_RUNTIME_PYTHON},
		runtimeFilterHost{runtime: "FLOWDOTNET"},
		runtimeFilterHost{runtime: "FLOWJSONRPC"},
		runtimeFilterHost{runtime: "FLOWDOTNET"},
		runtimeFilterHost{runtime: plugin.PLUGIN_RUNTIME_GO},
	}
	got := thirdPartyRuntimeFilterValues()
	if !reflect.DeepEqual(got, []string{"FLOWDOTNET", "FLOWJSONRPC"}) {
		t.Fatalf("runtimes = %#v", got)
	}
}

type runtimeFilterHost struct {
	runtime plugin.Runtime
}

func (h runtimeFilterHost) GetRuntime(context.Context) plugin.Runtime { return h.runtime }
func (h runtimeFilterHost) Start(context.Context) error               { return nil }
func (h runtimeFilterHost) Stop(context.Context)                      {}
func (h runtimeFilterHost) IsStarted(context.Context) bool            { return false }
func (h runtimeFilterHost) RuntimeStatus(context.Context) plugin.RuntimeHostStatus {
	return plugin.RuntimeHostStatus{}
}
func (h runtimeFilterHost) LoadPlugin(context.Context, plugin.Metadata, string) (plugin.Plugin, error) {
	return nil, nil
}
func (h runtimeFilterHost) UnloadPlugin(context.Context, plugin.Metadata) {}

func TestResetPluginFiltersClearsExclusiveDropdowns(t *testing.T) {
	app := bindTestApp(&App{
		pluginSettings:  newPluginSettingsController(CommonDeps{}),
		generalSettings: newGeneralSettingsController(CommonDeps{}, newSharedEditState()),
	})
	app.pluginSettings.SetFilters(pluginFilterState{
		enabledStatus: pluginFilterDisabled,
		pluginType:    pluginFilterThirdParty,
		runtime:       pluginFilterRuntimePython,
		widgets:       pluginFilterHasWidgets,
		storeSort:     plugin.StorePluginSortStars,
	})
	app.pluginSettings.resetPluginFilters()
	if got := app.pluginSettings.Filters(); got != (pluginFilterState{}) {
		t.Fatalf("reset filters = %+v, want empty All values", got)
	}
}

func TestGroupInstalledPluginsPutsEnabledFirstAndOmitsEmptySections(t *testing.T) {
	filtered := []filteredPlugin{
		{index: 0, plugin: pluginSettingsPlugin{ID: "disabled-system", Name: "Zebra", IsSystem: true, IsDisable: true}},
		{index: 1, plugin: pluginSettingsPlugin{ID: "enabled-third", Name: "Beta"}},
		{index: 2, plugin: pluginSettingsPlugin{ID: "enabled-system", Name: "Alpha", IsSystem: true}},
		{index: 3, plugin: pluginSettingsPlugin{ID: "disabled-third", Name: "Apple", IsDisable: true}},
	}
	got := groupInstalledPlugins(filtered)
	if len(got) != 2 || got[0].ID != pluginSectionEnabled || got[1].ID != pluginSectionDisabled {
		t.Fatalf("sections = %#v", got)
	}
	if ids := installedSectionPluginIDs(got[0]); !reflect.DeepEqual(ids, []string{"enabled-system", "enabled-third"}) {
		t.Fatalf("enabled order = %v, want name order without system first", ids)
	}
	if ids := installedSectionPluginIDs(got[1]); !reflect.DeepEqual(ids, []string{"disabled-third", "disabled-system"}) {
		t.Fatalf("disabled order = %v, want name order without system first", ids)
	}

	onlyEnabled := groupInstalledPlugins(filtered[1:3])
	if len(onlyEnabled) != 1 || onlyEnabled[0].ID != pluginSectionEnabled {
		t.Fatalf("single enabled section = %#v", onlyEnabled)
	}
	onlyDisabled := groupInstalledPlugins([]filteredPlugin{filtered[0], filtered[3]})
	if len(onlyDisabled) != 1 || onlyDisabled[0].ID != pluginSectionDisabled {
		t.Fatalf("single disabled section = %#v", onlyDisabled)
	}
	if got := groupInstalledPlugins(nil); len(got) != 0 {
		t.Fatalf("empty filter = %#v", got)
	}
}

func TestGroupStorePluginsPutsWoxFirst(t *testing.T) {
	filtered := []filteredPlugin{
		{index: 0, plugin: pluginSettingsPlugin{ID: "flow-b", Name: "Beta", Store: "flow"}},
		{index: 1, plugin: pluginSettingsPlugin{ID: "acme", Name: "Middle", Store: "acme"}},
		{index: 2, plugin: pluginSettingsPlugin{ID: "wox-z", Name: "Zinc", Store: "wox"}},
		{index: 3, plugin: pluginSettingsPlugin{ID: "flow-a", Name: "Alpine", Store: "FLOW"}},
		{index: 4, plugin: pluginSettingsPlugin{ID: "wox-a", Name: "Alpha"}},
	}
	got := groupStorePlugins(filtered, plugin.StorePluginSortDefault)
	if len(got) != 3 || got[0].ID != plugin.OfficialPluginStoreID || got[1].ID != "acme" || got[2].ID != "flow" {
		t.Fatalf("sections = %#v", got)
	}
	if ids := installedSectionPluginIDs(installedPluginSection{Plugins: got[0].Plugins}); !reflect.DeepEqual(ids, []string{"wox-a", "wox-z"}) {
		t.Fatalf("wox order = %v", ids)
	}
	if ids := installedSectionPluginIDs(installedPluginSection{Plugins: got[2].Plugins}); !reflect.DeepEqual(ids, []string{"flow-a", "flow-b"}) {
		t.Fatalf("flow order = %v", ids)
	}
	if got := groupStorePlugins(nil, plugin.StorePluginSortDefault); len(got) != 0 {
		t.Fatalf("empty filter = %#v", got)
	}
	if !pluginCatalogLess(pluginSettingsPlugin{Name: "Zebra", Store: "wox"}, pluginSettingsPlugin{Name: "Alpha", Store: "flow"}, true) {
		t.Fatal("official store must sort above other catalogs")
	}
	if pluginCatalogLess(pluginSettingsPlugin{Name: "Alpha", Store: "flow"}, pluginSettingsPlugin{Name: "Zebra", Store: "wox"}, true) {
		t.Fatal("another catalog must not sort above the official store")
	}
}

func installedSectionPluginIDs(section installedPluginSection) []string {
	ids := make([]string, len(section.Plugins))
	for index, entry := range section.Plugins {
		ids[index] = entry.plugin.ID
	}
	return ids
}

func TestFilterPluginsMatchesPinyinAndEnglishName(t *testing.T) {
	plugins := []pluginSettingsPlugin{{
		ID:            "file-search",
		Name:          "文件搜索",
		NameEn:        "File Search",
		Description:   "搜索本地文件",
		DescriptionEn: "Search local files",
	}}

	if got := filterPlugins(plugins, "wenjian", pluginFilterState{}, false, true); len(got) != 1 {
		t.Fatalf("pinyin query matches = %d, want 1", len(got))
	}
	if got := filterPlugins(plugins, "wenjian", pluginFilterState{}, false, false); len(got) != 0 {
		t.Fatalf("pinyin-disabled query matches = %d, want 0", len(got))
	}
	if got := filterPlugins(plugins, "file", pluginFilterState{}, false, false); len(got) != 1 {
		t.Fatalf("english name query matches = %d, want 1", len(got))
	}
	if got := filterPlugins(plugins, "文件", pluginFilterState{}, false, false); len(got) != 1 {
		t.Fatalf("localized name query matches = %d, want 1", len(got))
	}
}

func TestSplitPluginTriggerKeywords(t *testing.T) {
	got := splitPluginTriggerKeywords(" web, translate ,, clipboard ")
	want := []string{"web", "translate", "clipboard"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("split keywords = %#v, want %#v", got, want)
	}
}

func TestPluginTriggerKeywordsUseEditableTableAndPersistCoreCSV(t *testing.T) {
	definition := pluginTriggerKeywordDefinition()
	if definition.Type != "table" || !definition.Value.InlineTable || definition.Value.MinimumRowCount != 1 {
		t.Fatalf("trigger keyword definition = %#v, want an inline table with one required row", definition)
	}
	value := encodePluginTriggerKeywordRows([]string{" dictation ", "*"})
	state := &pluginSettingsFormState{
		formFieldsState: formFieldsState{definitions: []formDefinition{definition}, values: map[string]string{"TriggerKeywords": value}},
		initial:         map[string]string{"TriggerKeywords": "[]"},
	}
	_, persisted, err := preparePluginSettingSaveValues(state)
	if err != nil {
		t.Fatalf("prepare trigger keyword save: %v", err)
	}
	if persisted["TriggerKeywords"] != "dictation,*" {
		t.Fatalf("persisted trigger keywords = %q, want core CSV", persisted["TriggerKeywords"])
	}
}

func TestValidatePluginTriggerKeywordTableRowAllowsGlobalAndRejectsInstalledConflict(t *testing.T) {
	plugins := newPluginSettingsController(CommonDeps{})
	plugins.SetPlugins([]pluginSettingsPlugin{
		{ID: "current", Name: "Current"},
		{ID: "other", Name: "Clipboard", TriggerKeywords: []string{"cb"}},
	})
	plugins.SetForm(&pluginSettingsFormState{pluginID: "current"})
	a := bindTestApp(&App{
		pluginSettings: plugins,
		language:       languageCatalog{translations: map[string]string{"ui_plugin_trigger_keyword_duplicate_in_other_plugin": "%s conflict"}},
	})
	state := &formTableEditorState{
		definition: pluginTriggerKeywordDefinition(),
		rowForm:    &formFieldsState{values: map[string]string{"keyword": " cb "}},
		rowIndex:   -1,
	}

	if got := a.pluginSettings.validatePluginTriggerKeywordTableRow(state); got != "Clipboard conflict" {
		t.Fatalf("cross-plugin validation = %q, want named conflict", got)
	}
	state.rowForm.values["keyword"] = "*"
	if got := a.pluginSettings.validatePluginTriggerKeywordTableRow(state); got != "" {
		t.Fatalf("global trigger validation = %q, want shared global trigger", got)
	}
}

func TestPluginSettingKeepVisibleUsesMeasuredRowKey(t *testing.T) {
	fields := formFieldsSnapshot{definitions: []formDefinition{{}, {}, {}}, focused: 2}
	if got := pluginSettingKeepVisibleKey(fields, 0); got != "" {
		t.Fatalf("inactive plugin form scroll target = %q, want no automatic scrolling", got)
	}
	fields.active = true
	if got := pluginSettingKeepVisibleKey(fields, 1); got != woxwidget.Key("plugin-setting-row-2") {
		t.Fatalf("keep-visible key = %q, want measured third row", got)
	}
	if got := pluginSettingKeepVisibleKey(fields, 3); got != "" {
		t.Fatalf("hidden focused row key = %q, want empty", got)
	}
}

func TestPluginSettingEnterValidatesSingleLineOnly(t *testing.T) {
	app := newSettingsWindowKeyTestApp()
	app.settingsWindow.tab = "plugins"
	app.language.translations = map[string]string{"ui_validator_value_can_not_be_empty": "Required"}
	definition := formDefinition{Type: "textbox", Value: formDefinitionValue{
		Key: "name", Validators: []formValidator{{Type: "not_empty"}},
	}}
	form := &pluginSettingsFormState{formFieldsState: newFormFieldsState([]formDefinition{definition}, nil, true)}
	app.pluginSettings.SetForm(form)
	enter := woxui.KeyEvent{Key: woxui.KeyEnter, Down: true}
	for _, event := range []woxui.KeyEvent{
		{Key: woxui.KeyEnter, Down: true, Composing: true},
		{Key: woxui.KeyEnter, Down: true, Repeat: true},
		{Key: woxui.KeyEnter},
	} {
		app.pluginSettings.onPluginSettingsKey(event)
		if len(form.fieldErrors) != 0 {
			t.Fatalf("unexpected validation on %+v", event)
		}
	}
	form.definitions[0].Value.MaxLines = 3
	if app.pluginSettings.onPluginSettingsKey(enter) || len(form.fieldErrors) != 0 {
		t.Fatal("multiline settings should keep Enter for newlines")
	}
	form.definitions[0].Value.MaxLines = 1
	if !app.pluginSettings.onPluginSettingsKey(enter) || form.fieldErrors["name"] != "Required" {
		t.Fatalf("Enter should run save validation, got %v", form.fieldErrors)
	}
}

func TestPluginSettingTabMovesOneHostFocusPerPress(t *testing.T) {
	fields := newFormFieldsState([]formDefinition{
		{Type: "textbox", Value: formDefinitionValue{Key: "days"}},
		{Type: "checkbox", Value: formDefinitionValue{Key: "enabled"}},
		{Type: "textbox", Value: formDefinitionValue{Key: "imageDays"}},
		{Type: "checkbox", Value: formDefinitionValue{Key: "ocr"}},
	}, nil, true)
	deps := CommonDeps{}
	plugins := newPluginSettingsController(deps)
	plugins.SetForm(&pluginSettingsFormState{formFieldsState: fields})
	app := bindTestApp(&App{
		settingsWindow: settingsWindowController{tab: "plugins"},
		pluginSettings: plugins,
		hotkeySettings: newHotkeySettingsController(deps),
	})
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return woxwidget.Flex{Axis: woxwidget.Vertical, Children: []woxwidget.Widget{
			woxwidget.Focusable{Key: "plugin-settings-field-0", OnKey: app.pluginSettings.onPluginSettingsKey, Child: woxwidget.Container{Width: 100, Height: 30}},
			woxwidget.Focusable{Key: "plugin-settings-field-1", Child: woxwidget.Container{Width: 100, Height: 30}},
			woxwidget.Focusable{Key: "plugin-settings-field-2", OnKey: app.pluginSettings.onPluginSettingsKey, OnFocusChange: func(focused bool) {
				if focused {
					app.pluginSettings.focusPluginFormField(2)
				}
			}, Child: woxwidget.Container{Width: 100, Height: 30}},
			woxwidget.Focusable{Key: "plugin-settings-field-3", Child: woxwidget.Container{Width: 100, Height: 30}},
		}}
	})
	host.AttachServices(formTableHostServices{})
	app.settingsWindow.host = host
	displayList := woxui.DisplayList{}
	host.Frame(&displayList, woxui.FrameInfo{Size: woxui.Size{Width: 100, Height: 120}, PixelSize: woxui.PixelSize{Width: 100, Height: 120}, Scale: 1})
	host.RequestFocus("plugin-settings-field-0")

	if !host.Key(woxui.KeyEvent{Key: woxui.KeyTab, Down: true}) || !host.HasFocus("plugin-settings-field-1") {
		t.Fatal("Tab from a plugin text field did not focus the next plugin setting")
	}
	if !host.Key(woxui.KeyEvent{Key: woxui.KeyTab, Down: true}) || !host.HasFocus("plugin-settings-field-2") {
		t.Fatal("Tab from a plugin checkbox did not focus the next plugin setting")
	}
	host.Key(woxui.KeyEvent{Key: woxui.KeyTab})
	if !host.HasFocus("plugin-settings-field-2") {
		t.Fatal("Tab key release advanced plugin focus a second time")
	}
}

func TestPluginDetailDisabledLabel(t *testing.T) {
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.language.translations = map[string]string{"ui_plugin_filter_disabled": "Disabled"}
	for _, disabled := range []bool{false, true} {
		item := pluginSettingsPlugin{Name: "Example", IsInstalled: true, IsDisable: disabled}
		want := ""
		if disabled {
			want = "Disabled"
		}
		if got := a.pluginSettings.pluginHeaderProps(settingsSnapshot{}, item, 1).DisabledLabel; got != want {
			t.Fatalf("installed disabled=%v: label %q, want %q", disabled, got, want)
		}
		if got := a.pluginSettings.pluginStoreDetailProps(settingsSnapshot{}, item, 600, 1).DisabledLabel; got != want {
			t.Fatalf("store disabled=%v: label %q, want %q", disabled, got, want)
		}
	}
}

func TestPluginCommandsUseHintAndReadonlyTable(t *testing.T) {
	plugins := newPluginSettingsController(CommonDeps{})
	plugins.SetPlugins([]pluginSettingsPlugin{{
		ID: "ai", Name: "AI Commands", Commands: []pluginCommand{
			{Command: "translate", Description: "Translate selection"},
			{Command: "fix", Description: "Fix selection"},
		},
	}})
	plugins.SetSelected(0)
	plugins.SetDetailTab("commands")
	plugins.SetForm(&pluginSettingsFormState{formFieldsState: formFieldsState{definitions: []formDefinition{pluginTriggerKeywordDefinition()}}})
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.uiCall = func(callback func()) error {
		callback()
		return nil
	}
	a.pluginSettings = plugins
	a.bindPluginSettings()
	a.language.translations = map[string]string{
		"ui_plugin_commands_tip":         "Command help",
		"ui_plugin_command_name_column":  "Name",
		"ui_plugin_command_desc_column":  "Description",
		"ui_plugin_no_commands":          "No commands",
		"ui_plugin_tab_commands":         "Commands",
		"ui_plugin_tab_settings":         "Settings",
		"ui_plugin_tab_description":      "Description",
		"ui_plugin_tab_trigger_keywords": "Keywords",
		"ui_plugin_tab_privacy":          "Privacy",
	}
	props := a.pluginSettings.pluginDetailProps(settingsSnapshot{plugins: plugins.Snapshot()}, 800, 600, 1)

	if props.Editor == nil || props.Editor.Form == nil || props.Editor.Keywords == nil || props.Editor.Metadata == nil || props.Editor.DescriptionDetail == nil {
		t.Fatal("all installed plugin sections must be built regardless of the previous tab selection")
	}
	if props.Editor == nil || props.Editor.Commands == nil || props.Editor.Commands.Intro != "" || len(props.Editor.Commands.Rows) != 1 {
		t.Fatalf("command form = %#v, want one shared table without a separate hint box", props.Editor)
	}
	table := props.Editor.Commands.Rows[0].(woxwidget.Keyed).Child.(woxwidget.Container)
	tableRows := table.Child.(woxwidget.Flex).Children
	titleBlock := tableRows[0].(woxwidget.Flex).Children[0].(woxwidget.Expanded).Child.(woxwidget.Container).Child.(woxwidget.Flex)
	if props.Editor.Commands.SectionLabel != "Commands" || len(titleBlock.Children) != 1 || titleBlock.Children[0].(woxwidget.TextBlock).Value != "Command help" {
		t.Fatal("command group must own the title, with only description above the table")
	}
	grid := tableRows[1].(woxwidget.Stateful)
	state := grid.CreateState()
	state.InitState(woxwidget.StateContext{}, grid.Widget)
	rendered := state.Build(woxwidget.StateContext{}, grid.Widget).(woxwidget.Stack).Children[1].Child.(woxwidget.Flex)
	header := rendered.Children[0].(woxwidget.Flex).Children[0].(woxwidget.ScrollView).Child.(woxwidget.Flex)
	if header.Children[0].(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Flex).Children[0].(woxwidget.TextBlock).Value != "Name" {
		t.Fatal("command table should expose Flutter's localized name column")
	}
	body := pluginTableScrollContent(t, rendered.Children[1]).(woxwidget.Flex).Children[0].(woxwidget.ScrollView).Child.(woxwidget.LazyList)
	firstCell := body.ItemBuilder(0).(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Container).Child.(woxwidget.Clip).Child.(woxwidget.Align).Child.(woxwidget.Semantics)
	if firstCell.Role != woxui.AccessibilityRoleText || firstCell.Label != "fix" || firstCell.Value != "fix" {
		t.Fatalf("first command semantics = %#v, want accessible command text", firstCell)
	}
	firstCommand := firstCell.Child.(woxwidget.TextBlock).Value
	if firstCommand != "fix" {
		t.Fatalf("first command = %q, want Flutter's command sort order", firstCommand)
	}
}

func TestPluginInstalledToolsUseReadonlyTable(t *testing.T) {
	plugins := newPluginSettingsController(CommonDeps{})
	plugins.SetPlugins([]pluginSettingsPlugin{{
		ID: "notes", Name: "Notes",
		Tools: []contract.PluginContribution{
			{Name: "open_note", Description: "Open a note"},
			{Name: "create_note", Description: "Create a note"},
		},
	}})
	plugins.SetSelected(0)
	plugins.SetForm(&pluginSettingsFormState{formFieldsState: formFieldsState{definitions: []formDefinition{pluginTriggerKeywordDefinition()}}})
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.uiCall = func(callback func()) error {
		callback()
		return nil
	}
	a.pluginSettings = plugins
	a.bindPluginSettings()
	a.language.translations = map[string]string{
		"ui_plugin_tools_tip":            "Tool help",
		"ui_plugin_tool_name_column":     "Name",
		"ui_plugin_tool_desc_column":     "Description",
		"ui_plugin_tab_tools":            "Tools",
		"ui_plugin_tab_commands":         "Commands",
		"ui_plugin_tab_settings":         "Settings",
		"ui_plugin_tab_trigger_keywords": "Keywords",
		"ui_plugin_tab_privacy":          "Privacy",
	}
	props := a.pluginSettings.pluginDetailProps(settingsSnapshot{plugins: plugins.Snapshot()}, 800, 600, 1)
	if props.Editor == nil || props.Editor.Tools == nil || props.Editor.Tools.Intro != "" || len(props.Editor.Tools.Rows) != 1 {
		t.Fatalf("tool form = %#v, want one readonly table", props.Editor)
	}
	if props.Editor.Tools.SectionLabel != "Tools" {
		t.Fatalf("tool section = %q, want Tools", props.Editor.Tools.SectionLabel)
	}
	table := props.Editor.Tools.Rows[0].(woxwidget.Keyed).Child.(woxwidget.Container)
	tableRows := table.Child.(woxwidget.Flex).Children
	titleBlock := tableRows[0].(woxwidget.Flex).Children[0].(woxwidget.Expanded).Child.(woxwidget.Container).Child.(woxwidget.Flex)
	if len(titleBlock.Children) != 1 || titleBlock.Children[0].(woxwidget.TextBlock).Value != "Tool help" {
		t.Fatal("tool group must own the title, with only description above the table")
	}
	grid := tableRows[1].(woxwidget.Stateful)
	state := grid.CreateState()
	state.InitState(woxwidget.StateContext{}, grid.Widget)
	rendered := state.Build(woxwidget.StateContext{}, grid.Widget).(woxwidget.Stack).Children[1].Child.(woxwidget.Flex)
	body := pluginTableScrollContent(t, rendered.Children[1]).(woxwidget.Flex).Children[0].(woxwidget.ScrollView).Child.(woxwidget.LazyList)
	firstCell := body.ItemBuilder(0).(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Container).Child.(woxwidget.Clip).Child.(woxwidget.Align).Child.(woxwidget.Semantics)
	if firstCell.Label != "create_note" {
		t.Fatalf("first tool = %q, want name sort order", firstCell.Label)
	}
	if ops := pluginTableOperationButtons(t, props.Editor.Tools.Rows[0]); len(ops) != 0 {
		t.Fatalf("installed tools must be read-only, got operations %#v", ops)
	}
}

func TestPluginOmitsEmptyToolAndWidgetSections(t *testing.T) {
	plugins := newPluginSettingsController(CommonDeps{})
	plugins.SetPlugins([]pluginSettingsPlugin{{ID: "empty", Name: "Empty"}})
	plugins.SetSelected(0)
	plugins.SetForm(&pluginSettingsFormState{formFieldsState: formFieldsState{definitions: []formDefinition{pluginTriggerKeywordDefinition()}}})
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.uiCall = func(callback func()) error {
		callback()
		return nil
	}
	a.pluginSettings = plugins
	a.bindPluginSettings()
	a.language.translations = map[string]string{
		"ui_plugin_tab_settings":         "Settings",
		"ui_plugin_tab_trigger_keywords": "Keywords",
		"ui_plugin_tab_privacy":          "Privacy",
	}
	props := a.pluginSettings.pluginDetailProps(settingsSnapshot{plugins: plugins.Snapshot()}, 800, 600, 1)
	if props.Editor == nil || props.Editor.Tools != nil || props.Editor.Widgets != nil {
		t.Fatalf("empty tools and widgets must omit their sections, got %#v", props.Editor)
	}
}

// TestPluginWidgetSectionUsesInstalledDeclarations renders a disabled provider with no active cards.
func TestPluginWidgetSectionUsesInstalledDeclarations(t *testing.T) {
	items, err := pluginSettingsPluginsFromContract([]contract.PluginCatalogItem{{
		ID: "media", IsDisable: true, IsInstalled: true, Widgets: []widgetmodel.Declaration{{Name: "Now playing", Template: widgetmodel.Media}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.language.translations = map[string]string{"ui_widget_title": "Widgets"}
	c := a.pluginSettings
	c.SetPlugins(items)
	c.SetSelected(0)
	c.SetForm(&pluginSettingsFormState{formFieldsState: formFieldsState{definitions: []formDefinition{pluginTriggerKeywordDefinition()}}})
	props := c.pluginDetailProps(settingsSnapshot{plugins: c.Snapshot()}, 600, 480, 1)
	section := props.Editor.Widgets
	if section == nil || section.SectionLabel != "Widgets" || len(section.Rows) != 1 {
		t.Fatalf("widget section = %+v", section)
	}
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return section.Rows[0] })
	defer host.Dispose()
	host.AttachServices(formTableHostServices{})
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 600, Height: 300}, PixelSize: woxui.PixelSize{Width: 600, Height: 300}, Scale: 1})
	if _, ok := host.BoundsForKey("plugin-widgets-row-0-thumbnail"); !ok {
		t.Fatal("disabled provider should still show its static preview")
	}
	var cells []string
	for _, node := range host.Snapshot().Tree.Nodes {
		if strings.HasPrefix(node.AutomationID, "plugin-widgets-row-0-cell-") {
			cells = append(cells, node.Value)
		}
	}
	if !reflect.DeepEqual(cells, []string{"Now playing"}) {
		t.Fatalf("widget cells = %v, want the name alone for a widget without a description", cells)
	}
}

func TestPluginKeywordAndCommandQueryText(t *testing.T) {
	if got := pluginKeywordQueryText("cb"); got != "cb " {
		t.Fatalf("keyword query = %q, want a trailing space so the plugin activates", got)
	}
	if got := pluginKeywordQueryText("*"); got != "" {
		t.Fatalf("global keyword query = %q, want empty so the launcher can scope the plugin", got)
	}
	if got := pluginCommandQueryText([]string{"cb"}, "fav"); got != "cb fav " {
		t.Fatalf("command query = %q, want trigger, command, and trailing space", got)
	}
	if got := pluginCommandQueryText([]string{"*"}, "set-volume"); got != "set-volume " {
		t.Fatalf("global command query = %q, want the command with a trailing space", got)
	}
}

func TestPluginInstalledTablesOfferQueryTest(t *testing.T) {
	plugins := newPluginSettingsController(CommonDeps{})
	plugin := pluginSettingsPlugin{
		ID: "clipboard", Name: "Clipboard", TriggerKeywords: []string{"cb"},
		Commands: []pluginCommand{{Command: "fav", Description: "Favorites"}, {Command: "paste", Description: "Paste"}},
		Setting:  pluginSettingsData{TriggerKeywords: []string{"cb"}},
	}
	plugins.SetPlugins([]pluginSettingsPlugin{plugin})
	plugins.SetSelected(0)
	plugins.SetForm(&pluginSettingsFormState{formFieldsState: newFormFieldsState(
		[]formDefinition{pluginTriggerKeywordDefinition()},
		map[string]string{"TriggerKeywords": encodePluginTriggerKeywordRows([]string{"cb"})},
		true,
	)})
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.uiCall = func(callback func()) error {
		callback()
		return nil
	}
	a.pluginSettings = plugins
	a.bindPluginSettings()
	a.language.translations = map[string]string{
		"ui_plugin_commands_tip":           "Command help",
		"ui_plugin_command_name_column":    "Name",
		"ui_plugin_command_desc_column":    "Description",
		"ui_plugin_no_commands":            "No commands",
		"ui_plugin_tab_commands":           "Commands",
		"ui_plugin_tab_settings":           "Settings",
		"ui_plugin_tab_description":        "Description",
		"ui_plugin_tab_trigger_keywords":   "Keywords",
		"ui_plugin_tab_privacy":            "Privacy",
		"ui_plugin_trigger_keywords_tip":   "Keyword help",
		"ui_plugin_trigger_keyword_column": "Keyword",
		"ui_plugin_test_keyword":           "Test this keyword",
		"ui_plugin_test_command":           "Test this command",
		"ui_operation":                     "Operation",
		"ui_add":                           "Add",
		"ui_setting_theme_edit":            "Edit",
		"ui_clone_row":                     "Clone",
		"ui_delete":                        "Delete",
	}
	props := a.pluginSettings.pluginDetailProps(settingsSnapshot{plugins: plugins.Snapshot()}, 800, 600, 1)
	if props.Editor == nil || props.Editor.Keywords == nil || props.Editor.Commands == nil {
		t.Fatal("installed plugin detail should include keyword and command tables")
	}

	keywordOps := pluginTableOperationButtons(t, props.Editor.Keywords.Rows[0])
	if len(keywordOps) != 4 || keywordOps[0].ID != "plugin-settings-field-0-row-0-test-query" || keywordOps[0].Label != "Test this keyword" || keywordOps[0].OnTap == nil {
		t.Fatalf("keyword operations = %+v, want a leading test action", keywordOps)
	}

	commandOps := pluginTableOperationButtons(t, props.Editor.Commands.Rows[0])
	if len(commandOps) != 1 || commandOps[0].ID != "plugin-commands-row-0-test-query" || commandOps[0].Label != "Test this command" || commandOps[0].OnTap == nil {
		t.Fatalf("command operations = %+v, want only a test action", commandOps)
	}
}

func TestPluginGlobalTriggerKeywordOmitsQueryTest(t *testing.T) {
	plugins := newPluginSettingsController(CommonDeps{})
	plugin := pluginSettingsPlugin{
		ID: "sys", Name: "System", TriggerKeywords: []string{"*"},
		Setting: pluginSettingsData{TriggerKeywords: []string{"*"}},
	}
	plugins.SetPlugins([]pluginSettingsPlugin{plugin})
	plugins.SetSelected(0)
	plugins.SetForm(&pluginSettingsFormState{formFieldsState: newFormFieldsState(
		[]formDefinition{pluginTriggerKeywordDefinition()},
		map[string]string{"TriggerKeywords": encodePluginTriggerKeywordRows([]string{"*"})},
		true,
	)})
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.uiCall = func(callback func()) error {
		callback()
		return nil
	}
	a.pluginSettings = plugins
	a.bindPluginSettings()
	a.language.translations = map[string]string{
		"ui_plugin_tab_trigger_keywords":   "Keywords",
		"ui_plugin_tab_settings":           "Settings",
		"ui_plugin_tab_description":        "Description",
		"ui_plugin_tab_privacy":            "Privacy",
		"ui_plugin_tab_commands":           "Commands",
		"ui_plugin_trigger_keywords_tip":   "Keyword help",
		"ui_plugin_trigger_keyword_column": "Keyword",
		"ui_plugin_trigger_keyword_global": "Global trigger",
		"ui_plugin_test_keyword":           "Test this keyword",
		"ui_add":                           "Add",
		"ui_setting_theme_edit":            "Edit",
		"ui_clone_row":                     "Clone",
		"ui_delete":                        "Delete",
		"ui_operation":                     "Operation",
	}
	props := a.pluginSettings.pluginDetailProps(settingsSnapshot{plugins: plugins.Snapshot()}, 800, 600, 1)
	if props.Editor == nil || props.Editor.Keywords == nil {
		t.Fatal("installed plugin detail should include the keyword table")
	}
	ops := pluginTableOperationButtons(t, props.Editor.Keywords.Rows[0])
	if len(ops) != 3 {
		t.Fatalf("global keyword operations = %+v, want edit, clone, and delete without a test action", ops)
	}
	for _, op := range ops {
		if op.ID == "plugin-settings-field-0-row-0-test-query" {
			t.Fatal("global trigger keywords should not expose a query test action")
		}
	}
}

func TestPluginStoreTablesOmitQueryTest(t *testing.T) {
	plugins := newPluginSettingsController(CommonDeps{})
	plugins.SetPlugins([]pluginSettingsPlugin{{
		ID: "clipboard", Name: "Clipboard", IsInstalled: true, TriggerKeywords: []string{"cb"},
		Commands: []pluginCommand{{Command: "fav", Description: "Favorites"}},
	}})
	plugins.SetSelected(0)
	plugins.SetPluginsStore(true)
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.pluginSettings = plugins
	a.bindPluginSettings()
	a.language.translations = map[string]string{
		"ui_plugin_commands_tip":            "Command help",
		"ui_plugin_command_name_column":     "Name",
		"ui_plugin_command_desc_column":     "Description",
		"ui_plugin_no_commands":             "No commands",
		"ui_plugin_tab_commands":            "Commands",
		"ui_plugin_trigger_keywords_tip":    "Keyword help",
		"ui_plugin_trigger_keyword_column":  "Keyword",
		"ui_plugin_trigger_keyword_tooltip": "Keyword tip",
		"ui_plugin_no_trigger_keywords":     "No keywords",
	}
	props := a.pluginSettings.pluginDetailProps(settingsSnapshot{plugins: plugins.Snapshot()}, 800, 600, 1)
	if props.Store == nil || props.Store.Keywords == nil || props.Store.Commands == nil {
		t.Fatal("store plugin detail should include keyword and command tables")
	}
	if ops := pluginTableOperationButtons(t, props.Store.Keywords.Rows[0]); len(ops) != 0 {
		t.Fatalf("store keyword operations = %+v, want none", ops)
	}
	if ops := pluginTableOperationButtons(t, props.Store.Commands.Rows[0]); len(ops) != 0 {
		t.Fatalf("store command operations = %+v, want none", ops)
	}
}

func pluginTableOperationButtons(t *testing.T, tableWidget woxwidget.Widget) []woxcomponent.IconButtonProps {
	return pluginTableOperationButtonsAt(t, tableWidget, 0)
}

func pluginTableOperationButtonsAt(t *testing.T, tableWidget woxwidget.Widget, rowIndex int) []woxcomponent.IconButtonProps {
	t.Helper()
	actions := pluginTableOperationActionWidgetsAt(t, tableWidget, rowIndex)
	buttons := make([]woxcomponent.IconButtonProps, 0, len(actions))
	for _, action := range actions {
		buttons = append(buttons, pluginTableOperationIconButton(t, action))
	}
	return buttons
}

func pluginTableOperationActionWidgetsAt(t *testing.T, tableWidget woxwidget.Widget, rowIndex int) []woxwidget.Widget {
	t.Helper()
	table := tableWidget.(woxwidget.Keyed).Child.(woxwidget.Container)
	children := table.Child.(woxwidget.Flex).Children
	grid, ok := children[len(children)-1].(woxwidget.Stateful)
	if !ok {
		t.Fatalf("table grid = %T, want stateful grid", children[len(children)-1])
	}
	state := grid.CreateState()
	state.InitState(woxwidget.StateContext{}, grid.Widget)
	rendered := state.Build(woxwidget.StateContext{}, grid.Widget).(woxwidget.Stack).Children[1].Child.(woxwidget.Flex)
	bodyContent := pluginTableScrollContent(t, rendered.Children[1])
	body, ok := bodyContent.(woxwidget.Flex)
	if !ok {
		t.Fatalf("table body = %T, want a horizontal row of columns and operations", bodyContent)
	}
	if len(body.Children) < 2 {
		return nil
	}
	var row woxwidget.Widget
	switch operationRows := body.Children[1].(type) {
	case woxwidget.Flex:
		if rowIndex < 0 || rowIndex >= len(operationRows.Children) {
			return nil
		}
		row = operationRows.Children[rowIndex]
	case woxwidget.LazyList:
		if rowIndex < 0 || rowIndex >= operationRows.ItemCount {
			return nil
		}
		row = operationRows.ItemBuilder(rowIndex)
	default:
		return nil
	}
	return row.(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Flex).Children
}

func pluginTableScrollContent(t *testing.T, body woxwidget.Widget) woxwidget.Widget {
	t.Helper()
	switch typed := body.(type) {
	case woxwidget.Stateful:
		state := typed.CreateState()
		state.InitState(woxwidget.StateContext{}, typed.Widget)
		return pluginTableScrollContent(t, state.Build(woxwidget.StateContext{}, typed.Widget))
	case woxwidget.Gesture:
		return pluginTableScrollContent(t, typed.Child)
	case woxwidget.Stack:
		if len(typed.Children) == 0 {
			t.Fatal("scroll stack is empty")
		}
		return pluginTableScrollContent(t, typed.Children[0].Child)
	case woxwidget.ScrollView:
		return typed.Child
	case woxwidget.Flex:
		return typed
	default:
		t.Fatalf("table scroll body = %T", body)
		return nil
	}
}

func pluginTableOperationIconButton(t *testing.T, action woxwidget.Widget) woxcomponent.IconButtonProps {
	t.Helper()
	stateful, ok := action.(woxwidget.Stateful)
	if !ok {
		t.Fatalf("operation action = %T, want icon button", action)
	}
	if props, ok := stateful.Widget.(woxcomponent.IconButtonProps); ok {
		return props
	}
	built := stateful.CreateState().Build(woxwidget.StateContext{}, stateful.Widget)
	if nested, ok := built.(woxwidget.Stateful); ok {
		if props, ok := nested.Widget.(woxcomponent.IconButtonProps); ok {
			return props
		}
	}
	t.Fatalf("operation action widget = %T, want icon button props", stateful.Widget)
	return woxcomponent.IconButtonProps{}
}

func TestPreparePluginSettingSaveValuesPersistsText(t *testing.T) {
	for _, fieldType := range []string{"textbox", "password"} {
		for _, change := range [][2]string{{"", "secret"}, {"secret", "updated"}, {"secret", ""}} {
			t.Run(fieldType+"/"+change[0]+"/"+change[1], func(t *testing.T) {
				state := &pluginSettingsFormState{
					formFieldsState: formFieldsState{
						definitions: []formDefinition{{Type: fieldType, Value: formDefinitionValue{Key: "api_key"}}},
						values:      map[string]string{"api_key": change[1]},
					},
					initial: map[string]string{"api_key": change[0]},
				}
				if !pluginFormDirty(state.definitions, state.values, state.initial) {
					t.Fatal("changed field should mark the form dirty")
				}
				submitted, persisted, err := preparePluginSettingSaveValues(state)
				if err != nil {
					t.Fatalf("prepare setting: %v", err)
				}
				for _, values := range []map[string]string{submitted, persisted} {
					if value, exists := values["api_key"]; !exists || value != change[1] {
						t.Fatalf("api_key = %q (present %v), want %q", value, exists, change[1])
					}
				}
			})
		}
	}
}

func TestSelectPluginRevertsInvalidRequiredSetting(t *testing.T) {
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.pluginSettings.SetPlugins([]pluginSettingsPlugin{
		{
			ID: "yt", Name: "YouTube",
			SettingDefinitions: []formDefinition{{
				Type: "textbox", Value: formDefinitionValue{Key: "api_key", Validators: []formValidator{{Type: "not_empty"}}},
			}},
			Setting: pluginSettingsData{Settings: map[string]string{"api_key": "secret"}},
		},
		{ID: "other", Name: "Other"},
	})
	a.pluginSettings.setPluginSelectionLocked(0)
	form := a.pluginSettings.Form()
	if form == nil {
		t.Fatal("youtube form should be built")
	}
	form.values["api_key"] = ""

	a.pluginSettings.selectPlugin(1)
	if a.pluginSettings.Selected() != 1 {
		t.Fatalf("selected = %d, want to leave YouTube even when the empty key cannot be saved", a.pluginSettings.Selected())
	}
	a.pluginSettings.selectPlugin(0)
	form = a.pluginSettings.Form()
	if form == nil || form.values["api_key"] != "secret" {
		t.Fatalf("api_key after return = %q, want the last saved value", form.values["api_key"])
	}
}

func TestPluginSettingSaveReconcileRebuildsFormReplacedDuringSave(t *testing.T) {
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.pluginSettings.SetPlugins([]pluginSettingsPlugin{{
		ID: "app", Name: "Apps",
		SettingDefinitions: []formDefinition{{Type: "textbox", Value: formDefinitionValue{
			Key: "accessKey", Validators: []formValidator{{Type: "not_empty"}},
		}}},
		Setting: pluginSettingsData{Settings: map[string]string{}},
	}})
	a.pluginSettings.setPluginSelectionLocked(0)
	replaced := a.pluginSettings.Form()
	if replaced == nil || replaced.values["accessKey"] != "" {
		t.Fatal("switch-back should first rebuild from the settings saved before this request")
	}
	submitted := &pluginSettingsFormState{pluginID: "app"}

	resubmit := a.pluginSettings.reconcilePluginSettingSave(submitted, "app", map[string]string{"accessKey": "saved-key"}, map[string]string{"accessKey": "saved-key"}, nil)
	form := a.pluginSettings.Form()
	if resubmit || form == nil || form == replaced || form.values["accessKey"] != "saved-key" || len(form.fieldErrors) != 0 {
		t.Fatalf("reconciled form = %v resubmit=%v value=%q errors=%v", form == replaced, resubmit, formValue(form, "accessKey"), formErrors(form))
	}
}

func TestPluginSettingSaveReconcileKeepsEditOnReplacementForm(t *testing.T) {
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	definition := formDefinition{Type: "textbox", Value: formDefinitionValue{Key: "accessKey"}}
	a.pluginSettings.SetPlugins([]pluginSettingsPlugin{{
		ID: "app", Name: "Apps",
		SettingDefinitions: []formDefinition{definition},
		Setting:            pluginSettingsData{Settings: map[string]string{"accessKey": "saved-key"}},
	}})
	a.pluginSettings.setPluginSelectionLocked(0)
	form := a.pluginSettings.Form()
	form.values["accessKey"] = "typed-during-save"
	submitted := &pluginSettingsFormState{pluginID: "app"}

	resubmit := a.pluginSettings.reconcilePluginSettingSave(submitted, "app", map[string]string{"accessKey": "saved-key"}, map[string]string{"accessKey": "saved-key"}, nil)
	if resubmit || a.pluginSettings.Form() != form || form.values["accessKey"] != "typed-during-save" {
		t.Fatalf("replacement edit = %q resubmit=%v same=%v", form.values["accessKey"], resubmit, a.pluginSettings.Form() == form)
	}
}

func TestPluginSettingSaveReconcileResubmitsEditOnOriginalForm(t *testing.T) {
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	definition := formDefinition{Type: "textbox", Value: formDefinitionValue{Key: "accessKey"}}
	a.pluginSettings.SetPlugins([]pluginSettingsPlugin{{
		ID: "app", Name: "Apps",
		SettingDefinitions: []formDefinition{definition},
		Setting:            pluginSettingsData{Settings: map[string]string{}},
	}})
	a.pluginSettings.setPluginSelectionLocked(0)
	form := a.pluginSettings.Form()
	form.saving = true
	form.values["accessKey"] = "typed-during-save"

	resubmit := a.pluginSettings.reconcilePluginSettingSave(form, "app", map[string]string{"accessKey": "saved-key"}, map[string]string{"accessKey": "saved-key"}, nil)
	if !resubmit || form.saving || form.initial["accessKey"] != "saved-key" || form.values["accessKey"] != "typed-during-save" {
		t.Fatalf("original form resubmit=%v saving=%v initial=%q value=%q", resubmit, form.saving, form.initial["accessKey"], form.values["accessKey"])
	}
}

func TestPluginSelectionRefreshSkipsFormWhileSaveInFlight(t *testing.T) {
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.pluginSettings.SetPlugins([]pluginSettingsPlugin{{
		ID: "app", Name: "Apps",
		SettingDefinitions: []formDefinition{{Type: "textbox", Value: formDefinitionValue{
			Key: "accessKey", Validators: []formValidator{{Type: "not_empty"}},
		}}},
		Setting: pluginSettingsData{Settings: map[string]string{"accessKey": "temporary-key"}},
	}})
	a.pluginSettings.setPluginSelectionLocked(0)
	form := a.pluginSettings.Form()
	form.saving = true
	form.initial["accessKey"] = ""
	form.values["accessKey"] = ""

	a.pluginSettings.setPluginSelectionLocked(0)
	if a.pluginSettings.Form() != form || form.values["accessKey"] != "" {
		t.Fatalf("in-flight refresh replaced the cleared field with %q", formValue(a.pluginSettings.Form(), "accessKey"))
	}
}

// TestPluginSelectionRefreshPreservesEditsAndUpdatesDisplayFields covers catalog refresh during editing and saving.
func TestPluginSelectionRefreshPreservesEditsAndUpdatesDisplayFields(t *testing.T) {
	for _, test := range []struct {
		name   string
		saving bool
		dirty  bool
	}{
		{name: "value save in flight", saving: true},
		{name: "unsaved edits", dirty: true},
		{name: "value save with unsaved edits", saving: true, dirty: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
			defer a.cancel()
			item := pluginSettingsPlugin{
				ID: "file", Name: "File Search",
				SettingDefinitions: []formDefinition{
					{Type: "fileIndexService", Value: formDefinitionValue{Key: "service", Status: "Update required", Detail: "2.8.2 → 2.8.3", Actions: []formServiceAction{{ID: "start", Enabled: true}}}},
					{Type: "textbox", Value: formDefinitionValue{Key: "directory"}},
					{Type: "stats", Value: formDefinitionValue{Key: "stats", Rows: []formStatsRow{{Label: "Files", Value: "10"}}}},
					{Type: "label", Value: formDefinitionValue{Content: "old first"}},
					{Type: "label", Value: formDefinitionValue{Content: "old second"}},
				},
				Setting: pluginSettingsData{Settings: map[string]string{"directory": "saved"}},
			}
			a.pluginSettings.SetPlugins([]pluginSettingsPlugin{item})
			a.pluginSettings.setPluginSelectionLocked(0)
			form := a.pluginSettings.Form()
			form.saving = test.saving
			wantValue := "saved"
			if test.dirty {
				wantValue = "unsaved"
				form.values["directory"] = wantValue
			}
			item.SettingDefinitions = []formDefinition{
				{Type: "fileIndexService", Value: formDefinitionValue{Key: "service", Status: "Running", Detail: "2.8.3", Actions: []formServiceAction{{ID: "uninstall", Enabled: true}}}},
				{Type: "textbox", Value: formDefinitionValue{Key: "directory", DefaultValue: "new default"}},
				{Type: "stats", Value: formDefinitionValue{Key: "stats", Rows: []formStatsRow{{Label: "Files", Value: "20"}}}},
				{Type: "label", Value: formDefinitionValue{Content: "new first"}},
				{Type: "label", Value: formDefinitionValue{Content: "new second"}},
			}
			a.pluginSettings.SetPlugins([]pluginSettingsPlugin{item})

			a.pluginSettings.setPluginSelectionLocked(0)

			if a.pluginSettings.Form() != form || form.values["directory"] != wantValue || form.initial["directory"] != "saved" || form.saving != test.saving {
				t.Fatal("service refresh replaced the retained form or changed its edits/save state")
			}
			service := form.definitions[1].Value
			if service.Status != "Running" || service.Detail != "2.8.3" || len(service.Actions) != 1 || service.Actions[0].ID != "uninstall" {
				t.Fatalf("service row retained stale update state: %+v", service)
			}
			if form.definitions[2].Value.DefaultValue != "" || form.definitions[3].Value.Rows[0].Value != "20" || form.definitions[4].Value.Content != "new first" || form.definitions[5].Value.Content != "new second" {
				t.Fatal("refresh must preserve editable definitions and update every display row independently")
			}
		})
	}
}

type pluginSettingActionTestServices struct {
	contract.Services
	actionErr error
	release   chan struct{}
}

func (s pluginSettingActionTestServices) ExecutePluginSettingAction(context.Context, string, string, string) error {
	<-s.release
	return s.actionErr
}

func (s pluginSettingActionTestServices) Plugins(context.Context, string, contract.PluginCatalog) ([]contract.PluginCatalogItem, error) {
	return []contract.PluginCatalogItem{{ID: "file", SettingDefinitions: definition.PluginSettingDefinitions{{
		Type:  definition.PluginSettingDefinitionTypeFileIndexService,
		Value: &definition.PluginSettingValueService{Key: "service", Status: "Running", Detail: "2.8.3"},
	}}}}, nil
}

// TestPluginSettingActionDoesNotOwnFormSaveState exercises completion across a form refresh without a native service or UAC.
func TestPluginSettingActionDoesNotOwnFormSaveState(t *testing.T) {
	for _, actionErr := range []error{nil, fmt.Errorf("service action failed")} {
		t.Run(fmt.Sprint(actionErr), func(t *testing.T) {
			a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
			defer a.cancel()
			release := make(chan struct{})
			a.services = pluginSettingActionTestServices{actionErr: actionErr, release: release}
			a.bindPluginSettings()
			a.pluginSettings.SetPlugins([]pluginSettingsPlugin{{ID: "file", SettingDefinitions: []formDefinition{{
				Type: "fileIndexService", Value: formDefinitionValue{Key: "service", Status: "Update required"},
			}}}})
			a.pluginSettings.setPluginSelectionLocked(0)
			original := a.pluginSettings.Form()
			original.status = "existing form status"
			finished := make(chan struct{}, 1)
			// The service stays blocked while the test edits the form. Completion then
			// runs inline, including nested window lookups, before publishing the result.
			a.uiCall = func(fn func()) error {
				fn()
				if a.pluginSettings.settingAction.actionID == "" {
					select {
					case finished <- struct{}{}:
					default:
					}
				}
				return nil
			}
			a.pluginSettings.runPluginServiceAction("start")
			if original.saving || original.status != "existing form status" || a.pluginSettings.Snapshot().PluginSettingAction.actionID != "start" {
				t.Fatal("service progress must be independent of editable values and their save status")
			}
			a.pluginSettings.setPluginSelectionLocked(0)
			if a.pluginSettings.Form() == original || a.pluginSettings.settingAction.actionID != "start" {
				t.Fatal("form replacement must not discard action progress")
			}
			close(release)
			select {
			case <-finished:
			case <-time.After(5 * time.Second):
				t.Fatal("setting action did not finish")
			}
			form := a.pluginSettings.Form()
			if form.saving || form.statusError {
				t.Fatal("service completion changed form save state")
			}
			if actionErr == nil {
				if form.definitions[1].Value.Status != "Running" || a.pluginSettings.settingAction.errorText != "" {
					t.Fatal("successful service action did not refresh the current page")
				}
			} else if a.pluginSettings.settingAction.errorText != actionErr.Error() {
				t.Fatal("service error was lost when the form changed")
			}
		})
	}
}

func formValue(form *pluginSettingsFormState, key string) string {
	if form == nil {
		return ""
	}
	return form.values[key]
}

func formErrors(form *pluginSettingsFormState) map[string]string {
	if form == nil {
		return nil
	}
	return form.fieldErrors
}

func TestBlurPluginFormFieldShowsNotEmptyError(t *testing.T) {
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.language.translations = map[string]string{"ui_validator_value_can_not_be_empty": "Value cannot be empty"}
	definition := formDefinition{Type: "textbox", Value: formDefinitionValue{Key: "api_key", Validators: []formValidator{{Type: "not_empty"}}}}
	a.pluginSettings.SetForm(&pluginSettingsFormState{
		pluginID:        "yt",
		formFieldsState: newFormFieldsState([]formDefinition{definition}, map[string]string{"api_key": "secret"}, true),
		initial:         map[string]string{"api_key": "secret"},
	})

	a.pluginSettings.setPluginFormText(0, "")
	a.pluginSettings.blurPluginFormField(0)
	form := a.pluginSettings.Form()
	if form == nil {
		t.Fatal("plugin form should still be open")
	}
	if got := form.fieldErrors["api_key"]; got != "Value cannot be empty" {
		t.Fatalf("api_key error = %q, want the not_empty message under the field", got)
	}

	a.pluginSettings.setPluginFormText(0, "new-key")
	if _, exists := a.pluginSettings.Form().fieldErrors["api_key"]; exists {
		t.Fatal("editing the field should clear its validation error")
	}
}

func TestDeactivatePluginFormShowsNotEmptyError(t *testing.T) {
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.language.translations = map[string]string{"ui_validator_value_can_not_be_empty": "Value cannot be empty"}
	definition := formDefinition{Type: "textbox", Value: formDefinitionValue{Key: "api_key", Validators: []formValidator{{Type: "not_empty"}}}}
	a.pluginSettings.SetForm(&pluginSettingsFormState{
		pluginID:        "yt",
		formFieldsState: newFormFieldsState([]formDefinition{definition}, map[string]string{"api_key": ""}, true),
		initial:         map[string]string{"api_key": "secret"},
	})

	a.pluginSettings.deactivatePluginForm()
	form := a.pluginSettings.Form()
	if form == nil {
		t.Fatal("plugin form should still be open")
	}
	if got := form.fieldErrors["api_key"]; got != "Value cannot be empty" {
		t.Fatalf("api_key error = %q, want the not_empty message after blur", got)
	}
	if form.values["api_key"] != "" {
		t.Fatalf("staged api_key = %q, want to keep the empty edit until the user leaves the plugin", form.values["api_key"])
	}
}

func TestPluginDetailRendersRequiredSettingErrorUnderField(t *testing.T) {
	plugins := newPluginSettingsController(CommonDeps{})
	plugins.SetPlugins([]pluginSettingsPlugin{{ID: "yt", Name: "YouTube"}})
	plugins.SetSelected(0)
	plugins.SetForm(&pluginSettingsFormState{
		pluginID: "yt",
		formFieldsState: newFormFieldsState([]formDefinition{
			pluginTriggerKeywordDefinition(),
			{Type: "textbox", Value: formDefinitionValue{Key: "api_key", Label: "API Key"}},
		}, map[string]string{"api_key": ""}, true),
		fieldErrors: map[string]string{"api_key": "Value cannot be empty"},
	})
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.pluginSettings = plugins
	a.bindPluginSettings()
	a.language.translations = map[string]string{
		"ui_plugin_tab_settings":         "Settings",
		"ui_plugin_tab_commands":         "Commands",
		"ui_plugin_tab_description":      "Description",
		"ui_plugin_tab_trigger_keywords": "Keywords",
		"ui_plugin_tab_privacy":          "Privacy",
		"ui_plugin_no_settings":          "No settings",
		"ui_plugin_no_settings_subtitle": "This plugin has no settings",
	}
	props := a.pluginSettings.pluginDetailProps(settingsSnapshot{plugins: plugins.Snapshot()}, 800, 600, 1)
	if props.Editor == nil || props.Editor.Form == nil || len(props.Editor.Form.Rows) == 0 {
		t.Fatal("plugin settings form should include the API Key field")
	}
	errorNode, ok := findPluginSemanticsByAutomationID(props.Editor.Form.Rows[0], "plugin-settings-field-1-error")
	if !ok {
		t.Fatal("cleared required setting is missing plugin-settings-field-1-error")
	}
	if errorNode.Label != "Value cannot be empty" {
		t.Fatalf("field error = %q, want Value cannot be empty", errorNode.Label)
	}
}

func TestPluginSettingSaveErrorAppearsUnderHotkey(t *testing.T) {
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.pluginSettings.SetPlugins([]pluginSettingsPlugin{{ID: "test", Name: "Test"}})
	a.pluginSettings.SetSelected(0)
	form := &pluginSettingsFormState{pluginID: "test", saving: true, formFieldsState: newFormFieldsState([]formDefinition{
		pluginTriggerKeywordDefinition(), {Type: "hotkey", Value: formDefinitionValue{Key: "hotkey", Label: "Hotkey"}},
	}, map[string]string{"hotkey": "hold:right_shift"}, true)}
	a.pluginSettings.SetForm(form)
	err := &contract.PluginSettingUpdateError{Key: "hotkey", Err: errors.New("hotkey unavailable")}
	if a.pluginSettings.reconcilePluginSettingSave(form, "test", map[string]string{"hotkey": "hold:right_shift"}, nil, err) {
		t.Fatal("failed value should not be resubmitted")
	}
	if form.status != "" || form.fieldErrors["hotkey"] != "hotkey unavailable" {
		t.Fatalf("status = %q, field errors = %v", form.status, form.fieldErrors)
	}
	props := a.pluginSettings.pluginDetailProps(settingsSnapshot{plugins: a.pluginSettings.Snapshot()}, 800, 600, 1)
	node, ok := findPluginSemanticsByAutomationID(props.Editor.Form.Rows[0], "plugin-settings-field-1-error")
	if !ok || node.Label != "hotkey unavailable" {
		t.Fatalf("missing inline hotkey error: %+v", node)
	}
	form.values["hotkey"] = "hold:left_shift"
	form.fieldErrors = nil
	if !a.pluginSettings.reconcilePluginSettingSave(form, "test", map[string]string{"hotkey": "hold:right_shift"}, nil, err) || len(form.fieldErrors) != 0 {
		t.Fatal("a stale failure should resubmit the edited value without showing its error")
	}
}

func findPluginSemanticsByAutomationID(widget woxwidget.Widget, automationID string) (woxwidget.Semantics, bool) {
	switch node := widget.(type) {
	case woxwidget.Semantics:
		if node.AutomationID == automationID {
			return node, true
		}
		return findPluginSemanticsByAutomationID(node.Child, automationID)
	case woxwidget.Keyed:
		return findPluginSemanticsByAutomationID(node.Child, automationID)
	case woxwidget.Container:
		return findPluginSemanticsByAutomationID(node.Child, automationID)
	case woxwidget.Expanded:
		return findPluginSemanticsByAutomationID(node.Child, automationID)
	case woxwidget.Align:
		return findPluginSemanticsByAutomationID(node.Child, automationID)
	case woxwidget.Clip:
		return findPluginSemanticsByAutomationID(node.Child, automationID)
	case woxwidget.Flex:
		for _, child := range node.Children {
			if found, ok := findPluginSemanticsByAutomationID(child, automationID); ok {
				return found, true
			}
		}
	}
	return woxwidget.Semantics{}, false
}

func TestPluginDetailShowsNativeSettingsButton(t *testing.T) {
	plugins := newPluginSettingsController(CommonDeps{})
	plugins.SetPlugins([]pluginSettingsPlugin{{ID: "dict", Name: "Dictionary", HasNativeSettings: true}})
	plugins.SetSelected(0)
	plugins.SetForm(&pluginSettingsFormState{
		pluginID:        "dict",
		formFieldsState: newFormFieldsState([]formDefinition{pluginTriggerKeywordDefinition()}, map[string]string{}, false),
	})
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.pluginSettings = plugins
	a.bindPluginSettings()
	a.language.translations = map[string]string{
		"ui_plugin_tab_settings":                "Settings",
		"ui_plugin_tab_commands":                "Commands",
		"ui_plugin_tab_description":             "Description",
		"ui_plugin_tab_trigger_keywords":        "Keywords",
		"ui_plugin_tab_privacy":                 "Privacy",
		"ui_plugin_native_settings_title":       "Settings window",
		"ui_plugin_native_settings_description": "This plugin opens its settings in its own window.",
		"ui_plugin_native_settings_open":        "Open settings",
	}
	props := a.pluginSettings.pluginDetailProps(settingsSnapshot{plugins: plugins.Snapshot()}, 800, 600, 1)
	if props.Editor == nil || props.Editor.Form == nil || len(props.Editor.Form.Rows) == 0 {
		t.Fatal("native settings should add a settings row")
	}
	button, ok := findPluginSemanticsByAutomationID(props.Editor.Form.Rows[0], "plugin-native-settings")
	if !ok {
		t.Fatal("native settings row is missing the open button")
	}
	if button.Label != "Open settings" || button.Disabled {
		t.Fatalf("open button = %+v", button)
	}
}

func TestPluginSelectionRefreshKeepsDetailTabForSamePlugin(t *testing.T) {
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.pluginSettings.SetPlugins([]pluginSettingsPlugin{{ID: "app", Name: "Apps"}, {ID: "sys", Name: "System"}})
	a.pluginSettings.setPluginSelectionLocked(0)
	a.pluginSettings.SetDetailTab("keywords")

	// Saving a trigger keyword refreshes the same plugin's form; the tab must survive.
	a.pluginSettings.setPluginSelectionLocked(0)
	if tab := a.pluginSettings.DetailTab(); tab != "keywords" {
		t.Fatalf("detail tab after same-plugin refresh = %q, want keywords", tab)
	}

	a.pluginSettings.setPluginSelectionLocked(1)
	if tab := a.pluginSettings.DetailTab(); tab != "settings" {
		t.Fatalf("detail tab after selecting another plugin = %q, want settings", tab)
	}
}

func TestPluginSelectionRefreshPreservesUnsavedField(t *testing.T) {
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.language.translations = map[string]string{"ui_validator_value_can_not_be_empty": "Value cannot be empty"}
	a.pluginSettings.SetPlugins([]pluginSettingsPlugin{{
		ID: "app", Name: "Apps",
		SettingDefinitions: []formDefinition{{Type: "textbox", Value: formDefinitionValue{
			Key: "accessKey", Validators: []formValidator{{Type: "not_empty"}},
		}}},
		Setting: pluginSettingsData{Settings: map[string]string{"accessKey": "temporary-key"}},
	}})
	a.pluginSettings.setPluginSelectionLocked(0)
	form := a.pluginSettings.Form()
	a.pluginSettings.focusPluginFormField(1)
	a.pluginSettings.setPluginFormText(1, "")
	a.pluginSettings.blurPluginFormField(1)

	a.pluginSettings.setPluginSelectionLocked(0)
	if a.pluginSettings.Form() != form || form.values["accessKey"] != "" || form.fieldErrors["accessKey"] == "" {
		t.Fatalf("same-plugin refresh discarded the dirty required field: value=%q errors=%v", form.values["accessKey"], form.fieldErrors)
	}
}

func TestPluginSelectionRefreshPreservesFocusedField(t *testing.T) {
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.pluginSettings.SetPlugins([]pluginSettingsPlugin{{
		ID: "app", SettingDefinitions: []formDefinition{{Type: "textbox", Value: formDefinitionValue{Key: "accessKey"}}},
		Setting: pluginSettingsData{Settings: map[string]string{"accessKey": "saved-key"}},
	}})
	a.pluginSettings.setPluginSelectionLocked(0)
	a.pluginSettings.focusPluginFormField(1)
	previous := a.pluginSettings.Form()
	previousEditor := previous.editor

	a.pluginSettings.setPluginSelectionLocked(0)
	current := a.pluginSettings.Form()
	if !current.active || current.focused != 1 || current.editor != previousEditor || current.editor.Text() != "saved-key" {
		t.Fatalf("same-plugin refresh lost the active editor: active=%v focused=%d editor preserved=%v", current.active, current.focused, current.editor == previousEditor)
	}

	plugins := a.pluginSettings.Plugins()
	plugins[0].Setting.Settings["accessKey"] = "normalized-key"
	a.pluginSettings.SetPlugins(plugins)
	a.pluginSettings.setPluginSelectionLocked(0)
	current = a.pluginSettings.Form()
	if !current.active || current.focused != 1 || current.editor.Text() != "normalized-key" {
		t.Fatal("same-plugin refresh did not update the active field's persisted value")
	}

	plugins[0].SettingDefinitions[0].Value.Key = "replacement"
	a.pluginSettings.SetPlugins(plugins)
	a.pluginSettings.setPluginSelectionLocked(0)
	if a.pluginSettings.Form().active {
		t.Fatal("a replacement field must not inherit the previous field's focus")
	}
}

func TestPluginSelectionRefreshKeepsHotkeyRecordingOnCurrentForm(t *testing.T) {
	services := &actionRecordingTestServices{kinds: make(chan []string, 1)}
	a := newApp(false, services, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.settingsWindow.open = true
	a.pluginSettings.SetPlugins([]pluginSettingsPlugin{{
		ID: "app", SettingDefinitions: []formDefinition{{Type: "hotkey", Value: formDefinitionValue{Key: "hotkey"}}},
		Setting: pluginSettingsData{Settings: map[string]string{"hotkey": "right_shift"}},
	}})
	a.pluginSettings.setPluginSelectionLocked(0)
	previous := a.pluginSettings.Form()
	a.hotkeyRecording.SetRecording(&hotkeyRecordingState{
		diagnosticCtx: context.Background(), target: &previous.formFieldsState, fieldIndex: 1,
		idPrefix: "plugin-settings", display: "right_shift",
	})

	plugins := a.pluginSettings.Plugins()
	plugins[0].SettingDefinitions = append([]formDefinition{{Type: "textbox", Value: formDefinitionValue{Key: "other"}}}, plugins[0].SettingDefinitions...)
	a.pluginSettings.SetPlugins(plugins)
	a.pluginSettings.setPluginSelectionLocked(0)
	current := a.pluginSettings.Form()
	if current == previous || a.hotkeyRecording.Recording().target != &current.formFieldsState || a.hotkeyRecording.Recording().fieldIndex != 2 {
		t.Fatal("recording did not follow the hotkey field to the refreshed form")
	}
	if !a.onSettingsWindowKey(woxui.KeyEvent{Key: woxui.KeyEnter, Down: true}) || a.hotkeyRecording.Recording() != nil {
		t.Fatal("the first Enter after refresh must stop recording")
	}

	a.hotkeyRecording.SetRecording(&hotkeyRecordingState{
		diagnosticCtx: context.Background(), target: &current.formFieldsState, fieldIndex: 2,
		idPrefix: "plugin-settings", display: "right_shift",
	})
	plugins[0].SettingDefinitions = plugins[0].SettingDefinitions[:1]
	a.pluginSettings.SetPlugins(plugins)
	a.pluginSettings.setPluginSelectionLocked(0)
	if a.hotkeyRecording.Recording() != nil {
		t.Fatal("recording must stop when the refreshed form removes its field")
	}
}

func TestOpenPluginAIModelChoiceUsesCachedCatalogAndEmptyState(t *testing.T) {
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.language.translations = map[string]string{
		"ui_ai_model_selector_no_models_title":  "No AI provider configured",
		"ui_ai_model_selector_open_ai_settings": "Open AI settings",
		"ui_ai_model_selector_no_models_desc":   "Configure a provider first.",
	}
	definition := formDefinition{Type: "selectAIModel", Value: formDefinitionValue{Key: "aiModel", Label: "AI model"}}
	a.pluginSettings.SetForm(&pluginSettingsFormState{
		pluginID:        "test-plugin",
		formFieldsState: formFieldsState{definitions: []formDefinition{definition}, values: map[string]string{"aiModel": ""}, focused: 0, active: true},
		initial:         map[string]string{"aiModel": ""},
	})

	a.aiSettings.SetModels([]aiModel{{Name: "deepseek-chat", Provider: "deepseek"}})
	a.pluginSettings.openPluginAIModelChoice(0, true, woxui.Rect{Width: 40, Height: 24})
	picker := a.generalSettings.ChoicePicker()
	if picker == nil || len(picker.item.choices) != 1 || picker.item.choices[0].label != "deepseek" {
		t.Fatalf("cached catalog picker = %#v, want one deepseek provider", picker)
	}

	a.generalSettings.SetChoicePicker(nil)
	a.aiSettings.SetModels(nil)
	a.pluginSettings.Form().definitions[0].Value.Options = nil
	a.pluginSettings.openPluginAIModelChoice(0, true, woxui.Rect{Width: 40, Height: 24})
	picker = a.generalSettings.ChoicePicker()
	if picker == nil || len(picker.item.choices) != 1 || picker.item.choices[0].value != pluginAIModelOpenSettingsValue {
		t.Fatalf("empty picker = %#v, want an Open AI settings action", picker)
	}
}

func TestPluginWebsiteButtonsCoverSystemGuidesAndOtherSites(t *testing.T) {
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.language.translations = map[string]string{"ui_plugin_website": "Website", "ui_about_docs": "Docs"}
	const guide = "https://www.woxlauncher.com/guide/plugins/system/application.html"
	for _, test := range []struct {
		website, chipLabel, actionLabel string
		isSystem                        bool
	}{
		{guide, "Docs", "Docs", true},
		{guide, "Website", "Website", false},
		{"https://github.com/Wox-launcher/Wox", "GitHub", "Website", true},
		{"https://github.com/example/plugin", "GitHub", "Website", false},
		{"https://gist.github.com/example/123", "GitHub", "Website", false},
		{"https://example.com/plugin", "Website", "Website", false},
		{"https://example.com/github.com", "Website", "Website", false},
		{"", "", "", false},
	} {
		item := pluginSettingsPlugin{Website: test.website, IsSystem: test.isSystem}
		props := a.pluginSettings.pluginStoreDetailProps(settingsSnapshot{}, item, 600, 1)
		if props.WebsiteChipLabel != test.chipLabel {
			t.Fatalf("website %q (system: %v) label = %q, want %q", test.website, test.isSystem, props.WebsiteChipLabel, test.chipLabel)
		}
		if (props.OnWebsite != nil) != (test.website != "") {
			t.Fatalf("website %q has incorrect button availability", test.website)
		}
		actions := a.pluginSettings.pluginMetadataActions(settingsSnapshot{}, item, 1)
		if test.actionLabel == "" {
			if len(actions) != 0 {
				t.Fatalf("website %q has unexpected metadata actions: %v", test.website, actions)
			}
		} else if len(actions) != 1 || actions[0].Label != test.actionLabel || actions[0].OnTap == nil {
			t.Fatalf("website %q (system: %v) metadata actions = %v, want %q", test.website, test.isSystem, actions, test.actionLabel)
		}
	}
}

func TestSystemPluginGuideFollowsWoxLanguage(t *testing.T) {
	const english = "https://www.woxlauncher.com/guide/plugins/system/application.html"
	const chinese = "https://www.woxlauncher.com/zh/guide/plugins/system/application.html"
	const github = "https://github.com/Wox-launcher/Wox"
	for _, test := range []struct {
		website, language, want string
		isSystem                bool
	}{
		{english, "en_US", english, true},
		{english, "zh_CN", chinese, true},
		{english, "ja_JP", english, true},
		{english, "zh_CN", english, false},
		{github, "zh_CN", github, true},
	} {
		item := pluginSettingsPlugin{Website: test.website, IsSystem: test.isSystem}
		if got := item.websiteURL(test.language); got != test.want {
			t.Errorf("website %q (system: %v) in %s = %q, want %q", test.website, test.isSystem, test.language, got, test.want)
		}
	}
}

func TestStorePluginStatisticsSorting(t *testing.T) {
	zero, two, ten := 0, 2, 10
	plugins := []pluginSettingsPlugin{
		{ID: "unknown", Name: "A", DateUpdated: "invalid"},
		{ID: "zero", Name: "B", StarCount: &zero, DownloadCount: &ten, DateUpdated: "2025-01-01 12:00:00"},
		{ID: "high", Name: "C", StarCount: &ten, DownloadCount: &two, DateUpdated: "2026-01-01 12:00:00"},
		{ID: "other", Name: "D", Store: "other", StarCount: &ten},
	}
	for _, tc := range []struct {
		order plugin.StorePluginSort
		want  []string
	}{
		{plugin.StorePluginSortDefault, []string{"zero", "high", "unknown", "other"}},
		{plugin.StorePluginSortName, []string{"unknown", "zero", "high", "other"}},
		{plugin.StorePluginSortStars, []string{"high", "zero", "unknown", "other"}},
		{plugin.StorePluginSortDownloads, []string{"zero", "high", "unknown", "other"}},
		{plugin.StorePluginSortUpdated, []string{"high", "zero", "unknown", "other"}},
	} {
		filtered := filterPlugins(plugins, "", pluginFilterState{storeSort: tc.order}, true, false)
		got := installedSectionPluginIDs(installedPluginSection{Plugins: filtered})
		if !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("order %q = %v, want %v", tc.order, got, tc.want)
		}
		sections := groupStorePlugins(filtered, tc.order)
		if ids := installedSectionPluginIDs(installedPluginSection{Plugins: sections[0].Plugins}); !reflect.DeepEqual(ids, tc.want[:3]) {
			t.Fatalf("visible order %q = %v, want %v", tc.order, ids, tc.want[:3])
		}
	}
}

func TestStorePluginSandboxSummaryMatchesPrivacyNotice(t *testing.T) {
	app := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer app.cancel()
	for _, tc := range []struct {
		item    pluginSettingsPlugin
		warning bool
	}{
		{pluginSettingsPlugin{Runtime: "nodejs"}, true},
		{pluginSettingsPlugin{Runtime: "python"}, true},
		{pluginSettingsPlugin{Runtime: "wasm"}, false},
		{pluginSettingsPlugin{IsSystem: true}, false},
	} {
		detail := app.pluginSettings.pluginStoreDetailProps(settingsSnapshot{}, tc.item, 600, 1)
		if (detail.UnsandboxedLabel != "") != tc.warning || (detail.Metadata.Notice != nil) != tc.warning || (detail.SandboxedLabel != "" && tc.warning) {
			t.Fatalf("runtime %q (system=%t): unexpected sandbox disclosure %q", tc.item.Runtime, tc.item.IsSystem, detail.UnsandboxedLabel)
		}
	}
}

func TestStorePluginStatisticsFollowSortAndAppearInDetails(t *testing.T) {
	app := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer app.cancel()
	choices := app.pluginSettings.pluginFilterChoices("sort")
	if len(choices) != 4 || choices[0].value != pluginFilterAll || choices[0].label != app.pluginSettings.language.translate("i18n:ui_plugin_store_sort_downloads") || choices[2].value != string(plugin.StorePluginSortStars) {
		t.Fatalf("sort choices = %#v", choices)
	}
	stars, downloads := 0, 1234
	item := pluginSettingsPlugin{ID: "example", Name: "Example", Version: "1.0", Author: "Author", StarCount: &stars, DownloadCount: &downloads, DateUpdated: "2026-01-02 03:04:05"}
	for _, test := range []struct {
		order plugin.StorePluginSort
		want  string
	}{
		{plugin.StorePluginSortDefault, "↓ 1234"},
		{plugin.StorePluginSortStars, "★ 0"},
		{plugin.StorePluginSortDownloads, "↓ 1234"},
		{plugin.StorePluginSortUpdated, "2026-01-02"},
		{plugin.StorePluginSortName, ""},
	} {
		snapshot := settingsSnapshot{plugins: pluginSettingsSnapshot{PluginsStore: true, PluginFilters: pluginFilterState{storeSort: test.order}}}
		entries := app.pluginSettings.pluginListEntries(snapshot, []filteredPlugin{{plugin: item}}, 1)
		if row := entries[0].Item; row.SortMetric != test.want || row.Status != "Author" {
			t.Errorf("sort %q status = %q and metric = %q, want %q and %q", test.order, row.Status, row.SortMetric, "Author", test.want)
		}
	}

	detail := app.pluginSettings.pluginStoreDetailProps(settingsSnapshot{}, item, 600, 1)
	if len(detail.Statistics) != 2 || detail.Statistics[0].ID != "stars" || detail.Statistics[0].Value != "0" || detail.Statistics[1].ID != "downloads" || detail.Statistics[1].Value != "1234" {
		t.Fatalf("detail statistics = %#v", detail.Statistics)
	}
	header := app.pluginSettings.pluginHeaderProps(settingsSnapshot{}, item, 1)
	if len(header.Statistics) != 2 || header.Statistics[0].Value != "0" || header.Statistics[1].Value != "1234" {
		t.Fatalf("installed detail statistics = %#v", header.Statistics)
	}
	if got := app.pluginSettings.pluginStoreDetailProps(settingsSnapshot{}, pluginSettingsPlugin{}, 600, 1).Statistics; len(got) != 0 {
		t.Fatalf("unknown statistics = %#v", got)
	}
}

func TestPluginSettingsRendersDynamicRuntimeTriggerKeywordsSeparately(t *testing.T) {
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.uiCall = func(callback func()) error {
		callback()
		return nil
	}
	a.bindPluginSettings()
	a.language.translations = map[string]string{
		"ui_plugin_tab_trigger_keywords":                "Keywords",
		"ui_plugin_tab_settings":                        "Settings",
		"ui_plugin_tab_description":                     "Description",
		"ui_plugin_tab_privacy":                         "Privacy",
		"ui_plugin_tab_commands":                        "Commands",
		"ui_plugin_trigger_keywords_tip":                "Keyword help",
		"ui_plugin_trigger_keyword_column":              "Keyword",
		"ui_plugin_trigger_keyword_global":              "Global trigger",
		"ui_plugin_trigger_keyword_dynamic":             "Dynamic",
		"ui_plugin_trigger_keyword_dynamic_tooltip":     "Registered dynamically",
		"ui_plugin_trigger_keyword_duplicate_in_plugin": "Duplicate keyword",
		"ui_plugin_test_keyword":                        "Test this keyword",
		"ui_operation":                                  "Operation",
		"ui_add":                                        "Add",
		"ui_setting_theme_edit":                         "Edit",
		"ui_clone_row":                                  "Clone",
		"ui_delete":                                     "Delete",
	}

	plugins := a.pluginSettings
	plugin := pluginSettingsPlugin{
		ID:                     "websearch",
		Name:                   "Web Search",
		TriggerKeywords:        []string{"*", "g", "x"},
		RuntimeTriggerKeywords: []string{"g", "x"},
		Setting:                pluginSettingsData{TriggerKeywords: []string{"*"}},
	}
	plugins.SetPlugins([]pluginSettingsPlugin{plugin})
	plugins.setPluginSelectionLocked(0)

	form := plugins.Form()
	staticRows, err := decodePluginTriggerKeywordRows(form.values["TriggerKeywords"])
	if err != nil || !reflect.DeepEqual(staticRows, []string{"*"}) {
		t.Fatalf("editable static keywords = %v (err %v), want [*]", staticRows, err)
	}
	_, persisted, err := preparePluginSettingSaveValues(&pluginSettingsFormState{
		formFieldsState: formFieldsState{definitions: form.definitions, values: form.values},
		initial:         map[string]string{"TriggerKeywords": "[]"},
	})
	if err != nil || persisted["TriggerKeywords"] != "*" {
		t.Fatalf("persisted trigger keywords = %q (err %v), want *", persisted["TriggerKeywords"], err)
	}

	// Duplicate validation must reject a keyword already registered dynamically by the same plugin.
	dupState := &formTableEditorState{
		definition: pluginTriggerKeywordDefinition(),
		rowForm:    &formFieldsState{values: map[string]string{"keyword": "g"}},
		rowIndex:   -1,
	}
	if got := a.pluginSettings.validatePluginTriggerKeywordTableRow(dupState); got != "Duplicate keyword" {
		t.Fatalf("duplicate validation against runtime keyword = %q, want Duplicate keyword", got)
	}

	props := a.pluginSettings.pluginDetailProps(settingsSnapshot{plugins: plugins.Snapshot()}, 800, 600, 1)
	if props.Editor == nil || props.Editor.Keywords == nil || len(props.Editor.Keywords.Rows) == 0 {
		t.Fatal("missing keywords section")
	}
	row0Ops := pluginTableOperationButtonsAt(t, props.Editor.Keywords.Rows[0], 0)
	if len(row0Ops) != 3 {
		t.Fatalf("global row operations count = %d, want 3: %+v", len(row0Ops), row0Ops)
	}
	row1Widgets := pluginTableOperationActionWidgetsAt(t, props.Editor.Keywords.Rows[0], 1)
	if len(row1Widgets) != 4 {
		t.Fatalf("first dynamic row operations count = %d, want 4", len(row1Widgets))
	}
	row1Test := pluginTableOperationIconButton(t, row1Widgets[0])
	if row1Test.ID != "plugin-settings-field-0-row--1-test-query" || row1Test.Disabled || row1Test.OnTap == nil {
		t.Fatalf("first dynamic row test action = %+v, want enabled test-query", row1Test)
	}
	if !pluginTableOperationIconButton(t, row1Widgets[1]).Disabled || !pluginTableOperationIconButton(t, row1Widgets[2]).Disabled {
		t.Fatal("first dynamic row edit/clone buttons should be disabled")
	}
	row2Widgets := pluginTableOperationActionWidgetsAt(t, props.Editor.Keywords.Rows[0], 2)
	if len(row2Widgets) != 4 {
		t.Fatalf("second dynamic row operations count = %d, want 4", len(row2Widgets))
	}
	row2Test := pluginTableOperationIconButton(t, row2Widgets[0])
	if row2Test.ID != "plugin-settings-field-0-row--2-test-query" || row2Test.Disabled || row2Test.OnTap == nil {
		t.Fatalf("second dynamic row test action = %+v, want enabled test-query", row2Test)
	}
	if !pluginTableOperationIconButton(t, row2Widgets[1]).Disabled || !pluginTableOperationIconButton(t, row2Widgets[2]).Disabled {
		t.Fatal("second dynamic row edit/clone buttons should be disabled")
	}
	if got := pluginFormTriggerKeywords(plugin, form.values); !reflect.DeepEqual(got, []string{"*", "g", "x"}) {
		t.Fatalf("pluginFormTriggerKeywords = %v, want [* g x]", got)
	}
}

func TestPluginSettingsRendersTriggerKeywordIconsAndDescriptions(t *testing.T) {
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.uiCall = func(callback func()) error {
		callback()
		return nil
	}
	a.bindPluginSettings()
	a.language.translations = map[string]string{
		"ui_plugin_tab_trigger_keywords":   "Keywords",
		"ui_plugin_trigger_keywords_tip":   "Keyword help",
		"ui_plugin_trigger_keyword_column": "Keyword",
		"ui_plugin_command_desc_column":    "Description",
		"ui_plugin_trigger_keyword_global": "Global trigger",
	}

	ctrl := a.pluginSettings
	withMeta := pluginSettingsPlugin{
		ID:                     "websearch",
		TriggerKeywords:        []string{"*", "g"},
		RuntimeTriggerKeywords: []string{"g"},
		TriggerKeywordMetadata: map[string]pluginTriggerKeywordMeta{
			"g": {
				Icon:        woxImage{ImageType: "emoji", ImageData: "🔍"},
				Description: "Search Google for <query>",
			},
		},
	}
	tableWithMeta := launcherview.FormTableFieldProps{
		Columns: []launcherview.FormTableColumn{{Label: "Keyword"}},
		Rows: []launcherview.FormTableRow{
			{Index: 0, Cells: []launcherview.FormTableCell{{Text: "Global trigger"}}},
			{Index: -1, ReadOnly: true, Cells: []launcherview.FormTableCell{{Text: "g"}}},
		},
	}
	ctrl.applyPluginTriggerKeywordMetadata(&tableWithMeta, []string{"*", "g"}, withMeta.TriggerKeywordMetadata, 1)
	if len(tableWithMeta.Columns) != 2 || tableWithMeta.Columns[1].Label != "Description" {
		t.Fatalf("columns with metadata = %+v, want Keyword + Description", tableWithMeta.Columns)
	}
	if tableWithMeta.Rows[1].Cells[0].ResolveIcon == nil {
		t.Fatal("expected ResolveIcon on row with icon metadata")
	}
	if len(tableWithMeta.Rows[1].Cells) != 2 || tableWithMeta.Rows[1].Cells[1].Text != "Search Google for <query>" {
		t.Fatalf("row cells = %+v, want description cell", tableWithMeta.Rows[1].Cells)
	}

	tableWithoutMeta := launcherview.FormTableFieldProps{
		Columns: []launcherview.FormTableColumn{{Label: "Keyword"}},
		Rows:    []launcherview.FormTableRow{{Index: 0, Cells: []launcherview.FormTableCell{{Text: "cb"}}}},
	}
	ctrl.applyPluginTriggerKeywordMetadata(&tableWithoutMeta, []string{"cb"}, nil, 1)
	if len(tableWithoutMeta.Columns) != 1 {
		t.Fatalf("columns without metadata = %+v, want 1", tableWithoutMeta.Columns)
	}
}

func TestOpenPluginFormChoiceCarriesOptionIcons(t *testing.T) {
	a := bindTestApp(&App{
		pluginSettings:  newPluginSettingsController(CommonDeps{}),
		generalSettings: newGeneralSettingsController(CommonDeps{}, newSharedEditState()),
	})
	chromeIcon := woxImage{ImageType: "svg", ImageData: "<svg/>"}
	a.pluginSettings.SetForm(&pluginSettingsFormState{
		pluginID: "websearch",
		formFieldsState: formFieldsState{
			definitions: []formDefinition{
				{
					Type: "select",
					Value: formDefinitionValue{
						Key:   "defaultBrowser",
						Label: "Default browser",
						Options: []formOption{
							{Label: "System default", Value: "system"},
							{Label: "Google Chrome", Value: "chrome", Icon: chromeIcon},
						},
					},
				},
				{
					Type: "select",
					Value: formDefinitionValue{
						Key:   "plain",
						Label: "Plain",
						Options: []formOption{
							{Label: "One", Value: "1"},
							{Label: "Two", Value: "2"},
						},
					},
				},
			},
			values: map[string]string{"defaultBrowser": "chrome", "plain": "1"},
		},
	})

	a.pluginSettings.openPluginFormChoice(0, woxui.Rect{})
	picker := a.generalSettings.ChoicePicker()
	if picker == nil {
		t.Fatal("expected choice picker for icon select")
	}
	if !picker.item.preserveIconColor {
		t.Fatal("expected preserveIconColor=true when options provide icons")
	}
	if got := picker.item.icons["chrome"]; got != chromeIcon {
		t.Fatalf("chrome icon = %+v, want %+v", got, chromeIcon)
	}
	if _, exists := picker.item.icons["system"]; exists {
		t.Fatal("empty option icon should not be inserted")
	}

	a.pluginSettings.openPluginFormChoice(1, woxui.Rect{})
	picker = a.generalSettings.ChoicePicker()
	if picker == nil {
		t.Fatal("expected choice picker for plain select")
	}
	if picker.item.preserveIconColor || len(picker.item.icons) != 0 {
		t.Fatalf("plain select should not carry icons: preserve=%v icons=%+v", picker.item.preserveIconColor, picker.item.icons)
	}
}
