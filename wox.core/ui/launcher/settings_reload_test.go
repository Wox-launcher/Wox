package launcher

import (
	"context"
	"errors"
	"testing"
	"time"

	"wox/i18n"
	"wox/setting"
	"wox/ui/contract"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// settingsReloadServices allows a newer reload to complete at a specific I/O
// boundary without relying on goroutine scheduling or sleeps.
type settingsReloadServices struct {
	contract.Services
	data              contract.GeneralSettings
	afterRead         func()
	duringTranslation func()
}

func (s *settingsReloadServices) GeneralSettings(context.Context, string) (contract.GeneralSettings, error) {
	return s.data, nil
}

// AvailableLanguages runs after the general settings payload has been copied.
func (s *settingsReloadServices) AvailableLanguages(context.Context, string) ([]i18n.Lang, error) {
	if resume := s.afterRead; resume != nil {
		s.afterRead = nil
		resume()
	}
	return nil, nil
}

// LanguageBundle runs between settings publication and Glance refresh.
func (s *settingsReloadServices) LanguageBundle(context.Context, string, i18n.LangCode) (map[string]string, error) {
	if resume := s.duringTranslation; resume != nil {
		s.duringTranslation = nil
		resume()
	}
	return nil, nil
}

// TestSettingsReloadDuringWindowOpen exercises the real setup transitions, but
// stops before either controller can present a native window.
func TestSettingsReloadDuringWindowOpen(t *testing.T) {
	for _, name := range []string{"settings", "onboarding"} {
		t.Run(name, func(t *testing.T) {
			service := &settingsReloadServices{data: contract.GeneralSettings{AppFontFamily: "old", MainHotkey: "alt+1"}}
			app := bindTestApp(&App{isPrimary: true, services: service})
			t.Cleanup(app.stopDecorationTimer)
			service.afterRead = func() {
				service.data = contract.GeneralSettings{AppFontFamily: "new", MainHotkey: "alt+2"}
				if err := app.reloadSettings(); err != nil {
					t.Fatal(err)
				}
			}
			prepared := errors.New("stop before native presentation")
			app.uiCall = func(fn func()) error {
				fn()
				if app.settingsWindow.open || app.onboarding.isOpen() {
					return prepared
				}
				return nil
			}
			var err error
			if name == "settings" {
				err = app.openSettings(settingWindowContext{Path: "general"})
			} else {
				err = app.openOnboarding()
			}
			if !errors.Is(err, prepared) {
				t.Fatalf("window setup did not reach presentation: %v", err)
			}
			if got := app.generalSettings.Data().AppFontFamily; got != "new" {
				t.Fatalf("late settings replaced the font with %q", got)
			}
			form := app.hotkeySettings.Form()
			if app.generalSettings.Form() == nil || app.aiSettings.Form() == nil || form == nil {
				t.Fatal("overlapping reload lost window forms")
			}
			if got := form.values["MainHotkey"]; got != "alt+2" {
				t.Fatalf("form used stale hotkey %q", got)
			}
		})
	}
}

// The instance can close after the service returned its payload but before UI publication.
func TestSettingsReloadAfterDestroy(t *testing.T) {
	service := &settingsReloadServices{data: contract.GeneralSettings{AppFontFamily: "late"}}
	app := bindTestApp(&App{services: service})
	service.afterRead = func() { app.destroyed.Store(true) }
	if err := app.reloadSettings(); !errors.Is(err, context.Canceled) {
		t.Fatalf("destroyed instance reload returned %v", err)
	}
	if app.generalSettings.appliedRevision != 0 || app.generalSettings.Data().AppFontFamily == "late" {
		t.Fatal("late reload changed the destroyed instance")
	}
}

// A reload can lose the race either before publication or while loading the
// language bundle. Neither completion may clear a newer Glance or rebroadcast.
func TestReloadSettingSuperseded(t *testing.T) {
	for _, phase := range []string{"settings", "translations"} {
		t.Run(phase, func(t *testing.T) {
			service := &settingsReloadServices{}
			app := bindTestApp(&App{services: service, windows: woxui.NewWindowManager()})
			broadcasts := 0
			t.Cleanup(app.windows.SubscribeMessages("", settingsChangedTopic, func(message woxui.WindowMessage) {
				if message.Payload == "settings" {
					broadcasts++
				}
			}))
			newer := &glanceItem{Text: "new"}
			finishNewer := func() {
				service.data.AppFontFamily = "new"
				if err := app.ReloadSetting(t.Context()); err != nil {
					t.Fatal(err)
				}
				app.glance.glanceItem = newer
			}
			if phase == "settings" {
				service.afterRead = finishNewer
			} else {
				service.duringTranslation = finishNewer
			}
			if err := app.ReloadSetting(t.Context()); err != nil {
				t.Fatal(err)
			}
			if app.glance.glanceItem != newer || broadcasts != 1 || app.generalSettings.Data().AppFontFamily != "new" {
				t.Fatalf("stale completion interfered with current settings: glance=%v broadcasts=%d", app.glance.glanceItem, broadcasts)
			}
		})
	}
}

// TestReloadSettingSnapshotDispatch makes the test goroutine the UI thread.
// It builds snapshots between dispatched updates while the worker reloads.
func TestReloadSettingSnapshotDispatch(t *testing.T) {
	app := bindTestApp(&App{services: &settingsReloadServices{}, querySession: queryController{editor: woxui.NewTextEditor("")}})
	app.glance.glanceItem = &glanceItem{Text: "previous"}
	callbacks := make(chan func())
	resetOnUI := false
	app.uiCall = func(fn func()) error {
		done := make(chan struct{})
		callbacks <- func() {
			before := app.snapshot().glance
			fn()
			if before != nil && app.snapshot().glance == nil {
				resetOnUI = true
			}
			close(done)
		}
		<-done
		return nil
	}
	result := make(chan error, 1)
	go func() { result <- app.ReloadSetting(t.Context()) }()
	timeout := time.After(5 * time.Second)
	for {
		// The worker can run between UI turns, just as it can between frames.
		_ = app.snapshot()
		select {
		case fn := <-callbacks:
			fn()
		case err := <-result:
			if err != nil || !resetOnUI || app.snapshot().glance != nil {
				t.Fatalf("settings reload did not clear Glance on the UI thread: err=%v reset=%v", err, resetOnUI)
			}
			return
		case <-timeout:
			t.Fatal("settings reload blocked during UI dispatch")
		}
	}
}

// A settings read can overlap typing. Only a still-visible homepage may start a new query.
func TestSettingsReloadRefreshesOnlyVisibleHomepage(t *testing.T) {
	service := &settingsReloadServices{Services: requestHomepageTestServices{}}
	app := bindTestApp(&App{
		services: service, isPrimary: true, visible: true,
		show:         showAppParams{StartPage: setting.StartPageHomepage},
		querySession: queryController{editor: woxui.NewTextEditor(""), query: newInputQuery("")},
	})
	t.Cleanup(app.stopDecorationTimer)
	before := app.querySession.query.QueryID
	service.data.ShowHomepageResults = true
	if err := app.reloadSettings(); err != nil {
		t.Fatal(err)
	}
	if app.querySession.query.QueryID == before {
		t.Fatal("changing homepage results did not refresh the visible homepage")
	}
	typed := newInputQuery("notes")
	service.afterRead = func() { app.setQuery(typed) }
	service.data.HomepageMaxResultCount++
	if err := app.reloadSettings(); err != nil {
		t.Fatal(err)
	}
	if app.querySession.query.QueryID != typed.QueryID || app.querySession.query.QueryText != typed.QueryText {
		t.Fatal("a late settings refresh replaced the user's query")
	}
}

// A change to the settings alone must invalidate a retained overview.
func TestHotkeyOverviewFollowsSettingsReload(t *testing.T) {
	service := &settingsReloadServices{}
	app := bindTestApp(&App{services: service})
	snapshot := viewSnapshot{palette: defaultPalette()}
	props := func() previewSectionProps {
		result := queryResult{Preview: queryPreview{PreviewType: "hotkey_overview", PreviewData: "{}"}}
		return app.buildPreviewSection(result, snapshot, 700, 400, 1).(woxwidget.Boundary[previewSectionProps]).Props
	}
	before := props()
	if !before.Equal(props()) {
		t.Fatal("unchanged overview should be reusable")
	}
	service.data.MainHotkey = "alt+2"
	if err := app.reloadSettings(); err != nil {
		t.Fatal(err)
	}
	if before.Equal(props()) {
		t.Fatal("overview still reused the old shortcuts")
	}
}
