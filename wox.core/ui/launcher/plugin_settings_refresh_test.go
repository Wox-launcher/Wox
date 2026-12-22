package launcher

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"wox/common"
	"wox/plugin"
	"wox/setting/definition"
	"wox/ui/contract"
	woxui "wox/ui/runtime"
)

type pluginDefinitionRefreshServices struct {
	contract.Services
	plugins    []contract.PluginCatalogItem
	duringLoad func()
}

// Plugins completes another save after the refresh snapshot has been taken.
func (s pluginDefinitionRefreshServices) Plugins(context.Context, string, contract.PluginCatalog) ([]contract.PluginCatalogItem, error) {
	if s.duringLoad != nil {
		s.duringLoad()
	}
	return s.plugins, nil
}

// TestPluginDefinitionRefreshPreservesNewerSave forces an older refresh to arrive after a newer save.
func TestPluginDefinitionRefreshPreservesNewerSave(t *testing.T) {
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.uiCall = nil
	a.pluginSettings.SetPlugins([]pluginSettingsPlugin{{
		ID: "calculator", Name: "Calculator",
		SettingDefinitions: []formDefinition{{Type: "textbox", Value: formDefinitionValue{Key: "precision"}}},
		Setting: pluginSettingsData{
			TriggerKeywords: []string{"*"}, Settings: map[string]string{"precision": "10"},
		},
	}})
	a.pluginSettings.setPluginSelectionLocked(0)
	a.services = pluginDefinitionRefreshServices{
		plugins: []contract.PluginCatalogItem{{
			ID: "calculator",
			Setting: contract.PluginSetting{
				TriggerKeywords: []string{"*"}, Settings: map[string]string{"precision": "10"},
			},
		}},
		duringLoad: func() {
			a.pluginSettings.reconcilePluginSettingSave(&pluginSettingsFormState{pluginID: "calculator"}, "calculator", map[string]string{
				"TriggerKeywords": encodePluginTriggerKeywordRows([]string{"*", "calculator"}), "precision": "20",
			}, map[string]string{"TriggerKeywords": "*,calculator", "precision": "20"}, nil)
		},
	}

	a.bindPluginSettings()
	a.pluginSettings.refreshPluginFormDefinitions("calculator", a.pluginSettings.settingSaveRevisions["calculator"])

	keywords, err := decodePluginTriggerKeywordRows(a.pluginSettings.Form().values["TriggerKeywords"])
	if err != nil || !reflect.DeepEqual(keywords, []string{"*", "calculator"}) {
		t.Fatalf("keywords after older refresh = %q (err %v), want [* calculator]", keywords, err)
	}
	if got := a.pluginSettings.Form().values["precision"]; got != "20" {
		t.Fatalf("precision after older refresh = %q, want 20", got)
	}
	plugins, _ := a.pluginSettings.CachedPlugins(false)
	if len(plugins) != 1 || !reflect.DeepEqual(plugins[0].Setting.TriggerKeywords, []string{"*", "calculator"}) || plugins[0].Setting.Settings["precision"] != "20" {
		t.Fatalf("cached settings after older refresh = %+v", plugins)
	}
}

// TestPluginDefinitionRefreshAppliesCurrentSave keeps dynamic definitions and normalized values refreshing.
func TestPluginDefinitionRefreshAppliesCurrentSave(t *testing.T) {
	for _, otherPluginSave := range []bool{false, true} {
		t.Run(fmt.Sprintf("otherPluginSave=%t", otherPluginSave), func(t *testing.T) {
			a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
			defer a.cancel()
			a.uiCall = nil
			a.pluginSettings.SetPlugins([]pluginSettingsPlugin{{ID: "calculator", TriggerKeywords: []string{"*"}}})
			a.pluginSettings.setPluginSelectionLocked(0)
			a.services = pluginDefinitionRefreshServices{
				plugins: []contract.PluginCatalogItem{{
					ID: "calculator",
					SettingDefinitions: definition.PluginSettingDefinitions{{
						Type:  definition.PluginSettingDefinitionTypeTextBox,
						Value: &definition.PluginSettingValueTextBox{Key: "precision", Label: "Precision"},
					}},
					Setting: contract.PluginSetting{
						TriggerKeywords: []string{"*", "calculator"}, Settings: map[string]string{"precision": "20"},
					},
				}},
				duringLoad: func() {
					if otherPluginSave {
						a.pluginSettings.reconcilePluginSettingSave(&pluginSettingsFormState{pluginID: "other"}, "other", nil, nil, nil)
					}
				},
			}

			a.bindPluginSettings()
			a.pluginSettings.refreshPluginFormDefinitions("calculator", a.pluginSettings.settingSaveRevisions["calculator"])

			form := a.pluginSettings.Form()
			if len(form.definitions) != 2 || form.definitions[1].Value.Label != "Precision" || form.values["precision"] != "20" {
				t.Fatalf("current refresh did not apply dynamic definition and value: %+v", form)
			}
		})
	}
}

