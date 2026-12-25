package launcher

import (
	"context"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"wox/setting"
	"wox/ui/contract"
	woxui "wox/ui/runtime"
)

func TestHotkeyRecordingHintMatchesAllowedKinds(t *testing.T) {
	app := newActionFormHotkeyTestApp(nil)
	app.language.translations = map[string]string{
		"ui_hotkey_hint_normal_combo": "normal", "ui_hotkey_hint_double_modifier": "double",
		"ui_hotkey_hint_caps_lock_combo": "caps", "ui_hotkey_hint_press_modifier": "press",
		"ui_hotkey_hint_hold_modifier": "hold", "ui_hotkey_hint_hold_key": "hold key", "ui_hotkey_hint_press_win": "win",
	}
	kinds := []string{"normalCombo", "doubleModifier", "capsLockCombo", "pressModifier", "holdModifier", "holdKey"}
	labels := []string{"normal", "double", "caps", "press", "hold", "hold key"}
	for mask := 1; mask < 1<<len(kinds); mask++ {
		var allowed, want []string
		for i, kind := range kinds {
			if mask&(1<<i) != 0 {
				allowed, want = append(allowed, kind), append(want, labels[i])
			}
		}
		if containsString(allowed, "normalCombo") {
			want = []string{"normal"}
		}
		if got := app.hotkeyRecording.hotkeyRecordingHint(allowed, false); got != strings.Join(want, " · ") {
			t.Fatalf("kinds %v: hint = %q, want %v", allowed, got, want)
		}
	}
	if got := app.hotkeyRecording.hotkeyRecordingHint([]string{"normalCombo", "pressModifier"}, true); got != "normal" {
		t.Fatalf("Windows main hotkey hint = %q", got)
	}
	if got := app.hotkeyRecording.hotkeyRecordingHint([]string{"pressModifier"}, true); got != "win" {
		t.Fatalf("Windows modifier-only hint = %q", got)
	}
}

func TestRecordableHotkeyKindsUsesAvailableFallback(t *testing.T) {
	allowed := []string{"normalCombo", "holdModifier"}
	if got := recordableHotkeyKinds(allowed, contract.HotkeyRecordingCapability{RawRecorderAvailable: true}); !reflect.DeepEqual(got, allowed) {
		t.Fatalf("raw kinds = %v", got)
	}
	capability := contract.HotkeyRecordingCapability{FallbackAllowedKinds: []string{"normalCombo", "capsLockCombo"}}
	if got := recordableHotkeyKinds(allowed, capability); !reflect.DeepEqual(got, []string{"normalCombo"}) {
		t.Fatalf("fallback kinds = %v", got)
	}
}

func TestCanonicalRecordedHotkeyPrefixesHoldModifier(t *testing.T) {
	if got := canonicalRecordedHotkey(recordedHotkeyPayload{Hotkey: "cmd", Kind: "holdModifier"}); got != "hold:cmd" {
		t.Fatalf("canonical hold hotkey = %q, want hold:cmd", got)
	}
	if got := canonicalRecordedHotkey(recordedHotkeyPayload{Hotkey: "hold:shift", Kind: "holdModifier"}); got != "hold:shift" {
		t.Fatalf("canonical existing hold hotkey = %q, want hold:shift", got)
	}
	if got := canonicalRecordedHotkey(recordedHotkeyPayload{Hotkey: "delete", Kind: "holdKey"}); got != "hold:delete" {
		t.Fatalf("canonical standalone hold hotkey = %q", got)
	}
}

func TestModifierOnlyHotkeysSkipAvailabilityCheck(t *testing.T) {
	for _, kind := range []string{"pressModifier", "holdModifier", "holdKey"} {
		if !hotkeyKindSkipsAvailability(kind) {
			t.Fatalf("%s should be accepted without an availability check", kind)
		}
	}
	for _, kind := range []string{"normalCombo", "doubleModifier", "capsLockCombo"} {
		if hotkeyKindSkipsAvailability(kind) {
			t.Fatalf("%s should still use the availability check", kind)
		}
	}
}

func TestHotkeyRecordingPresentationKeepsConflictCandidate(t *testing.T) {
	app := bindTestApp(&App{hotkeyRecording: hotkeyRecordingController{recording: &hotkeyRecordingState{
		idPrefix: "plugin-settings", fieldIndex: 2, display: "cmd+a", status: "conflict", statusError: true,
	}}})

	presentation := app.hotkeyRecording.hotkeyRecordingFieldStatus("plugin-settings", 2)
	if !presentation.Active || presentation.Value != "cmd+a" || presentation.Status != "conflict" || !presentation.Error {
		t.Fatalf("recording presentation = %+v", presentation)
	}
}

func TestHotkeyRecordingFocusKeysMatchFlutter(t *testing.T) {
	if !hotkeyRecordingStops(woxui.KeyEvent{Key: woxui.KeyEscape}) {
		t.Fatal("Escape should stop the recorder")
	}
	for _, modifiers := range []woxui.KeyModifiers{woxui.KeyModifierControl, woxui.KeyModifierMeta} {
		if hotkeyRecordingStops(woxui.KeyEvent{Key: woxui.KeyEscape, Modifiers: modifiers}) {
			t.Fatalf("Escape with modifiers %v should remain available as a shortcut candidate", modifiers)
		}
	}
	if !hotkeyRecordingStops(woxui.KeyEvent{Key: woxui.KeyTab}) {
		t.Fatal("Tab should stop the recorder")
	}
	if !hotkeyRecordingStops(woxui.KeyEvent{Key: woxui.KeyTab, Modifiers: woxui.KeyModifierShift}) {
		t.Fatal("Shift+Tab should stop the recorder")
	}
	if hotkeyRecordingStops(woxui.KeyEvent{Key: woxui.KeyTab, Modifiers: woxui.KeyModifierControl}) {
		t.Fatal("Ctrl+Tab should remain available as a shortcut candidate")
	}
	if !hotkeyRecordingStops(woxui.KeyEvent{Key: woxui.KeyEnter}) {
		t.Fatal("Enter should stop the recorder")
	}
	if hotkeyRecordingStops(woxui.KeyEvent{Key: woxui.KeyEnter, Modifiers: woxui.KeyModifierShift}) {
		t.Fatal("Shift+Enter should remain available as a shortcut candidate")
	}
}

