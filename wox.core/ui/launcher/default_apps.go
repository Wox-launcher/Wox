package launcher

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"wox/common"
	"wox/ui/launcher/component"
	"wox/ui/launcher/view"
	woxui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/util"
	"wox/util/shell"
)

const (
	defaultAppsKey    = "DefaultApps"
	managerTestPrefix = "Wox File Manager Test "
	managerTestFile   = "Example File.txt"
	managerTestFolder = "Example Folder"
)

var fileManagerVariables = []queryHotkeyVariable{
	{shell.ManagerPath, "i18n:ui_manager_path", "i18n:ui_manager_path_tip", "document"},
	{shell.ManagerParent, "i18n:ui_manager_parent", "i18n:ui_manager_parent_tip", "folder-open"},
	{shell.ManagerName, "i18n:ui_query_hotkeys_name", "i18n:ui_manager_name_tip", "edit"},
}

// Reuse the row editor's app picker, IME, keyboard handling and variable chips on a General subpage.
func (a *App) openDefaultApps() {
	if a.settingsWindow.saving || a.formTables.settingsEditor != nil {
		return
	}
	m := a.generalSettings.Data().FileManager
	if pending := a.generalSettings.pendingManager; pending != nil {
		m = *pending
	}
	mode := "system"
	if m.Custom {
		mode = "custom"
	}
	custom := formTableColumnVisibleWhen{Key: "Mode", Values: []string{"custom"}}
	definition := formDefinition{defaultApps: true, Type: "table", Value: formDefinitionValue{Key: defaultAppsKey, Columns: []formTableColumn{
		{Type: "select", Key: "Mode", Label: "i18n:ui_file_manager", Tooltip: "i18n:ui_default_apps_tips", SelectOptions: []formOption{{Value: "system", Label: "i18n:ui_app_font_family_system_default"}, {Value: "custom", Label: "i18n:ui_navigation_bindings_custom"}}},
		{Type: "filePath", Key: "App", Label: "i18n:ui_hotkey_ignore_apps_app", VisibleWhen: custom},
		{Type: "queryVariable", Key: "OpenArgs", Label: "i18n:ui_manager_open", Tooltip: "i18n:ui_manager_help", QueryVariableKind: defaultAppsKey, VisibleWhen: custom},
		{Type: "queryVariable", Key: "RevealArgs", Label: "i18n:ui_manager_reveal", Tooltip: "i18n:ui_manager_help", QueryVariableKind: defaultAppsKey, VisibleWhen: custom},
	}}}
	selected := ignoredHotkeyApp{Name: m.Name, Path: m.Path, Identity: m.Identity}
	if m.Path != "" {
		selected.Icon = fromCoreImage(common.NewWoxImageFileIcon(m.Path))
	}
	fields, _ := formTableRowFields(definition, map[string]any{"Mode": mode, "App": m.Path, "OpenArgs": m.OpenArgs, "RevealArgs": m.RevealArgs})
	a.formTables.settingsEditor = &formTableEditorState{target: a.generalSettings.Form(), definition: definition, managerApp: selected, autoSave: a.saveDefaultApps, rowEditorOnly: true, rowForm: &fields, deletePending: -1}
	a.updateSettingsTextInput(false)
	a.settingsWindow.invalidateSettingsWindow()
}

// Keep picker anchors in window coordinates while the editor occupies just the content pane.
func (a *App) defaultAppsPage(s settingsSnapshot, width, height, scale float32) widget.Widget {
	editor := s.tableEditor
	palette := s.palette
	contentWidth := view.SettingsPageContentWidth(width)
	c := &a.formTables
	header := view.SettingsSubpageHeader(palette, "default-apps-back", a.language.translate("i18n:ui_back"), a.language.translate("i18n:ui_default_apps"), c.cancelFormTableRowEdit, nil)
	callbacks := formFieldCallbacks{settingsLayout: true, imageScale: scale, focus: c.focusFormTableRowField, change: c.changeFormTableRowChoice, setText: c.setFormTableRowText, onKey: c.onFormTableKey, openChoice: c.openFormTableRowChoice, pickPath: c.openFormTableAppPicker}
	fields := editor.rowForm
	var rows []widget.Widget
	var keepVisible widget.Key
	for i, field := range fields.definitions {
		key := widget.Key(fmt.Sprintf("form-table-row-%d", i))
		if fields.focused == i {
			keepVisible = key
		}
		indent := float32(0)
		if field.Value.Key != "Mode" {
			indent = palette.Scaled(component.SettingsNestedIndent)
		}
		row := c.buildFormTableRowField(*fields, callbacks, palette, i, field, contentWidth-indent, 0, "")
		if indent > 0 {
			row = widget.Container{Width: contentWidth, Padding: widget.Insets{Left: indent}, Child: row}
		}
		rows = append(rows, widget.Keyed{Key: key, Child: row})
	}
	if editor.status != "" {
		rows = append(rows, widget.TextBlock{Value: editor.status, Width: contentWidth, Color: palette.Error, Style: woxui.TextStyle{Size: palette.Scaled(component.SettingsHelpFontSize)}})
	}
	return view.SettingsPage(view.SettingsPageProps{ID: "default-apps", Width: width, Height: height, Theme: palette, SeparateSections: true, KeepVisibleKey: keepVisible, Children: []widget.Widget{header, widget.Flex{Axis: widget.Vertical, Children: rows}}})
}

