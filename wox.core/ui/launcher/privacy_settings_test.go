package launcher

import (
	"fmt"
	"testing"

	woxplugin "wox/plugin"
	woxcomponent "wox/ui/launcher/component"
	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildPrivacySettingsPageAggregatesGrantsAndUnsandboxedPlugins(t *testing.T) {
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	a.uiCall = func(callback func()) error { callback(); return nil }
	a.pluginSettings = newPluginSettingsController(CommonDeps{})
	a.bindPluginSettings()
	a.language.translations = map[string]string{
		"ui_privacy":                               "Privacy",
		"ui_privacy_description":                   "Manage privacy.",
		"ui_privacy_plugin_permissions_title":      "Granted plugin permissions",
		"ui_privacy_plugin_permissions_desc":       "Runtime approvals.",
		"ui_privacy_plugin_permissions_empty":      "None.",
		"ui_privacy_plugin_permissions_revoke_all": "Revoke all",
		"ui_plugin_privacy_revoke":                 "Revoke",
		"ui_plugin_privacy_custom_network":         "Custom network domains",
		"ui_plugin_privacy_custom_filesystem":      "Custom file & folder access",
		"ui_privacy_plugin_access_read":            "Read-only",
		"ui_privacy_plugin_access_write":           "Read & Write",
		"ui_privacy_unsandboxed_section":           "Unsandboxed plugins",
		"ui_privacy_unsandboxed_section_count":     "Unsandboxed plugins (%d)",
		"ui_privacy_unsandboxed_section_desc":      "Outside Wox sandbox.",
		"ui_privacy_unsandboxed_empty":             "All sandboxed.",
		"ui_privacy_unsandboxed_show_all":          "Show all (%d)",
		"ui_privacy_unsandboxed_show_less":         "Show less",
		"ui_privacy_open_plugin":                   "Details",
		"ui_plugin_uninstall":                      "Uninstall",
		"ui_cloud_sync_confirm":                    "Confirm",
		"ui_plugin_process_background":             "Background",
	}

	installed := []pluginSettingsPlugin{
		{ID: "sys-app", Name: "Apps", Runtime: "Go", IsSystem: true},
		{
			ID: "rss", Name: "RSS Reader", Runtime: "WASM",
			GrantedNetworkHosts: []string{"news.example.org", "blog.example.com"},
		},
		{
			ID: "obsidian", Name: "Obsidian", Runtime: "WASM",
			GrantedFilesystemPaths:      []string{"/tmp/obsidian.json"},
			GrantedFilesystemWritePaths: []string{"/tmp/vault"},
		},
	}
	for i := 1; i <= 5; i++ {
		installed = append(installed, pluginSettingsPlugin{
			ID:      fmt.Sprintf("node-%d", i),
			Name:    fmt.Sprintf("Node Plugin %d", i),
			Runtime: "NODEJS",
		})
	}
	// Alphabetically last, but has background running permission -> must sort first.
	installed = append(installed, pluginSettingsPlugin{
		ID:      "zebra-bg",
		Name:    "Zebra BG",
		Runtime: "NODEJS",
		Process: &woxplugin.ProcessSnapshot{Policy: woxplugin.ProcessPolicy{Background: true}},
	})

	// Simulate the Plugins tab currently displaying Store Plugins while InstalledPlugins is cached.
	snap := settingsSnapshot{
		palette: settingsPalette(),
		plugins: pluginSettingsSnapshot{
			PluginsStore:     true,
			Plugins:          []pluginSettingsPlugin{{ID: "store-only", Name: "Store Plugin", Runtime: "PYTHON"}},
			InstalledLoaded:  true,
			InstalledPlugins: installed,
		},
		privacy: a.privacySettings.Snapshot(),
	}

	page := a.buildPrivacySettingsPage(snap, 960, 800, 1)
	fields := page.(woxwidget.Container).Child.(woxwidget.ScrollView).Child.(woxwidget.Flex)
	require.Len(t, fields.Children, 6)

	// Verify RSS Reader's 2 network hosts are grouped into 1 plugin block with a per-plugin Revoke all button.
	permSection := fields.Children[4].(woxwidget.Container).Child.(woxwidget.Flex)
	netCard := permSection.Children[2].(woxwidget.Flex).Children[1].(woxwidget.Container).Child.(woxwidget.Flex)
	require.Len(t, netCard.Children, 1)
	rssBlock := netCard.Children[0].(woxwidget.Container).Child.(woxwidget.Flex)
	require.Len(t, rssBlock.Children[0].(woxwidget.Flex).Children, 2)
	rssEntries := rssBlock.Children[1].(woxwidget.Container).Child.(woxwidget.Flex).Children
	require.Len(t, rssEntries, 2)

	// Verify Obsidian's read & write paths are grouped into 1 filesystem plugin block with 2 entries.
	fsCard := permSection.Children[3].(woxwidget.Flex).Children[1].(woxwidget.Container).Child.(woxwidget.Flex)
	require.Len(t, fsCard.Children, 1)
	obsidianBlock := fsCard.Children[0].(woxwidget.Container).Child.(woxwidget.Flex)
	require.Len(t, obsidianBlock.Children[0].(woxwidget.Flex).Children, 2)
	obsidianEntries := obsidianBlock.Children[1].(woxwidget.Container).Child.(woxwidget.Flex).Children
	require.Len(t, obsidianEntries, 2)

	// Verify all 6 unsandboxed plugins are listed directly without collapsing.
	unsandboxedSection := fields.Children[5].(woxwidget.Container).Child.(woxwidget.Flex)
	header := unsandboxedSection.Children[0].(woxwidget.Container).Child.(woxwidget.Flex)
	headerRow := header.Children[1].(woxwidget.Container).Child.(woxwidget.Flex)
	title := headerRow.Children[0].(woxwidget.Expanded).Child.(woxwidget.Align).Child.(woxwidget.Text)
	assert.Equal(t, "UNSANDBOXED PLUGINS (6)", title.Value)

	card := unsandboxedSection.Children[2].(woxwidget.Container).Child.(woxwidget.Flex)
	// 6 rows + 5 dividers = 11 children.
	assert.Len(t, card.Children, 11)
	assert.Len(t, unsandboxedSection.Children, 3)
	assert.Contains(t, fmt.Sprintf("%+v", card.Children[0]), "Zebra BG")
	assert.Contains(t, fmt.Sprintf("%+v", card.Children[0]), "Background")
	assert.Contains(t, fmt.Sprintf("%+v", card.Children[0]), "Uninstall")

	// Armed state switches label to "Confirm Uninstall"; running state shows "Uninstall…".
	snap.plugins.PluginUninstallArmed = "node-1"
	armedPage := a.buildPrivacySettingsPage(snap, 960, 800, 1)
	assert.Contains(t, fmt.Sprintf("%+v", armedPage), "Confirm Uninstall")

	snap.plugins.PluginUninstallArmed = ""
	snap.plugins.PluginOperation = "uninstall:node-1"
	busyPage := a.buildPrivacySettingsPage(snap, 960, 800, 1)
	assert.Contains(t, fmt.Sprintf("%+v", busyPage), "Uninstall…")
	_ = woxcomponent.ControlTheme{}
	_ = launcherview.PrivacySettingsProps{}
}