func TestFallbackHotkeyStringRecordsPunctuationCombos(t *testing.T) {
	for _, tc := range []struct {
		key    woxui.Key
		hotkey string
	}{
		{woxui.Key(","), "ctrl+,"},
		{woxui.Key("."), "ctrl+."},
		{woxui.Key("/"), "ctrl+/"},
		{woxui.Key(";"), "ctrl+;"},
		{woxui.Key("'"), "ctrl+'"},
		{woxui.Key("["), "ctrl+["},
		{woxui.Key("]"), "ctrl+]"},
		{woxui.Key("\\"), "ctrl+\\"},
		{woxui.Key("-"), "ctrl+-"},
		{woxui.Key("="), "ctrl+="},
	} {
		if got := fallbackHotkeyString(woxui.KeyEvent{Key: tc.key, Down: true, Modifiers: woxui.KeyModifierControl}, false); got != tc.hotkey {
			t.Fatalf("%s = %q, want %q", tc.key, got, tc.hotkey)
		}
	}
}

func TestFallbackHotkeyStringAllowsStandaloneFunctionKeys(t *testing.T) {
	want := "alt+space"
	if runtime.GOOS == "darwin" {
		want = "option+space"
	}
	if got := fallbackHotkeyString(woxui.KeyEvent{Key: woxui.KeySpace, Down: true, Modifiers: woxui.KeyModifierAlt}, false); got != want {
		t.Fatalf("Alt+Space = %q", got)
	}
	if got := fallbackHotkeyString(woxui.KeyEvent{Key: woxui.Key("f12"), Down: true}, false); got != "f12" {
		t.Fatalf("standalone F12 = %q, want f12", got)
	}
	if got := fallbackHotkeyString(woxui.KeyEvent{Key: woxui.Key("a"), Down: true}, true); got != "" {
		t.Fatalf("standalone letter = %q, want empty", got)
	}
	if got := fallbackHotkeyString(woxui.KeyEvent{Key: "`", Down: true}, false); got != "" {
		t.Fatalf("standalone global backquote = %q, want empty", got)
	}
}

// localHotkeyTestServices observes candidates without starting native windows.
type localHotkeyTestServices struct {
	contract.Services
	candidates chan string
	savedKey   string
	savedValue string
}

func (s *localHotkeyTestServices) StartHotkeyRecording(context.Context, string, string, []string) (contract.HotkeyRecordingCapability, error) {
	return contract.HotkeyRecordingCapability{RawRecorderAvailable: true, FallbackAllowedKinds: []string{"normalCombo"}}, nil
}

func (s *localHotkeyTestServices) UpdateGeneralSetting(_ context.Context, _, key, value string) error {
	s.savedKey, s.savedValue = key, value
	return nil
}

func (s *localHotkeyTestServices) SubmitHotkeyRecordingCandidate(_ context.Context, _ string, hotkey string) error {
	s.candidates <- hotkey
	return nil
}

// Exercise Settings with shortcuts that need a focused window event for recording.
func TestRecordClearQueryHotkeyFromWindow(t *testing.T) {
	const shortcut = "ctrl+shift+backspace"
	services := &localHotkeyTestServices{candidates: make(chan string, 1)}
	app := newActionFormHotkeyTestApp(services)
	app.settingsWindow.open, app.settingsWindow.tab = true, "hotkey"
	form := newHotkeySettingsForm(settingsData{})
	app.hotkeySettings.SetForm(&form)
	updates := make(chan func(), 1)
	app.hotkeyRecording.runOnUI = func(_ string, fn func()) error {
		updates <- fn
		return nil
	}
	applyUpdate := func() {
		t.Helper()
		select {
		case fn := <-updates:
			fn()
		case key := <-services.candidates:
			t.Fatalf("sent in-app shortcut %q to the global recorder", key)
		case <-time.After(time.Second):
			t.Fatal("missing recorder update")
		}
	}
	for index, field := range form.definitions {
		if field.Value.Key == "ClearQueryHotkey" {
			app.hotkeySettings.recordHotkeySettingsField(index)
			break
		}
	}
	applyUpdate()

	event := woxui.KeyEvent{Key: woxui.KeyBackspace, Modifiers: woxui.KeyModifierControl | woxui.KeyModifierShift, Down: true}
	app.generalSettings.Update(func(d *settingsData) { d.PreviewToggleHotkey = shortcut })
	if !app.onSettingsWindowKey(event) || !app.hotkeyRecording.Recording().statusError || form.values["ClearQueryHotkey"] != "" {
		t.Fatal("recorder accepted a shortcut already assigned to Toggle Preview")
	}
	app.generalSettings.Update(func(d *settingsData) { d.PreviewToggleHotkey = "" })
	for _, tc := range []struct {
		event woxui.KeyEvent
		want  string
	}{
		{event, shortcut},
		{woxui.KeyEvent{Key: "`", Down: true}, "`"},
		{woxui.KeyEvent{Key: "~", Modifiers: woxui.KeyModifierShift, Down: true}, "shift+~"},
		{woxui.KeyEvent{Key: woxui.KeyBackspace, Down: true}, ""},
	} {
		if !app.onSettingsWindowKey(tc.event) {
			t.Fatalf("Settings did not handle %+v", tc.event)
		}
		applyUpdate()
		if services.savedKey != "ClearQueryHotkey" || services.savedValue != tc.want || app.clearQueryHotkey() != tc.want {
			t.Fatalf("saved %s=%q, active shortcut %q, want %q", services.savedKey, services.savedValue, app.clearQueryHotkey(), tc.want)
		}
		if tc.want != "" && !hotkeyMatches(app.clearQueryHotkey(), tc.event) {
			t.Fatalf("saved shortcut %q did not match its original event %+v", tc.want, tc.event)
		}
	}
}

