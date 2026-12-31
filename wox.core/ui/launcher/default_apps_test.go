package launcher

import (
	"context"
	"encoding/json"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"wox/ui/runtime"
	"wox/ui/widget"
	"wox/util/shell"
)

// Exercise the same General entry, form dependencies and variable selection as the live editor.
func TestDefaultAppsEditor(t *testing.T) {
	a := New(false, nil)
	t.Cleanup(a.cancel)
	a.settingsWindow.open = true
	form := newGeneralQuerySettingsForm(settingsData{})
	a.generalSettings.SetForm(&form)
	for i, item := range settingItemsForSnapshot(a.settingsSnapshot()) {
		if item.key == defaultAppsKey {
			a.settingsWindow.row = i
			a.generalSettings.openOrActivateSetting()
			break
		}
	}
	c := &a.formTables
	a.uiCall = nil
	recorder := &managerSettingsRecorder{}
	a.generalSettings.services = recorder
	state := c.settingsEditor
	if state == nil || !state.definition.defaultApps || len(state.rowForm.definitions) != 1 {
		t.Fatal("expected system default with custom controls hidden")
	}
	if state.rowForm.definitions[0].Value.Tooltip != "i18n:ui_default_apps_tips" {
		t.Fatal("missing file manager description")
	}
	c.openFormTableRowChoice(0, woxui.Rect{})
	c.chooseFormTableChoice(1)
	a.settingsWindow.pendingSaves.Wait()
	if recorder.key != "" {
		t.Fatal("incomplete custom mode was saved")
	}
	if len(state.rowForm.definitions) != 4 {
		t.Fatal("missing custom controls")
	}
	if state.rowForm.definitions[0].Value.Tooltip != "i18n:ui_default_apps_tips" {
		t.Fatal("custom mode replaced file manager description")
	}
	c.hotkeySettings().SetAppCandidates([]ignoredHotkeyApp{{Name: "Example Files", Path: "/example", Identity: "example"}})
	c.hotkeySettings().SetAppsLoaded(true)
	c.openFormTableAppPicker(1)
	c.chooseFormTableAppCandidate(ignoredHotkeyApp{Name: "Example Files", Path: "/example", Identity: "example"})
	a.settingsWindow.pendingSaves.Wait()
	if saved := a.generalSettings.Data().FileManager; !saved.Custom || saved.Path != "/example" {
		t.Fatalf("app selection not saved: %+v", saved)
	}
	c.focusFormTableRowField(3)
	c.setFormTableRowText(3, "/select={")
	if state.queryVariable == nil {
		t.Fatal("missing variable menu")
	}
	c.chooseFormTableQueryVariable(0)
	draft := fileManagerDraft(state)
	if !draft.Custom || draft.Path != "/example" || draft.RevealArgs != "/select="+shell.ManagerPath {
		t.Fatalf("draft = %+v", draft)
	}
	for _, scale := range []float32{.9, 1, 1.1, 1.2} {
		s := a.settingsSnapshot()
		s.palette.DensityScale = scale
		host := widget.NewHost(func(frame woxui.FrameInfo) widget.Widget {
			return a.defaultAppsPage(s, frame.Size.Width, frame.Size.Height, frame.Scale)
		})
		host.AttachServices(formTableHostServices{})
		for _, dpi := range []float32{1, 1.5, 2} {
			host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 650, Height: 600}, PixelSize: woxui.PixelSize{Width: int(650 * dpi), Height: int(600 * dpi)}, Scale: dpi})
			for _, id := range []widget.Key{"form-table-row-field-2", "form-table-row-field-3"} {
				input, found := host.BoundsForKey(id)
				help, ok := host.BoundsForKey(id + "-help")
				if !found || !ok || input.X != help.X || help.Y < input.Y+input.Height || help.Height <= 0 {
					t.Fatalf("%s input %+v help %+v", id, input, help)
				}
			}
			var right float32
			for _, key := range []widget.Key{"form-table-row-field-0", "form-table-row-field-1-browse", "form-table-row-field-2-action", "form-table-row-field-3-action"} {
				b, ok := host.BoundsForKey(key)
				if !ok || b.Width <= 0 {
					t.Fatalf("missing %s", key)
				}
				if right != 0 && b.X+b.Width != right {
					t.Errorf("%s right edge %g, expected %g", key, b.X+b.Width, right)
				}
				right = b.X + b.Width
			}
		}
		for _, key := range []widget.Key{"form-table-row-2", "form-table-row-3"} {
			if bounds, ok := host.BoundsForKey(key); !ok || bounds.Width <= 0 || bounds.X+bounds.Width > 650 {
				t.Errorf("field %s bounds %+v", key, bounds)
			}
		}
		host.Dispose()
	}
	c.cancelFormTableRowEdit()
	a.settingsWindow.pendingSaves.Wait()
	if c.settingsEditor != nil || a.generalSettings.Data().FileManager != draft {
		t.Fatal("back must save edits")
	}
}

