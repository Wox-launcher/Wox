package launcher

import (
	"crypto/sha256"
	"fmt"
	"math"

	"wox/plugin"
	woxcomponent "wox/ui/launcher/component"
	previewview "wox/ui/launcher/view/preview"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

const (
	requirementFormID     = "requirement-form"
	triggerConflictFormID = "trigger-conflict"
)

func queryFormPreviewKey(result queryResult, preview queryPreview) string {
	return fmt.Sprintf("%s|%s|%x", result.QueryID, result.ID, sha256.Sum256([]byte(preview.PreviewData)))
}

// Drafts survive focus changes. Only the selected editable preview may own launcher shortcuts.
func (a *App) selectedQueryForm(results []queryResult, selected int) plugin.WoxPreviewType {
	if selected < 0 || selected >= len(results) {
		return ""
	}
	kind := results[selected].Preview.PreviewType
	switch kind {
	case plugin.WoxPreviewTypeQueryRequirementSettings:
		if form := a.requirements.requirementForm; form != nil && form.focused >= 0 {
			return kind
		}
	case plugin.WoxPreviewTypeTriggerKeywordConflict:
		if form := a.conflicts.triggerConflict; form != nil && form.focused >= 0 {
			return kind
		}
	}
	return ""
}

// queryFormPreviewHeight measures the same rows at their final logical width. A zero
// image scale reserves icon slots without loading bitmaps during measurement.
func (a *App) queryFormPreviewHeight(result queryResult, palette uiPalette, width, resultLimit int) int {
	limit := max(resultLimit, int(a.appearance.densityMetrics.scaled(360)))
	bounds := woxcomponent.LauncherContentBounds(float32(width), float32(limit), palette.AppContentInset, palette.Surfaces)
	var props previewview.QueryFormPreviewProps
	if result.Preview.PreviewType == plugin.WoxPreviewTypeTriggerKeywordConflict {
		props = a.triggerConflictPreviewProps(result, result.Preview, palette, bounds.Width, 0, 0)
	} else {
		props = a.requirementPreviewProps(result, result.Preview, palette, bounds.Width, 0)
	}
	if props.FatalError != "" {
		return limit
	}
	return min(limit, int(math.Ceil(float64(props.PreferredHeight()))))
}

// queryFormProps applies launcher density before measuring either the header or the fields.
func (a *App) queryFormProps(id string, palette uiPalette, width, height float32) previewview.QueryFormPreviewProps {
	props := previewview.QueryFormPreviewProps{ID: id, Width: width, Height: height, Theme: palette.componentTheme(), Window: a.window}
	props.Theme.Controls.DensityScale = a.appearance.densityMetrics.normalized().scale
	return props
}

// populateQueryForm keeps the scroll targets and fallback save action identical across query forms.
func (a *App) populateQueryForm(props *previewview.QueryFormPreviewProps, form formFieldsSnapshot, callbacks formFieldCallbacks, saving bool, submit func()) {
	// The panel temporarily owns focus. Preserve the controller's editing state for dismissal.
	form.active = form.active && !a.actions.actionPanel
	callbacks.idPrefix, callbacks.stacked, callbacks.disabled = props.ID, true, saving
	// PreferredHeight already reserves space for feedback. Re-measuring with a
	// live error would move the toolbar when the action panel opens or closes.
	if props.Height == 0 {
		callbacks.fieldErrors = nil
		callbacks.richRuns = nil
	}
	props.EmptyMessage = a.language.translate("i18n:ui_plugin_no_settings")
	if a.show.HideToolbar {
		props.OnSubmit = submit
		props.SaveDisabled = props.SaveDisabled || saving
		if saving {
			props.SaveLabel = a.language.translate("i18n:ui_saving")
		} else {
			props.SaveLabel = a.language.translate("i18n:plugin_query_requirement_settings_save")
			props.SaveHotkey = primaryHotkey("enter")
		}
	}
	props.Rows = make([]woxwidget.Widget, 0, len(form.definitions))
	for index, definition := range form.definitions {
		row := a.buildFormField(form, callbacks, props.Theme.Controls, index, definition, props.ContentWidth(), 0)
		// Keep the input and its validation together. Specialized editors own their entire row.
		key := woxwidget.Key(fmt.Sprintf("%s-field-%d-control", props.ID, index))
		if !formDefinitionTextEditable(definition) && definition.Type != "checkbox" && definition.Type != "select" && definition.Type != "selectAIModel" {
			row = woxwidget.Keyed{Key: key, Child: row}
		}
		if form.active && form.focused == index {
			props.KeepVisibleKey = key
		}
		props.Rows = append(props.Rows, row)
	}
}

// requestQueryFormFocus updates the draft and native text input together, even when a
// field cannot receive host focus until the next frame.
func requestQueryFormFocus(host *woxwidget.Host, prefix string, focus func(int), index int) {
	focus(index)
	if host != nil {
		host.RequestFocus(woxwidget.Key(fmt.Sprintf("%s-field-%d", prefix, index)))
	}
}

// nextQueryFormField wraps within the editable fields, skipping static help and fixed owners.
func nextQueryFormField(fields []formDefinition, from, delta int) int {
	for range fields {
		from = (from + delta + len(fields)) % len(fields)
		if formDefinitionFocusable(fields[from]) {
			return from
		}
	}
	return -1
}

// queryFormTextKey leaves multiline cursor movement to the editor.
func queryFormTextKey(event woxui.KeyEvent, multiline bool, move func(int)) bool {
	switch event.Key {
	case woxui.KeyTab:
		delta := 1
		if event.Modifiers&woxui.KeyModifierShift != 0 {
			delta = -1
		}
		move(delta)
	case woxui.KeyArrowDown, woxui.KeyArrowUp:
		if multiline {
			return false
		}
		if event.Key == woxui.KeyArrowDown {
			move(1)
		} else {
			move(-1)
		}
	case woxui.KeyEnter:
		return !multiline
	default:
		return false
	}
	return true
}

// deactivateQueryForms hands focus back to the query without discarding either draft.
func (a *App) deactivateQueryForms() {
	a.requirements.deactivateRequirementForm()
	a.conflicts.deactivateTriggerConflictPreview()
}
