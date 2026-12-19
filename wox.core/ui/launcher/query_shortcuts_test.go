package launcher

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"wox/plugin"
	"wox/setting"
	"wox/ui/contract"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// No hidden drafts should replace dismissed rows while the user is reviewing the hint.
func TestQueryShortcutLimit(t *testing.T) {
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer a.cancel()
	snapshot := settingsSnapshot{tab: "hotkey", palette: settingsPalette()}
	if a.shortcutHint(snapshot, 650, 1) != nil {
		t.Fatal("empty hint reserves space")
	}
	c := a.hotkeySettings
	items := previewQueryShortcuts(c.deps.Translate)
	c.showShortcuts(append(items, plugin.QueryHotkeyRecommendation{Query: "extra "}))
	if len(c.shortcuts.drafts) != 3 || c.shortcuts.drafts[2].item.Query != items[2].Query || a.shortcutHint(snapshot, 650, 1) == nil {
		t.Fatal("expected only the three highest ranked shortcuts")
	}
}

type shortcutServicesFixture struct {
	sendQueryRecorderServices
	selected []string
	saved    plugin.QueryHotkeyRecommendation
	empty    bool
	failSave bool
}

func (f *shortcutServicesFixture) RecordQuerySelection(_ context.Context, _, _, id string) {
	f.selected = append(f.selected, id)
}

func (f *shortcutServicesFixture) QueryShortcuts(context.Context) []plugin.QueryHotkeyRecommendation {
	if f.empty {
		return nil
	}
	return []plugin.QueryHotkeyRecommendation{{Entrance: setting.QueryEntrance{PluginID: "clip", Command: "fav"}, Name: "Favorites", Query: "cb fav ", Hotkey: "Ctrl+Alt+F"}}
}

func (f *shortcutServicesFixture) AddQueryShortcut(_ context.Context, item plugin.QueryHotkeyRecommendation) ([]setting.QueryHotkey, error) {
	if f.failSave {
		return nil, fmt.Errorf("conflict")
	}
	f.saved = item
	return []setting.QueryHotkey{{Name: item.Name, Query: item.Query, Hotkey: item.Hotkey}}, nil
}

func (f *shortcutServicesFixture) DismissQueryShortcut(context.Context, setting.QueryEntrance) error {
	return nil
}

// The launcher must not treat restored input, automatic focus, or hover as deliberate navigation.
func TestQueryShortcutManualSelection(t *testing.T) {
	a := newQuerySelectionTestApp(t)
	svc := &shortcutServicesFixture{}
	a.services = svc
	a.setQuery(newInputQuery("cb "))
	rows := []queryResult{{ID: "1"}, {ID: "2"}}
	a.applyResults(a.querySession.query.QueryID, rows, nil, nil, nil, 0, true)
	a.moveSelection(1)
	a.applyQueryTextChangeLocked("cb fav ")
	a.applyResults(a.querySession.query.QueryID, rows, nil, nil, nil, 0, true)
	a.hoverResult(1, true)
	if len(svc.selected) != 0 {
		t.Fatal(svc.selected)
	}
	a.moveSelection(1)
	a.selectManualResult(0)
	if !slices.Equal(svc.selected, []string{"2", "1"}) {
		t.Fatal(svc.selected)
	}
}

// Dispatch controller responses explicitly without opening a native window.
func openShortcutSettings(t *testing.T, dev bool, svc *shortcutServicesFixture) (*App, func()) {
	t.Helper()
	a := New(dev, svc)
	t.Cleanup(a.cancel)
	callbacks := make(chan func(), 2)
	a.hotkeySettings.deps.RunOnUI = func(_ string, fn func()) error { callbacks <- fn; return nil }
	apply := func() {
		select {
		case fn := <-callbacks:
			fn()
		case <-time.After(3 * time.Second):
			t.Fatal("no UI callback")
		}
	}
	a.settingsWindow.beginSessionLocked("hotkey")
	a.rebuildSettingsFormsOnUI(settingsData{})
	apply()
	return a, apply
}

// Only the debug toggle may replace real suggestions with local preview rows.
func TestQueryShortcutPreview(t *testing.T) {
	data, err := settingsDataFromContract(contract.GeneralSettings{DebugQueryShortcuts: true})
	if err != nil {
		t.Fatal(err)
	}
	release, finish := openShortcutSettings(t, false, &shortcutServicesFixture{empty: true})
	release.rebuildSettingsFormsOnUI(data)
	finish()
	if release.hotkeySettings.shortcuts.preview || len(release.hotkeySettings.shortcuts.drafts) != 0 {
		t.Fatal("preview visible in release mode")
	}
	svc := &shortcutServicesFixture{empty: true}
	a, apply := openShortcutSettings(t, true, svc)
	c := a.hotkeySettings
	if c.shortcuts.preview || len(c.shortcuts.drafts) != 0 {
		t.Fatal("preview enabled by default")
	}
	svc.empty = false
	a.selectSettingTab("debug")
	a.generalSettings.ApplyData(data)
	a.selectSettingTab("hotkey")
	if !c.shortcuts.preview || len(c.shortcuts.drafts) != 3 {
		t.Fatal("missing shortcut preview")
	}
	for _, dismiss := range []bool{false, true} {
		d := c.shortcuts.drafts[0]
		c.saveShortcut(d, dismiss)
		if c.ownsShortcut(&d.form) || c.shortcuts.busy || c.settings.saving {
			t.Fatal("preview action did not remove the draft locally")
		}
	}
	c.setShortcutSuggestionsDisabled(true)
	if len(c.shortcuts.drafts) != 0 || !c.shortcuts.disabled || c.settings.saving {
		t.Fatal("preview opt-out changed real preferences")
	}
	c.setShortcutSuggestionsDisabled(false)
	if c.shortcuts.disabled || len(c.shortcuts.drafts) != 3 || c.settings.saving {
		t.Fatal("preview restore did not reset the mock rows")
	}
	a.rebuildSettingsFormsOnUI(data)
	if len(c.shortcuts.drafts) != 3 || svc.saved.Query != "" {
		t.Fatal("preview actions persisted")
	}
	a.selectSettingTab("debug")
	a.generalSettings.ApplyData(settingsData{})
	a.selectSettingTab("hotkey")
	apply()
	if c.shortcuts.preview || len(c.shortcuts.drafts) != 1 || c.shortcuts.drafts[0].item.Entrance.PluginID != "clip" {
		t.Fatal("preview masked real suggestions")
	}
}

