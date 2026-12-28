package launcher

import (
	"fmt"
	"slices"
	"strings"
	"wox/plugin"
	"wox/setting"
	"wox/ui/contract"
	woxcomponent "wox/ui/launcher/component"
	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
	"wox/util/diagnostic"
)

const pluginHotkeyTableKey = "PluginQueryHotkey"

// loadPluginHotkeys resolves live routing in Core, never in the isolated Settings process.
func (c *pluginSettingsController) loadPluginHotkeys() {
	service, ok := c.services.(contract.PluginQueryHotkeyServices)
	form := c.Form()
	if !ok || form == nil || c.PluginsStore() {
		return
	}
	form.hotkeyRequest++
	revision, id := form.hotkeyRequest, form.pluginID
	util.Go(c.lifecycleCtx, "load plugin shortcuts", func() {
		targets, err := service.ListPluginQueryHotkeys(c.lifecycleCtx, id)
		if err != nil {
			util.GetLogger().Warn(c.lifecycleCtx, "load plugin shortcuts: "+diagnostic.ErrorKind(err))
			return
		}
		_ = c.runOnUI("display plugin shortcuts", func() {
			if form != c.Form() || revision != form.hotkeyRequest {
				return
			}
			form.hotkeyTargets = targets
			c.settings.invalidateSettingsWindow()
		})
	})
}

// addPluginHotkeyColumn joins by the source keyword or command, independent of table sort order.
func (c *pluginSettingsController) addPluginHotkeyColumn(table *launcherview.FormTableFieldProps, form *pluginSettingsFormSnapshot, names []string, commands bool) {
	if form == nil || len(form.hotkeyTargets) == 0 {
		return
	}
	targets := make(map[string]plugin.PluginHotkeyTarget)
	for _, target := range form.hotkeyTargets {
		key := target.Keyword
		if commands {
			key = target.Command
		}
		if key != "" {
			targets[key] = target
		}
	}
	if len(targets) == 0 {
		return
	}
	theme := table.Theme
	width := max(theme.Scaled(158), min(theme.Scaled(310), table.Width*0.32))
	if commands {
		table.Columns[0].Width, width = pluginCommandColumnWidths(table, names, targets)
	}
	hint := c.language.translate("i18n:ui_plugin_hotkey_column_hint")
	if strings.Count(hint, "%s") == 2 {
		hint = fmt.Sprintf(hint, c.language.translate("i18n:ui_hotkeys"), c.language.translate("i18n:ui_query_hotkeys"))
	} else {
		hint = c.language.translate("i18n:ui_query_hotkeys_hotkey_tooltip")
	}
	column := launcherview.FormTableColumn{Label: c.language.translate("i18n:ui_query_hotkeys_hotkey"), HeaderHint: hint, Width: width}
	contentWidth := column.ContentWidth()
	table.Columns = append(table.Columns, column)
	for i := range table.Rows {
		row := &table.Rows[i]
		target, ok := targets[names[i]]
		cell := launcherview.FormTableCell{}
		if ok {
			group := woxwidget.Wrap{Gap: theme.Scaled(8), RunGap: theme.Scaled(6)}
			id := fmt.Sprintf("%s-hotkey-%d", table.ID, row.Index)
			for _, binding := range target.Bindings {
				original := binding
				labels := formatHotkeyLabels(binding.Value.Hotkey)
				label := woxcomponent.HotkeyDisplayText(labels)
				palette := theme
				if binding.Value.Disabled {
					palette.Text = theme.TextSecondary
					label += " · " + c.language.translate("i18n:ui_disabled")
				}
				keys, keyWidth := woxcomponent.WoxSettingsHotkey(labels, palette, table.Window)
				if binding.Value.Disabled || keyWidth > contentWidth {
					keys = woxwidget.TextBlock{Value: label, Width: contentWidth, ShrinkWrap: true, Style: woxui.TextStyle{Size: theme.Scaled(12)}, Color: palette.Text}
				}
				group.Children = append(group.Children, pluginHotkeyButton(fmt.Sprintf("%s-%d", id, binding.Index), label, keys, theme, func() { c.openPluginHotkey(form.pluginID, target, &original) }))
			}
			addLabel := c.language.translate("i18n:ui_plugin_set_hotkey")
			style := woxui.TextStyle{Size: theme.Scaled(13), Weight: woxui.FontWeightMedium}
			var add woxwidget.Widget = woxwidget.TextBlock{Value: addLabel, Width: contentWidth, ShrinkWrap: true, Style: style, Color: theme.TextSecondary}
			if len(target.Bindings) > 0 {
				add = woxwidget.Align{Width: theme.Scaled(24), Height: theme.Scaled(22), Horizontal: 0.5, Vertical: 0.5, Child: woxwidget.Text{Value: "+", Style: style, Color: theme.TextSecondary}}
			}
			group.Children = append(group.Children, pluginHotkeyButton(id+"-add", addLabel, add, theme, func() { c.openPluginHotkey(form.pluginID, target, nil) }))
			cell.Child = group
			row.MinHeight = woxwidget.MeasureStateless(table.Window, group, contentWidth).Height + theme.Scaled(10)
		}
		row.Cells = append(row.Cells, cell)
	}
}

