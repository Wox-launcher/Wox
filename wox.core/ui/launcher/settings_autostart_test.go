package launcher

import (
	"context"
	"testing"
	"time"
	"wox/ui/contract"
	"wox/util/autostart"
)

type loginItemServices struct {
	contract.Services
	status autostart.Status
}

func (s *loginItemServices) AutostartStatus(context.Context, string) (autostart.Status, error) {
	return s.status, nil
}

// System Settings can change the item while an unrelated editor has a draft.
// Apply the result on the test's UI thread, including a delayed response.
func TestAutostartRefreshOnSettingsFocus(t *testing.T) {
	service := &loginItemServices{status: autostart.RequiresApproval}
	app := bindTestApp(&App{services: service, lifecycleCtx: t.Context()})
	app.settingsWindow.open = true
	app.generalSettings.ApplyData(settingsData{Autostart: autostart.Enabled, MainHotkey: "ctrl+1"})
	app.generalSettings.BeginEdit("general", "HttpProxyUrl")
	posted := make(chan func(), 1)
	app.uiCall = func(fn func()) error { posted <- fn; return nil }
	refresh := func() func() {
		app.settingsWindow.onSettingsWindowFocus(true)
		select {
		case fn := <-posted:
			return fn
		case <-time.After(3 * time.Second):
			t.Fatal("no login item refresh")
			return nil
		}
	}
	oldReload := app.generalSettings.reloadRevision.Add(1)
	apply := refresh()
	app.uiCall = nil
	apply()
	data := app.generalSettings.Data()
	if data.Autostart != autostart.RequiresApproval || data.MainHotkey != "ctrl+1" || app.generalSettings.EditKey() != "HttpProxyUrl" {
		t.Fatal("login item refresh lost the status or an unrelated draft")
	}
	row := settingItems("general", data)[0]
	if row.key != "EnableAutostart" || row.value != "false" || !row.disabled {
		t.Fatal("revoked login item must not appear enabled or allow silent re-registration")
	}
	app.generalSettings.applyReload(settingsData{Autostart: autostart.Enabled, MainHotkey: "ctrl+2"}, oldReload)
	if got := app.generalSettings.Data(); got.Autostart != autostart.RequiresApproval || got.MainHotkey != "ctrl+2" {
		t.Fatal("an older full reload superseded the focus result or lost unrelated settings")
	}
	app.uiCall = func(fn func()) error { posted <- fn; return nil }
	stale := refresh()
	app.uiCall = nil
	app.generalSettings.ApplyData(settingsData{Autostart: autostart.Enabled})
	stale()
	if app.generalSettings.Data().Autostart != autostart.Enabled {
		t.Fatal("a delayed focus refresh overwrote a newer save")
	}
}
