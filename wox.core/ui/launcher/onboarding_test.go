package launcher

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"wox/common"
	"wox/plugin/thirdparty/migrate"
	"wox/resource"
	"wox/setting"
	"wox/ui/contract"
	launcherview "wox/ui/launcher/view"
	"wox/ui/omarchytheme"
	woxui "wox/ui/runtime"
	"wox/util/keyboard"
)

type onboardingHotkeyTestServices struct {
	contract.Services
	err error
}

func (s *onboardingHotkeyTestServices) SaveMainHotkey(context.Context, string, string) (contract.MainHotkeyStatus, error) {
	return contract.MainHotkeyReady, s.err
}

func TestOnboardingRetainsHotkeySaveFailureAfterRecorderCloses(t *testing.T) {
	services := &onboardingHotkeyTestServices{err: fmt.Errorf("portal: %w", keyboard.ErrGlobalHotkeysUnavailable)}
	app := bindTestApp(&App{
		services:        services,
		onboarding:      onboardingController{open: true},
		generalSettings: newGeneralSettingsController(CommonDeps{}, newSharedEditState()),
		language:        languageCatalog{translations: map[string]string{"ui_hotkey_registration_unsupported": "Registration unavailable"}},
	})
	form := newFormFieldsState(nil, map[string]string{"MainHotkey": "Alt+K"}, true)
	state := &hotkeyRecordingState{diagnosticCtx: context.Background(), target: &form, persistKey: "MainHotkey"}
	app.hotkeyRecording.saveRecordedHotkeySetting(state, "MainHotkey", "Alt+K", "Ctrl+Space")
	if app.onboarding.pageError != "Registration unavailable" || form.values["MainHotkey"] != "Ctrl+Space" {
		t.Fatalf("failed save: error=%q hotkey=%q", app.onboarding.pageError, form.values["MainHotkey"])
	}
	services.err = nil
	app.hotkeyRecording.saveRecordedHotkeySetting(state, "MainHotkey", "Alt+K", "Ctrl+Space")
	if app.onboarding.pageError != "" || app.generalSettings.Data().MainHotkey != "Alt+K" {
		t.Fatalf("successful retry: error=%q hotkey=%q", app.onboarding.pageError, app.generalSettings.Data().MainHotkey)
	}
}

func TestOnboardingMigrationStepFollowsWelcome(t *testing.T) {
	plain := (bindTestApp(&App{})).onboarding.onboardingSteps()
	for _, step := range plain {
		if step.ID == "migrate" {
			t.Fatal("migration step appears without a detected launcher")
		}
	}
	if plain[len(plain)-1].ID != "finish" {
		t.Fatalf("last step = %q", plain[len(plain)-1].ID)
	}
	app := bindTestApp(&App{
		onboarding: onboardingController{
			migration: onboardingMigrationState{installations: []migrate.Installation{
				onboardingMigrationStub{id: "flow", name: "Flow Launcher"},
				onboardingMigrationStub{id: "other", name: "Other"},
			}},
		},
	})
	steps := app.onboarding.onboardingSteps()
	wantIndex := 1
	if runtime.GOOS == "darwin" {
		wantIndex = 2
		if steps[1].ID != "permissions" {
			t.Fatalf("steps %#v", steps)
		}
	}
	if steps[0].ID != "welcome" || steps[wantIndex].ID != "migrate" || steps[wantIndex+1].ID != "mainHotkey" {
		t.Fatalf("steps start %#v", []any{steps[0].ID, steps[wantIndex].ID, steps[wantIndex+1].ID})
	}
	app.onboarding.step = wantIndex
	app.onboarding.migration.selectedID = "flow"
	app.onboarding.selectOnboardingStep(wantIndex - 1)
	if app.onboarding.step != wantIndex || !app.onboarding.migration.choosing || app.onboarding.migration.selectedID != "" {
		t.Fatalf("back from items step=%d choosing=%v selected=%q", app.onboarding.step, app.onboarding.migration.choosing, app.onboarding.migration.selectedID)
	}
}

func TestSingleDetectedLauncherSkipsTheChooser(t *testing.T) {
	one := newOnboardingMigrationState([]migrate.Installation{onboardingMigrationStub{id: "flow", name: "Flow Launcher"}})
	if one.choosing || one.selectedID != "flow" {
		t.Fatalf("one launcher = choosing %v selected %q", one.choosing, one.selectedID)
	}
	many := newOnboardingMigrationState([]migrate.Installation{
		onboardingMigrationStub{id: "flow"}, onboardingMigrationStub{id: "other"},
	})
	if !many.choosing || many.selectedID != "" {
		t.Fatalf("many launchers = choosing %v selected %q", many.choosing, many.selectedID)
	}
}

func TestNormalizeLauncherHotkeyAcceptsFlowSpacing(t *testing.T) {
	got, ok := normalizeLauncherHotkey("Alt + Space")
	if !ok || got != "Alt+Space" {
		t.Fatalf("hotkey = %q ok=%v", got, ok)
	}
	if _, ok := normalizeLauncherHotkey("not a hotkey"); ok {
		t.Fatal("accepted an invalid hotkey")
	}
}

type migrationSettingWriter struct {
	contract.Services
	values map[string]string
}

func (s *migrationSettingWriter) UpdateGeneralSetting(_ context.Context, _, key, value string) error {
	if s.values == nil {
		s.values = map[string]string{}
	}
	s.values[key] = value
	return nil
}

type pluginSettingMigrationWriter struct {
	contract.Services
	pluginID string
	values   map[string]string
	general  string
}

func (s *pluginSettingMigrationWriter) UpdatePluginSettings(_ context.Context, _, pluginID string, values map[string]string) error {
	s.pluginID = pluginID
	s.values = values
	return nil
}

func (s *pluginSettingMigrationWriter) UpdateGeneralSetting(_ context.Context, _, key, value string) error {
	s.general = key + "=" + value
	return nil
}