// TestHotkeyLocalFallbackWithRawAvailable reproduces the UI state of a partially
// functioning event tap and ensures the local candidate still reaches core.
func TestHotkeyLocalFallbackWithRawAvailable(t *testing.T) {
	services := &localHotkeyTestServices{candidates: make(chan string, 1)}
	app := bindTestApp(&App{
		hotkeyRecording: hotkeyRecordingController{recording: &hotkeyRecordingState{
			ready: true, raw: true, fallback: true, diagnosticCtx: context.Background(),
		}},
		services:     services,
		lifecycleCtx: context.Background(),
	})
	if !app.hotkeyRecording.onHotkeyRecordingKey(woxui.KeyEvent{Key: woxui.Key("a"), Down: true, Modifiers: woxui.KeyModifierControl}) {
		t.Fatal("recording did not consume the local key")
	}
	select {
	case candidate := <-services.candidates:
		if candidate != "ctrl+a" {
			t.Fatalf("unexpected candidate: %s", candidate)
		}
	case <-time.After(time.Second):
		t.Fatal("raw availability disabled local fallback")
	}
}

// TestFallbackHotkeyStringIgnoresPureModifiers keeps dictation modifier input
// out of the normal-combo path while preserving the following ordinary key.
func TestFallbackHotkeyStringIgnoresPureModifiers(t *testing.T) {
	modifiers := woxui.KeyModifierControl | woxui.KeyModifierShift | woxui.KeyModifierAlt | woxui.KeyModifierMeta
	for _, key := range []woxui.Key{woxui.KeyAlt, woxui.KeyMeta, "shift", "ctrl", "control"} {
		if got := fallbackHotkeyString(woxui.KeyEvent{Key: key, Down: true, Modifiers: modifiers}, false); got != "" {
			t.Fatalf("modifier %s produced candidate %q", key, got)
		}
	}
	if got := fallbackHotkeyString(woxui.KeyEvent{Key: woxui.Key("c"), Down: true, Modifiers: woxui.KeyModifierControl | woxui.KeyModifierShift}, false); got != "ctrl+shift+c" {
		t.Fatalf("normal combination changed: %q", got)
	}
}

// actionRecordingTestServices captures the kinds requested from the native recorder.
type actionRecordingTestServices struct {
	contract.Services
	kinds chan []string
}

func (s *actionRecordingTestServices) StartHotkeyRecording(_ context.Context, _ string, _ string, kinds []string) (contract.HotkeyRecordingCapability, error) {
	s.kinds <- kinds
	return contract.HotkeyRecordingCapability{}, nil
}

func (s *actionRecordingTestServices) StopHotkeyRecording(context.Context, string) error {
	return nil
}

func (s *actionRecordingTestServices) CheckHotkeyAvailability(context.Context, string, string) (contract.HotkeyAvailability, error) {
	return contract.HotkeyAvailability{Available: true}, nil
}

// newActionFormHotkeyTestApp builds a launcher app that can open action forms without a native loop.
func newActionFormHotkeyTestApp(services contract.Services) *App {
	deps := CommonDeps{}
	return bindTestApp(&App{
		hotkeySettings: newHotkeySettingsController(deps),
		pluginSettings: newPluginSettingsController(deps),
		services:       services,
		lifecycleCtx:   context.Background(),
		window:         &woxui.Window{},
		querySession:   queryController{editor: woxui.NewTextEditor("")},
		language:       languageCatalog{translations: map[string]string{}},
		appearance: appearanceController{
			palette:        defaultPalette(),
			densityMetrics: launcherDensityMetricsFor(""),
		},
		show: showAppParams{WindowWidth: 800, MaxResultCount: 8},
	})
}

// TestOpenFormActionStartsHotkeyRecording starts capture as soon as a hotkey form opens.
func TestOpenFormActionStartsHotkeyRecording(t *testing.T) {
	services := &actionRecordingTestServices{kinds: make(chan []string, 1)}
	app := newActionFormHotkeyTestApp(services)
	app.forms.openFormAction(queryResult{ID: "settings", QueryID: "q"}, resultAction{
		ID:   "__system_set_result_hotkey__",
		Form: []formDefinition{{Type: "hotkey", Value: formDefinitionValue{Key: "hotkey"}}},
	})
	recording := app.hotkeyRecording.Recording()
	if recording == nil || recording.idPrefix != "action-form" || recording.fieldIndex != 0 {
		t.Fatalf("recording = %+v, want action-form field 0", recording)
	}
	select {
	case <-services.kinds:
	case <-time.After(time.Second):
		t.Fatal("opening a hotkey form did not start the recorder")
	}
	app.forms.closeFormAction()
	if app.hotkeyRecording.Recording() != nil {
		t.Fatal("closing the form must stop recording")
	}
}

// TestOpenFormActionSkipsRecordingForTextFields keeps alias and other text forms on the editor.
func TestOpenFormActionSkipsRecordingForTextFields(t *testing.T) {
	services := &actionRecordingTestServices{kinds: make(chan []string, 1)}
	app := newActionFormHotkeyTestApp(services)
	app.forms.openFormAction(queryResult{ID: "settings", QueryID: "q"}, resultAction{
		ID:   "__system_set_result_alias__",
		Form: []formDefinition{{Type: "textbox", Value: formDefinitionValue{Key: "alias"}}},
	})
	if app.hotkeyRecording.Recording() != nil {
		t.Fatal("alias form must not start the hotkey recorder")
	}
	select {
	case <-services.kinds:
		t.Fatal("textbox form started the recorder")
	case <-time.After(50 * time.Millisecond):
	}
}

