package launcher

import (
	"fmt"
	"testing"

	"wox/common/icons"
	"wox/plugin"
	woxui "wox/ui/runtime"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func seedSandboxedShieldImage(a *App, size int) *woxui.Image {
	source := fromCoreImage(icons.Get(icons.PluginSandboxed))
	img := &woxui.Image{Width: size, Height: size}
	key := fmt.Sprintf("%s-svg-%d", imageKey(source), size)
	a.imageStore.images[key] = img
	a.imageStore.images[key+"-dark"] = img
	return img
}

func TestPluginWasmRuntimeFilterAndLabel(t *testing.T) {
	wasm := pluginSettingsPlugin{ID: "gallery", Runtime: "WASM"}
	py := pluginSettingsPlugin{ID: "calc", Runtime: "python"}
	assert.True(t, pluginMatchesRuntimeFilter(wasm, pluginFilterRuntimeWasm))
	assert.False(t, pluginMatchesRuntimeFilter(py, pluginFilterRuntimeWasm))
	assert.True(t, isBuiltinRuntimeFilter("WASM"))
	assert.Equal(t, "Wox WASM", pluginRuntimeLabel("wasm"))
}

func TestPluginWasmSandboxedBadgeAndPrivacyItems(t *testing.T) {
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.uiCall = func(callback func()) error { callback(); return nil }
	a.pluginSettings = newPluginSettingsController(CommonDeps{})
	a.bindPluginSettings()
	shieldImg := seedSandboxedShieldImage(a, 16)
	a.language.translations = map[string]string{
		"ui_plugin_tab_privacy":                             "Privacy",
		"ui_plugin_sandboxed":                               "Sandboxed",
		"ui_plugin_sandboxed_tooltip":                       "Runs in WASM sandbox",
		"ui_plugin_privacy_sandboxed":                       "WebAssembly Sandbox",
		"ui_plugin_privacy_sandboxed_desc":                  "Isolated execution",
		"ui_plugin_privacy_network":                         "Network access",
		"ui_plugin_privacy_network_desc":                    "Allowed to send HTTP requests through Wox only to:",
		"ui_plugin_privacy_network_none_desc":               "No network access",
		"ui_plugin_privacy_capability_clipboard_write":      "Write to clipboard",
		"ui_plugin_privacy_capability_clipboard_write_desc": "Writes clipboard",
		"ui_plugin_privacy_capability_alarm":                "Alarms",
		"ui_plugin_privacy_capability_alarm_desc":           "Schedules alarms",
		"ui_plugin_privacy_capability_audio":                "Play audio",
		"ui_plugin_privacy_capability_audio_desc":           "Plays packaged or streaming audio",
		"ui_plugin_privacy_capability_filesystem_read":      "Read selected folders",
		"ui_plugin_privacy_capability_filesystem_read_desc": "Reads configured folders",
		"ui_plugin_privacy_capability_open_folder":          "Open selected folders",
		"ui_plugin_privacy_capability_open_folder_desc":     "Opens configured folders",
		"ui_plugin_privacy_llm":                             "LLM",
		"ui_plugin_privacy_llm_desc":                        "Uses LLM",
	}

	wasmPlugin := pluginSettingsPlugin{
		ID:      "gallery-wasm",
		Name:    "Gallery",
		Runtime: "WASM",
		Permissions: &plugin.MetadataPermissions{
			Network: []string{"api.gallery.example", "images.gallery.example"},
			Capabilities: []plugin.PluginCapability{
				plugin.PluginCapabilityClipboardWrite,
				plugin.PluginCapabilityAlarm,
				plugin.PluginCapabilityAudio,
				plugin.PluginCapabilityFilesystemRead,
				plugin.PluginCapabilityOpenFolder,
			},
		},
	}

	storeDetail := a.pluginSettings.pluginStoreDetailProps(settingsSnapshot{}, wasmPlugin, 600, 1)
	assert.Equal(t, "Wox WASM", storeDetail.Runtime)
	assert.Equal(t, "Sandboxed", storeDetail.SandboxedLabel)
	assert.Equal(t, shieldImg, storeDetail.SandboxedIcon)
	require.NotNil(t, storeDetail.Metadata)
	require.Len(t, storeDetail.Metadata.Items, 7)
	assert.Equal(t, "WebAssembly Sandbox", storeDetail.Metadata.Items[0].Title)
	assert.Equal(t, "Network access", storeDetail.Metadata.Items[1].Title)
	assert.Equal(t, "Allowed to send HTTP requests through Wox only to:", storeDetail.Metadata.Items[1].Description)
	assert.Equal(t, []string{"api.gallery.example", "images.gallery.example"}, storeDetail.Metadata.Items[1].Entries)
	assert.Equal(t, "Write to clipboard", storeDetail.Metadata.Items[2].Title)
	assert.Equal(t, "Alarms", storeDetail.Metadata.Items[3].Title)
	assert.Equal(t, "Play audio", storeDetail.Metadata.Items[4].Title)
	assert.Equal(t, "Read selected folders", storeDetail.Metadata.Items[5].Title)
	assert.Equal(t, "Open selected folders", storeDetail.Metadata.Items[6].Title)

	pyPlugin := pluginSettingsPlugin{ID: "calc", Name: "Calc", Runtime: "PYTHON"}
	pyDetail := a.pluginSettings.pluginStoreDetailProps(settingsSnapshot{}, pyPlugin, 600, 1)
	assert.Empty(t, pyDetail.SandboxedLabel)
	assert.Nil(t, pyDetail.SandboxedIcon)

	// No network permissions declared -> explicitly show none.
	noNet := pluginSettingsPlugin{ID: "offline-wasm", Runtime: "WASM"}
	items := pluginPrivacyItems(&a.language, noNet)
	require.Len(t, items, 2)
	assert.Equal(t, "No network access", items[1].Description)
}

func TestPluginWasmCatalogShieldAndRuntimeFilterOrder(t *testing.T) {
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.uiCall = func(callback func()) error { callback(); return nil }
	a.pluginSettings = newPluginSettingsController(CommonDeps{})
	a.bindPluginSettings()
	shieldImg := seedSandboxedShieldImage(a, 16)
	a.language.translations = map[string]string{
		"ui_all":                            "All",
		"ui_runtime_name_wasm":              "WASM",
		"ui_runtime_name_nodejs":            "Node.js",
		"ui_runtime_name_python":            "Python",
		"ui_runtime_name_script":            "Script",
		"ui_plugin_sandboxed_tooltip":       "Runs in WASM sandbox",
		"ui_setting_plugin_section_enabled": "Enabled",
	}

	choices := a.pluginSettings.pluginFilterChoices("runtime")
	require.GreaterOrEqual(t, len(choices), 5)
	assert.Equal(t, pluginFilterAll, choices[0].value)
	assert.Equal(t, pluginFilterRuntimeWasm, choices[1].value)

	for _, isStore := range []bool{true, false} {
		snap := settingsSnapshot{
			plugins: pluginSettingsSnapshot{
				PluginsStore: isStore,
				Plugins: []pluginSettingsPlugin{
					{ID: "meter", Name: "Meter", Runtime: "WASM"},
					{ID: "calc", Name: "Calc", Runtime: "PYTHON"},
				},
			},
		}
		listProps := a.pluginSettings.pluginListProps(snap, 260, 600, 1)
		assert.Equal(t, shieldImg, listProps.SandboxedIcon)
		assert.NotNil(t, listProps.OnSandboxedHover)

		var meterItem, calcItem *bool
		for _, entry := range listProps.Entries {
			if entry.Item.ID == "meter" {
				v := entry.Item.ShowSandboxedIcon
				meterItem = &v
			}
			if entry.Item.ID == "calc" {
				v := entry.Item.ShowSandboxedIcon
				calcItem = &v
			}
		}
		require.NotNil(t, meterItem)
		require.NotNil(t, calcItem)
		assert.True(t, *meterItem)
		assert.False(t, *calcItem)
	}
}

func TestPluginPrivacyCustomNetworkAndAuthorizedDirs(t *testing.T) {
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.language.translations = map[string]string{
		"ui_plugin_privacy_sandboxed":                       "WebAssembly Sandbox",
		"ui_plugin_privacy_sandboxed_desc":                  "Sandboxed",
		"ui_plugin_privacy_network":                         "Network access",
		"ui_plugin_privacy_network_none_desc":               "No network access",
		"ui_plugin_privacy_custom_network":                  "Custom network domains",
		"ui_plugin_privacy_custom_network_desc":             "User-approved domains:",
		"ui_plugin_privacy_custom_network_empty_desc":       "May request domains",
		"ui_plugin_privacy_url_schemes":                     "Custom URL schemes",
		"ui_plugin_privacy_url_schemes_desc":                "Can open links handled by these apps:",
		"ui_plugin_privacy_custom_filesystem":               "Custom file & folder access",
		"ui_plugin_privacy_custom_filesystem_desc":          "User-approved files and folders:",
		"ui_plugin_privacy_custom_filesystem_empty_desc":    "May request files",
		"ui_plugin_privacy_revoke":                          "Revoke",
		"ui_plugin_privacy_capability_filesystem_read":      "Read selected folders",
		"ui_plugin_privacy_capability_filesystem_read_desc": "Reads configured folders",
	}

	var revokedHost string
	var revokedPath string
	rss := pluginSettingsPlugin{
		ID:      "rss",
		Name:    "Feed Demo",
		Runtime: "WASM",
		Permissions: &plugin.MetadataPermissions{
			AllowCustomNetwork:    true,
			AllowCustomFilesystem: true,
			URLSchemes:            []string{"notebook"},
			Capabilities:          []plugin.PluginCapability{plugin.PluginCapabilityFilesystemRead},
		},
		GrantedNetworkHosts:    []string{"blog.example.com", "news.example.org"},
		GrantedFilesystemPaths: []string{"/Users/demo/Library/Application Support/notebook/notebook.json"},
		AuthorizedDirectories:  []string{"/Users/demo/Notes"},
	}

	items := pluginPrivacyItemsWithActions(&a.language, rss, func(host string) {
		revokedHost = host
	}, func(path string) {
		revokedPath = path
	})
	require.Len(t, items, 5)
	assert.Equal(t, "WebAssembly Sandbox", items[0].Title)
	assert.Equal(t, "Custom network domains", items[1].Title)
	assert.Equal(t, "User-approved domains:", items[1].Description)
	require.Len(t, items[1].ActionEntries, 2)
	assert.Equal(t, "blog.example.com", items[1].ActionEntries[0].Label)
	assert.Equal(t, "Revoke", items[1].ActionEntries[0].ActionLabel)
	items[1].ActionEntries[0].OnAction()
	assert.Equal(t, "blog.example.com", revokedHost)

	assert.Equal(t, "Custom URL schemes", items[2].Title)
	assert.Equal(t, []string{"notebook"}, items[2].Entries)

	assert.Equal(t, "Custom file & folder access", items[3].Title)
	require.Len(t, items[3].ActionEntries, 1)
	assert.Equal(t, "/Users/demo/Library/Application Support/notebook/notebook.json", items[3].ActionEntries[0].Label)
	items[3].ActionEntries[0].OnAction()
	assert.Equal(t, "/Users/demo/Library/Application Support/notebook/notebook.json", revokedPath)

	assert.Equal(t, "Read selected folders", items[4].Title)
	assert.Equal(t, []string{"/Users/demo/Notes"}, items[4].Entries)
}

func TestPluginWasmPrivacySeparatesWritableFilesystemPaths(t *testing.T) {
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.uiCall = func(callback func()) error { callback(); return nil }
	a.language.translations = map[string]string{
		"ui_plugin_privacy_sandboxed":                        "WebAssembly Sandbox",
		"ui_plugin_privacy_sandboxed_desc":                   "Isolated execution",
		"ui_plugin_privacy_network_none_desc":                "No network access",
		"ui_plugin_privacy_network":                          "Network access",
		"ui_plugin_privacy_custom_filesystem":                "Custom file & folder access",
		"ui_plugin_privacy_custom_filesystem_desc":           "User-approved files and folders:",
		"ui_plugin_privacy_custom_filesystem_empty_desc":     "May request files",
		"ui_plugin_privacy_custom_filesystem_write":          "Custom writable files & folders",
		"ui_plugin_privacy_custom_filesystem_write_desc":     "User-approved writable paths:",
		"ui_plugin_privacy_revoke":                           "Revoke",
		"ui_plugin_privacy_capability_filesystem_read":       "Read selected folders",
		"ui_plugin_privacy_capability_filesystem_read_desc":  "Reads configured folders",
		"ui_plugin_privacy_capability_filesystem_write":      "Modify selected folders",
		"ui_plugin_privacy_capability_filesystem_write_desc": "Modifies write-authorized folders",
	}

	var revokedRead, revokedWrite string
	notebook := pluginSettingsPlugin{
		ID:      "notebook",
		Name:    "Notebook",
		Runtime: "WASM",
		Permissions: &plugin.MetadataPermissions{
			AllowCustomFilesystem: true,
			WriteExtensions:       []string{".md", ".canvas"},
			Capabilities:          []plugin.PluginCapability{plugin.PluginCapabilityFilesystemRead, plugin.PluginCapabilityFilesystemWrite},
		},
		GrantedFilesystemPaths:      []string{"/Users/demo/Library/Application Support/notebook/notebook.json"},
		GrantedFilesystemWritePaths: []string{"/Users/demo/Documents/MyVault"},
	}

	items := pluginPrivacyItemsWithAllActions(&a.language, notebook, nil, func(p string) {
		revokedRead = p
	}, func(p string) {
		revokedWrite = p
	})
	require.Len(t, items, 6)
	assert.Equal(t, "Custom file & folder access", items[2].Title)
	items[2].ActionEntries[0].OnAction()
	assert.Equal(t, "/Users/demo/Library/Application Support/notebook/notebook.json", revokedRead)

	assert.Equal(t, "Custom writable files & folders", items[3].Title)
	require.Len(t, items[3].ActionEntries, 1)
	items[3].ActionEntries[0].OnAction()
	assert.Equal(t, "/Users/demo/Documents/MyVault", revokedWrite)

	assert.Equal(t, "Modify selected folders", items[5].Title)
	assert.Equal(t, []string{".md", ".canvas"}, items[5].Entries)
}

func TestPluginPrivacyNonWasmShowsUnsandboxedNoticeAndBuiltinShowsNeutralRow(t *testing.T) {
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.uiCall = func(callback func()) error { callback(); return nil }
	a.pluginSettings = newPluginSettingsController(CommonDeps{})
	a.bindPluginSettings()
	a.language.translations = map[string]string{
		"ui_plugin_tab_privacy":                      "Privacy",
		"ui_plugin_no_data_access":                   "This plugin requires no data access",
		"ui_plugin_privacy_unsandboxed":              "Not sandboxed",
		"ui_plugin_privacy_unsandboxed_with_runtime": "Not sandboxed (%s)",
		"ui_plugin_privacy_unsandboxed_desc":         "Runs outside the Wox sandbox.",
		"ui_plugin_privacy_builtin":                  "Built-in plugin",
		"ui_plugin_privacy_builtin_desc":             "Built into Wox.",
		"ui_plugin_privacy_llm":                      "Large Language Model (LLM)",
		"ui_plugin_privacy_llm_desc":                 "Uses LLM",
		"ui_plugin_privacy_browser_url":              "Active browser URL",
		"ui_plugin_privacy_browser_url_desc":         "Reads active browser URL",
	}

	// Third-party non-WASM plugins with no features show the unsandboxed notice, never "no data access".
	for _, tc := range []struct {
		runtime string
		want    string
	}{
		{runtime: "NODEJS", want: "Not sandboxed (Wox Node.js)"},
		{runtime: "PYTHON", want: "Not sandboxed (Wox Python)"},
		{runtime: "SCRIPT", want: "Not sandboxed (Wox Script)"},
		{runtime: "FLOWJSONRPC", want: "Not sandboxed (Flow JSON-RPC)"},
	} {
		p := pluginSettingsPlugin{ID: "ext-" + tc.runtime, Name: tc.runtime, Runtime: tc.runtime}
		meta := a.pluginSettings.pluginPrivacyMetadataProps(settingsSnapshot{palette: settingsPalette()}, p, 1)
		require.NotNil(t, meta.Notice)
		assert.Equal(t, "plugin-privacy-unsandboxed-notice", meta.Notice.AutomationID)
		assert.Equal(t, tc.want, meta.Notice.Title)
		assert.Equal(t, "Runs outside the Wox sandbox.", meta.Notice.Description)
		assert.Equal(t, woxui.Color{}, meta.Notice.Accent)
		assert.Empty(t, meta.EmptyTitle)
		assert.Empty(t, meta.Items)

		storeDetail := a.pluginSettings.pluginStoreDetailProps(settingsSnapshot{palette: settingsPalette()}, p, 600, 1)
		require.NotNil(t, storeDetail.Metadata)
		require.NotNil(t, storeDetail.Metadata.Notice)
		assert.Equal(t, tc.want, storeDetail.Metadata.Notice.Title)
		assert.Empty(t, storeDetail.Metadata.EmptyTitle)
	}

	// Third-party non-WASM plugin with features and stale Permissions keeps only Wox-mediated features.
	withFeatures := pluginSettingsPlugin{
		ID:      "ext-with-features",
		Runtime: "NODEJS",
		Features: []pluginFeature{
			{Name: "queryEnv", Params: map[string]any{"requireActiveBrowserUrl": true}},
			{Name: "llm"},
		},
		Permissions: &plugin.MetadataPermissions{
			Network:               []string{"api.example.com"},
			AllowCustomFilesystem: true,
			Capabilities:          []plugin.PluginCapability{plugin.PluginCapabilityClipboardWrite},
		},
	}
	meta := a.pluginSettings.pluginPrivacyMetadataProps(settingsSnapshot{}, withFeatures, 1)
	require.NotNil(t, meta.Notice)
	assert.Equal(t, woxui.Color{}, meta.Notice.Accent)
	assert.Empty(t, meta.EmptyTitle)
	require.Len(t, meta.Items, 2)
	assert.Equal(t, "Active browser URL", meta.Items[0].Title)
	assert.Equal(t, "Large Language Model (LLM)", meta.Items[1].Title)

	// Built-in system plugins show a neutral row without an unsandboxed warning.
	builtin := pluginSettingsPlugin{ID: "clipboard", Runtime: "Go", IsSystem: true}
	builtinMeta := a.pluginSettings.pluginPrivacyMetadataProps(settingsSnapshot{palette: settingsPalette()}, builtin, 1)
	assert.Nil(t, builtinMeta.Notice)
	assert.Empty(t, builtinMeta.EmptyTitle)
	require.Len(t, builtinMeta.Items, 1)
	assert.Equal(t, "Built-in plugin", builtinMeta.Items[0].Title)
	assert.Equal(t, "Built into Wox.", builtinMeta.Items[0].Description)

	builtinWithLLM := pluginSettingsPlugin{ID: "ai-chat", Runtime: "Go", IsSystem: true, Features: []pluginFeature{{Name: "llm"}}}
	builtinLLMMeta := a.pluginSettings.pluginPrivacyMetadataProps(settingsSnapshot{palette: settingsPalette()}, builtinWithLLM, 1)
	assert.Nil(t, builtinLLMMeta.Notice)
	require.Len(t, builtinLLMMeta.Items, 2)
	assert.Equal(t, "Built-in plugin", builtinLLMMeta.Items[0].Title)
	assert.Equal(t, "Large Language Model (LLM)", builtinLLMMeta.Items[1].Title)
}
