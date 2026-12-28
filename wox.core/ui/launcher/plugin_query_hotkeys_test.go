package launcher

import (
	"context"
	"errors"
	"testing"
	"time"

	"wox/plugin"
	"wox/setting"
	"wox/ui/contract"
	woxcomponent "wox/ui/launcher/component"
	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"

	"github.com/stretchr/testify/require"
)

type pluginHotkeyTestService struct {
	pluginSettingsServices
	targets []plugin.PluginHotkeyTarget
	edit    contract.PluginQueryHotkeyEdit
	rename  contract.PluginKeywordRename
	err     error
}

func (s *pluginHotkeyTestService) ListPluginQueryHotkeys(context.Context, string) ([]plugin.PluginHotkeyTarget, error) {
	return s.targets, nil
}

func (s *pluginHotkeyTestService) SavePluginQueryHotkey(_ context.Context, edit contract.PluginQueryHotkeyEdit) ([]setting.QueryHotkey, error) {
	s.edit = edit
	return []setting.QueryHotkey{{Query: edit.Query, Hotkey: edit.Hotkey, IsSilentExecution: edit.IsSilentExecution}}, s.err
}

func (s *pluginHotkeyTestService) RenamePluginTriggerKeyword(_ context.Context, rename contract.PluginKeywordRename) ([]setting.QueryHotkey, error) {
	s.rename = rename
	return []setting.QueryHotkey{{Query: rename.NewKeyword + " ", Hotkey: "ctrl+u"}}, s.err
}

// Pump UI callbacks explicitly so a completed save and a subsequent list refresh are observable separately.
func pluginHotkeyTestApp(t *testing.T, service *pluginHotkeyTestService) (*App, func()) {
	t.Helper()
	a := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	t.Cleanup(a.cancel)
	a.uiCall = func(callback func()) error { callback(); return nil }
	a.settingsWindow.open = true
	a.settingsWindow.tab = "plugins"
	c := a.pluginSettings
	c.services = service
	callbacks := make(chan func(), 5)
	c.runOnUI = func(_ string, fn func()) error { callbacks <- fn; return nil }
	c.SetPlugins([]pluginSettingsPlugin{{ID: "test", TriggerKeywords: []string{"example"}, Setting: pluginSettingsData{TriggerKeywords: []string{"example"}}}})
	c.SetSelected(0)
	value := encodePluginTriggerKeywordRows([]string{"example"})
	c.SetForm(&pluginSettingsFormState{pluginID: "test", initial: map[string]string{"TriggerKeywords": value}, formFieldsState: newFormFieldsState([]formDefinition{pluginTriggerKeywordDefinition()}, map[string]string{"TriggerKeywords": value}, true)})
	h := newHotkeySettingsForm(settingsData{})
	a.hotkeySettings.SetForm(&h)
	return a, func() {
		t.Helper()
		select {
		case fn := <-callbacks:
			fn()
		case <-time.After(3 * time.Second):
			t.Fatal("missing shortcut callback")
		}
	}
}