// The settings helper sends one local preference to Core and reopens the saved draft.
type managerSettingsRecorder struct {
	generalSettingServices
	key, value string
	wait       <-chan struct{}
}

func (r *managerSettingsRecorder) UpdateGeneralSetting(_ context.Context, _, key, value string) error {
	if r.wait != nil {
		<-r.wait
	}
	r.key, r.value = key, value
	return nil
}

func TestDefaultAppsSave(t *testing.T) {
	a := New(false, nil)
	t.Cleanup(a.cancel)
	a.uiCall = nil
	a.settingsWindow.open = true
	form := newGeneralQuerySettingsForm(settingsData{})
	a.generalSettings.SetForm(&form)
	recorder := &managerSettingsRecorder{}
	a.generalSettings.services = recorder
	want := shell.FileManager{Custom: true, Name: "Example", Path: "/example", Identity: "example", OpenArgs: shell.ManagerPath, RevealArgs: "--select " + shell.ManagerName}
	initial := want
	initial.OpenArgs = ""
	a.generalSettings.Update(func(data *settingsData) { data.FileManager = initial })
	a.openDefaultApps()
	a.formTables.focusFormTableRowField(2)
	a.formTables.setFormTableRowText(2, want.OpenArgs)
	a.formTables.moveFormTableRowFocus(1)
	a.settingsWindow.pendingSaves.Wait()
	var got shell.FileManager
	if err := json.Unmarshal([]byte(recorder.value), &got); err != nil || recorder.key != "FileManager" || got != want || a.formTables.settingsEditor == nil {
		t.Fatalf("saved %s: %+v (%v)", recorder.key, got, err)
	}
	a.formTables.cancelFormTableRowEdit()
	a.openDefaultApps()
	if draft := fileManagerDraft(a.formTables.settingsEditor); draft != want {
		t.Fatalf("reopened draft: %+v", draft)
	}
}

// Navigate using the rendered buttons so a dropdown cannot silently replace the General entry.
func TestDefaultAppsPageNavigation(t *testing.T) {
	a := New(false, nil)
	t.Cleanup(a.cancel)
	a.uiCall = nil
	a.settingsWindow.open = true
	form := newGeneralQuerySettingsForm(settingsData{})
	a.generalSettings.SetForm(&form)
	frame := woxui.FrameInfo{Size: woxui.Size{Width: 880, Height: 1200}, PixelSize: woxui.PixelSize{Width: 880, Height: 1200}, Scale: 1}
	host := widget.NewHost(func(f woxui.FrameInfo) widget.Widget {
		s := a.settingsSnapshot()
		if s.tableEditor != nil {
			return a.defaultAppsPage(s, f.Size.Width, f.Size.Height, f.Scale)
		}
		return a.buildSettingsPage(s, settingItemsForSnapshot(s), f.Size.Width, f.Size.Height, f.Scale)
	})
	defer host.Dispose()
	host.AttachServices(formTableHostServices{})
	for _, key := range []widget.Key{"default-apps-manage", "default-apps-back"} {
		host.Frame(&woxui.DisplayList{}, frame)
		if _, ok := host.BoundsForKey("default-apps-save"); ok {
			t.Fatal("unexpected save button")
		}
		if !host.RequestFocus(key) || !host.Key(woxui.KeyEvent{Key: woxui.KeyEnter, Down: true}) {
			t.Fatalf("could not activate %s", key)
		}
	}
	if a.formTables.settingsEditor != nil || a.settingsWindow.tab != "general" {
		t.Fatal("back did not return to General")
	}
}