// Fit Name and Hotkey to their contents so Description receives the remaining space.
func pluginCommandColumnWidths(table *launcherview.FormTableFieldProps, names []string, targets map[string]plugin.PluginHotkeyTarget) (float32, float32) {
	column := table.Columns[0]
	padding := column.Width - column.ContentWidth()
	nameWidth := table.Theme.Scaled(72)
	hotkeyWidth := table.Theme.Scaled(96)
	style := woxui.TextStyle{Size: table.Theme.Scaled(woxcomponent.TableBodyFontSize)}
	for _, name := range names {
		if len(targets[name].Bindings) > 0 {
			hotkeyWidth = table.Theme.Scaled(144)
		}
		if table.Window != nil && nameWidth < column.Width {
			metrics, err := table.Window.MeasureText(name, style)
			if err != nil {
				nameWidth = column.Width
				continue
			}
			nameWidth = max(nameWidth, metrics.Size.Width+padding)
		}
	}
	return min(column.Width, nameWidth), hotkeyWidth
}

// pluginHotkeyButton makes each chord a separate keyboard and pointer target.
func pluginHotkeyButton(id, label string, child woxwidget.Widget, theme woxcomponent.ControlTheme, tap func()) woxwidget.Widget {
	return woxwidget.Semantics{AutomationID: id, Role: woxui.AccessibilityRoleButton, Label: label, Actions: []woxui.AccessibilityAction{woxui.AccessibilityActionActivate},
		OnAction: func(action woxui.AccessibilityAction, _ string) error {
			if action == woxui.AccessibilityActionActivate {
				tap()
			}
			return nil
		},
		Child: woxwidget.Focusable{
			Key: woxwidget.Key(id), FocusRingColor: theme.Focus, FocusRingRadius: 4,
			Child: woxcomponent.Hoverable(woxwidget.Key(id+"-hover"), false, func(hovered bool, onHoverAt func(bool, woxui.Rect)) woxwidget.Widget {
				background := woxui.Color{}
				if hovered {
					background = theme.Hover
				}
				return woxwidget.Gesture{
					ID: id, Cursor: woxui.PointerCursorHand, OnTap: tap, OnHoverAt: onHoverAt,
					Child: woxwidget.Container{Color: background, Radius: 4, Padding: woxwidget.Insets{Top: 2, Bottom: 2}, Child: child},
				}
			}),
		},
	}
}