// TestActionFormEscapeAndEnterStopRecordingOnce matches Settings: one
// Escape/Enter ends capture. The form panel Boundary must also miss cache so
// the recorder leaves "Recording..." on that same keypress.
func TestActionFormEscapeAndEnterStopRecordingOnce(t *testing.T) {
	for _, key := range []woxui.Key{woxui.KeyEscape, woxui.KeyEnter} {
		services := &actionRecordingTestServices{kinds: make(chan []string, 1)}
		app := newActionFormHotkeyTestApp(services)
		app.forms.openFormAction(queryResult{ID: "settings", QueryID: "q"}, resultAction{
			ID:   "__system_set_result_hotkey__",
			Form: []formDefinition{{Type: "hotkey", Value: formDefinitionValue{Key: "hotkey"}}},
		})
		select {
		case <-services.kinds:
		case <-time.After(time.Second):
			t.Fatal("opening a hotkey form did not start the recorder")
		}
		formSnapshot := viewSnapshot{form: snapshotFormLocked(app.forms.form), palette: app.appearance.palette, densityMetrics: app.appearance.densityMetrics}
		recordingSignature := app.launcherFormSectionSignature(formSnapshot, 400)
		if !app.hotkeyRecording.onHotkeyRecordingKey(woxui.KeyEvent{Key: key, Down: true}) {
			t.Fatalf("%s should stop the action-form recorder", key)
		}
		if app.hotkeyRecording.Recording() != nil {
			t.Fatalf("%s left the action-form recorder active", key)
		}
		if app.launcherFormSectionSignature(formSnapshot, 400) == recordingSignature {
			t.Fatalf("%s stopped recording but the form section cache would still show Recording...", key)
		}
		if app.forms.onFormKey(woxui.KeyEvent{Key: woxui.KeyEnter, Down: true}) && app.hotkeyRecording.Recording() != nil {
			t.Fatalf("a follow-up Enter after %s restarted recording", key)
		}
	}
}

type delayedAvailabilityServices struct {
	actionRecordingTestServices
	started chan struct{}
	release chan struct{}
}

type pluginConflictServices struct {
	contract.Services
	conflict contract.HotkeyAvailability
}

func (s *pluginConflictServices) CheckHotkeyAvailability(context.Context, string, string) (contract.HotkeyAvailability, error) {
	return s.conflict, nil
}

func TestRecordingPluginHotkeyDistinguishesItsOwnBinding(t *testing.T) {
	for _, tc := range []struct {
		name     string
		conflict contract.HotkeyAvailability
		wantSelf bool
	}{
		{"same field", contract.HotkeyAvailability{ConflictType: "plugin", PluginID: "plugin", SettingKey: "hotkey"}, true},
		{"different plugin", contract.HotkeyAvailability{ConflictType: "plugin", PluginID: "other", SettingKey: "hotkey"}, false},
		{"different setting", contract.HotkeyAvailability{ConflictType: "plugin", PluginID: "plugin", SettingKey: "other"}, false},
		{"table row", contract.HotkeyAvailability{ConflictType: "plugin", PluginID: "plugin", SettingKey: "hotkey", ItemID: "row", ColumnKey: "hotkey"}, false},
		{"system", contract.HotkeyAvailability{ConflictType: "system"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			services := &pluginConflictServices{conflict: tc.conflict}
			app := newActionFormHotkeyTestApp(services)
			app.settingsWindow.open = true
			form := &pluginSettingsFormState{pluginID: "plugin", saving: true, formFieldsState: newFormFieldsState(
				[]formDefinition{{Type: "hotkey", Value: formDefinitionValue{Key: "hotkey"}}}, map[string]string{"hotkey": "ctrl+shift+o"}, true,
			)}
			app.pluginSettings.SetForm(form)
			state := &hotkeyRecordingState{diagnosticCtx: context.Background(), target: &form.formFieldsState, idPrefix: "plugin-settings", display: "ctrl+shift+p", statusError: true}
			app.hotkeyRecording.SetRecording(state)
			app.hotkeyRecording.checkRecordedHotkey(state, "ctrl+shift+o")
			if state.statusError == tc.wantSelf {
				t.Fatalf("status error = %t, want %t", state.statusError, !tc.wantSelf)
			}
		})
	}
}

func (s *delayedAvailabilityServices) CheckHotkeyAvailability(context.Context, string, string) (contract.HotkeyAvailability, error) {
	s.started <- struct{}{}
	<-s.release
	return contract.HotkeyAvailability{Available: false, ConflictType: "system"}, nil
}

func TestApplyRecordedHotkeyShowsCandidateBeforeAvailability(t *testing.T) {
	services := &delayedAvailabilityServices{
		actionRecordingTestServices: actionRecordingTestServices{kinds: make(chan []string, 1)},
		started:                     make(chan struct{}, 1),
		release:                     make(chan struct{}),
	}
	app := newActionFormHotkeyTestApp(services)
	// Serialize capability and availability updates as the native UI loop would.
	updates := make(chan func(), 1)
	app.hotkeyRecording.runOnUI = func(_ string, fn func()) error { updates <- fn; return nil }
	applyUpdate := func() {
		t.Helper()
		select {
		case fn := <-updates:
			fn()
		case <-time.After(time.Second):
			t.Fatal("missing recorder update")
		}
	}
	app.forms.openFormAction(queryResult{ID: "settings", QueryID: "q"}, resultAction{
		ID:   "__system_set_result_hotkey__",
		Form: []formDefinition{{Type: "hotkey", Value: formDefinitionValue{Key: "hotkey"}}},
	})
	applyUpdate()
	if err := app.hotkeyRecording.applyRecordedHotkey(recordedHotkeyPayload{Hotkey: "ctrl+shift+p", Kind: "normalCombo"}); err != nil {
		t.Fatal(err)
	}
	state := app.hotkeyRecording.Recording()
	if state == nil || state.display != "ctrl+shift+p" || state.statusError || !state.checking {
		t.Fatalf("recording display = %+v, want keycaps before the availability probe finishes", state)
	}
	select {
	case <-services.started:
	case <-time.After(time.Second):
		t.Fatal("availability check did not start")
	}
	close(services.release)
	applyUpdate()
}