func TestMigrationPluginSettingUsesThePluginStore(t *testing.T) {
	services := &pluginSettingMigrationWriter{}
	app := bindTestApp(&App{
		services:  services,
		sessionID: "session",
	})
	err := app.onboarding.applyOnboardingMigrationSetting(context.Background(), migrate.SettingWrite{
		Key: "ignorePatterns", Value: `[{"Pattern":"**/AppData/**"}]`, PluginID: common.FileSearchPluginID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if services.pluginID != common.FileSearchPluginID || services.values["ignorePatterns"] != `[{"Pattern":"**/AppData/**"}]` || services.general != "" {
		t.Fatalf("plugin=%s values=%v general=%q", services.pluginID, services.values, services.general)
	}
}

type migrationThemeInstaller struct {
	contract.Services
	theme common.Theme
}

func (s *migrationThemeInstaller) InstallMigratedTheme(_ context.Context, _ string, theme common.Theme) error {
	s.theme = theme
	return nil
}

func TestMigratedThemeIsInstalledAndSelected(t *testing.T) {
	var theme common.Theme
	if err := json.Unmarshal([]byte(`{"SchemaVersion":2,"ThemeId":"flow-cyan","ThemeName":"Cyan Dark","BaseBackgroundColor":"#0F1F26","BaseTextColor":"#E7E9EB","BaseAccentColor":"#58C2B4"}`), &theme); err != nil {
		t.Fatal(err)
	}
	services := &migrationThemeInstaller{}
	app := bindTestApp(&App{
		services:        services,
		generalSettings: newGeneralSettingsController(CommonDeps{}, newSharedEditState()),
	})
	err := app.onboarding.applyMigrationWriteGroup(context.Background(), &migrationWriteGroup{themes: []migrate.ThemeWrite{{
		ItemIDs: []string{"setting:theme"},
		Theme:   theme,
	}}})
	if err != "" {
		t.Fatal(err)
	}
	if services.theme.ThemeId != "flow-cyan" || app.generalSettings.Data().ThemeID != "flow-cyan" {
		t.Fatalf("installed %#v selected %s", services.theme.ThemeId, app.generalSettings.Data().ThemeID)
	}
	for _, step := range app.onboarding.onboardingSteps() {
		if step.ID == "themeInstall" {
			t.Fatal("theme step still shown after a launcher theme was imported")
		}
	}
}

func TestImportedQueryHotkeysAreAppended(t *testing.T) {
	services := &migrationSettingWriter{}
	app := bindTestApp(&App{
		services:        services,
		generalSettings: newGeneralSettingsController(CommonDeps{}, newSharedEditState()),
		hotkeySettings:  newHotkeySettingsController(CommonDeps{}),
	})
	app.generalSettings.ApplyData(settingsData{QueryHotkeys: []queryHotkeySetting{{
		Hotkey: "Ctrl+Shift+V", Query: "cb ", Position: "system_default",
	}}})
	form := newFormFieldsState(nil, map[string]string{"QueryHotkeys": `[{"Hotkey":"Ctrl+Shift+V","Query":"cb "}]`}, true)
	app.hotkeySettings.SetForm(&form)

	err := app.onboarding.applyOnboardingMigrationSetting(context.Background(), migrate.SettingWrite{
		Key:   "QueryHotkeys",
		Value: `[{"Hotkey":"Ctrl+Shift+E","Query":"test on flow"}]`,
	})
	if err != nil {
		t.Fatal(err)
	}
	got := app.generalSettings.Data().QueryHotkeys
	if len(got) != 2 || got[0].Query != "cb " || got[1].Hotkey != "Ctrl+Shift+E" || got[1].Query != "test on flow" || got[1].Position != "system_default" {
		t.Fatalf("query hotkeys = %+v", got)
	}
	stored := services.values["QueryHotkeys"]
	if !strings.Contains(stored, `"Query":"cb "`) || !strings.Contains(stored, `"Query":"test on flow"`) {
		t.Fatalf("stored %s", stored)
	}
	if form.values["QueryHotkeys"] != stored {
		t.Fatalf("form %s", form.values["QueryHotkeys"])
	}
}

func TestImportedQueryHotkeyKeepsTheExistingChord(t *testing.T) {
	services := &migrationSettingWriter{}
	app := bindTestApp(&App{
		services:        services,
		generalSettings: newGeneralSettingsController(CommonDeps{}, newSharedEditState()),
	})
	app.generalSettings.ApplyData(settingsData{QueryHotkeys: []queryHotkeySetting{{
		Hotkey: "Ctrl+Shift+E", Query: "keep",
	}}})
	err := app.onboarding.applyOnboardingMigrationSetting(context.Background(), migrate.SettingWrite{
		Key:   "QueryHotkeys",
		Value: `[{"Hotkey":"Ctrl + Shift + E","Query":"replace"}]`,
	})
	if err != nil {
		t.Fatal(err)
	}
	got := app.generalSettings.Data().QueryHotkeys
	if len(got) != 1 || got[0].Query != "keep" {
		t.Fatalf("query hotkeys = %+v", got)
	}
	if _, wrote := services.values["QueryHotkeys"]; wrote {
		t.Fatalf("stored %s", services.values["QueryHotkeys"])
	}
}

func TestImportedQueryAliasesAreAppended(t *testing.T) {
	services := &migrationSettingWriter{}
	app := bindTestApp(&App{
		services:        services,
		generalSettings: newGeneralSettingsController(CommonDeps{}, newSharedEditState()),
	})
	app.generalSettings.ApplyData(settingsData{QueryAliases: []queryAliasSetting{{
		Alias: "hw", Query: "hello world",
	}}})
	form := newFormFieldsState(nil, map[string]string{"QueryAliases": `[{"Shortcut":"hw","Query":"hello world"}]`}, true)
	app.generalSettings.SetForm(&form)

	err := app.onboarding.applyOnboardingMigrationSetting(context.Background(), migrate.SettingWrite{
		Key:   "QueryAliases",
		Value: `[{"Shortcut":"HW","Query":"other"},{"Shortcut":"gg","Query":"google"}]`,
	})
	if err != nil {
		t.Fatal(err)
	}
	got := app.generalSettings.Data().QueryAliases
	if len(got) != 2 || got[0].Alias != "hw" || got[0].Query != "hello world" || got[1].Alias != "gg" || got[1].Query != "google" {
		t.Fatalf("aliases = %+v", got)
	}
	if !strings.Contains(services.values["QueryAliases"], `"Shortcut":"hw"`) || !strings.Contains(services.values["QueryAliases"], `"Shortcut":"gg"`) {
		t.Fatalf("stored %s", services.values["QueryAliases"])
	}
	if strings.Contains(services.values["QueryAliases"], `"Query":"other"`) {
		t.Fatalf("stored replaced an alias: %s", services.values["QueryAliases"])
	}
}

func TestStagedMigrationHotkeyIsShownBeforeRegistration(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	services := &blockingMigrationHotkeyServices{started: started, release: release}
	form := newFormFieldsState(nil, map[string]string{"MainHotkey": "alt+space"}, true)
	app := bindTestApp(&App{
		services:        services,
		lifecycleCtx:    context.Background(),
		generalSettings: newGeneralSettingsController(CommonDeps{}, newSharedEditState()),
		hotkeySettings:  newHotkeySettingsController(CommonDeps{}),
	})
	app.hotkeySettings.SetForm(&form)
	updates := make(chan func(), 1)
	app.onboarding.runOnUI = func(op string, fn func()) error {
		if op == "apply migrated main hotkey result" {
			updates <- fn
		} else {
			fn()
		}
		return nil
	}
	app.onboarding.migration.stagedMainHotkey = "ctrl+shift+space"
	app.onboarding.applyStagedMigrationHotkey()
	if form.values["MainHotkey"] != "ctrl+shift+space" {
		t.Fatalf("hotkey before registration = %q", form.values["MainHotkey"])
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("registration did not start")
	}
	close(release)
	select {
	case apply := <-updates:
		apply()
	case <-time.After(2 * time.Second):
		t.Fatal("registration did not finish")
	}
	if app.onboarding.migration.stagedMainHotkeyError == "" || form.values["MainHotkey"] != "ctrl+shift+space" {
		t.Fatalf("after registration hotkey=%q error=%q", form.values["MainHotkey"], app.onboarding.migration.stagedMainHotkeyError)
	}
}

func TestSettingsReloadKeepsTheStagedMigrationHotkey(t *testing.T) {
	data := overlayStagedMigrationHotkey(settingsData{MainHotkey: "alt+space"}, onboardingMigrationState{
		stagedMainHotkey:      "ctrl+shift+space",
		stagedMainHotkeyError: "i18n:onboarding_migrate_hotkey_next",
	})
	if data.MainHotkey != "ctrl+shift+space" || !data.MainHotkeyRegistrationFailed || data.MainHotkeyRegistrationError != "i18n:onboarding_migrate_hotkey_next" {
		t.Fatalf("reloaded hotkey = %+v", data.MainHotkey)
	}
	plain := overlayStagedMigrationHotkey(settingsData{MainHotkey: "alt+space"}, onboardingMigrationState{})
	if plain.MainHotkey != "alt+space" || plain.MainHotkeyRegistrationFailed {
		t.Fatalf("unstaged reload = %+v", plain.MainHotkey)
	}
}

type blockingMigrationHotkeyServices struct {
	contract.Services
	started chan struct{}
	release chan struct{}
}

func (s *blockingMigrationHotkeyServices) SaveMainHotkey(context.Context, string, string) (contract.MainHotkeyStatus, error) {
	close(s.started)
	<-s.release
	return contract.MainHotkeyUnavailable, fmt.Errorf("hotkey already registered: 1409")
}

type currentMainHotkeyServices struct {
	contract.Services
	saved chan string
}

func (s *currentMainHotkeyServices) CheckHotkeyAvailability(context.Context, string, string) (contract.HotkeyAvailability, error) {
	return contract.HotkeyAvailability{Available: false, ConflictType: "main"}, nil
}

func (s *currentMainHotkeyServices) SaveMainHotkey(_ context.Context, _, value string) (contract.MainHotkeyStatus, error) {
	s.saved <- value
	return contract.MainHotkeyReady, nil
}

func (s *currentMainHotkeyServices) StopHotkeyRecording(context.Context, string) error {
	return nil
}

func TestOnboardingCanRecordTheSameMainHotkeyAfterRegistrationFailure(t *testing.T) {
	services := &currentMainHotkeyServices{saved: make(chan string, 1)}
	const hotkey = "alt+space"
	form := newFormFieldsState(
		[]formDefinition{{Type: "hotkey", Value: formDefinitionValue{Key: "MainHotkey"}}},
		map[string]string{"MainHotkey": hotkey},
		true,
	)
	app := bindTestApp(&App{
		services:        services,
		onboarding:      onboardingController{open: true},
		lifecycleCtx:    t.Context(),
		generalSettings: newGeneralSettingsController(CommonDeps{}, newSharedEditState()),
		hotkeySettings:  newHotkeySettingsController(CommonDeps{}),
	})
	app.generalSettings.ApplyData(settingsData{MainHotkey: hotkey, MainHotkeyRegistrationFailed: true})
	app.hotkeySettings.SetForm(&form)
	uiUpdates := make(chan func(), 2)
	app.hotkeyRecording.runOnUI = func(_ string, update func()) error {
		uiUpdates <- update
		return nil
	}
	app.hotkeyRecording.SetRecording(&hotkeyRecordingState{
		diagnosticCtx: t.Context(), target: &form, idPrefix: "hotkey-settings", persistKey: "MainHotkey",
		display: hotkey, allowed: map[string]bool{"normalCombo": true},
	})
	if err := app.hotkeyRecording.applyRecordedHotkey(recordedHotkeyPayload{Hotkey: hotkey, Kind: "normalCombo"}); err != nil {
		t.Fatal(err)
	}
	for _, operation := range []string{"availability check", "save"} {
		select {
		case update := <-uiUpdates:
			update()
		case <-time.After(time.Second):
			t.Fatalf("timed out waiting for hotkey %s", operation)
		}
	}
	if got := <-services.saved; got != hotkey {
		t.Fatalf("saved %q, want the original main hotkey", got)
	}
	if data := app.generalSettings.Data(); data.MainHotkeyRegistrationFailed || data.MainHotkey != hotkey {
		t.Fatalf("main hotkey = %q, registration failed = %t", data.MainHotkey, data.MainHotkeyRegistrationFailed)
	}
}

func TestMigrationHotkeyMessageDoesNotNameTheOccupant(t *testing.T) {
	taken := fmt.Errorf("failed to register hotkey (err=1409)")
	if got := migrationHotkeyPageMessage(taken); got != "i18n:onboarding_migrate_hotkey_next" {
		t.Fatalf("occupied shortcut message = %q", got)
	}
	if got := migrationApplyError(taken); got != migrationHotkeyTaken {
		t.Fatalf("occupied shortcut row = %q", got)
	}
	generic := fmt.Errorf("failed to register main hotkey: Alt+Space")
	if got := migrationHotkeyPageMessage(generic); got != "i18n:ui_hotkey_registration_failed" {
		t.Fatalf("generic registration message = %q", got)
	}
	if got := migrationApplyError(fmt.Errorf("portal: %w", keyboard.ErrHotkeyConflict)); got != migrationHotkeyTaken {
		t.Fatalf("confirmed conflict row = %q", got)
	}
}

type onboardingMigrationStub struct {
	id   string
	name string
}

func (s onboardingMigrationStub) ID() string            { return s.id }
func (s onboardingMigrationStub) Name() string          { return s.name }
func (s onboardingMigrationStub) Version() string       { return "" }
func (s onboardingMigrationStub) Location() string      { return "" }
func (s onboardingMigrationStub) Icon() common.WoxImage { return common.WoxImage{} }
func (s onboardingMigrationStub) Hotkey() string        { return "" }
func (s onboardingMigrationStub) Plugins(context.Context) ([]migrate.Plugin, error) {
	return nil, nil
}
func (s onboardingMigrationStub) Catalog(context.Context) ([]migrate.Category, error) {
	return nil, nil
}
func (s onboardingMigrationStub) Import(context.Context, []string) (migrate.ImportResult, error) {
	return migrate.ImportResult{}, nil
}

type exportInstallStub struct {
	onboardingMigrationStub
	resets     int
	generation uint64
}

func (s *exportInstallStub) Recognize(string) (bool, string) { return true, "" }
func (s *exportInstallStub) Unlock(context.Context, string, string) error {
	s.generation++
	return nil
}
func (s *exportInstallStub) Reset() {
	s.resets++
	s.generation++
}
func (s *exportInstallStub) Generation() uint64               { return s.generation }
func (s *exportInstallStub) SetKeepKeyword(string, bool) bool { return false }

func TestLeavingMigrationReleasesTheExport(t *testing.T) {
	source := &exportInstallStub{onboardingMigrationStub: onboardingMigrationStub{id: "raycast", name: "Raycast"}}
	app := bindTestApp(&App{
		onboarding:     onboardingController{migration: newOnboardingMigrationState([]migrate.Installation{source})},
		hotkeySettings: newHotkeySettingsController(CommonDeps{}),
	})
	migrateIndex := -1
	for index, step := range app.onboarding.onboardingSteps() {
		if step.ID == "migrate" {
			migrateIndex = index
		}
	}
	if migrateIndex < 0 {
		t.Fatal("migration step missing")
	}
	app.onboarding.step = migrateIndex
	app.onboarding.selectOnboardingStep(migrateIndex + 1)
	if source.resets != 1 || app.onboarding.migration.unlocked {
		t.Fatalf("resets=%d unlocked=%v", source.resets, app.onboarding.migration.unlocked)
	}
	app.onboarding.releaseOnboardingMigrationSession()
	if source.resets != 2 {
		t.Fatalf("second release resets=%d", source.resets)
	}
}

type orderedImportInstall struct {
	onboardingMigrationStub
}

func (orderedImportInstall) Import(_ context.Context, ids []string) (migrate.ImportResult, error) {
	result := migrate.ImportResult{}
	for _, id := range ids {
		switch id {
		case "quicklink:1":
			result.Quicklinks = append(result.Quicklinks, migrate.QuicklinkWrite{ItemID: id, Title: "wox", Keyword: "wox", URL: "https://example.com"})
		case migrate.ClipboardSummaryID:
			result.Clipboard = append(result.Clipboard, migrate.ClipboardWrite{ItemID: id, Text: "copied"})
		case "setting:autostart":
			result.Settings = append(result.Settings, migrate.SettingWrite{ItemIDs: []string{id}, Key: "EnableAutostart", Value: "true"})
		}
	}
	return result, nil
}

type orderedImportServices struct {
	contract.Services
	active func() string
	seen   []string
}

func (s *orderedImportServices) note(id string) {
	s.seen = append(s.seen, s.active()+"="+id)
}

func (s *orderedImportServices) ImportMigratedQuicklinks(_ context.Context, _ string, items []contract.MigratedQuicklink) []contract.MigratedItemResult {
	if len(items) == 0 {
		return nil
	}
	s.note(items[0].ItemID)
	return []contract.MigratedItemResult{{ID: items[0].ItemID, Status: "imported"}}
}

func (s *orderedImportServices) ImportMigratedFavorites(context.Context, string, []contract.MigratedFavorite) []contract.MigratedItemResult {
	return nil
}

func (s *orderedImportServices) ImportMigratedNotes(context.Context, string, []contract.MigratedNote) []contract.MigratedItemResult {
	return nil
}

func (s *orderedImportServices) ImportMigratedResultBindings(context.Context, string, []contract.MigratedResultBinding) []contract.MigratedItemResult {
	return nil
}

func (s *orderedImportServices) ImportMigratedClipboard(_ context.Context, _ string, items []contract.MigratedClipboard) []contract.MigratedItemResult {
	if len(items) == 0 {
		return nil
	}
	s.note(items[0].ItemID)
	return []contract.MigratedItemResult{{ID: items[0].ItemID, Status: "imported"}}
}

func (s *orderedImportServices) UpdateGeneralSetting(context.Context, string, string, string) error {
	s.note("setting:autostart")
	return nil
}

func TestImportShowsEachRowBeforeWritingIt(t *testing.T) {
	install := orderedImportInstall{onboardingMigrationStub: onboardingMigrationStub{id: "raycast", name: "Raycast"}}
	services := &orderedImportServices{}
	app := bindTestApp(&App{
		lifecycleCtx:   context.Background(),
		services:       services,
		onboarding:     onboardingController{migration: newOnboardingMigrationState([]migrate.Installation{install})},
		hotkeySettings: newHotkeySettingsController(CommonDeps{}),
	})
	app.onboarding.migration.categories = []onboardingMigrationCategory{
		{id: "quicklinks", items: []onboardingMigrationItem{{item: migrate.Item{ID: "quicklink:1", Kind: migrate.ItemKindQuicklink, Selectable: true}, selected: true}}},
		{id: "clipboard", items: []onboardingMigrationItem{{item: migrate.Item{ID: migrate.ClipboardSummaryID, Kind: migrate.ItemKindClipboard, Selectable: true}, selected: true}}},
		{id: "general", items: []onboardingMigrationItem{{item: migrate.Item{ID: "setting:autostart", Kind: migrate.ItemKindSetting, Selectable: true}, selected: true}}},
	}
	services.active = func() string { return app.onboarding.migration.activeID }
	done := make(chan struct{})
	var once sync.Once
	app.uiCall = func(fn func()) error {
		fn()
		if app.onboarding.migration.done {
			once.Do(func() { close(done) })
		}
		return nil
	}
	app.onboarding.importOnboardingMigration()
	if app.onboarding.migration.activeID != "quicklink:1" || !app.onboarding.migration.importing {
		t.Fatalf("click did not mark the first row active: %+v", app.onboarding.migration.activeID)
	}
	select {
	case <-done:
	case <-time.After(4 * time.Second):
		t.Fatal("import did not finish")
	}
	want := []string{"quicklink:1=quicklink:1", migrate.ClipboardSummaryID + "=" + migrate.ClipboardSummaryID, "setting:autostart=setting:autostart"}
	if app.onboarding.migration.completed != len(want) || app.onboarding.migration.total != len(want) {
		t.Fatalf("progress = %d/%d", app.onboarding.migration.completed, app.onboarding.migration.total)
	}
	if strings.Join(services.seen, ",") != strings.Join(want, ",") {
		t.Fatalf("write order = %#v", services.seen)
	}
	for _, category := range app.onboarding.migration.categories {
		for _, item := range category.items {
			if !item.copied {
				t.Fatalf("row %s was not marked imported", item.item.ID)
			}
		}
	}
}

func TestMigrationDisplayWaitStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	started := time.Now()
	waitOnboardingMigrationDisplay(ctx, started)
	if time.Since(started) > 50*time.Millisecond {
		t.Fatal("cancelled display wait blocked")
	}
}

func TestOnboardingStepsStartWithIntroductionAndOmitAdvancedQuerySetup(t *testing.T) {
	steps := (bindTestApp(&App{})).onboarding.onboardingSteps()
	want := []string{"welcome", "mainHotkey"}
	if runtime.GOOS == "darwin" {
		want = []string{"welcome", "permissions", "mainHotkey"}
	}
	if len(steps) < len(want) {
		t.Fatalf("onboarding steps = %#v, want prefix %v", steps, want)
	}
	for index, id := range want {
		if string(steps[index].ID) != id {
			t.Fatalf("onboarding step %d = %q, want %q in %#v", index, steps[index].ID, id, steps)
		}
	}
	for _, step := range steps {
		if step.ID == "selectionHotkey" || step.ID == "trayQueries" {
			t.Fatalf("onboarding includes removed step %q", step.ID)
		}
	}
}

func TestDefaultOnboardingQueryHotkeyUsesPlatformSuggestion(t *testing.T) {
	want := "Ctrl+Shift+V"
	switch runtime.GOOS {
	case "darwin":
		want = "CapsLock+V"
	case "linux":
		want = "Ctrl+Alt+V"
	}
	if got := defaultOnboardingQueryHotkey(); got != want {
		t.Fatalf("default query hotkey = %q, want %q", got, want)
	}
}

func TestOnboardingQueryHotkeysPreserveOtherBindings(t *testing.T) {
	current := []queryHotkeySetting{
		{Hotkey: "Ctrl+G", Query: "github"},
		{Hotkey: "Ctrl+C", Query: " cb ", Disabled: true, Name: "custom", Width: 600},
		{Hotkey: "Ctrl+1", Query: "emoji rocket", Name: "Rocket", Position: "mouse_screen"},
		{Hotkey: "Ctrl+2", Query: "emoji rocket"},
	}
	s := newOnboardingQueryHotkeys(current)
	if len(s.examples) != 3 || s.examples[0].savedHotkey != "" || s.examples[1].savedHotkey != "Ctrl+1" || s.examples[2].savedHotkey != "" {
		t.Fatalf("examples: %+v", s.examples)
	}
	items := s.examples[0].update(current, "Ctrl+V")
	if len(items) != 4 || items[1].Disabled || items[1].Width != 600 || items[1].Name != "custom" || !current[1].Disabled {
		t.Fatalf("enabled: %+v", items)
	}
	items = s.examples[2].update(items, "Alt+Shift+P")
	if items[4].Query != launcherview.OnboardingAwakeQuery || items[4].Hotkey != "Alt+Shift+P" {
		t.Fatalf("new binding: %+v", items)
	}
	edited := s.examples[1].update(items, "Ctrl+3")
	if edited[2].Name != "Rocket" || edited[2].Hotkey != "Ctrl+3" || edited[2].Position != "mouse_screen" || edited[3] != current[3] {
		t.Fatalf("edited: %+v", edited)
	}
	removed := s.examples[1].update(items, "")
	if len(removed) != 4 || removed[0] != current[0] || removed[2] != current[3] || removed[3] != items[4] {
		t.Fatalf("removed: %+v", removed)
	}
}

func TestOnboardingRecognizesExistingWPMHotkey(t *testing.T) {
	current := []queryHotkeySetting{{Query: strings.Replace(launcherview.OnboardingAwakeQuery, "store ", "wpm ", 1), Hotkey: "Ctrl+1"}}
	example := newOnboardingQueryHotkeys(current).examples[2]
	if example.query != launcherview.OnboardingAwakeQuery || example.savedHotkey != "Ctrl+1" {
		t.Fatalf("existing store shortcut was not recognized: %+v", example)
	}
	edited := example.update(current, "Ctrl+2")
	if len(edited) != 1 || edited[0].Query != current[0].Query || edited[0].Hotkey != "Ctrl+2" {
		t.Fatalf("editing the shortcut should preserve its original query: %+v", edited)
	}
}

func TestRecordingConfiguredOnboardingQueryHotkeyPreservesBinding(t *testing.T) {
	s := newOnboardingQueryHotkeys([]queryHotkeySetting{{Query: "emoji rocket", Hotkey: "Ctrl+1"}})
	app := bindTestApp(&App{onboarding: onboardingController{open: true, queryHotkey: s}})
	recorded := -1
	app.onboarding.startHotkeyRecording = func(_ string, target *formFieldsState, i int, _ string, _ []string, _ func(woxui.KeyEvent) bool) {
		if target == &s.form {
			recorded = i
		}
	}
	app.onboarding.recordOnboardingQueryHotkey(1)
	if s.examples[1].savedHotkey != "Ctrl+1" || recorded != 1 || s.preview != 1 {
		t.Fatal("recording changed the active shortcut or targeted the wrong example")
	}
}

func TestOnboardingRecommendedPluginsUsesStableOrderAndPlatformFilter(t *testing.T) {
	cards := onboardingPluginCards("windows")
	if len(cards) != 4 {
		t.Fatalf("unexpected recommendation count: %d", len(cards))
	}
	plugins := []contract.OnboardingPlugin{
		{ID: cards[3].ID, Name: "Region Demo"},
		{ID: cards[1].ID, Name: "Windows Demo"},
		{ID: cards[2].ID, Name: "Gallery", TriggerKeywords: []string{"*", "gallery", "wallpaper"}},
		{ID: cards[0].ID, Name: "Focus", IsInstalled: true, TriggerKeywords: []string{"fc"}},
	}
	windows := onboardingRecommendedPlugins(plugins, cards)
	if len(windows) != 4 || windows[0].Name != "Focus" || windows[1].Name != "Windows Demo" || windows[2].Name != "Gallery" || windows[3].Name != "Region Demo" {
		t.Fatalf("Windows recommendations = %#v", windows)
	}
	if windows[0].Keyword != "fc" || !windows[0].IsInstalled || windows[1].Keyword != "" || windows[2].Keyword != "gallery" {
		t.Fatalf("unexpected recommendation keywords or install state: %+v", windows)
	}
	linux := onboardingRecommendedPlugins(plugins, onboardingPluginCards("linux"))
	if len(linux) != 3 || linux[0].Name != "Focus" || linux[1].Name != "Gallery" || linux[2].Name != "Region Demo" {
		t.Fatalf("Linux recommendations = %#v", linux)
	}
}

func TestOnboardingSystemThemesUsesBundledOrder(t *testing.T) {
	themes := []themeSettingsTheme{
		{ID: "00bd6884-bd4c-49c7-9053-1af14f00fe36", Name: "Wox Jade"},
		{ID: "92dc0ea7-a52f-4b0a-9f0d-7cb36a634860", Name: "Wox Light"},
		{ID: onboardingGlassID, Name: "Wox Glass"},
		{ID: "53c1d0a4-ffc8-4d90-91dc-b408fb0b9a03", Name: "Wox Dark"},
		{ID: "community", Name: "Community"},
	}
	got := onboardingSystemThemes(themes)
	if len(got) != 4 || got[0].Name != "Wox Glass" || got[1].Name != "Wox Dark" || got[2].Name != "Wox Light" || got[3].Name != "Wox Jade" {
		t.Fatalf("onboarding system themes = %#v", got)
	}
	if onboardingGlassID != setting.DefaultThemeId {
		t.Fatalf("onboarding glass id = %s, default theme = %s", onboardingGlassID, setting.DefaultThemeId)
	}
}

func TestOnboardingReplacesWoxJadeWithOmarchyAuto(t *testing.T) {
	themes := []themeSettingsTheme{
		{ID: "00bd6884-bd4c-49c7-9053-1af14f00fe36", Name: "Wox Jade"},
		{ID: "92dc0ea7-a52f-4b0a-9f0d-7cb36a634860", Name: "Wox Light"},
		{ID: onboardingGlassID, Name: "Wox Glass"},
		{ID: "53c1d0a4-ffc8-4d90-91dc-b408fb0b9a03", Name: "Wox Dark"},
		{ID: omarchytheme.ThemeID, Name: omarchytheme.ThemeName},
	}
	got := onboardingSystemThemes(themes)
	if len(got) != 4 || got[0].Name != "Wox Glass" || got[1].Name != "Wox Dark" || got[2].Name != "Wox Light" {
		t.Fatalf("onboarding themes = %#v", got)
	}
	want := "Wox Jade"
	if omarchytheme.Available() {
		want = "Omarchy Auto"
	}
	if got[3].Name != want {
		t.Fatalf("fourth theme = %s, want %s", got[3].Name, want)
	}
}

type onboardingThemeApplyStub struct {
	contract.Services
	mu sync.Mutex
	id string
}

func (s *onboardingThemeApplyStub) OperateTheme(_ context.Context, _ string, themeID string, _ contract.ThemeOperation) error {
	s.mu.Lock()
	s.id = themeID
	s.mu.Unlock()
	return nil
}

func (s *onboardingThemeApplyStub) CurrentTheme(context.Context, string) (common.Theme, error) {
	return common.Theme{ThemeId: omarchytheme.ThemeID, ThemeName: omarchytheme.ThemeName}, nil
}

func (s *onboardingThemeApplyStub) applied() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.id
}

