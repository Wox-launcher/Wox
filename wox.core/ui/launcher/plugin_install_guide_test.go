package launcher

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	widgetmodel "wox/common/widget"
	"wox/ui/contract"
	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
)

type installGuideService struct {
	contract.Services
	release chan struct{}
	err     error
}

func (s installGuideService) OperatePlugin(context.Context, string, string, contract.PluginOperation) error {
	<-s.release
	return s.err
}

// Reverse the catalog order to ensure the guide follows the plugin, not the row.
func (s installGuideService) Plugins(context.Context, string, contract.PluginCatalog) ([]contract.PluginCatalogItem, error) {
	return []contract.PluginCatalogItem{
		{ID: "other", Name: "Other"},
		{ID: "sample", Name: "Sample", IsInstalled: true, TriggerKeywords: []string{"*", "custom", "alt"}},
	}, nil
}

func TestPluginInstallGuideLifecycle(t *testing.T) {
	for _, scenario := range []string{"close", "switch", "switch during install", "failure", "upgrade", "hotkey"} {
		t.Run(scenario, func(t *testing.T) {
			app := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
			defer app.cancel()
			var ui testUIRunner
			app.uiCall = nil
			app.settingsSearch.deps.RunOnUI = ui.Run
			app.settingsWindow.beginSessionLocked("plugins")
			c := app.pluginSettings
			c.runOnUI = ui.Run
			c.deps.RunOnUI = ui.Run
			service := installGuideService{release: make(chan struct{})}
			if scenario == "failure" {
				service.err = context.Canceled
			}
			c.services = service
			c.SetPluginsStore(true)
			upgrade := scenario == "upgrade"
			c.SetPlugins([]pluginSettingsPlugin{{ID: "sample", IsInstalled: upgrade, IsUpgradable: upgrade, TriggerKeywords: []string{"default"}}, {ID: "other"}})
			c.SetSelected(0)
			guide := func() *launcherview.PluginInstallGuideProps {
				snapshot := settingsSnapshot{plugins: c.Snapshot(), palette: settingsPalette()}
				return c.pluginDetailProps(snapshot, 550, 660, 1).Store.InstallGuide
			}
			require.Nil(t, guide())
			c.runSelectedPluginPrimaryOperation()

			require.NotEmpty(t, c.Operation())
			require.Nil(t, guide())
			if scenario == "switch during install" {
				c.selectPlugin(1)
			}
			close(service.release)

			require.Eventually(t, func() bool {
				var ready bool
				ui.Do(func() { ready = c.Operation() == "" && (service.err != nil || c.installedCatalog.loaded) })
				return ready
			}, 3*time.Second, time.Millisecond)
			require.Empty(t, c.Operation())
			switch scenario {
			case "switch during install":
				require.Equal(t, "other", c.Plugins()[c.Selected()].ID)
				require.Nil(t, guide())
				return
			case "failure", "upgrade":
				require.Nil(t, guide())
				return
			}
			g := guide()
			require.NotNil(t, g)
			require.Equal(t, "custom", g.Keyword)
			var got plainQuery
			c.runQueryTest = func(q plainQuery) { got = q }
			g.OnAction()
			require.Equal(t, "custom ", got.QueryText)
			switch scenario {
			case "close":
				g.OnClose()
			case "switch":
				c.selectPlugin(0)
				c.selectPlugin(1)
			case "hotkey":
				form := newHotkeySettingsForm(settingsData{})
				form.values["QueryHotkeys"] = `[{"Query":"custom","Hotkey":"alt+j"}]`
				app.hotkeySettings.SetForm(&form)
				g.OnHotkey()
				require.Equal(t, "hotkey", app.settingsWindow.tab)
				editor := app.formTables.settingsEditor
				require.NotNil(t, editor)
				require.Equal(t, -1, editor.rowIndex)
				require.Equal(t, "Sample", editor.rowForm.values["Name"])
				require.Equal(t, "custom ", editor.rowForm.values["Query"])
				require.Equal(t, "Hotkey", editor.rowForm.definitions[editor.rowForm.focused].Value.Key)
			}
			require.Nil(t, guide())
		})
	}
}

func TestPluginInstallGuideWithoutDirectKeyword(t *testing.T) {
	app := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer app.cancel()
	c := app.pluginSettings
	var got plainQuery
	c.runQueryTest = func(q plainQuery) { got = q }
	guide := c.pluginInstallGuide(pluginSettingsPlugin{ID: "global", TriggerKeywords: []string{"*"}})
	require.Nil(t, guide.OnHotkey)
	guide.OnAction()
	require.Empty(t, got.QueryText)
	require.Equal(t, []queryScopePlugin{{PluginID: "global"}}, got.QueryScope.Plugins)

	guide = c.pluginInstallGuide(pluginSettingsPlugin{ID: "cards", Widgets: []widgetmodel.Declaration{{}}})
	require.Nil(t, guide.OnHotkey)
	guide.OnAction()
	require.True(t, app.widgets.managerVisible(app.settingsWindow.tab))

	var opened string
	c.openPluginSettings = func(id string) { opened = id }
	guide = c.pluginInstallGuide(pluginSettingsPlugin{ID: "paused", IsDisable: true, TriggerKeywords: []string{"example"}})
	require.Nil(t, guide.OnHotkey)
	guide.OnAction()
	require.Equal(t, "paused", opened)
}