// Exercise the controls in a narrow command cell, independently of command sorting and trigger aliases.
func TestPluginHotkeyDialog(t *testing.T) {
	target := plugin.PluginHotkeyTarget{Command: "open", Query: "example open "}
	for i, key := range []string{"ctrl+shift+u", "ctrl+shift+v", "ctrl+shift+w", "ctrl+shift+x"} {
		target.Bindings = append(target.Bindings, plugin.PluginHotkeyBinding{Index: i + 2, Value: setting.QueryHotkey{Query: "other open ", Hotkey: key, Disabled: i == 2, IsSilentExecution: i == 1}})
	}
	service := &pluginHotkeyTestService{targets: []plugin.PluginHotkeyTarget{target}}
	a, pump := pluginHotkeyTestApp(t, service)
	c := a.pluginSettings
	c.loadPluginHotkeys()
	pump()
	recording := -1
	a.formTables.recordFormTableRowHotkey = func(i int) { recording = i }
	var group woxwidget.Wrap
	for _, scale := range []float32{0.9, 1, 1.1, 1.5} {
		table := launcherview.FormTableFieldProps{ID: "test", Width: 340, Columns: []launcherview.FormTableColumn{{Width: 120}, {}}, Theme: woxcomponent.ControlTheme{DensityScale: scale}, Rows: []launcherview.FormTableRow{{Index: 0}, {Index: 1}}}
		c.addPluginHotkeyColumn(&table, c.Snapshot().PluginForm, []string{"close", "open"}, true)
		require.Equal(t, table.Theme.Scaled(144), table.Columns[2].Width)
		require.Nil(t, table.Rows[0].Cells[0].Child)
		group = table.Rows[1].Cells[0].Child.(woxwidget.Wrap)
		require.Len(t, group.Children, 5)
		require.Greater(t, table.Rows[1].MinHeight, table.Theme.Scaled(40))
	}
	activate := func(i int) {
		require.NoError(t, group.Children[i].(woxwidget.Semantics).OnAction(woxui.AccessibilityActionActivate, ""))
	}
	activate(4)
	require.Equal(t, 0, recording)
	editor := a.formTables.settingsEditor
	require.Len(t, editor.rowForm.definitions, 2)
	require.Equal(t, c.language.translate("i18n:ui_plugin_set_hotkey"), editor.definition.Value.Title)
	require.Equal(t, "example open", snapshotFormTableEditorLocked(editor).pluginHotkeyQuery)
	require.NotEqual(t, "true", editor.rowForm.values["IsSilentExecution"])
	a.formTables.cancelFormTableRowEdit()
	require.Nil(t, a.formTables.settingsEditor)
	require.Empty(t, service.edit)
	require.NotContains(t, c.Form().values, pluginHotkeyTableKey)
	activate(1)
	editor = a.formTables.settingsEditor
	require.Equal(t, "other open", snapshotFormTableEditorLocked(editor).pluginHotkeyQuery)
	require.Equal(t, "true", editor.rowForm.values["IsSilentExecution"])
	require.Equal(t, "ctrl+shift+v", editor.rowForm.values["Hotkey"])
	require.True(t, sameQueryHotkeyOwner(contract.HotkeyAvailability{ConflictType: "query"}, editor, &hotkeyRecordingState{idPrefix: "form-table-row", target: editor.rowForm}, "ctrl+shift+v"))
	editor.rowForm.values["Hotkey"] = "ctrl+alt+q"
	service.err = errors.New("conflict")
	a.formTables.saveFormTableRowEdit()
	pump()
	pump()
	require.Same(t, editor, a.formTables.settingsEditor)
	require.NotEmpty(t, editor.status)
	require.Empty(t, a.generalSettings.Data().QueryHotkeys)
	service.err = nil
	a.formTables.saveFormTableRowEdit()
	pump()
	pump()
	require.Nil(t, a.formTables.settingsEditor)
	require.Equal(t, &target.Bindings[1], service.edit.Original)
	require.True(t, service.edit.IsSilentExecution)
	require.Equal(t, "ctrl+alt+q", a.generalSettings.Data().QueryHotkeys[0].Hotkey)
	require.Contains(t, a.hotkeySettings.Form().values["QueryHotkeys"], "ctrl+alt+q")
}

// Only an edit with an original keyword is a rename. Adding or deleting a row stays on the ordinary path.
func TestPluginHotkeyRename(t *testing.T) {
	service := &pluginHotkeyTestService{}
	a, pump := pluginHotkeyTestApp(t, service)
	form := a.pluginSettings.Form()
	a.formTables.openFormTableLocked(&form.formFieldsState, 0)
	editor := a.formTables.settingsEditor
	require.False(t, a.pluginSettings.savePluginHotkeyRow(editor))
	a.formTables.beginFormTableRowEdit(0, true, false)
	a.formTables.setFormTableRowText(0, "changed")
	a.formTables.saveFormTableRowEdit()
	pump()
	pump()
	require.Equal(t, contract.PluginKeywordRename{PluginID: "test", Keywords: []string{"example"}, OldKeyword: "example", NewKeyword: "changed"}, service.rename)
	require.Equal(t, encodePluginTriggerKeywordRows([]string{"changed"}), form.values["TriggerKeywords"])
	require.Equal(t, form.initial["TriggerKeywords"], form.values["TriggerKeywords"])
	require.Equal(t, "changed ", a.generalSettings.Data().QueryHotkeys[0].Query)
	require.Nil(t, a.formTables.settingsEditor)
}