type onboardingCatalogStub struct{ contract.Services }

func (*onboardingCatalogStub) Themes(_ context.Context, _ string, catalog contract.ThemeCatalog) ([]contract.ThemeCatalogItem, error) {
	if catalog != contract.ThemeCatalogSystem {
		return nil, fmt.Errorf("unexpected catalog %q", catalog)
	}
	return []contract.ThemeCatalogItem{{Theme: common.Theme{ThemeId: onboardingGlassID}}}, nil
}

// Hold the UI callback to simulate a load completing after the guide is reopened.
func TestOnboardingThemePreviewsStayInTheirSession(t *testing.T) {
	app := bindTestApp(&App{
		services: &onboardingCatalogStub{}, lifecycleCtx: context.Background(),
		generalSettings: newGeneralSettingsController(CommonDeps{}, newSharedEditState()),
		themeSettings:   newThemeSettingsController(CommonDeps{}),
	})
	app.themeSettings.SetThemes([]themeSettingsTheme{{ID: "custom"}})
	c := &app.onboarding
	pending := make(chan func(), 1)
	c.runOnUI = func(name string, apply func()) error {
		if name == "apply onboarding themes" {
			pending <- apply
		} else {
			apply()
		}
		return nil
	}
	load := func() func() {
		t.Helper()
		app.themeSettings.SetThemeWallpaperImage(&woxui.Image{})
		app.themeSettings.SetThemeWallpaperBlurred(&woxui.Image{})
		c.loadOnboardingThemes()
		select {
		case apply := <-pending:
			return apply
		case <-time.After(2 * time.Second):
			t.Fatal("theme load timed out")
			return nil
		}
	}
	c.beginSessionLocked(nil)
	stale := load()
	c.leaveLocked()
	c.beginSessionLocked(nil)
	apply := load()
	stale()
	if !c.themes.loading || c.themes.catalog != nil {
		t.Fatal("stale previews reached the next session")
	}
	apply()
	if len(c.themes.catalog) != 1 || c.themes.catalog[0].ID != onboardingGlassID {
		t.Fatalf("system preview missing: %s", c.themes.error)
	}
	c.leaveLocked()
	if c.themes.catalog != nil || app.themeSettings.ThemeWallpaperImage() != nil || app.themeSettings.ThemeWallpaperBlurred() != nil {
		t.Fatal("guide retained preview images")
	}
	if themes := app.themeSettings.Themes(); len(themes) != 1 || themes[0].ID != "custom" {
		t.Fatal("guide replaced the settings catalog")
	}
}