type actionFormSubmitServices struct {
	actionRecordingTestServices
	submitted chan map[string]string
}

func (s *actionFormSubmitServices) SubmitFormAction(_ context.Context, _, _, _, _ string, values map[string]string) error {
	s.submitted <- values
	return nil
}

// TestActionFormPrimaryEnterSavesWhileRecording matches the Save (Ctrl/Cmd+Enter)
// hint: the recorder yields that chord so the form handler can submit the last shown combo.
func TestActionFormPrimaryEnterSavesWhileRecording(t *testing.T) {
	services := &actionFormSubmitServices{
		actionRecordingTestServices: actionRecordingTestServices{kinds: make(chan []string, 1)},
		submitted:                   make(chan map[string]string, 1),
	}
	app := newActionFormHotkeyTestApp(services)
	app.forms.openFormAction(queryResult{ID: "settings", QueryID: "q"}, resultAction{
		ID:   "__system_set_result_hotkey__",
		Form: []formDefinition{{Type: "hotkey", Value: formDefinitionValue{Key: "hotkey"}}},
	})
	select {
	case <-services.kinds:
	case <-time.After(time.Second):
		t.Fatal("opening a hotkey form did not start the recorder")
	}
	recording := app.hotkeyRecording.Recording()
	recording.display = "ctrl+shift+,"
	recording.checking = true
	saveHotkey := "ctrl+enter"
	if runtime.GOOS == "darwin" {
		saveHotkey = "command+enter"
	}
	if err := app.hotkeyRecording.applyRecordedHotkey(recordedHotkeyPayload{Hotkey: saveHotkey, Kind: "normalCombo"}); err != nil {
		t.Fatal(err)
	}
	if app.forms.form != nil {
		t.Fatal("Ctrl/Cmd+Enter left the action form open")
	}
	if app.hotkeyRecording.Recording() != nil {
		t.Fatal("Ctrl/Cmd+Enter left the action-form recorder active")
	}
	select {
	case values := <-services.submitted:
		if values["hotkey"] != "ctrl+shift+," {
			t.Fatalf("submitted hotkey = %q, want the last shown combo", values["hotkey"])
		}
	case <-time.After(time.Second):
		t.Fatal("Ctrl/Cmd+Enter did not submit the action form")
	}
}

func TestRecordedHotkeyWithoutParentHookStaysACandidate(t *testing.T) {
	fields := newFormFieldsState([]formDefinition{{Type: "hotkey", Value: formDefinitionValue{Key: "MainHotkey"}}}, nil, true)
	controller := newHotkeySettingsController(CommonDeps{})
	controller.SetForm(&fields)
	app := bindTestApp(&App{
		hotkeyRecording: hotkeyRecordingController{recording: &hotkeyRecordingState{
			target: &fields, fieldIndex: 0, idPrefix: "hotkey-settings", allowed: map[string]bool{"normalCombo": true},
			diagnosticCtx: context.Background(),
		}},
		hotkeySettings: controller,
		pluginSettings: newPluginSettingsController(CommonDeps{}),
		settingsWindow: settingsWindowController{
			open: true,
			tab:  "hotkey",
		},
		services:     &actionRecordingTestServices{},
		lifecycleCtx: context.Background(),
	})
	if err := app.hotkeyRecording.applyRecordedHotkey(recordedHotkeyPayload{Hotkey: "ctrl+enter", Kind: "normalCombo"}); err != nil {
		t.Fatal(err)
	}
	state := app.hotkeyRecording.Recording()
	if state == nil || state.display != "ctrl+enter" {
		t.Fatalf("settings recording display = %+v, want ctrl+enter kept as a candidate", state)
	}
}