type shortcutRecorderFixture struct {
	actionRecordingTestServices
}

func (f *shortcutRecorderFixture) StartHotkeyRecording(_ context.Context, _, _ string, kinds []string) (contract.HotkeyRecordingCapability, error) {
	f.kinds <- kinds
	return contract.HotkeyRecordingCapability{RawRecorderAvailable: true}, nil
}

// Click the suggestion's actual recorder and route a native Caps Lock chord through availability checking.
func TestQueryShortcutRecordsCapsLockCombo(t *testing.T) {
	svc := &shortcutServicesFixture{}
	a, apply := openShortcutSettings(t, false, svc)
	recorder := &shortcutRecorderFixture{actionRecordingTestServices{kinds: make(chan []string, 1)}}
	a.hotkeyRecording.services = recorder
	a.hotkeyRecording.runOnUI = a.hotkeySettings.deps.RunOnUI
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return a.shortcutHint(settingsSnapshot{tab: "hotkey", palette: settingsPalette()}, 740, 1)
	})
	defer host.Dispose()
	host.AttachServices(formTableHostServices{})
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 740, Height: 240}, PixelSize: woxui.PixelSize{Width: 740, Height: 240}, Scale: 1})
	field, ok := host.BoundsForKey("shortcut-clip-fav")
	if !ok {
		t.Fatal("missing shortcut recorder")
	}
	pos := woxui.Point{X: field.X + 5, Y: field.Y + 5}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Button: woxui.PointerButtonPrimary, Position: pos})
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary, Position: pos})
	apply()
	if kinds := <-recorder.kinds; !slices.Contains(kinds, "capsLockCombo") {
		t.Fatalf("recorder excluded Caps Lock: %v", kinds)
	}
	if err := a.hotkeyRecording.applyRecordedHotkey(recordedHotkeyPayload{Hotkey: "capslock+e", Kind: "capsLockCombo"}); err != nil {
		t.Fatal(err)
	}
	apply()
	draft := a.hotkeySettings.shortcuts.drafts[0]
	if draft.form.values["Hotkey"] != "capslock+e" || a.hotkeyRecording.Recording() != nil || svc.saved.Hotkey != "" {
		t.Fatal("Caps Lock + E should stay in the draft until Add")
	}
	a.hotkeySettings.saveShortcut(draft, false)
	apply()
	if svc.saved.Hotkey != "capslock+e" {
		t.Fatalf("saved %q instead of Caps Lock + E", svc.saved.Hotkey)
	}
}

// Exercise the async controller without registering a real global hotkey.
func TestQueryShortcutSaveDraft(t *testing.T) {
	svc := &shortcutServicesFixture{}
	a, apply := openShortcutSettings(t, false, svc)
	c := a.hotkeySettings
	if len(c.shortcuts.drafts) != 1 {
		t.Fatal("missing recommendation")
	}
	d := c.shortcuts.drafts[0]
	d.form.values["Hotkey"] = "Ctrl+Alt+J"
	if svc.saved.Query != "" {
		t.Fatal("saved before Add")
	}
	svc.failSave = true
	c.saveShortcut(d, false)
	apply()
	if !c.ownsShortcut(&d.form) || d.errorMessage == "" || d.form.values["Hotkey"] != "Ctrl+Alt+J" || c.shortcuts.busy {
		t.Fatal("failed save lost the draft or blocked retry")
	}
	svc.failSave = false
	c.saveShortcut(d, false)
	apply()
	if svc.saved.Hotkey != "Ctrl+Alt+J" || len(c.shortcuts.drafts) != 0 || !strings.Contains(c.form.values["QueryHotkeys"], "cb fav ") {
		t.Fatalf("stale shortcut: %+v", svc.saved)
	}
}

// A late response cannot undo an opt-out. Restoration uses the same local preference.
func TestQueryShortcutOptOut(t *testing.T) {
	a, apply := openShortcutSettings(t, false, &shortcutServicesFixture{})
	c := a.hotkeySettings
	writes := make(chan string, 1)
	a.generalSettings.saveSetting = func(item settingItem, choice settingChoice) {
		writes <- item.key + "=" + choice.value
	}
	for _, disable := range []bool{true, false} {
		if disable {
			c.loadShortcuts(settingsData{})
		}
		c.setShortcutSuggestionsDisabled(disable)
		select {
		case got := <-writes:
			if got != fmt.Sprintf("DisableQueryHotkeySuggestions=%t", disable) {
				t.Fatalf("unexpected setting write: %s", got)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("missing preference write")
		}
		c.settings.saving = false
		data, err := settingsDataFromContract(contract.GeneralSettings{DisableQueryHotkeySuggestions: disable})
		if err != nil {
			t.Fatal(err)
		}
		a.rebuildSettingsFormsOnUI(data)
		apply()
		if c.shortcuts.disabled != disable || (len(c.shortcuts.drafts) == 0) != disable {
			t.Fatalf("disabled=%t: got %d suggestions", disable, len(c.shortcuts.drafts))
		}
	}
}