// A catalog-only refresh may finish while the user is editing or browsing the store.
func TestPluginDefinitionRefreshKeepsResolvedValuesInInstalledCatalog(t *testing.T) {
	for _, store := range []bool{false, true} {
		t.Run(fmt.Sprintf("store=%t", store), func(t *testing.T) {
			a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
			defer a.cancel()
			a.uiCall = nil
			c := a.pluginSettings
			installed := []pluginSettingsPlugin{{ID: "dynamic", SettingDefinitions: []formDefinition{{Type: "textbox", Value: formDefinitionValue{Key: "secret"}}}, Setting: pluginSettingsData{Settings: map[string]string{"secret": "already saved"}}}}
			c.SetPlugins(installed)
			c.cachePlugins(false, installed)
			c.setPluginSelectionLocked(0)
			a.services = pluginDefinitionRefreshServices{plugins: []contract.PluginCatalogItem{{ID: "dynamic", Process: &plugin.ProcessSnapshot{}, HasDynamicSettings: true, Setting: contract.PluginSetting{Settings: map[string]string{"static": "changed"}}}}, duringLoad: func() {
				if store {
					c.SetPluginsStore(true)
					c.SetPlugins([]pluginSettingsPlugin{{ID: "store-only"}})
					c.SetForm(nil)
				}
			}}
			a.bindPluginSettings()
			c.refreshPluginFormDefinitions("dynamic", 0)
			items, _ := c.CachedPlugins(false)
			if len(items) != 1 || items[0].ID != "dynamic" || items[0].Setting.Settings["secret"] != "already saved" || items[0].Setting.Settings["static"] != "changed" {
				t.Fatalf("installed catalog = %+v", items)
			}
			if store {
				if c.Plugins()[0].ID != "store-only" {
					t.Fatal("installed refresh replaced store")
				}
			} else if c.Form().values["secret"] != "already saved" {
				t.Fatalf("lost dynamic draft: %+v", c.Form().values)
			}
		})
	}
}

