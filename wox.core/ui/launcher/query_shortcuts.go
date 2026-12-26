package launcher

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"wox/common/icons"
	"wox/plugin"
	"wox/setting"
	"wox/ui/contract"
	launcherview "wox/ui/launcher/view"
	woxwidget "wox/ui/widget"
	"wox/util"
)

// Each row owns a stable recorder target when other suggestions are dismissed.
type shortcutDraft struct {
	item         plugin.QueryHotkeyRecommendation
	form         formFieldsState
	errorMessage string
}

type shortcutSuggestions struct {
	drafts   []*shortcutDraft
	busy     bool
	preview  bool
	disabled bool
	revision uint64
}

// Keep preview rows in the launcher so they never enter usage history or hotkey registration.
func previewQueryShortcuts(t func(string) string) []plugin.QueryHotkeyRecommendation {
	clipboard := t("i18n:plugin_clipboard_plugin_name")
	return []plugin.QueryHotkeyRecommendation{
		{Entrance: setting.QueryEntrance{PluginID: "debug-clipboard"}, Icon: icons.Get(icons.PluginClipboard), Name: clipboard, Query: "cb ", Hotkey: "Ctrl+Alt+C"},
		{Entrance: setting.QueryEntrance{PluginID: "debug-emoji"}, Icon: icons.Get(icons.PluginEmoji), Name: t("i18n:plugin_emoji_plugin_name"), Query: "emoji ", Hotkey: "Ctrl+Alt+E"},
		{Entrance: setting.QueryEntrance{PluginID: "debug-clipboard", Command: "fav"}, Icon: icons.Get(icons.PluginClipboard), Name: clipboard + " · " + t("i18n:plugin_clipboard_command_fav_description"), Query: "cb fav ", Hotkey: "Ctrl+Alt+F"},
	}
}

func (c *hotkeySettingsController) ownsShortcut(target *formFieldsState) bool {
	return slices.ContainsFunc(c.shortcuts.drafts, func(d *shortcutDraft) bool { return &d.form == target })
}

// Probe system shortcuts off the UI thread. Late responses cannot repopulate a closed page.
func (c *hotkeySettingsController) loadShortcuts(data settingsData) {
	service, ok := c.services.(contract.QueryShortcutServices)
	if !ok || !c.settings.open || c.settings.tab != "hotkey" {
		return
	}
	if rec := c.hotkeyRecording.Recording(); rec != nil && c.ownsShortcut(rec.target) {
		c.hotkeyRecording.stopHotkeyRecording()
	}
	c.shortcuts = shortcutSuggestions{revision: c.shortcuts.revision + 1, preview: c.deps.IsDev && data.DebugQueryShortcuts}
	if c.shortcuts.preview {
		c.showShortcuts(previewQueryShortcuts(c.deps.Translate))
		return
	}
	if data.DisableQueryHotkeySuggestions {
		c.shortcuts.disabled = true
		return
	}
	revision := c.shortcuts.revision
	ctx := c.hotkeyRecording.lifecycleCtx
	util.Go(ctx, "load query shortcuts", func() {
		items := service.QueryShortcuts(ctx)
		c.deps.OnUI("show query shortcuts", func() {
			if c.shortcuts.revision != revision || !c.settings.open || c.settings.tab != "hotkey" {
				return
			}
			c.showShortcuts(items)
		})
	})
}

// Both real and preview rows use the same editable recorder state.
func (c *hotkeySettingsController) showShortcuts(items []plugin.QueryHotkeyRecommendation) {
	for _, item := range items[:min(len(items), contract.MaxQueryShortcuts)] {
		form := newFormFieldsState([]formDefinition{{Type: "hotkey", Value: formDefinitionValue{Key: "Hotkey", HotkeyScope: "global"}}}, map[string]string{"Hotkey": item.Hotkey}, true)
		c.shortcuts.drafts = append(c.shortcuts.drafts, &shortcutDraft{item: item, form: form})
	}
	c.settings.invalidateSettingsWindow()
}

// Persist only the explicit Add or Dismiss action. Editing never registers a shortcut.
func (c *hotkeySettingsController) saveShortcut(d *shortcutDraft, dismiss bool) {
	svc, ok := c.services.(contract.QueryShortcutServices)
	if !ok || c.settings.saving || c.shortcuts.busy || !c.ownsShortcut(&d.form) {
		return
	}
	if !dismiss && c.hotkeyRecording.hotkeyRecordingBlocksSave(&d.form, false) {
		return
	}
	c.hotkeyRecording.stopHotkeyRecording()
	if c.shortcuts.preview {
		c.shortcuts.drafts = slices.DeleteFunc(c.shortcuts.drafts, func(row *shortcutDraft) bool { return row == d })
		c.settings.invalidateSettingsWindow()
		return
	}
	item := d.item
	item.Hotkey = d.form.values["Hotkey"]
	c.shortcuts.busy = true
	c.settings.saving = true
	c.settings.invalidateSettingsWindow()
	ctx := c.hotkeyRecording.lifecycleCtx
	util.Go(ctx, "save query shortcut", func() {
		var saved []setting.QueryHotkey
		var err error
		if dismiss {
			err = svc.DismissQueryShortcut(ctx, item.Entrance)
		} else {
			saved, err = svc.AddQueryShortcut(ctx, item)
		}
		c.deps.OnUI("finish query shortcut", func() {
			c.settings.saving = false
			if err == nil && !dismiss {
				c.applySavedQueryHotkeys(saved)
			}
			if !c.ownsShortcut(&d.form) {
				c.loadShortcuts(c.generalSettings().Data())
				return
			}
			c.shortcuts.busy = false
			if err != nil {
				d.errorMessage = c.deps.Translate("i18n:ui_shortcut_save_failed")
			} else {
				c.shortcuts.drafts = slices.DeleteFunc(c.shortcuts.drafts, func(row *shortcutDraft) bool {
					return row == d || (!dismiss && strings.EqualFold(row.form.values["Hotkey"], item.Hotkey))
				})
			}
			c.settings.invalidateSettingsWindow()
		})
	})
}