// Keep catalog metadata only while the editable path still identifies the selected application.
func (state *formTableEditorState) fileManagerApp() ignoredHotkeyApp {
	path := state.rowForm.values["App"]
	if path == state.managerApp.Path {
		return state.managerApp
	}
	if path == "" {
		return ignoredHotkeyApp{}
	}
	return ignoredHotkeyApp{Path: path, Name: filepath.Base(path), Identity: path}
}

// Autosave and Test read the active edit buffer, including changes that have not lost focus.
func fileManagerDraft(state *formTableEditorState) shell.FileManager {
	syncFormFieldsEditorLocked(state.rowForm)
	values := state.rowForm.values
	app := state.fileManagerApp()
	return shell.FileManager{Custom: values["Mode"] == "custom", Path: app.Path, Name: app.Name, Identity: app.Identity, OpenArgs: values["OpenArgs"], RevealArgs: values["RevealArgs"]}
}

// Keep one writer per settings window. Edits made during a write replace the queued snapshot.
func (a *App) saveDefaultApps(state *formTableEditorState) {
	manager := fileManagerDraft(state)
	if manager.Custom && manager.Path == "" {
		return
	}
	general := a.generalSettings
	if general.pendingManager != nil {
		general.pendingManager = &manager
		return
	}
	if manager == general.Data().FileManager {
		return
	}
	general.pendingManager = &manager
	a.settingsWindow.runSave(a.lifecycleCtx, "save default apps", func() {
		current := manager
		for {
			data, err := json.Marshal(current)
			if err == nil {
				err = general.writeGeneralSetting("FileManager", string(data))
			}
			if err == nil {
				a.publishSettingsChanged("FileManager")
			}
			more := false
			if a.runOnUI("finish saving default apps", func() {
				if err == nil {
					general.Update(func(data *settingsData) { data.FileManager = current })
				}
				if next := *general.pendingManager; next != current {
					current = next
					more = true
					return
				}
				general.pendingManager = nil
				if editor := a.formTables.settingsEditor; err != nil && editor != nil && editor.definition.defaultApps && fileManagerDraft(editor) == current {
					editor.status = err.Error()
					a.settingsWindow.invalidateSettingsWindow()
				}
			}) != nil || !more {
				return
			}
		}
	})
}

// The random directory suffix is only known after the user clicks Test.
func (c *formTableController) managerTestTooltip(key string) string {
	message, name := "i18n:ui_manager_test_open", managerTestFolder
	if key == "RevealArgs" {
		message, name = "i18n:ui_manager_test_reveal", managerTestFile
	}
	return strings.ReplaceAll(c.language.translate(message), "%s", name) + "\n" + filepath.Join("…", managerTestPrefix+"…", name)
}

// Run without the system fallback so a broken configuration is visible during testing.
func (c *formTableController) testFileManager(key string) {
	state := c.settingsEditor
	if state == nil || !state.definition.defaultApps {
		return
	}
	m := fileManagerDraft(state)
	state.status = ""
	action := shell.OpenDirectory
	if key == "RevealArgs" {
		action = shell.RevealItem
	}
	util.Go(c.lifecycleCtx, "test file manager", func() {
		err := testManagerLaunch(c.lifecycleCtx, m, action)
		_ = c.runOnUI("file manager test result", func() {
			if state != c.settingsEditor {
				return
			}
			if err != nil {
				state.status = c.language.translate("i18n:ui_file_manager_invalid")
			}
			c.invalidateFormTableWindow()
		})
	})
}

// Give the user time to inspect the selection. Never remove files they add to the test folder.
func testManagerLaunch(ctx context.Context, m shell.FileManager, action shell.FileManagerAction) error {
	root, err := os.MkdirTemp("", managerTestPrefix)
	if err != nil {
		return err
	}
	file := filepath.Join(root, managerTestFile)
	folder := filepath.Join(root, managerTestFolder)
	cleanup := func() { _ = os.Remove(file); _ = os.Remove(folder); _ = os.Remove(root) }
	if err = os.Mkdir(folder, 0700); err == nil {
		err = os.WriteFile(file, nil, 0600)
	}
	target := folder
	if action == shell.RevealItem {
		target = file
	}
	if err == nil {
		err = m.Launch(action, target)
	}
	if err != nil {
		cleanup()
		return err
	}
	timer := time.AfterFunc(10*time.Minute, cleanup)
	context.AfterFunc(ctx, func() {
		if timer.Stop() {
			cleanup()
		}
	})
	return nil
}

// The native picker also covers portable applications outside the indexed catalog.
func (c *formTableController) browseFileManager() {
	window := c.formTableNativeWindow()
	if window == nil {
		return
	}
	path, err := window.PickFile(woxui.FileDialogOptions{})
	if err != nil || path == "" {
		return
	}
	c.chooseFormTableAppCandidate(ignoredHotkeyApp{Name: filepath.Base(path), Identity: path, Path: path, Icon: fromCoreImage(common.NewWoxImageFileIcon(path))})
}