func TestPluginRuntimeStateRefreshUpdatesKeywordsWithoutDiscardingEdits(t *testing.T) {
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.uiCall = func(callback func()) error {
		callback()
		return nil
	}
	c := a.pluginSettings
	c.SetPlugins([]pluginSettingsPlugin{{
		ID:                     "websearch",
		Name:                   "Web Search",
		TriggerKeywords:        []string{"*"},
		RuntimeTriggerKeywords: nil,
		SettingDefinitions:     []formDefinition{{Type: "textbox", Value: formDefinitionValue{Key: "note"}}},
		Setting:                pluginSettingsData{TriggerKeywords: []string{"*"}, Settings: map[string]string{"note": "initial"}},
	}})
	c.setPluginSelectionLocked(0)
	c.Form().values["note"] = "unsaved edit"

	a.services = pluginDefinitionRefreshServices{
		plugins: []contract.PluginCatalogItem{{
			ID:                     "websearch",
			TriggerKeywords:        []string{"*", "g", "x"},
			RuntimeTriggerKeywords: []string{"g", "x"},
			Commands:               []plugin.MetadataCommand{{Command: "search", Description: "Search"}},
			Setting:                contract.PluginSetting{TriggerKeywords: []string{"*"}, Settings: map[string]string{"note": "initial"}},
		}},
	}
	a.bindPluginSettings()
	c.refreshPluginFormDefinitions("websearch", c.settingSaveRevisions["websearch"])

	plugins := c.Plugins()
	if !reflect.DeepEqual(plugins[0].RuntimeTriggerKeywords, []string{"g", "x"}) || !reflect.DeepEqual(plugins[0].TriggerKeywords, []string{"*", "g", "x"}) {
		t.Fatalf("refreshPluginFormDefinitions did not update trigger keywords: %+v", plugins[0])
	}
	if len(plugins[0].Commands) != 1 || plugins[0].Commands[0].Command != "search" {
		t.Fatalf("refreshPluginFormDefinitions did not update commands: %+v", plugins[0].Commands)
	}

	// applyInstalledRuntimeStateLocked updates runtime keywords/commands without discarding unsaved form edits.
	c.Form().values["note"] = "still unsaved"
	c.applyInstalledRuntimeStateLocked([]pluginSettingsPlugin{{
		ID:                     "websearch",
		TriggerKeywords:        []string{"*", "g", "x", "yt"},
		RuntimeTriggerKeywords: []string{"g", "x", "yt"},
		Commands:               []pluginCommand{{Command: "open", Description: "Open"}},
	}})
	plugins = c.Plugins()
	if !reflect.DeepEqual(plugins[0].RuntimeTriggerKeywords, []string{"g", "x", "yt"}) || len(plugins[0].Commands) != 1 || plugins[0].Commands[0].Command != "open" {
		t.Fatalf("applyInstalledRuntimeStateLocked did not update runtime state: %+v", plugins[0])
	}
	if c.Form().values["note"] != "still unsaved" {
		t.Fatalf("applyInstalledRuntimeStateLocked discarded unsaved edit: %+v", c.Form().values)
	}

	// Updating only TriggerKeywordMetadata (same keywords) must propagate through both refresh paths.
	updatedIcon := woxImage{ImageType: "emoji", ImageData: "🌐"}
	a.services = pluginDefinitionRefreshServices{
		plugins: []contract.PluginCatalogItem{{
			ID:                     "websearch",
			TriggerKeywords:        []string{"*", "g", "x", "yt"},
			RuntimeTriggerKeywords: []string{"g", "x", "yt"},
			TriggerKeywordMetadata: map[string]plugin.TriggerKeywordDisplay{
				"g": {Icon: common.WoxImage{ImageType: "emoji", ImageData: "🔍"}, Description: "Search Google"},
			},
			Commands: []plugin.MetadataCommand{{Command: "open", Description: "Open"}},
			Setting:  contract.PluginSetting{TriggerKeywords: []string{"*"}, Settings: map[string]string{"note": "initial"}},
		}},
	}
	a.bindPluginSettings()
	c.refreshPluginFormDefinitions("websearch", c.settingSaveRevisions["websearch"])
	plugins = c.Plugins()
	if got := plugins[0].TriggerKeywordMetadata["g"]; got.Description != "Search Google" || got.Icon.ImageData != "🔍" {
		t.Fatalf("refreshPluginFormDefinitions did not update TriggerKeywordMetadata: %+v", plugins[0].TriggerKeywordMetadata)
	}

	c.applyInstalledRuntimeStateLocked([]pluginSettingsPlugin{{
		ID:                     "websearch",
		TriggerKeywords:        []string{"*", "g", "x", "yt"},
		RuntimeTriggerKeywords: []string{"g", "x", "yt"},
		TriggerKeywordMetadata: map[string]pluginTriggerKeywordMeta{
			"g": {Icon: updatedIcon, Description: "Google Search"},
		},
		Commands: []pluginCommand{{Command: "open", Description: "Open"}},
	}})
	plugins = c.Plugins()
	if got := plugins[0].TriggerKeywordMetadata["g"]; got.Description != "Google Search" || got.Icon != updatedIcon {
		t.Fatalf("applyInstalledRuntimeStateLocked did not update TriggerKeywordMetadata: %+v", plugins[0].TriggerKeywordMetadata)
	}
	if c.Form().values["note"] != "still unsaved" {
		t.Fatalf("metadata refresh discarded unsaved edit: %+v", c.Form().values)
	}
}