func TestActionHotkeyRecordingOnlyAllowsNormalCombos(t *testing.T) {
	services := &actionRecordingTestServices{kinds: make(chan []string, 1)}
	app := newApp(false, services, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer app.cancel()
	app.settingsWindow.open = true
	app.settingsWindow.tab = "hotkey"
	form := newHotkeySettingsForm(settingsData{})
	app.hotkeySettings.SetForm(&form)
	for index, definition := range form.definitions {
		if definition.Value.Key == "ActionPanelHotkey" {
			app.hotkeySettings.recordHotkeySettingsField(index)
			break
		}
	}
	select {
	case kinds := <-services.kinds:
		if len(kinds) != 1 || kinds[0] != "normalCombo" {
			t.Fatalf("action shortcut recording kinds = %v", kinds)
		}
	case <-time.After(time.Second):
		t.Fatal("recorder did not start")
	}
}

// TestMainHotkeyRecordingAllowsWindowsKeyOnlyOnWindows keeps the launcher
// exception separate from local action shortcuts and other modifier presses.
func TestMainHotkeyRecordingAllowsWindowsKeyOnlyOnWindows(t *testing.T) {
	services := &actionRecordingTestServices{kinds: make(chan []string, 1)}
	app := newApp(false, services, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer app.cancel()
	app.settingsWindow.open = true
	app.settingsWindow.tab = "hotkey"
	form := newHotkeySettingsForm(settingsData{})
	app.hotkeySettings.SetForm(&form)
	for index, definition := range form.definitions {
		if definition.Value.Key == "MainHotkey" {
			app.hotkeySettings.recordHotkeySettingsField(index)
			break
		}
	}
	select {
	case kinds := <-services.kinds:
		if containsString(kinds, "pressModifier") != (runtime.GOOS == "windows") {
			t.Fatalf("main shortcut recording kinds = %v", kinds)
		}
	case <-time.After(time.Second):
		t.Fatal("recorder did not start")
	}
	if err := app.hotkeyRecording.applyRecordedHotkey(recordedHotkeyPayload{Hotkey: "left_ctrl", Kind: "pressModifier"}); err != nil {
		t.Fatal(err)
	}
	if app.hotkeyRecording.Recording().display == "left_ctrl" {
		t.Fatal("main shortcut must not accept other single modifiers")
	}
}

func TestInAppHotkeyConflicts(t *testing.T) {
	app := bindTestApp(&App{language: languageCatalog{translations: map[string]string{
		"ui_in_app_hotkey_conflict":     "Already used by {action}",
		"ui_refinement_hotkey":          "Filters",
		"ui_preview_toggle_hotkey":      "Toggle Preview",
		"ui_clear_query_hotkey":         "Clear Query",
		"ui_action_panel_hotkey":        "Actions",
		"ui_navigation_bindings":        "Navigation",
		"ui_navigation_up_hotkey":       "Navigate up",
		"ui_navigation_down_hotkey":     "Navigate down",
		"ui_navigation_left_hotkey":     "Navigate left",
		"ui_navigation_right_hotkey":    "Navigate right",
		"ui_hotkey":                     "Main",
		"ui_query_hotkeys":              "Query",
		"ui_in_app_hotkey_text_editing": "Editing",
	}}})
	app.generalSettings.ApplyData(settingsData{
		MainHotkey: "alt+space", ActionPanelHotkey: "alt+k", RefinementHotkey: "alt+g", PreviewToggleHotkey: primaryHotkey("p"), ClearQueryHotkey: "alt+c",
		NavigationBindings: "emacs", QueryHotkeys: []queryHotkeySetting{{Hotkey: "alt+q"}, {Hotkey: "alt+d", Disabled: true}},
	})
	modifier := "alt+"
	if runtime.GOOS == "darwin" {
		modifier = "ctrl+"
	}
	for _, tc := range []struct{ key, hotkey, want string }{
		{"RefinementHotkey", "alt+k", "Already used by Actions"},
		{"ActionPanelHotkey", "alt+g", "Already used by Filters"},
		{"RefinementHotkey", primaryHotkey("p"), "Already used by Toggle Preview"},
		{"PreviewToggleHotkey", primaryHotkey("p"), ""},
		{"RefinementHotkey", modifier + "n", "Already used by Navigation"},
		{"RefinementHotkey", modifier + "f", "Already used by Navigation"},
		{"RefinementHotkey", "alt+space", "Already used by Main"},
		{"RefinementHotkey", "alt+q", "Already used by Query"},
		{"RefinementHotkey", primaryHotkey("c"), "Already used by Editing"},
		{"RefinementHotkey", "alt+d", ""},
		{"RefinementHotkey", "alt+g", ""},
		{"ClearQueryHotkey", "alt+k", "Already used by Actions"},
		{"ClearQueryHotkey", "alt+c", ""},
		{"RefinementHotkey", "alt+c", "Already used by Clear Query"},
	} {
		if got := app.hotkeyRecording.inAppHotkeyConflict(tc.key, tc.hotkey); got != tc.want {
			t.Errorf("%s %s: got %q, want %q", tc.key, tc.hotkey, got, tc.want)
		}
	}

	// Custom navigation checks sibling directions and allows primary+p once PreviewToggleHotkey is rebound or cleared.
	app.generalSettings.ApplyData(settingsData{
		MainHotkey: "alt+space", ActionPanelHotkey: "alt+k", RefinementHotkey: "ctrl+f", PreviewToggleHotkey: primaryHotkey("p"),
		NavigationBindings: setting.NavigationBindingModeCustom, NavigationUpHotkey: "alt+i", NavigationDownHotkey: "ctrl+n",
	})
	if got := app.hotkeyRecording.inAppHotkeyConflict("NavigationUpHotkey", primaryHotkey("p")); got != "Already used by Toggle Preview" {
		t.Fatalf("custom up vs default preview toggle = %q", got)
	}
	if got := app.hotkeyRecording.inAppHotkeyConflict("NavigationDownHotkey", "alt+i"); got != "Already used by Navigate up" {
		t.Fatalf("custom down vs custom up = %q", got)
	}
	if got := app.hotkeyRecording.inAppHotkeyConflict("NavigationUpHotkey", "alt+i"); got != "" {
		t.Fatalf("re-recording custom up = %q, want empty", got)
	}
	app.generalSettings.Update(func(d *settingsData) { d.PreviewToggleHotkey = "" })
	if got := app.hotkeyRecording.inAppHotkeyConflict("NavigationUpHotkey", primaryHotkey("p")); got != "" {
		t.Fatalf("custom up after clearing preview toggle = %q, want empty", got)
	}
}

// TestSameTableHotkeyOwner accepts only the edited row's own binding.
func TestSameTableHotkeyOwner(t *testing.T) {
	form := &pluginSettingsFormState{pluginID: "plugin"}
	row := &formFieldsState{definitions: []formDefinition{{Value: formDefinitionValue{Key: "hotkey"}}}}
	editor := &formTableEditorState{target: &form.formFieldsState, rowForm: row, rowIndex: 0, rowBase: map[string]any{"id": "row-1"}, definition: formDefinition{Value: formDefinitionValue{Key: "actions"}}}
	state := &hotkeyRecordingState{target: row, fieldIndex: 0, idPrefix: "form-table-row"}
	availability := contract.HotkeyAvailability{ConflictType: "plugin", PluginID: "plugin", SettingKey: "actions", ItemID: "row-1", ColumnKey: "hotkey"}
	if !sameTableHotkeyOwner(availability, form, editor, state) {
		t.Fatal("own shortcut rejected")
	}
	availability.ItemID = "row-2"
	if sameTableHotkeyOwner(availability, form, editor, state) {
		t.Fatal("another row accepted")
	}
	availability.ItemID = "row-1"
	editor.rowIndex = -1
	if sameTableHotkeyOwner(availability, form, editor, state) {
		t.Fatal("new or cloned row accepted")
	}
}

func TestFallbackHotkeyStringRecordsInsert(t *testing.T) {
	for _, tc := range []struct {
		modifiers woxui.KeyModifiers
		want      string
	}{
		{want: "insert"},
		{modifiers: woxui.KeyModifierControl, want: "ctrl+insert"},
	} {
		if got := fallbackHotkeyString(woxui.KeyEvent{Key: woxui.KeyInsert, Down: true, Modifiers: tc.modifiers}, false); got != tc.want {
			t.Fatalf("Insert with modifiers %v = %q, want %q", tc.modifiers, got, tc.want)
		}
	}
}

func TestFallbackHotkeyStringRecordsDelete(t *testing.T) {
	for _, tc := range []struct {
		modifiers woxui.KeyModifiers
		want      string
	}{
		{want: "delete"},
		{modifiers: woxui.KeyModifierControl, want: "ctrl+delete"},
	} {
		if got := fallbackHotkeyString(woxui.KeyEvent{Key: woxui.KeyDelete, Down: true, Modifiers: tc.modifiers}, false); got != tc.want {
			t.Fatalf("Delete with modifiers %v = %q, want %q", tc.modifiers, got, tc.want)
		}
	}
}

func TestModifiedEscapeRecordsInsideFormTableAndActionForm(t *testing.T) {
	t.Run("form table row editor", func(t *testing.T) {
		services := &localHotkeyTestServices{candidates: make(chan string, 2)}
		app := newActionFormHotkeyTestApp(services)
		app.settingsWindow.open, app.settingsWindow.tab = true, "hotkey"
		fields := newFormFieldsState([]formDefinition{{Type: "table", Value: formDefinitionValue{
			Key:     "QueryHotkeys",
			Columns: []formTableColumn{{Key: "Hotkey", Type: "hotkey"}},
		}}}, nil, true)
		app.hotkeySettings.SetForm(&fields)
		rowForm := newFormFieldsState([]formDefinition{{Type: "hotkey", Value: formDefinitionValue{Key: "Hotkey"}}}, map[string]string{"Hotkey": ""}, true)
		app.formTables.settingsEditor = &formTableEditorState{
			target: &fields, definition: fields.definitions[0], rowForm: &rowForm, rowIndex: 0, deletePending: -1,
		}
		app.hotkeyRecording.SetRecording(&hotkeyRecordingState{
			diagnosticCtx: context.Background(), target: &rowForm, fieldIndex: 0, idPrefix: "form-table-row",
			allowed: map[string]bool{"normalCombo": true}, ready: true, raw: true, fallback: true,
			onKey: app.formTables.onFormTableKey,
		})

		// Raw recorder candidates with modifiers must not cancel the row editor dialog.
		for _, chord := range []string{"ctrl+escape", "cmd+escape"} {
			if err := app.hotkeyRecording.applyRecordedHotkey(recordedHotkeyPayload{Hotkey: chord, Kind: "normalCombo"}); err != nil {
				t.Fatal(err)
			}
			if app.formTables.settingsEditor.rowForm == nil {
				t.Fatalf("%s closed the form-table row editor", chord)
			}
			if state := app.hotkeyRecording.Recording(); state == nil || state.display != chord {
				t.Fatalf("%s display = %+v, want %q", chord, state, chord)
			}
			app.hotkeyRecording.Recording().checking = false
		}

		// Local fallback key events must submit ctrl+escape / cmd+escape instead of stopping capture.
		for _, tc := range []struct {
			modifiers woxui.KeyModifiers
			want      string
		}{
			{woxui.KeyModifierControl, "ctrl+escape"},
			{woxui.KeyModifierMeta, map[bool]string{true: "cmd+escape", false: "win+escape"}[runtime.GOOS == "darwin"]},
		} {
			if !app.onSettingsWindowKey(woxui.KeyEvent{Key: woxui.KeyEscape, Down: true, Modifiers: tc.modifiers}) {
				t.Fatalf("Settings did not consume modified Escape %v", tc.modifiers)
			}
			if app.formTables.settingsEditor.rowForm == nil || app.hotkeyRecording.Recording() == nil {
				t.Fatalf("modified Escape %v closed the dialog or stopped recording", tc.modifiers)
			}
			select {
			case got := <-services.candidates:
				if got != tc.want {
					t.Fatalf("submitted fallback candidate = %q, want %q", got, tc.want)
				}
			case <-time.After(time.Second):
				t.Fatalf("modified Escape %v did not submit fallback candidate", tc.modifiers)
			}
		}

		// Bare Escape still stops recording first without closing the dialog.
		if !app.onSettingsWindowKey(woxui.KeyEvent{Key: woxui.KeyEscape, Down: true}) {
			t.Fatal("bare Escape was not consumed")
		}
		if app.hotkeyRecording.Recording() != nil || app.formTables.settingsEditor.rowForm == nil {
			t.Fatal("bare Escape should stop recording before closing the dialog")
		}
	})

	t.Run("action form", func(t *testing.T) {
		services := &actionRecordingTestServices{kinds: make(chan []string, 1)}
		app := newActionFormHotkeyTestApp(services)
		app.forms.openFormAction(queryResult{ID: "settings", QueryID: "q"}, resultAction{
			ID:   "__system_set_result_hotkey__",
			Form: []formDefinition{{Type: "hotkey", Value: formDefinitionValue{Key: "hotkey"}}},
		})
		select {
		case <-services.kinds:
		case <-time.After(time.Second):
			t.Fatal("opening a hotkey form did not start the recorder")
		}
		if err := app.hotkeyRecording.applyRecordedHotkey(recordedHotkeyPayload{Hotkey: "ctrl+escape", Kind: "normalCombo"}); err != nil {
			t.Fatal(err)
		}
		if app.forms.form == nil {
			t.Fatal("ctrl+escape closed the action form")
		}
		if state := app.hotkeyRecording.Recording(); state == nil || state.display != "ctrl+escape" {
			t.Fatalf("action form recording display = %+v, want ctrl+escape", state)
		}
	})
}

// TestRecordedHotkeyStatusErrorBlocksSavingAndCommit keeps a rejected shortcut out of the saved row/form.
func TestRecordedHotkeyStatusErrorBlocksSavingAndCommit(t *testing.T) {
	row := newFormFieldsState([]formDefinition{{Type: "hotkey", Value: formDefinitionValue{Key: "Hotkey"}}}, map[string]string{"Hotkey": "ctrl+a"}, true)
	other := newFormFieldsState(nil, nil, true)
	app := bindTestApp(&App{})
	state := &hotkeyRecordingState{diagnosticCtx: context.Background(), target: &row, fieldIndex: 0, display: "ctrl+escape", statusError: true}
	app.hotkeyRecording.SetRecording(state)
	// An unavailable-recorder error alone is not a rejection.
	if app.hotkeyRecording.hotkeyRecordingBlocksSave(&row, true) {
		t.Fatal("recorder-unavailable error must not block saving")
	}
	state.rejected = true

	if !app.hotkeyRecording.hotkeyRecordingBlocksSave(&row, true) {
		t.Fatal("a rejected shortcut must block saving")
	}
	if app.hotkeyRecording.hotkeyRecordingBlocksSave(&other, true) {
		t.Fatal("another form must not be blocked")
	}
	app.hotkeyRecording.commitHotkeyRecordingValue()
	if got := row.values["Hotkey"]; got != "ctrl+a" {
		t.Fatalf("rejected shortcut was committed: %q", got)
	}

	state.statusError, state.rejected, state.checking = false, false, true
	if app.hotkeyRecording.hotkeyRecordingBlocksSave(&row, true) {
		t.Fatal("an in-flight probe must not block when allowChecking is set")
	}
	if !app.hotkeyRecording.hotkeyRecordingBlocksSave(&row, false) {
		t.Fatal("an in-flight probe must block the table row save")
	}
}

// TestSameQueryHotkeyOwner accepts only the edited, previously enabled row's own shortcut.
func TestSameQueryHotkeyOwner(t *testing.T) {
	row := &formFieldsState{}
	newEditor := func(index int, base map[string]any) *formTableEditorState {
		return &formTableEditorState{rowForm: row, rowIndex: index, rowBase: base, definition: formDefinition{Value: formDefinitionValue{Key: "QueryHotkeys"}}}
	}
	state := &hotkeyRecordingState{target: row, idPrefix: "form-table-row"}
	query := contract.HotkeyAvailability{ConflictType: "query"}

	if !sameQueryHotkeyOwner(query, newEditor(0, map[string]any{"Hotkey": "ctrl+escape"}), state, "ctrl+escape") {
		t.Fatal("own active shortcut rejected")
	}
	if sameQueryHotkeyOwner(query, newEditor(0, map[string]any{"Hotkey": "ctrl+escape"}), state, "ctrl+q") {
		t.Fatal("another row's shortcut accepted")
	}
	if sameQueryHotkeyOwner(query, newEditor(-1, map[string]any{"Hotkey": "ctrl+escape"}), state, "ctrl+escape") {
		t.Fatal("new or cloned row accepted")
	}
	if sameQueryHotkeyOwner(query, newEditor(0, map[string]any{"Hotkey": "ctrl+escape", "Disabled": true}), state, "ctrl+escape") {
		t.Fatal("previously disabled row accepted")
	}
	if sameQueryHotkeyOwner(contract.HotkeyAvailability{ConflictType: "system"}, newEditor(0, map[string]any{"Hotkey": "ctrl+escape"}), state, "ctrl+escape") {
		t.Fatal("non-query conflict accepted")
	}
}

// TestFormTableRowReRecordingProbesAndRejectedShortcutKeepsEditorOpen covers re-recording the shown shortcut.
func TestFormTableRowReRecordingProbesAndRejectedShortcutKeepsEditorOpen(t *testing.T) {
	services := &pluginConflictServices{conflict: contract.HotkeyAvailability{ConflictType: "system"}}
	app := newActionFormHotkeyTestApp(services)
	app.settingsWindow.open, app.settingsWindow.tab = true, "hotkey"
	fields := newFormFieldsState([]formDefinition{{Type: "table", Value: formDefinitionValue{
		Key: "QueryHotkeys", Columns: []formTableColumn{{Key: "Hotkey", Type: "hotkey"}},
	}}}, nil, true)
	app.hotkeySettings.SetForm(&fields)
	rowForm := newFormFieldsState([]formDefinition{{Type: "hotkey", Value: formDefinitionValue{Key: "Hotkey"}}}, map[string]string{"Hotkey": "ctrl+escape"}, true)
	app.formTables.settingsEditor = &formTableEditorState{
		target: &fields, definition: fields.definitions[0], rowForm: &rowForm, rowIndex: 0, deletePending: -1,
	}
	state := &hotkeyRecordingState{
		diagnosticCtx: context.Background(), target: &rowForm, fieldIndex: 0, idPrefix: "form-table-row",
		allowed: map[string]bool{"normalCombo": true}, ready: true, raw: true, fallback: true, display: "ctrl+escape",
	}
	app.hotkeyRecording.SetRecording(state)

	// The displayed value equals the candidate, yet a table row must still probe availability.
	if err := app.hotkeyRecording.applyRecordedHotkey(recordedHotkeyPayload{Hotkey: "ctrl+escape", Kind: "normalCombo"}); err != nil {
		t.Fatal(err)
	}
	if !state.checking {
		t.Fatal("re-recording the displayed table shortcut was ignored as unchanged")
	}
	app.hotkeyRecording.checkRecordedHotkey(state, "ctrl+escape")
	if !state.statusError || !state.rejected {
		t.Fatalf("system conflict not rejected: statusError=%t rejected=%t", state.statusError, state.rejected)
	}

	app.formTables.saveFormTableRowEdit()
	if app.formTables.settingsEditor.rowForm == nil {
		t.Fatal("a rejected shortcut closed the row editor")
	}
}