func TestOnboardingThemeStepAppliesOmarchyAutoWhenStillDefault(t *testing.T) {
	if !omarchytheme.Available() {
		t.Skip("Omarchy Auto is offered only when Omarchy is installed")
	}
	services := &onboardingThemeApplyStub{}
	app := bindTestApp(&App{
		services:        services,
		lifecycleCtx:    context.Background(),
		generalSettings: newGeneralSettingsController(CommonDeps{}, newSharedEditState()),
		themeSettings:   newThemeSettingsController(CommonDeps{}),
		hotkeySettings:  newHotkeySettingsController(CommonDeps{}),
	})
	app.appearance.applyTheme = func(themeData) {}
	app.generalSettings.Update(func(data *settingsData) { data.ThemeID = onboardingGlassID })
	app.onboarding.themes.catalog = []themeSettingsTheme{
		{ID: onboardingGlassID, Name: "Wox Glass"},
		{ID: "53c1d0a4-ffc8-4d90-91dc-b408fb0b9a03", Name: "Wox Dark"},
		{ID: "92dc0ea7-a52f-4b0a-9f0d-7cb36a634860", Name: "Wox Light"},
		{ID: "00bd6884-bd4c-49c7-9053-1af14f00fe36", Name: "Wox Jade"},
		{ID: omarchytheme.ThemeID, Name: omarchytheme.ThemeName},
	}
	enterOnboardingThemeStep(t, app)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && (app.onboarding.themes.applying || app.generalSettings.Data().ThemeID != omarchytheme.ThemeID) {
		time.Sleep(10 * time.Millisecond)
	}
	if app.generalSettings.Data().ThemeID != omarchytheme.ThemeID || services.applied() != omarchytheme.ThemeID || app.onboarding.themes.applying || app.onboarding.themes.error != "" {
		t.Fatalf("theme = %s applied = %s applying=%v error=%s", app.generalSettings.Data().ThemeID, services.applied(), app.onboarding.themes.applying, app.onboarding.themes.error)
	}
	items := onboardingThemeItems(app.onboarding.themes.catalog, app.generalSettings.Data().ThemeID)
	if len(items) != 4 || items[3].ID != omarchytheme.ThemeID || !items[3].Selected || items[0].Name != "Wox Glass" {
		t.Fatalf("theme cards = %#v", items)
	}
	services.mu.Lock()
	services.id = ""
	services.mu.Unlock()
	enterOnboardingThemeStep(t, app)
	time.Sleep(30 * time.Millisecond)
	if services.applied() != "" || app.generalSettings.Data().ThemeID != omarchytheme.ThemeID {
		t.Fatalf("second visit applied %s theme %s", services.applied(), app.generalSettings.Data().ThemeID)
	}

	app.generalSettings.Update(func(data *settingsData) { data.ThemeID = onboardingGlassID })
	enterOnboardingThemeStep(t, app)
	time.Sleep(30 * time.Millisecond)
	if services.applied() != "" || app.generalSettings.Data().ThemeID != onboardingGlassID {
		t.Fatalf("explicit Glass was replaced: applied %s theme %s", services.applied(), app.generalSettings.Data().ThemeID)
	}
}

func TestOnboardingThemeStepKeepsAnExplicitTheme(t *testing.T) {
	catalog := []themeSettingsTheme{
		{ID: onboardingGlassID, Name: "Wox Glass"},
		{ID: "53c1d0a4-ffc8-4d90-91dc-b408fb0b9a03", Name: "Wox Dark"},
		{ID: "92dc0ea7-a52f-4b0a-9f0d-7cb36a634860", Name: "Wox Light"},
		{ID: "00bd6884-bd4c-49c7-9053-1af14f00fe36", Name: "Wox Jade"},
		{ID: omarchytheme.ThemeID, Name: omarchytheme.ThemeName},
	}
	app := bindTestApp(&App{
		services:        &migrationSettingWriter{},
		generalSettings: newGeneralSettingsController(CommonDeps{}, newSharedEditState()),
		themeSettings:   newThemeSettingsController(CommonDeps{}),
		hotkeySettings:  newHotkeySettingsController(CommonDeps{}),
	})
	app.generalSettings.Update(func(data *settingsData) { data.ThemeID = "53c1d0a4-ffc8-4d90-91dc-b408fb0b9a03" })
	app.onboarding.themes.catalog = catalog
	enterOnboardingThemeStep(t, app)
	if app.generalSettings.Data().ThemeID != "53c1d0a4-ffc8-4d90-91dc-b408fb0b9a03" || app.onboarding.themes.applying {
		t.Fatalf("chosen theme = %s applying=%v", app.generalSettings.Data().ThemeID, app.onboarding.themes.applying)
	}
}