// A settings reload must leave the active text buffer and navigation intact.
func TestDefaultAppsReloadWhileEditing(t *testing.T) {
	a := New(false, nil)
	t.Cleanup(a.cancel)
	a.uiCall = nil
	// The read fixture is a fixed snapshot. Do not broadcast saves back to it.
	a.windows = nil
	a.settingsWindow.open = true
	service := &settingsReloadServices{}
	service.data.FileManager = shell.FileManager{Custom: true, Path: "/example", Name: "Example", Identity: "example"}
	a.services = service
	a.generalSettings.services = &managerSettingsRecorder{}
	if err := a.reloadSettings(); err != nil {
		t.Fatal(err)
	}
	a.openDefaultApps()
	host := widget.NewHost(a.buildSettings)
	defer host.Dispose()
	a.settingsWindow.host = host
	host.AttachServices(formTableHostServices{})
	frame := woxui.FrameInfo{Size: woxui.Size{Width: 1100, Height: 1200}, PixelSize: woxui.PixelSize{Width: 1100, Height: 1200}, Scale: 1, WindowFocused: true}
	draw := func() { host.Frame(&woxui.DisplayList{}, frame) }
	draw()
	const field = "form-table-row-field-1"
	if !host.RequestFocus(field) {
		t.Fatal("cannot focus app path")
	}
	draw()
	input := a.formTables.settingsEditor.rowForm.editor
	input.SetSelection(0, len(input.Text()))
	path := filepath.Join(t.TempDir(), "Draft Manager")
	if !host.TextInput(woxui.TextInputEvent{Kind: woxui.TextInputCommit, Text: path}) {
		t.Fatal("path input rejected")
	}
	service.data.HideOnLostFocus = true
	if err := a.reloadSettings(); err != nil {
		t.Fatal(err)
	}
	draw()
	if !a.generalSettings.Data().HideOnLostFocus || a.settingsSnapshot().tableEditor == nil || host.FocusedKey() != field {
		t.Fatal("settings did not refresh with the default apps page focused")
	}
	if got := a.formTables.settingsEditor.rowForm.editor; got != input || got.Text() != path {
		t.Fatal("refresh replaced the active path edit")
	}
	for _, key := range []widget.Key{"default-apps-back", "default-apps-manage"} {
		if !host.RequestFocus(key) || !host.Key(woxui.KeyEvent{Key: woxui.KeyEnter, Down: true}) {
			t.Fatalf("could not activate %s", key)
		}
		a.settingsWindow.pendingSaves.Wait()
		draw()
	}
	if a.settingsSnapshot().tableEditor == nil {
		t.Fatal("Manage did not reopen the editor")
	}
	if got := fileManagerDraft(a.formTables.settingsEditor).Path; got != path {
		t.Fatalf("reopened path = %q, want %q", got, path)
	}
}

// Hold the first write until the user switches back to system mode and leaves the page.
func TestDefaultAppsRapidChanges(t *testing.T) {
	a := New(false, nil)
	t.Cleanup(a.cancel)
	a.uiCall = nil
	a.settingsWindow.open = true
	form := newGeneralQuerySettingsForm(settingsData{})
	a.generalSettings.SetForm(&form)
	release := make(chan struct{})
	recorder := &managerSettingsRecorder{wait: release}
	a.generalSettings.services = recorder
	a.generalSettings.Update(func(data *settingsData) { data.FileManager = shell.FileManager{Custom: true, Path: "/example"} })
	a.openDefaultApps()
	c := &a.formTables
	c.focusFormTableRowField(2)
	c.setFormTableRowText(2, "--first")
	c.moveFormTableRowFocus(1)
	c.setFormTableRowText(3, "--last")
	c.changeFormTableRowChoice(0, 1)
	c.cancelFormTableRowEdit()
	close(release)
	a.settingsWindow.pendingSaves.Wait()
	var got shell.FileManager
	if err := json.Unmarshal([]byte(recorder.value), &got); err != nil || got.Custom || got.OpenArgs != "--first" || got.RevealArgs != "--last" || a.generalSettings.Data().FileManager != got {
		t.Fatalf("last change lost: %+v (%v)", got, err)
	}
}

// Keep the preview tied to the names passed to the temporary launch.
func TestDefaultAppsTestTooltips(t *testing.T) {
	a := New(false, nil)
	t.Cleanup(a.cancel)
	a.language.translations = map[string]string{"ui_manager_test_open": "Open %s", "ui_manager_test_reveal": "Select %s"}
	for _, tc := range []struct{ key, action, name string }{{"OpenArgs", "Open", "Example Folder"}, {"RevealArgs", "Select", "Example File.txt"}} {
		got := a.formTables.managerTestTooltip(tc.key)
		if !strings.HasPrefix(got, tc.action+" "+tc.name+"\n") || !strings.HasSuffix(got, filepath.Join("Wox File Manager Test …", tc.name)) {
			t.Errorf("%s tooltip = %q", tc.key, got)
		}
	}
}