// Following the settings link must leave the draft behind and focus the table, even when the tab was previously scrolled elsewhere.
func TestPluginHotkeyManagementLink(t *testing.T) {
	service := &pluginHotkeyTestService{}
	a, _ := pluginHotkeyTestApp(t, service)
	defer a.settingsWindow.clearFlashLocked()
	a.formTables.recordFormTableRowHotkey = func(int) {}
	a.pluginSettings.openPluginHotkey("test", plugin.PluginHotkeyTarget{Keyword: "example", Query: "example "}, nil)
	editor := a.formTables.settingsEditor
	editor.rowForm.values["Hotkey"] = "ctrl+alt+q"
	before := a.hotkeySettings.Form().values["QueryHotkeys"]
	editor.saving = true
	a.formTables.openPluginHotkeyManagement()
	require.Same(t, editor, a.formTables.settingsEditor)
	require.Equal(t, "plugins", a.settingsWindow.tab)
	editor.saving = false
	a.formTables.openPluginHotkeyManagement()
	require.Nil(t, a.formTables.settingsEditor)
	require.Equal(t, "hotkey", a.settingsWindow.tab)
	require.True(t, a.hotkeySettings.Focused())
	form := a.hotkeySettings.Form()
	require.Equal(t, "QueryHotkeys", form.definitions[form.focused].Value.Key)
	require.Equal(t, before, form.values["QueryHotkeys"])
	require.Empty(t, service.edit)
}

// Check the hover surface through the retained widget tree without opening the editor.
func TestPluginHotkeyButtonHover(t *testing.T) {
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return pluginHotkeyButton("hotkey", "Set hotkey", woxwidget.Container{Width: 70, Height: 18}, settingsPalette(), func() { t.Fatal("hover activated button") })
	})
	host.AttachServices(formTableHostServices{})
	render := func() *woxui.DisplayList {
		list := &woxui.DisplayList{}
		host.Frame(list, woxui.FrameInfo{Size: woxui.Size{Width: 160, Height: 60}, Scale: 1})
		return list
	}
	idle := render()
	bounds, ok := host.BoundsForKey("hotkey")
	require.True(t, ok)
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: woxui.Point{X: 5, Y: 5}})
	require.Greater(t, render().CommandCount(), idle.CommandCount())
	hovered, ok := host.BoundsForKey("hotkey")
	require.True(t, ok)
	require.Equal(t, bounds, hovered)
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: woxui.Point{X: 150, Y: 50}})
	require.NoError(t, idle.Compare(render()))
}

// Short unbound commands should leave most of the data area for their descriptions.
func TestPluginCommandDescriptionWidth(t *testing.T) {
	a, _ := pluginHotkeyTestApp(t, &pluginHotkeyTestService{})
	c := a.pluginSettings
	form := &pluginSettingsFormSnapshot{hotkeyTargets: []plugin.PluginHotkeyTarget{{Command: "open"}}}
	table := launcherview.FormTableFieldProps{
		Width: 542, Theme: settingsPalette(), Columns: []launcherview.FormTableColumn{{Width: 120}, {}},
		Rows: []launcherview.FormTableRow{{Index: 0}},
	}
	c.addPluginHotkeyColumn(&table, form, []string{"open"}, true)
	require.Len(t, table.Columns, 3)
	require.Equal(t, float32(72), table.Columns[0].Width)
	require.Zero(t, table.Columns[1].Width)
	require.Equal(t, float32(96), table.Columns[2].Width)
}