func enterOnboardingThemeStep(t *testing.T, app *App) {
	t.Helper()
	for index, step := range app.onboarding.onboardingSteps() {
		if step.ID != "themeInstall" {
			continue
		}
		app.onboarding.selectOnboardingStep(index)
		return
	}
	t.Fatal("theme onboarding step not found")
}

// TestOnboardingThemeSelectionFollowsCurrentSetting covers a catalog cached before
// migration and navigation without clicking a card, including returning to the page.
func TestOnboardingThemeSelectionFollowsCurrentSetting(t *testing.T) {
	catalog := []themeSettingsTheme{
		{ID: onboardingGlassID, Name: "Wox Glass"},
		{ID: "53c1d0a4-ffc8-4d90-91dc-b408fb0b9a03", Name: "Wox Dark"},
		{ID: "92dc0ea7-a52f-4b0a-9f0d-7cb36a634860", Name: "Wox Light"},
		{ID: "00bd6884-bd4c-49c7-9053-1af14f00fe36", Name: "Wox Jade"},
	}
	for _, theme := range append(catalog, themeSettingsTheme{ID: "custom", Name: "Custom"}) {
		for _, imported := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/imported=%t", theme.Name, imported), func(t *testing.T) {
				services := &migrationSettingWriter{}
				app := bindTestApp(&App{
					services:        services,
					generalSettings: newGeneralSettingsController(CommonDeps{}, newSharedEditState()),
					themeSettings:   newThemeSettingsController(CommonDeps{}),
					hotkeySettings:  newHotkeySettingsController(CommonDeps{}),
				})
				app.generalSettings.Update(func(data *settingsData) { data.ThemeID = onboardingGlassID })
				app.onboarding.themes.catalog = catalog
				app.onboarding.loadOnboardingThemes()
				if imported {
					// Raycast appearance is imported as a general ThemeId setting.
					if err := app.onboarding.applyOnboardingMigrationSetting(context.Background(), migrate.SettingWrite{Key: "ThemeId", Value: theme.ID}); err != nil {
						t.Fatal(err)
					}
				} else {
					app.generalSettings.Update(func(data *settingsData) { data.ThemeID = theme.ID })
				}
				assertSelection := func() {
					t.Helper()
					items := onboardingThemeItems(app.onboarding.themes.catalog, app.generalSettings.Snapshot().Data.ThemeID)
					var selected []string
					for _, item := range items {
						if item.Selected {
							selected = append(selected, item.ID)
						}
					}
					var want []string
					if theme.ID != "custom" {
						want = []string{theme.ID}
					}
					if !reflect.DeepEqual(selected, want) || app.themeSettings.currentThemeID() != theme.ID {
						t.Fatalf("selected = %v, active = %s; want %v, %s", selected, app.themeSettings.currentThemeID(), want, theme.ID)
					}
				}
				for index, step := range app.onboarding.onboardingSteps() {
					if step.ID != "themeInstall" {
						continue
					}
					app.onboarding.step = index
					app.onboarding.selectOnboardingStep(index)
					assertSelection()
					app.onboarding.selectOnboardingStep(index + 1)
					if app.onboarding.step != index+1 {
						t.Fatal("Continue did not advance from the theme page")
					}
					assertSelection()
					app.onboarding.selectOnboardingStep(index)
					assertSelection()
					if imported && services.values["ThemeId"] != theme.ID {
						t.Fatalf("persisted theme = %s, want %s", services.values["ThemeId"], theme.ID)
					}
					return
				}
				t.Fatal("theme onboarding step not found")
			})
		}
	}
}

func TestGlassPreviewThemeUsesBundledPalette(t *testing.T) {
	data, err := resource.ThemeFS.ReadFile("themes/glass.json")
	if err != nil {
		t.Fatal(err)
	}
	var theme themeData
	if err := json.Unmarshal(data, &theme); err != nil {
		t.Fatal(err)
	}
	// The bundled theme has platform overrides; compare the resolved palette.
	if !reflect.DeepEqual(glassPreviewTheme(), paletteForTheme(theme).componentTheme()) {
		t.Fatalf("preview theme = %#v, want bundled Wox Glass palette", glassPreviewTheme())
	}
}

func TestOnboardingCanContinueWhileThemeApplies(t *testing.T) {
	app := bindTestApp(&App{
		onboarding:     onboardingController{themes: onboardingThemeState{applying: true}},
		hotkeySettings: newHotkeySettingsController(CommonDeps{}),
	})
	for index, step := range app.onboarding.onboardingSteps() {
		if step.ID != "themeInstall" {
			continue
		}
		app.onboarding.step = index
		app.onboarding.selectOnboardingStep(index + 1)
		if app.onboarding.step != index+1 {
			t.Fatalf("onboarding step = %d, want navigation to continue while the selected theme finishes applying", app.onboarding.step)
		}
		return
	}
	t.Fatal("theme onboarding step not found")
}

func TestClipboardSummaryOutcomeCollapsesEntryResults(t *testing.T) {
	ok := clipboardSummaryOutcome([]contract.MigratedItemResult{
		{ID: "clipboard:1", Status: "imported"},
		{ID: "clipboard:2", Status: "exists"},
		{ID: "clipboard:3", Status: "failed", ErrorCode: "write"},
	})
	if ok.ID != migrate.ClipboardSummaryID || ok.Status != "imported" || ok.ErrorCode != "" {
		t.Fatalf("partial success = %+v", ok)
	}
	failed := clipboardSummaryOutcome([]contract.MigratedItemResult{
		{ID: "clipboard:1", Status: "failed", ErrorCode: "write"},
	})
	if failed.Status != "failed" || failed.ErrorCode != "write" {
		t.Fatalf("failure = %+v", failed)
	}
}

type closeLauncherStub struct{ name string }

func (c closeLauncherStub) ID() string            { return "raycast" }
func (c closeLauncherStub) Name() string          { return c.name }
func (c closeLauncherStub) Version() string       { return "" }
func (c closeLauncherStub) Location() string      { return "" }
func (c closeLauncherStub) Icon() common.WoxImage { return common.WoxImage{} }
func (c closeLauncherStub) Hotkey() string        { return "" }
func (c closeLauncherStub) Plugins(context.Context) ([]migrate.Plugin, error) {
	return nil, nil
}
func (c closeLauncherStub) Catalog(context.Context) ([]migrate.Category, error) {
	return nil, nil
}
func (c closeLauncherStub) Import(context.Context, []string) (migrate.ImportResult, error) {
	return migrate.ImportResult{}, nil
}
func (c closeLauncherStub) CloseRunning(context.Context) error { return nil }

func TestMigrationCatalogStartsByClosingTheLauncher(t *testing.T) {
	catalog := onboardingMigrationCategories(closeLauncherStub{name: "Raycast"}, []migrate.Category{{
		ID:    migrate.CategoryHotkeys,
		Items: []migrate.Item{{ID: "setting:main_hotkey", TitleKey: "main_hotkey", Selectable: true}},
	}})
	if len(catalog) != 2 || catalog[0].id != migrate.CategoryPrepare || catalog[1].id != migrate.CategoryHotkeys {
		t.Fatalf("categories = %+v", catalog)
	}
	row := catalog[0].items[0]
	if !row.selected || !row.item.Required || row.item.Detail != "Raycast" || row.item.Kind != migrate.ItemKindCloseLauncher {
		t.Fatalf("close row = %+v", row)
	}
	if !migrationItemChosen(row) {
		t.Fatal("close row is not imported")
	}
	plain := catalog[1].items[0]
	plain.item.Selectable = false
	plain.selected = false
	if migrationItemChosen(plain) {
		t.Fatal("unselected row was imported")
	}
}

func TestOnboardingSessionStartsFreshAndLeavesOnce(t *testing.T) {
	app := bindTestApp(&App{})
	c := &app.onboarding
	c.step = 4
	c.pageError = "stale"
	c.themes.applying = true
	c.beginSessionLocked(nil)
	if !c.open || c.step != 0 || c.pageError != "" || c.themes.applying {
		t.Fatalf("new session = open %t step %d error %q applying %t, want a fresh first page", c.open, c.step, c.pageError, c.themes.applying)
	}

	c.choice = "language"
	if !c.leaveLocked() {
		t.Fatal("leaveLocked must report the open guide")
	}
	if c.open || c.choice != "" {
		t.Fatalf("after leave: open %t choice %q, want closed with no choice menu", c.open, c.choice)
	}
	if c.leaveLocked() {
		t.Fatal("leaving twice must not report an open guide")
	}
}

type onboardingSkipServices struct {
	contract.Services
	availability     chan struct{}
	mu               sync.Mutex
	updatedKey       string
	updatedValue     string
	onboardingStates []bool
}

// CheckHotkeyAvailability simulates a platform that returns success after cancellation.
func (s *onboardingSkipServices) CheckHotkeyAvailability(context.Context, string, string) (contract.HotkeyAvailability, error) {
	<-s.availability
	return contract.HotkeyAvailability{Available: true}, nil
}

func (s *onboardingSkipServices) UpdateGeneralSetting(_ context.Context, _, key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.updatedKey = key
	s.updatedValue = value
	return nil
}

func (s *onboardingSkipServices) LauncherShowOptions(context.Context, string) contract.ShowOptions {
	return contract.ShowOptions{LaunchMode: setting.LaunchModeContinue}
}

func (s *onboardingSkipServices) OnboardingViewChanged(_ context.Context, _ string, inOnboarding bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onboardingStates = append(s.onboardingStates, inOnboarding)
	return nil
}

type onboardingExampleServices struct{ contract.Services }

func (*onboardingExampleServices) LauncherShowOptions(context.Context, string) contract.ShowOptions {
	return contract.ShowOptions{LaunchMode: setting.LaunchModeFresh, SelectAll: true}
}