// A global opt-out leaves individual dismissals intact. Preview actions never change the real preference.
func (c *hotkeySettingsController) setShortcutSuggestionsDisabled(disabled bool) {
	if c.shortcuts.disabled == disabled || c.settings.saving || c.shortcuts.busy || !c.settings.open || c.settings.tab != "hotkey" {
		return
	}
	if rec := c.hotkeyRecording.Recording(); rec != nil && c.ownsShortcut(rec.target) {
		c.hotkeyRecording.stopHotkeyRecording()
	}
	if c.shortcuts.preview {
		c.shortcuts.disabled = disabled
		if disabled {
			c.shortcuts.drafts = nil
			c.settings.invalidateSettingsWindow()
		} else {
			c.showShortcuts(previewQueryShortcuts(c.deps.Translate))
		}
		return
	}
	c.generalSettings().startGeneralSettingSave("save hotkey suggestion preference", settingItem{key: "DisableQueryHotkeySuggestions"}, settingChoice{value: strconv.FormatBool(disabled)})
	c.settings.invalidateSettingsWindow()
}

// Materialize the visible recorder presentations on the settings UI thread.
func (a *App) shortcutHint(snapshot settingsSnapshot, width, scale float32) woxwidget.Widget {
	c := a.hotkeySettings
	state := c.shortcuts
	if len(state.drafts) == 0 {
		return nil
	}
	t := a.language.translate
	theme := snapshot.palette
	title := t("i18n:ui_shortcut_suggestions")
	if state.preview {
		title += " · " + t("i18n:ui_debug")
	}
	icon := a.imageForTint(fromCoreImage(icons.Get(icons.ControlLightbulb)), &theme.HintIcon, physicalImageSize(int(theme.Scaled(18)), scale))
	closeIcon := a.imageForTint(fromCoreImage(icons.Get(icons.ControlClose)), &theme.TextSecondary, physicalImageSize(int(theme.Scaled(16)), scale))
	rows := make([]launcherview.QueryShortcutProps, 0, len(state.drafts))
	for _, d := range state.drafts {
		id := fmt.Sprintf("shortcut-%s-%s", d.item.Entrance.PluginID, d.item.Entrance.Command)
		presentation := a.hotkeyRecording.hotkeyRecordingFieldStatus(id, 0)
		value := d.form.values["Hotkey"]
		status := d.errorMessage
		if presentation.Active {
			value = presentation.Value
			if presentation.Error {
				status = presentation.Status
			}
		}
		record := func() {
			if !c.ownsShortcut(&d.form) || c.shortcuts.busy {
				return
			}
			c.SetFocused(false)
			d.errorMessage = ""
			// Use the query hotkey editor's default kinds, including Caps Lock combinations.
			c.hotkeyRecording.startHotkeyRecording(id, &d.form, 0, "", nil, nil)
		}
		rows = append(rows, launcherview.QueryShortcutProps{
			ID: id, Label: d.item.Name, Query: strings.TrimSpace(d.item.Query), Window: a.settingsWindow.settingsNativeWindow(),
			Labels: formatHotkeyLabels(value), Recording: presentation.Active, Status: status, Hint: t("i18n:ui_hotkey_recording"), Busy: state.busy || snapshot.saving,
			AddLabel: t("i18n:ui_add"), DismissLabel: t("i18n:ui_shortcut_dismiss"), CloseIcon: closeIcon,
			Icon:    a.imageForTint(fromCoreImage(d.item.Icon), nil, physicalImageSize(int(theme.Scaled(18)), scale)),
			Blocked: c.hotkeyRecording.hotkeyRecordingBlocksSave(&d.form, false),
			Record:  record, Blur: func() {
				if r := c.hotkeyRecording.Recording(); r != nil && r.target == &d.form {
					c.hotkeyRecording.stopHotkeyRecording()
				}
			},
			Add: func() { c.saveShortcut(d, false) }, Dismiss: func() { c.saveShortcut(d, true) },
		})
	}
	return launcherview.QueryShortcutHint(launcherview.QueryShortcutHintProps{
		Title: title, Icon: icon, Width: width, Theme: theme, Rows: rows,
		DisableLabel: t("i18n:ui_shortcut_disable"), Busy: state.busy || snapshot.saving,
		Disable: func() { c.setShortcutSuggestionsDisabled(true) },
	})
}

// Keep both the settings snapshot and the existing table form current after a single-entry edit.
func (c *hotkeySettingsController) applySavedQueryHotkeys(saved []setting.QueryHotkey) {
	raw := settingsRowsJSON(saved)
	c.applyHotkeySettingsRawLocked("QueryHotkeys", raw)
	if c.form != nil {
		c.form.values["QueryHotkeys"] = raw
	}
}