// Keep the query outside the editable fields so opening the dialog still starts the recorder.
func (c *formTableController) pluginHotkeyQueryRow(theme woxcomponent.ControlTheme, query string, width, labelWidth float32) (woxwidget.Widget, float32) {
	const id = "plugin-hotkey-query"
	label := c.language.translate("i18n:ui_query_hotkeys_query")
	hint := c.language.translate("i18n:ui_plugin_hotkey_query_hint")
	labelWidth = min(labelWidth, max(float32(60), width-120))
	valueWidth := max(float32(0), width-labelWidth-10)
	row := woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 10, Children: []woxwidget.Widget{
		woxwidget.TextBlock{Value: label, Width: labelWidth, MinLineHeight: theme.Scaled(22), Style: woxui.TextStyle{Size: theme.Scaled(14), Weight: woxui.FontWeightSemibold}, Color: theme.Text},
		woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 4, Children: []woxwidget.Widget{
			woxwidget.Semantics{
				AutomationID: id, Role: woxui.AccessibilityRoleText, Label: label, Value: query, ReadOnly: true,
				Child: woxwidget.TextBlock{Value: query, Width: valueWidth, MinLineHeight: theme.Scaled(22), Style: woxui.TextStyle{Size: theme.Scaled(14)}, Color: theme.Text},
			},
			woxwidget.Semantics{
				AutomationID: id + "-description", Role: woxui.AccessibilityRoleText, Label: hint,
				Child: launcherview.FormTableRowDescription(hint, valueWidth, theme),
			},
		}},
	}}
	return row, woxwidget.MeasureStateless(c.formTableNativeWindow(), row, width).Height
}

// Keep the translated separator inside the link and the surrounding sentence outside its hit area.
func (c *formTableController) pluginHotkeyManagementHint(theme woxcomponent.ControlTheme) woxwidget.Widget {
	parts := strings.Split(c.language.translate("i18n:ui_plugin_hotkey_management_hint"), "%s")
	if len(parts) != 3 {
		// Older downloaded language packs may not have the hint yet.
		parts = []string{"", " → ", ""}
	}
	path := c.language.translate("i18n:ui_hotkeys") + parts[1] + c.language.translate("i18n:ui_query_hotkeys")
	return woxcomponent.WoxRichText(woxcomponent.RichTextProps{
		Theme: theme, Style: woxui.TextStyle{Size: woxcomponent.SettingsHelpFontSize}, Color: theme.TextSecondary,
		LineHeight: 18, TextAlignmentY: 0.5,
		Runs: []woxcomponent.RichTextRun{
			{Text: parts[0], Color: theme.TextSecondary},
			{ID: "plugin-hotkey-management-link", Text: path, Color: theme.Info, Underline: true, OnPress: c.openPluginHotkeyManagement},
			{Text: parts[2], Color: theme.TextSecondary},
		},
	})
}

// Leave the recorder through the cancel path so a draft can never become a saved binding on navigation.
func (c *formTableController) openPluginHotkeyManagement() {
	editor := c.settingsEditor
	if editor == nil || editor.pluginHotkey == nil || editor.saving {
		return
	}
	c.cancelFormTableRowEdit()
	c.openQueryHotkeys()
}

// openPluginHotkey uses a draft row in the existing settings dialog. It never writes
// shortcut fields into the plugin's editable settings or triggers plugin auto-save.
func (c *pluginSettingsController) openPluginHotkey(pluginID string, target plugin.PluginHotkeyTarget, original *plugin.PluginHotkeyBinding) {
	form := c.Form()
	if form == nil || form.pluginID != pluginID || c.formTables.settingsEditor != nil || c.settings.saving {
		return
	}
	c.SetSearchFocused(false)
	c.stopHotkeyRecording()
	definition := formDefinition{Type: "table", Value: formDefinitionValue{Key: pluginHotkeyTableKey, Title: c.language.translate("i18n:ui_plugin_set_hotkey"), UpdateDialogWidth: 425, Columns: []formTableColumn{
		{Key: "Hotkey", Type: "hotkey", HotkeyScope: "global", Label: "i18n:ui_query_hotkeys_hotkey", Validators: []formValidator{{Type: "not_empty"}}},
		{Key: "IsSilentExecution", Type: "checkbox", Label: "i18n:ui_query_hotkeys_preset_silent", Tooltip: "i18n:ui_plugin_hotkey_silent_hint"},
	}}}
	editor := &formTableEditorState{
		target: &form.formFieldsState, definition: definition, deletePending: -1, rowIndex: -1,
		pluginHotkey: &contract.PluginQueryHotkeyEdit{PluginID: pluginID, Query: target.Query, Original: original},
	}
	index := -1
	if original != nil {
		index = 0
		editor.rows = []map[string]any{{"Hotkey": original.Value.Hotkey, "IsSilentExecution": original.Value.IsSilentExecution, "Disabled": original.Value.Disabled}}
	}
	c.formTables.settingsEditor = editor
	c.formTables.beginFormTableRowEdit(index, true, false)
	c.formTables.finishOpeningFormTable()
	if original == nil {
		c.formTables.recordFormTableRowHotkey(0)
	}
}