// An injected query must survive fresh launch mode without leaving the guide.
func TestOnboardingTryQuery(t *testing.T) {
	app := bindTestApp(&App{services: &onboardingExampleServices{}, lifecycleCtx: t.Context()})
	c := &app.onboarding
	c.open = true
	for i, step := range c.onboardingSteps() {
		if step.ID == "queryConcept" {
			c.step = i
			break
		}
	}
	shown := make(chan contract.OpenInstanceOptions, 1)
	c.openQuery = func(options contract.OpenInstanceOptions) error { shown <- options; return nil }
	c.tryOnboardingQuery("emoji rocket")
	select {
	case options := <-shown:
		if options.Query.QueryType != "input" || options.Query.QueryText != "emoji rocket" || options.Show.LaunchMode != setting.LaunchModeContinue || options.Show.SelectAll || !c.open {
			t.Fatalf("unexpected example launch: %+v", options)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("example never opened")
	}
}

func TestOnboardingSkipSavesFinishedAndGuardsImport(t *testing.T) {
	services := &onboardingSkipServices{availability: make(chan struct{}, 2)}
	checked := make(chan struct{}, 2)
	done := make(chan struct{}, 1)
	var mu sync.Mutex
	launcherShown := false
	app := bindTestApp(&App{
		services:        services,
		lifecycleCtx:    t.Context(),
		generalSettings: newGeneralSettingsController(CommonDeps{}, newSharedEditState()),
		hotkeySettings:  newHotkeySettingsController(CommonDeps{}),
	})
	app.onboarding.open = true
	app.onboarding.step = 1
	app.onboarding.runOnUI = func(label string, fn func()) error {
		fn()
		if label == "apply onboarding query hotkey availability" {
			checked <- struct{}{}
		}
		return nil
	}
	app.onboarding.showLauncher = func(params showAppParams) error {
		if params.LaunchMode != setting.LaunchModeFresh {
			t.Errorf("tutorial query would be retained in mode %q", params.LaunchMode)
		}
		mu.Lock()
		launcherShown = true
		mu.Unlock()
		done <- struct{}{}
		return nil
	}

	app.onboarding.migration.importing = true
	app.onboarding.skipOnboarding()
	if app.onboarding.finishing || !app.onboarding.open {
		t.Fatal("skipOnboarding ran while migration import was active")
	}

	app.onboarding.migration.importing = false
	app.onboarding.stageMigratedMainHotkey("Ctrl+Space")
	app.onboarding.skipOnboarding()
	if !app.onboarding.confirmSkip || app.onboarding.finishing {
		t.Fatal("skipping an unconfirmed import must explain that the existing shortcut is retained")
	}
	pending := app.onboarding.onboardingMigrationItemView(onboardingMigrationItem{
		item: migrate.Item{ID: "setting:main_hotkey"}, copied: true,
	}, migrate.CategoryHotkeys, 1, woxui.Color{}, map[string]string{"migrate.pending": "Pending"}, "")
	if pending.Succeeded || pending.Status != "Pending" {
		t.Fatalf("staged shortcut reported as imported: %+v", pending)
	}
	app.onboarding.onOnboardingKey(woxui.KeyEvent{Key: woxui.KeyEscape, Down: true})
	app.onboarding.clearStagedMainHotkey()

	app.onboarding.prepareOnboardingQueryHotkey()
	if state := app.onboarding.queryHotkey; state.examples[0].savedHotkey != "" || state.cancelCheck != nil || state.saving {
		t.Fatal("visiting the page must not opt in to the clipboard shortcut")
	}
	releaseCheck := func() {
		t.Helper()
		services.availability <- struct{}{}
		select {
		case <-checked:
		case <-time.After(2 * time.Second):
			t.Fatal("availability result did not reach the UI")
		}
	}
	app.onboarding.toggleOnboardingQueryHotkey(0, true)
	app.onboarding.toggleOnboardingQueryHotkey(0, false)
	releaseCheck()
	if state := app.onboarding.queryHotkey; state.examples[0].savedHotkey != "" || state.saving {
		t.Fatal("a late availability result re-enabled the shortcut")
	}
	app.onboarding.toggleOnboardingQueryHotkey(0, true)
	app.onboarding.skipOnboarding()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("skipOnboarding did not finish and show the launcher")
	}
	releaseCheck()
	services.mu.Lock()
	key, value := services.updatedKey, services.updatedValue
	states := append([]bool(nil), services.onboardingStates...)
	services.mu.Unlock()
	mu.Lock()
	shown := launcherShown
	mu.Unlock()
	if key != "OnboardingFinished" || value != "true" {
		t.Fatalf("persisted setting = %q=%q, want OnboardingFinished=true", key, value)
	}
	if app.onboarding.open || app.onboarding.finishing {
		t.Fatalf("onboarding state after skip: open=%t finishing=%t, want false/false", app.onboarding.open, app.onboarding.finishing)
	}
	if !reflect.DeepEqual(states, []bool{false}) {
		t.Fatalf("OnboardingViewChanged calls = %v, want [false]", states)
	}
	if !shown {
		t.Fatal("launcher was not shown after skipping onboarding")
	}
}

func TestOnboardingNoteLauncherShownMarksTriedHotkeys(t *testing.T) {
	app := bindTestApp(&App{
		generalSettings: newGeneralSettingsController(CommonDeps{}, newSharedEditState()),
		hotkeySettings:  newHotkeySettingsController(CommonDeps{}),
	})
	app.onboarding.open = true
	steps := app.onboarding.onboardingSteps()

	stepIndex := func(id string) int {
		for index, step := range steps {
			if string(step.ID) == id {
				return index
			}
		}
		t.Fatalf("step %q not found", id)
		return -1
	}

	app.onboarding.step = stepIndex("mainHotkey")
	app.onboarding.noteLauncherShownOnUI(common.ShowSourceQueryHotkey, "")
	if app.onboarding.mainHotkeyTried {
		t.Fatal("ShowSourceQueryHotkey should not mark main hotkey tried")
	}
	app.onboarding.noteLauncherShownOnUI(common.ShowSourceDefault, "")
	if app.onboarding.mainHotkeyTried {
		t.Fatal("a tray reveal must not validate the main hotkey")
	}
	app.onboarding.noteLauncherShownOnUI(common.ShowSourceMainHotkey, "")
	if !app.onboarding.mainHotkeyTried {
		t.Fatal("main hotkey did not register as tried")
	}
	app.onboarding.noteSearchResults("1+1", []queryResult{{Title: "3"}})
	if app.onboarding.firstSearchDone {
		t.Fatal("unrelated result completed the search")
	}
	app.onboarding.noteSearchResults("1+1", []queryResult{{Title: "2"}})
	if !app.onboarding.firstSearchDone {
		t.Fatal("missing first search acknowledgement")
	}
	app.onboarding.clearStagedMainHotkey()
	if app.onboarding.mainHotkeyTried {
		t.Fatal("clearStagedMainHotkey should reset mainHotkeyTried")
	}

	app.onboarding.step = stepIndex("queryHotkeys")
	app.onboarding.queryHotkey = newOnboardingQueryHotkeys([]queryHotkeySetting{{Query: "cb ", Hotkey: "Ctrl+V"}})
	app.onboarding.noteLauncherShownOnUI(common.ShowSourceDefault, "cb ")
	if app.onboarding.queryHotkey.examples[0].tried {
		t.Fatal("ShowSourceDefault should not mark query hotkey tried")
	}
	app.onboarding.noteLauncherShownOnUI(common.ShowSourceQueryHotkey, "calc 1+1")
	if app.onboarding.queryHotkey.examples[0].tried {
		t.Fatal("non-clipboard query should not mark query hotkey tried")
	}
	app.onboarding.queryHotkey.examples[0].savedHotkey = ""
	app.onboarding.noteLauncherShownOnUI(common.ShowSourceQueryHotkey, "cb ")
	if app.onboarding.queryHotkey.examples[0].tried {
		t.Fatal("disabled query hotkey should not mark tried")
	}
	app.onboarding.queryHotkey.examples[0].savedHotkey = "Ctrl+V"
	app.onboarding.noteLauncherShownOnUI(common.ShowSourceQueryHotkey, "cb ")
	if !app.onboarding.queryHotkey.examples[0].tried {
		t.Fatal("ShowSourceQueryHotkey with cb should mark query hotkey tried")
	}
}

func TestOnboardingIncludesQueryConceptBeforeQueryHotkeys(t *testing.T) {
	app := bindTestApp(&App{})
	steps := app.onboarding.onboardingSteps()
	find := func(id string) int {
		for index, step := range steps {
			if string(step.ID) == id {
				return index
			}
		}
		return -1
	}
	mainIdx := find("mainHotkey")
	conceptIdx := find("queryConcept")
	queryHotkeyIdx := find("queryHotkeys")
	if mainIdx < 0 || conceptIdx < 0 || queryHotkeyIdx < 0 {
		t.Fatalf("missing expected steps in %#v", steps)
	}
	if conceptIdx != mainIdx+1 || conceptIdx+1 != queryHotkeyIdx || find("themeInstall") != queryHotkeyIdx+1 || find("wpmInstall") != queryHotkeyIdx+2 || find("glance") != -1 {
		t.Fatalf("unexpected step order: mainHotkey=%d queryConcept=%d queryHotkeys=%d", mainIdx, conceptIdx, queryHotkeyIdx)
	}
	labels := app.onboarding.onboardingLabels()
	for _, key := range []string{
		"queryConcept.body",
		"queryConcept.trigger",
		"queryConcept.command",
		"queryConcept.search",
		"queryConcept.optional",
		"queryConcept.try",
		"queryConcept.example.global.title",
		"queryConcept.example.global.desc",
		"queryConcept.example.trigger.title",
		"queryConcept.example.trigger.desc",
		"queryConcept.example.command.title",
		"queryConcept.example.command.desc",
		"queryConcept.preview",
	} {
		if labels[key] == "" {
			t.Fatalf("onboarding label %q is empty", key)
		}
	}
}

// Capture the same full-list writes used by Settings without registering OS shortcuts.
type onboardingQueryServices struct {
	contract.Services
	items []queryHotkeySetting
	fail  bool
}

func (s *onboardingQueryServices) StopHotkeyRecording(context.Context, string) error { return nil }

func (s *onboardingQueryServices) CheckHotkeyAvailability(_ context.Context, _, key string) (contract.HotkeyAvailability, error) {
	for _, item := range s.items {
		if queryHotkeyChord(item.Hotkey) == queryHotkeyChord(key) {
			return contract.HotkeyAvailability{ConflictType: "query", ConflictValue: item.Query}, nil
		}
	}
	return contract.HotkeyAvailability{Available: true}, nil
}

func (s *onboardingQueryServices) UpdateGeneralSetting(_ context.Context, _, key, value string) error {
	if s.fail || key != "QueryHotkeys" {
		return fmt.Errorf("cannot save %s", key)
	}
	return json.Unmarshal([]byte(value), &s.items)
}