// Exercise window fallback after the focused search field declines a printable key.
func TestDefaultAppsSettingsSearch(t *testing.T) {
	a := New(false, nil)
	t.Cleanup(a.cancel)
	a.settingsWindow.open = true
	form := newGeneralQuerySettingsForm(settingsData{})
	a.generalSettings.SetForm(&form)
	a.settingsSearch.SetEditor(widget.NewTextEditingController(""))
	a.openDefaultApps()
	host := widget.NewHost(a.buildSettings)
	defer host.Dispose()
	a.settingsWindow.host = host
	host.AttachServices(formTableHostServices{})
	frame := woxui.FrameInfo{Size: woxui.Size{Width: 1100, Height: 720}, PixelSize: woxui.PixelSize{Width: 1100, Height: 720}, Scale: 1, WindowFocused: true}
	host.Frame(&woxui.DisplayList{}, frame)
	if !host.RequestFocus("settings-search-field") || !a.settingsSearch.Focused() {
		t.Fatal("search did not receive focus")
	}
	if a.settingsWindow.onKey(woxui.KeyEvent{Key: "h", Down: true}) {
		t.Fatal("page swallowed search input")
	}
	if !host.TextInput(woxui.TextInputEvent{Kind: woxui.TextInputCommit, Text: "hotkey"}) || !a.settingsSearch.Panel() || a.settingsSearch.Editor().Text() != "hotkey" {
		t.Fatal("search did not open")
	}
	a.settingsSearch.blurSettingsSearch()
	modifier := woxui.KeyModifierControl
	if runtime.GOOS == "darwin" {
		modifier = woxui.KeyModifierMeta
	}
	shortcut := woxui.KeyEvent{Key: "f", Modifiers: modifier, Down: true}
	a.formTables.openFormTableRowChoice(0, woxui.Rect{})
	a.settingsWindow.onKey(shortcut)
	if a.settingsSearch.Focused() || a.formTables.settingsEditor.choicePicker == nil {
		t.Fatal("search stole focus from the mode picker")
	}
	a.settingsWindow.onKey(woxui.KeyEvent{Key: woxui.KeyEscape, Down: true})
	if !a.settingsWindow.onKey(shortcut) || !a.settingsSearch.Focused() {
		t.Fatal("search shortcut did not focus the sidebar")
	}
	if !a.settingsWindow.onKey(woxui.KeyEvent{Key: woxui.KeyEnter, Down: true}) || a.formTables.settingsEditor != nil {
		t.Fatal("search result did not leave default apps")
	}
}

// Exercise path input and picker replacement through the same rendered settings row.
func TestDefaultAppsManualPath(t *testing.T) {
	a := New(false, nil)
	t.Cleanup(a.cancel)
	a.uiCall = nil
	a.settingsWindow.open = true
	form := newGeneralQuerySettingsForm(settingsData{})
	a.generalSettings.SetForm(&form)
	a.generalSettings.services = &managerSettingsRecorder{}
	a.generalSettings.Update(func(data *settingsData) {
		data.FileManager = shell.FileManager{Custom: true, Name: "Example", Identity: "example", Path: "/example"}
	})
	a.openDefaultApps()
	c := &a.formTables
	c.hotkeySettings().SetAppsLoaded(true)
	host := widget.NewHost(a.buildSettings)
	defer host.Dispose()
	a.settingsWindow.host = host
	host.AttachServices(formTableHostServices{})
	frame := woxui.FrameInfo{Size: woxui.Size{Width: 1100, Height: 720}, PixelSize: woxui.PixelSize{Width: 1100, Height: 720}, Scale: 1, WindowFocused: true}
	host.Frame(&woxui.DisplayList{}, frame)
	if !host.RequestFocus("form-table-row-field-1") {
		t.Fatal("cannot focus app path")
	}
	host.Frame(&woxui.DisplayList{}, frame)
	editor := c.settingsEditor.rowForm.editor
	if editor == nil || editor.Text() != "/example" {
		t.Fatal("missing editable app path")
	}
	editor.SetSelection(0, len(editor.Text()))
	path := filepath.Join(t.TempDir(), "Example Manager")
	if !host.TextInput(woxui.TextInputEvent{Kind: woxui.TextInputCommit, Text: path}) {
		t.Fatal("path input rejected")
	}
	host.ClearFocus()
	a.settingsWindow.pendingSaves.Wait()
	if saved := a.generalSettings.Data().FileManager; saved.Path != path || saved.Identity != path || saved.Name != "Example Manager" {
		t.Fatalf("saved manual path: %+v", saved)
	}
	c.cancelFormTableRowEdit()
	a.openDefaultApps()
	if got := fileManagerDraft(c.settingsEditor); got.Path != path {
		t.Fatalf("reopened: %+v", got)
	}
	host.Frame(&woxui.DisplayList{}, frame)
	if !host.RequestFocus("form-table-row-field-1-browse") || !host.Key(woxui.KeyEvent{Key: woxui.KeyEnter, Down: true}) || c.settingsEditor.appPicker == nil || c.settingsEditor.appPicker.current.Path != path {
		t.Fatal("picker lost manual path")
	}
	c.chooseFormTableAppCandidate(ignoredHotkeyApp{Name: "Other", Identity: "other", Path: "/other"})
	a.settingsWindow.pendingSaves.Wait()
	if saved := a.generalSettings.Data().FileManager; saved.Path != "/other" || saved.Identity != "other" || c.settingsEditor.rowForm.values["App"] != "/other" {
		t.Fatalf("picker did not replace path: %+v", saved)
	}
}