// savePluginHotkeyRow intercepts only shortcut drafts and explicit edits to existing
// keyword rows. A delete and a later add must never be inferred to be a rename.
func (c *pluginSettingsController) savePluginHotkeyRow(editor *formTableEditorState) bool {
	service, ok := c.services.(contract.PluginQueryHotkeyServices)
	form := c.Form()
	if !ok || form == nil || editor.target != &form.formFieldsState {
		return false
	}
	var edit contract.PluginQueryHotkeyEdit
	var rename contract.PluginKeywordRename
	var newKeywords []string
	if editor.pluginHotkey != nil {
		edit = *editor.pluginHotkey
		edit.Hotkey = editor.rowForm.values["Hotkey"]
		edit.IsSilentExecution = editor.rowForm.values["IsSilentExecution"] == "true"
	} else {
		if editor.definition.Value.Key != "TriggerKeywords" || editor.rowIndex < 0 {
			return false
		}
		old, _ := editor.rowBase["keyword"].(string)
		keyword := editor.rowForm.values["keyword"]
		if old == keyword || old == "*" || keyword == "*" {
			return false
		}
		keys, err := decodePluginTriggerKeywordRows(form.values["TriggerKeywords"])
		i := slices.Index(keys, old)
		if err != nil || i < 0 {
			editor.status = c.language.translate("i18n:ui_plugin_hotkey_save_failed")
			c.settings.invalidateSettingsWindow()
			return true
		}
		rename = contract.PluginKeywordRename{PluginID: form.pluginID, Keywords: keys, OldKeyword: old, NewKeyword: keyword}
		newKeywords = slices.Clone(keys)
		newKeywords[i] = keyword
	}
	if form.saving || c.settings.saving {
		editor.status = c.language.translate("i18n:ui_plugin_hotkey_save_failed")
		c.settings.invalidateSettingsWindow()
		return true
	}
	c.settings.saving = true
	editor.saving = true
	c.settings.invalidateSettingsWindow()
	c.settings.runSave(c.lifecycleCtx, "save plugin shortcut", func() {
		var saved []setting.QueryHotkey
		var err error
		if newKeywords != nil {
			saved, err = service.RenamePluginTriggerKeyword(c.lifecycleCtx, rename)
		} else {
			saved, err = service.SavePluginQueryHotkey(c.lifecycleCtx, edit)
		}
		_ = c.runOnUI("apply plugin shortcut", func() {
			c.settings.saving = false
			editor.saving = false
			if err != nil {
				editor.status = c.language.translate("i18n:ui_plugin_hotkey_save_failed")
				if err.Error() == "i18n:ui_plugin_hotkey_restore_failed" {
					editor.status = c.language.translate(err.Error())
				}
				util.GetLogger().Warn(c.lifecycleCtx, "save plugin shortcut: "+diagnostic.ErrorKind(err))
			} else {
				c.formTables.hotkeySettings().applySavedQueryHotkeys(saved)
				if newKeywords != nil {
					value := encodePluginTriggerKeywordRows(newKeywords)
					form.values["TriggerKeywords"] = value
					c.reconcilePluginSettingSave(form, rename.PluginID, map[string]string{"TriggerKeywords": value}, map[string]string{"TriggerKeywords": strings.Join(newKeywords, ",")}, nil)
				}
				if c.formTables.settingsEditor == editor {
					c.formTables.closeFormTableEditor()
				}
			}
			c.loadPluginHotkeys()
			c.settings.invalidateSettingsWindow()
		})
	})
	return true
}