// Exercise draft recording, opt-in, conflicts, rollback and removal in one session.
func TestOnboardingQueryHotkeysSaveOnlyCheckedExamples(t *testing.T) {
	services := &onboardingQueryServices{}
	app := bindTestApp(&App{services: services, lifecycleCtx: t.Context(), onboarding: onboardingController{open: true},
		generalSettings: newGeneralSettingsController(CommonDeps{}, newSharedEditState()), hotkeySettings: newHotkeySettingsController(CommonDeps{})})
	guide := &app.onboarding
	guide.prepareOnboardingQueryHotkey()
	s := guide.queryHotkey
	updates := make(chan func(), 4)
	guide.runOnUI = func(op string, fn func()) error {
		// Queue background completions only. Nested window lookups run synchronously on the UI thread.
		if strings.HasPrefix(op, "apply onboarding query hotkey") {
			updates <- fn
		} else {
			fn()
		}
		return nil
	}
	guide.reloadSettings = func() error {
		app.generalSettings.ApplyData(settingsData{QueryHotkeys: append([]queryHotkeySetting(nil), services.items...)})
		return nil
	}
	guide.hotkeyConflictMessage = func(_, value string) string { return "Conflict: " + value }
	apply := func() {
		t.Helper()
		select {
		case fn := <-updates:
			fn()
		case <-time.After(2 * time.Second):
			t.Fatal("waiting for query hotkey update")
		}
	}
	record := func(index int, chord string) {
		t.Helper()
		state := &hotkeyRecordingState{target: &s.form, fieldIndex: index, idPrefix: "onboarding-query-hotkey", diagnosticCtx: t.Context()}
		app.hotkeyRecording.SetRecording(state)
		app.hotkeyRecording.acceptRecordedHotkey(state, chord)
	}
	record(1, "Ctrl+J")
	if s.saving || s.form.values["emoji rocket"] != "Ctrl+J" || s.examples[1].savedHotkey != "" {
		t.Fatal("draft was registered or dropped")
	}
	guide.toggleOnboardingQueryHotkey(1, true)
	guide.previewOnboardingQueryHotkey(0)
	apply()
	apply()
	if len(services.items) != 1 || services.items[0].Hotkey != "Ctrl+J" || services.items[0].Query != "emoji rocket" || s.preview != 0 {
		t.Fatalf("wrong target: %+v", services.items)
	}
	app.hotkeyRecording.SetRecording(&hotkeyRecordingState{target: &s.form, fieldIndex: 1, idPrefix: "onboarding-query-hotkey", diagnosticCtx: t.Context(), display: "Ctrl+J", allowed: map[string]bool{"normalCombo": true}})
	if err := app.hotkeyRecording.applyRecordedHotkey(recordedHotkeyPayload{Hotkey: "ctrl+j", Kind: "normalCombo"}); err != nil || app.hotkeyRecording.Recording() != nil || s.saving {
		t.Fatal("recording the active shortcut should finish without claiming a conflict")
	}
	s.form.values["cb "] = "Ctrl+J"
	guide.toggleOnboardingQueryHotkey(0, true)
	apply()
	if s.error != "Conflict: emoji rocket" || s.examples[0].savedHotkey != "" || s.saving {
		t.Fatalf("conflicting draft registered: %+v", s)
	}
	guide.toggleOnboardingQueryHotkey(2, true)
	apply()
	apply()
	if len(services.items) != 2 || services.items[1].Query != launcherview.OnboardingAwakeQuery {
		t.Fatalf("second opt-in replaced first: %+v", services.items)
	}
	services.fail = true
	record(1, "Ctrl+K")
	apply()
	if s.form.values["emoji rocket"] != "Ctrl+J" || s.error == "" {
		t.Fatal("failed edit did not restore previous binding")
	}
	services.fail = false
	record(1, "Ctrl+K")
	apply()
	if services.items[0].Hotkey != "Ctrl+K" || s.examples[1].savedHotkey != "Ctrl+K" {
		t.Fatal("new hotkey was not saved")
	}
	guide.toggleOnboardingQueryHotkey(1, false)
	apply()
	if len(services.items) != 1 || services.items[0].Query != launcherview.OnboardingAwakeQuery || s.examples[1].savedHotkey != "" {
		t.Fatalf("unchecked wrong example: %+v", services.items)
	}
	guide.toggleOnboardingQueryHotkey(2, false)
	apply()
	if services.items == nil || len(services.items) != 0 {
		t.Fatalf("expected an empty settings array, got %#v", services.items)
	}
}

type onboardingRecoveryTestServices struct {
	contract.Services
	saveErr error
	mu      sync.Mutex
	calls   []string
	handler func(ctx context.Context, hotkey string) (contract.MainHotkeyStatus, error)
	called  chan string
}

func (s *onboardingRecoveryTestServices) SaveMainHotkey(context.Context, string, string) (contract.MainHotkeyStatus, error) {
	return contract.MainHotkeyReady, s.saveErr
}

func (s *onboardingRecoveryTestServices) TryRecoverMainHotkey(ctx context.Context, _ string, request contract.MainHotkeyRecovery) (contract.MainHotkeyStatus, error) {
	hotkey := request.Hotkey
	s.mu.Lock()
	s.calls = append(s.calls, hotkey)
	handler := s.handler
	called := s.called
	s.mu.Unlock()
	if called != nil {
		select {
		case called <- hotkey:
		default:
		}
	}
	if handler != nil {
		return handler(ctx, hotkey)
	}
	return contract.MainHotkeyUnavailable, nil
}

func (s *onboardingRecoveryTestServices) callCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.calls)
}

func (s *onboardingRecoveryTestServices) MacOSPermissionStatus(context.Context, string) (contract.MacOSPermissionStatus, error) {
	return contract.MacOSPermissionStatus{}, nil
}

func (s *onboardingRecoveryTestServices) StartHotkeyRecording(context.Context, string, string, []string) (contract.HotkeyRecordingCapability, error) {
	return contract.HotkeyRecordingCapability{FallbackAllowedKinds: []string{"normalCombo"}}, nil
}

func (s *onboardingRecoveryTestServices) StopHotkeyRecording(context.Context, string) error {
	return nil
}

func newOnboardingRecoveryTestApp(t *testing.T, services *onboardingRecoveryTestServices, data settingsData) (*App, chan func()) {
	t.Helper()
	form := newFormFieldsState(
		[]formDefinition{{Type: "hotkey", Value: formDefinitionValue{Key: "MainHotkey"}}},
		map[string]string{"MainHotkey": data.MainHotkey},
		true,
	)
	app := bindTestApp(&App{
		services:        services,
		lifecycleCtx:    t.Context(),
		onboarding:      onboardingController{open: true},
		generalSettings: newGeneralSettingsController(CommonDeps{}, newSharedEditState()),
		hotkeySettings:  newHotkeySettingsController(CommonDeps{}),
	})
	app.generalSettings.ApplyData(data)
	app.hotkeySettings.SetForm(&form)
	app.hotkeyRecording.targetCurrent = func(target *formFieldsState) bool { return target == &form }
	app.hotkeyRecording.nativeWindow = func() *woxui.Window { return nil }
	app.hotkeyRecording.invalidate = func() {}
	updates := make(chan func(), 16)
	app.onboarding.runOnUI = func(op string, fn func()) error {
		// Keep reentrant UI calls synchronous, just like the native dispatcher.
		if op == "resolve onboarding native window" || op == "remember migrated setting" {
			fn()
			return nil
		}
		// Ignore unrelated macOS permission refreshes spawned by onOnboardingWindowFocus.
		if strings.Contains(op, "onboarding permission") {
			return nil
		}
		updates <- fn
		return nil
	}
	app.hotkeyRecording.runOnUI = func(_ string, fn func()) error {
		updates <- fn
		return nil
	}
	mainIdx := -1
	for i, step := range app.onboarding.onboardingSteps() {
		if step.ID == launcherview.StepMainHotkey {
			mainIdx = i
			break
		}
	}
	if mainIdx < 0 {
		t.Fatal("main hotkey step missing")
	}
	app.onboarding.step = mainIdx
	return app, updates
}

// Keep the UI completion queued so focus lands between accepting the new key and applying its save.
func TestOnboardingMainHotkeyRecoveryWaitsForRecordedSave(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"success", nil},
		{"failed", fmt.Errorf("registration failed")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			services := &onboardingRecoveryTestServices{saveErr: tc.err}
			app, updates := newOnboardingRecoveryTestApp(t, services, settingsData{
				MainHotkey: "alt+space", MainHotkeyRegistrationFailed: true,
			})
			defer app.onboarding.stopMainHotkeyRecoveryWatch()
			state := &hotkeyRecordingState{
				diagnosticCtx: t.Context(), target: app.hotkeySettings.Form(), idPrefix: "hotkey-settings", persistKey: "MainHotkey",
			}
			app.hotkeyRecording.SetRecording(state)
			app.hotkeyRecording.acceptRecordedHotkey(state, "ctrl+space")
			app.onboarding.onOnboardingWindowFocus(woxui.FocusEvent{Active: true})
			if app.onboarding.mainHotkeyRecoveryCancel != nil {
				t.Fatal("old key recovery restarted before save completion")
			}
			select {
			case apply := <-updates:
				apply()
			case <-time.After(time.Second):
				t.Fatal("missing save completion")
			}
			if tc.err != nil {
				if app.onboarding.mainHotkeyRecovery.Hotkey != "alt+space" {
					t.Fatal("failed save did not resume recovery of the original key")
				}
			} else if app.onboarding.mainHotkeyRecoveryCancel != nil || app.generalSettings.Data().MainHotkey != "ctrl+space" {
				t.Fatal("successful save did not keep the new key")
			}
		})
	}
}

// A shared Carbon registration does not prove the launcher will receive the press.
func TestOnboardingMainHotkeyRecoveryWaitsForDelivery(t *testing.T) {
	services := &onboardingRecoveryTestServices{
		handler: func(context.Context, string) (contract.MainHotkeyStatus, error) {
			return contract.MainHotkeyAwaitingPress, nil
		},
	}
	app, updates := newOnboardingRecoveryTestApp(t, services, settingsData{
		MainHotkey: "cmd+space", MainHotkeyRegistrationFailed: true,
	})
	guide := &app.onboarding
	guide.syncMainHotkeyRecoveryWatch(true)
	select {
	case apply := <-updates:
		apply()
	case <-time.After(time.Second):
		t.Fatal("missing shared registration result")
	}
	if !app.generalSettings.Data().MainHotkeyDeliveryPending || guide.mainHotkeyRecoveryCancel != nil {
		t.Fatal("expected a single live listener awaiting delivery")
	}
	step := guide.step
	for _, source := range []common.ShowSource{common.ShowSourceDefault, common.ShowSourceQueryHotkey} {
		guide.noteLauncherShownOnUI(source, "")
		guide.selectOnboardingStep(step + 1)
		if guide.step != step {
			t.Fatalf("unrelated launcher activation %v confirmed the shortcut", source)
		}
	}
	guide.noteLauncherShownOnUI(common.ShowSourceMainHotkey, "")
	guide.selectOnboardingStep(step + 1)
	if guide.step != step+1 || app.generalSettings.Data().MainHotkeyDeliveryPending {
		t.Fatal("actual main hotkey delivery did not unblock the guide")
	}
}