func TestApplyInstalledRuntimeStateDropsUninstalledPluginsAndUpdatesGrants(t *testing.T) {
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	c := a.pluginSettings
	initial := []pluginSettingsPlugin{
		{
			ID:                  "keep",
			Name:                "Keep",
			SettingDefinitions:  []formDefinition{{Type: "textbox", Value: formDefinitionValue{Key: "note"}}},
			Setting:             pluginSettingsData{Settings: map[string]string{"note": "saved"}},
			GrantedNetworkHosts: []string{"old.example.com"},
		},
		{ID: "removed", Name: "ASCII Art"},
	}
	c.SetPlugins(initial)
	c.cachePlugins(false, initial)
	c.setPluginSelectionLocked(1)

	c.applyInstalledRuntimeStateLocked([]pluginSettingsPlugin{
		{
			ID:                  "keep",
			Name:                "Keep",
			GrantedNetworkHosts: []string{"new.example.com"},
		},
	})

	if len(c.Plugins()) != 1 || c.Plugins()[0].ID != "keep" {
		t.Fatalf("active plugins = %+v, want only keep", c.Plugins())
	}
	cached, ok := c.CachedPlugins(false)
	if !ok || len(cached) != 1 || cached[0].ID != "keep" {
		t.Fatalf("cached installed plugins = %+v, want only keep", cached)
	}
	if cached[0].Setting.Settings["note"] != "saved" {
		t.Fatalf("lost preserved setting on surviving plugin: %+v", cached[0].Setting.Settings)
	}
	if !reflect.DeepEqual(cached[0].GrantedNetworkHosts, []string{"new.example.com"}) {
		t.Fatalf("granted network hosts not refreshed: %+v", cached[0].GrantedNetworkHosts)
	}
	if c.Selected() != 0 {
		t.Fatalf("selected index = %d, want clamped to 0", c.Selected())
	}
}

func TestApplyInstalledRuntimeStateRefreshesCleanSettingsAndRespectsDirtyOrStale(t *testing.T) {
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	c := a.pluginSettings
	initial := []pluginSettingsPlugin{{
		ID:                 "websearch",
		Name:               "Web Search",
		SettingDefinitions: []formDefinition{{Type: "table", Value: formDefinitionValue{Key: "webSearches"}}},
		Setting:            pluginSettingsData{Settings: map[string]string{"webSearches": `[{"Keyword":"bing","Icon":{}}]`}},
	}}
	c.SetPlugins(initial)
	c.cachePlugins(false, initial)
	c.setPluginSelectionLocked(0)
	c.settingSaveRevisions["websearch"] = 2

	updatedJSON := `[{"Keyword":"bing","Icon":{"ImageType":"base64","ImageData":"data:image/png;base64,fetched"}}]`
	// Stale revision snapshot must not overwrite newer saved values.
	c.applyInstalledRuntimeStateWithRevisionsLocked([]pluginSettingsPlugin{{
		ID:      "websearch",
		Setting: pluginSettingsData{Settings: map[string]string{"webSearches": `[{"Keyword":"bing","Icon":{"ImageType":"emoji","ImageData":"stale"}}]`}},
	}}, map[string]uint64{"websearch": 1})
	if got := c.Form().values["webSearches"]; got != `[{"Keyword":"bing","Icon":{}}]` {
		t.Fatalf("stale revision overwrote webSearches: %s", got)
	}

	// Current revision updates clean form values and initial immediately.
	c.applyInstalledRuntimeStateWithRevisionsLocked([]pluginSettingsPlugin{{
		ID:      "websearch",
		Setting: pluginSettingsData{Settings: map[string]string{"webSearches": updatedJSON}},
	}}, map[string]uint64{"websearch": 2})
	if got := c.Form().values["webSearches"]; got != updatedJSON {
		t.Fatalf("form values did not refresh: got %s, want %s", got, updatedJSON)
	}
	if got := c.Form().initial["webSearches"]; got != updatedJSON {
		t.Fatalf("form initial did not refresh: got %s, want %s", got, updatedJSON)
	}

	// Dirty form preserves unsaved edits.
	dirtyJSON := `[{"Keyword":"bing","Icon":{"ImageType":"emoji","ImageData":"✏️"}}]`
	c.Form().values["webSearches"] = dirtyJSON
	c.applyInstalledRuntimeStateWithRevisionsLocked([]pluginSettingsPlugin{{
		ID:      "websearch",
		Setting: pluginSettingsData{Settings: map[string]string{"webSearches": `[{"Keyword":"bing","Icon":{"ImageType":"base64","ImageData":"data:image/png;base64,newer"}}]`}},
	}}, map[string]uint64{"websearch": 2})
	if got := c.Form().values["webSearches"]; got != dirtyJSON {
		t.Fatalf("refresh overwrote dirty form edits: got %s, want %s", got, dirtyJSON)
	}
}