// A settings refresh can publish another shortcut before a successful probe reaches the UI.
func TestOnboardingMainHotkeyRecoveryDiscardsQueuedResult(t *testing.T) {
	services := &onboardingRecoveryTestServices{
		handler: func(context.Context, string) (contract.MainHotkeyStatus, error) { return contract.MainHotkeyReady, nil },
	}
	app, updates := newOnboardingRecoveryTestApp(t, services, settingsData{
		MainHotkey: "alt+space", MainHotkeyRegistrationFailed: true,
	})
	app.onboarding.syncMainHotkeyRecoveryWatch(true)
	select {
	case apply := <-updates:
		app.generalSettings.ApplyData(settingsData{MainHotkey: "ctrl+space"})
		app.hotkeySettings.Form().values["MainHotkey"] = "ctrl+space"
		apply()
	case <-time.After(time.Second):
		t.Fatal("missing recovery result")
	}
	if app.generalSettings.Data().MainHotkey != "ctrl+space" || app.hotkeySettings.Form().values["MainHotkey"] != "ctrl+space" {
		t.Fatal("queued recovery replaced the new shortcut")
	}
	if app.onboarding.mainHotkeyRecoveryCancel != nil {
		t.Fatal("stale recovery watcher still active")
	}
}

func TestOnboardingMainHotkeyRecoveryPollingClearsErrorAndStops(t *testing.T) {
	var attempts int
	var mu sync.Mutex
	services := &onboardingRecoveryTestServices{
		called: make(chan string, 8),
		handler: func(context.Context, string) (contract.MainHotkeyStatus, error) {
			mu.Lock()
			defer mu.Unlock()
			attempts++
			if attempts < 2 {
				return contract.MainHotkeyUnavailable, nil
			}
			return contract.MainHotkeyReady, nil
		},
	}
	app, updates := newOnboardingRecoveryTestApp(t, services, settingsData{
		MainHotkey:                   "alt+space",
		MainHotkeyRegistrationFailed: true,
		MainHotkeyRegistrationError:  "i18n:onboarding_hotkey_registration_failed",
	})
	app.onboarding.mainHotkeyRecoveryInterval = 15 * time.Millisecond
	app.onboarding.pageError = "stale error"
	app.onboarding.syncMainHotkeyRecoveryWatch(false)

	select {
	case fn := <-updates:
		fn()
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for main hotkey recovery")
	}

	data := app.generalSettings.Data()
	if data.MainHotkeyRegistrationFailed || data.MainHotkeyRegistrationError != "" || data.MainHotkey != "alt+space" {
		t.Fatalf("unexpected settings after recovery: %+v", data)
	}
	if app.onboarding.pageError != "" {
		t.Fatalf("pageError = %q, want empty", app.onboarding.pageError)
	}
	if app.onboarding.mainHotkeyRecoveryCancel != nil {
		t.Fatal("recovery watcher should stop after success")
	}
	afterCalls := services.callCount()
	time.Sleep(60 * time.Millisecond)
	if got := services.callCount(); got != afterCalls {
		t.Fatalf("recovery polled after success: before=%d after=%d", afterCalls, got)
	}

	mainIdx := app.onboarding.step
	app.onboarding.selectOnboardingStep(mainIdx + 1)
	if app.onboarding.step != mainIdx+1 {
		t.Fatalf("step = %d, want %d after recovery", app.onboarding.step, mainIdx+1)
	}
}

func TestOnboardingMainHotkeyRecoveryChecksImmediatelyOnFocus(t *testing.T) {
	services := &onboardingRecoveryTestServices{
		called: make(chan string, 4),
		handler: func(context.Context, string) (contract.MainHotkeyStatus, error) {
			return contract.MainHotkeyReady, nil
		},
	}
	app, updates := newOnboardingRecoveryTestApp(t, services, settingsData{
		MainHotkey:                   "alt+space",
		MainHotkeyRegistrationFailed: true,
	})
	app.onboarding.mainHotkeyRecoveryInterval = 10 * time.Second
	app.onboarding.syncMainHotkeyRecoveryWatch(false)

	app.onboarding.onOnboardingWindowFocus(woxui.FocusEvent{Active: true})
	select {
	case got := <-services.called:
		if got != "alt+space" {
			t.Fatalf("recovered hotkey = %q, want alt+space", got)
		}
	case <-time.After(time.Second):
		t.Fatal("focus did not trigger immediate main hotkey recovery check")
	}
	select {
	case fn := <-updates:
		fn()
	case <-time.After(time.Second):
		t.Fatal("timed out applying focus-triggered recovery")
	}
	if app.generalSettings.Data().MainHotkeyRegistrationFailed {
		t.Fatal("expected MainHotkeyRegistrationFailed to clear on focus recovery")
	}
}

func TestOnboardingMainHotkeyRecoveryLifecycle(t *testing.T) {
	t.Run("stops on leaving step, recording, and close", func(t *testing.T) {
		services := &onboardingRecoveryTestServices{called: make(chan string, 8)}
		app, _ := newOnboardingRecoveryTestApp(t, services, settingsData{
			MainHotkey:                   "alt+space",
			MainHotkeyRegistrationFailed: true,
		})
		mainIdx := app.onboarding.step
		app.onboarding.syncMainHotkeyRecoveryWatch(false)
		if app.onboarding.mainHotkeyRecoveryCancel == nil {
			t.Fatal("expected watcher to start on main hotkey step")
		}

		// Start recording stops watcher.
		app.hotkeyRecording.startHotkeyRecording("hotkey-settings", app.hotkeySettings.Form(), 0, "MainHotkey", nil, nil)
		if app.onboarding.mainHotkeyRecoveryCancel != nil {
			t.Fatal("expected watcher to stop while recording")
		}
		// Stopping recording resumes watcher while registration is still failed.
		app.hotkeyRecording.stopHotkeyRecording()
		if app.onboarding.mainHotkeyRecoveryCancel == nil {
			t.Fatal("expected watcher to resume after recording cancelled")
		}

		// Leaving the step stops watcher.
		app.onboarding.selectOnboardingStep(0)
		if app.onboarding.mainHotkeyRecoveryCancel != nil {
			t.Fatal("expected watcher to stop after leaving main hotkey step")
		}

		// Returning to the step restarts watcher, and closing onboarding stops it.
		app.onboarding.selectOnboardingStep(mainIdx)
		if app.onboarding.mainHotkeyRecoveryCancel == nil {
			t.Fatal("expected watcher to restart when returning to main hotkey step")
		}
		app.onboarding.leaveLocked()
		if app.onboarding.mainHotkeyRecoveryCancel != nil {
			t.Fatal("expected watcher to stop when onboarding closes")
		}
	})

	t.Run("skips unsupported error and stops on backend error", func(t *testing.T) {
		services := &onboardingRecoveryTestServices{}
		app, _ := newOnboardingRecoveryTestApp(t, services, settingsData{
			MainHotkey:                   "alt+space",
			MainHotkeyRegistrationFailed: true,
			MainHotkeyRegistrationError:  "i18n:ui_hotkey_registration_unsupported",
		})
		app.onboarding.syncMainHotkeyRecoveryWatch(true)
		if app.onboarding.mainHotkeyRecoveryCancel != nil {
			t.Fatal("watcher should not start for unsupported hotkey backend")
		}

		services.handler = func(context.Context, string) (contract.MainHotkeyStatus, error) {
			return contract.MainHotkeyUnavailable, fmt.Errorf("portal unavailable")
		}
		app2, updates := newOnboardingRecoveryTestApp(t, services, settingsData{
			MainHotkey:                   "alt+space",
			MainHotkeyRegistrationFailed: true,
			MainHotkeyRegistrationError:  "i18n:onboarding_hotkey_registration_failed",
		})
		app2.onboarding.syncMainHotkeyRecoveryWatch(true)
		select {
		case fn := <-updates:
			fn()
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for backend error to stop watcher")
		}
		if app2.onboarding.mainHotkeyRecoveryCancel != nil {
			t.Fatal("expected watcher to stop after non-timeout backend error")
		}
	})

	t.Run("recovers staged migration hotkey", func(t *testing.T) {
		services := &onboardingRecoveryTestServices{
			called: make(chan string, 4),
			handler: func(_ context.Context, hotkey string) (contract.MainHotkeyStatus, error) {
				if hotkey != "ctrl+shift+space" {
					return contract.MainHotkeyUnavailable, fmt.Errorf("wrong migration target")
				}
				return contract.MainHotkeyReady, nil
			},
		}
		app, updates := newOnboardingRecoveryTestApp(t, services, settingsData{MainHotkey: "alt+space"})
		for _, draft := range []string{"ctrl+space", "ctrl+shift+space"} {
			app.onboarding.stageMigratedMainHotkey(draft)
		}
		app.onboarding.migration.stagedMainHotkeyError = "i18n:onboarding_migrate_hotkey_next"
		app.generalSettings.ApplyData(app.onboarding.applyStagedHotkey(app.generalSettings.Data()))
		app.onboarding.syncMainHotkeyRecoveryWatch(true)
		if got := app.onboarding.mainHotkeyRecovery.Expected; got != "alt+space" {
			t.Fatalf("expected stored shortcut before both imports, got %q", got)
		}

		select {
		case fn := <-updates:
			fn()
		case <-time.After(time.Second):
			t.Fatal("timed out recovering staged migration hotkey")
		}
		if app.onboarding.migration.stagedMainHotkey != "" || app.onboarding.migration.stagedMainHotkeyError != "" {
			t.Fatalf("staged hotkey not cleared: %+v", app.onboarding.migration)
		}
		if got := app.onboarding.hotkeySettings().Form().values["MainHotkey"]; got != "ctrl+shift+space" {
			t.Fatalf("form MainHotkey = %q, want ctrl+shift+space", got)
		}
		if app.generalSettings.Data().MainHotkeyRegistrationFailed {
			t.Fatal("expected registration failure flag to clear")
		}
	})
}
