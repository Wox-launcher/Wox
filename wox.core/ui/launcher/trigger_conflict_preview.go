package launcher

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	launcherview "wox/ui/launcher/view"
	previewview "wox/ui/launcher/view/preview"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
	"wox/util/diagnostic"
)

type triggerConflictPreviewPlugin struct {
	PluginID        string   `json:"PluginId"`
	PluginName      string   `json:"PluginName"`
	Icon            woxImage `json:"Icon"`
	TriggerKeywords []string `json:"TriggerKeywords"`
}

type triggerConflictPreviewData struct {
	Keyword string                         `json:"Keyword"`
	Title   string                         `json:"Title"`
	Message string                         `json:"Message"`
	Plugins []triggerConflictPreviewPlugin `json:"Plugins"`
}

type triggerConflictPreviewState struct {
	formFieldsState
	key         string
	keyword     string
	title       string
	message     string
	pluginIDs   []string
	pluginIcons []woxImage
	initial     map[string]string
	saving      bool
	error       string
	revision    uint64
}

type triggerConflictPreviewSnapshot struct {
	formFieldsSnapshot
	key         string
	keyword     string
	title       string
	message     string
	pluginIcons []woxImage
	initial     map[string]string
	saving      bool
	error       string
}

// buildTriggerConflictPreview adapts conflict state and form rows to the pure preview view.
func (a *App) buildTriggerConflictPreview(result queryResult, preview queryPreview, palette uiPalette, width, height, imageScale float32) woxwidget.Widget {
	state, err := a.conflicts.triggerConflictPreviewSnapshotFor(result, preview)
	if err != nil {
		return previewview.TriggerConflictPreviewView(previewview.TriggerConflictPreviewProps{Width: width, Height: height, Theme: palette.componentTheme(), FatalError: err.Error()})
	}
	controlTheme := palette.componentTheme().Controls
	innerWidth := max(float32(0), width-36)
	hasPluginIcons := false
	for _, icon := range state.pluginIcons {
		if icon.ImageType != "" && icon.ImageData != "" {
			hasPluginIcons = true
			break
		}
	}
	labelWidth := float32(0)
	if hasPluginIcons {
		// Reserve icon + gap width without squeezing plugin names below the default 132px column on normal widths.
		iconSlot := controlTheme.Scaled(launcherview.FormFieldLabelIconSize) + launcherview.FormFieldLabelIconGap
		maxLabelWidth := max(float32(132), min(float32(220), float32(math.Floor(float64(innerWidth*0.35)))))
		measured := a.measureFormLabelWidth(state.definitions, a.window, 132, max(float32(0), maxLabelWidth-iconSlot))
		labelWidth = min(maxLabelWidth, float32(math.Ceil(float64(measured)))+iconSlot)
	}
	iconPixels := physicalImageSize(int(controlTheme.Scaled(launcherview.FormFieldLabelIconSize)), imageScale)
	callbacks := formFieldCallbacks{
		idPrefix:   "trigger-conflict",
		labelWidth: labelWidth,
		imageScale: imageScale,
		labelIcon: func(index int) (*woxui.Image, bool) {
			if !hasPluginIcons || index < 0 || index >= len(state.pluginIcons) {
				return nil, false
			}
			if a.conflicts.imageForSurface == nil {
				return nil, true
			}
			return a.conflicts.imageForSurface(state.pluginIcons[index], iconPixels, controlTheme.Background), true
		},
		focus:   a.conflicts.focusTriggerConflictField,
		setText: a.conflicts.setTriggerConflictText,
		onKey:   a.conflicts.onTriggerConflictPreviewKey,
	}
	rows := make([]woxwidget.Widget, 0, len(state.definitions))
	for index, definition := range state.definitions {
		rows = append(rows, woxwidget.Keyed{Key: formFieldRowKey("trigger-conflict", index), Child: a.buildFormField(state.formFieldsSnapshot, callbacks, controlTheme, index, definition, innerWidth, 0)})
	}
	dirty := false
	for key, value := range state.values {
		if strings.Join(parseTriggerKeywords(value), ",") != strings.Join(parseTriggerKeywords(state.initial[key]), ",") {
			dirty = true
			break
		}
	}
	return previewview.TriggerConflictPreviewView(previewview.TriggerConflictPreviewProps{
		Width: width, Height: height, Theme: palette.componentTheme(), Keyword: state.keyword, Title: state.title, Message: state.message,
		Error: state.error, SaveLabel: a.language.translate("i18n:ui_save"), Dirty: dirty, Saving: state.saving,
		Rows: rows, KeepVisibleKey: formFieldsKeepVisibleKey("trigger-conflict", state.formFieldsSnapshot),
		OnSubmit: a.conflicts.submitTriggerConflictPreview,
	})
}

// triggerConflictPreviewDataAndKey validates the payload and derives its stable controller identity.
func triggerConflictPreviewDataAndKey(result queryResult, preview queryPreview) (triggerConflictPreviewData, string, error) {
	var data triggerConflictPreviewData
	if err := json.Unmarshal([]byte(preview.PreviewData), &data); err != nil {
		return triggerConflictPreviewData{}, "", fmt.Errorf("decode trigger keyword conflict: %w", err)
	}
	if len(data.Plugins) == 0 {
		return triggerConflictPreviewData{}, "", fmt.Errorf("trigger keyword conflict has no plugins")
	}
	hash := sha256.Sum256([]byte(preview.PreviewData))
	return data, fmt.Sprintf("%s|%s|%x", result.QueryID, result.ID, hash), nil
}

// activateTriggerConflictPreview prepares the conflict form before rendering.
func (a *triggerConflictController) activateTriggerConflictPreview(result queryResult, preview queryPreview) error {
	data, key, err := triggerConflictPreviewDataAndKey(result, preview)
	if err != nil {
		return err
	}
	changed := a.triggerConflict != nil && a.triggerConflict.key != key
	if changed {
		a.deactivateTriggerConflictPreview()
	}

	if a.triggerConflict == nil || a.triggerConflict.key != key {
		definitions := make([]formDefinition, 0, len(data.Plugins))
		values := make(map[string]string, len(data.Plugins))
		initial := make(map[string]string, len(data.Plugins))
		pluginIDs := make([]string, 0, len(data.Plugins))
		pluginIcons := make([]woxImage, 0, len(data.Plugins))
		for _, plugin := range data.Plugins {
			if plugin.PluginID == "" {
				continue
			}
			label := plugin.PluginName
			if label == "" {
				label = plugin.PluginID
			}
			value := strings.Join(plugin.TriggerKeywords, ", ")
			definitions = append(definitions, formDefinition{Type: "textbox", Value: formDefinitionValue{Key: plugin.PluginID, Label: label, Tooltip: "Comma-separated trigger keywords"}})
			pluginIDs = append(pluginIDs, plugin.PluginID)
			pluginIcons = append(pluginIcons, plugin.Icon)
			values[plugin.PluginID] = value
			initial[plugin.PluginID] = value
		}
		if len(definitions) == 0 {
			return fmt.Errorf("trigger keyword conflict has no valid plugin ids")
		}
		fields := newFormFieldsState(definitions, values, false)
		a.triggerConflict = &triggerConflictPreviewState{
			formFieldsState: fields,
			key:             key,
			keyword:         data.Keyword,
			title:           data.Title,
			message:         data.Message,
			pluginIDs:       pluginIDs,
			pluginIcons:     pluginIcons,
			initial:         initial,
		}
	}
	return nil
}

// triggerConflictPreviewSnapshotFor returns prepared conflict form state.
func (a *triggerConflictController) triggerConflictPreviewSnapshotFor(result queryResult, preview queryPreview) (*triggerConflictPreviewSnapshot, error) {
	_, key, err := triggerConflictPreviewDataAndKey(result, preview)
	if err != nil {
		return nil, err
	}
	if a.triggerConflict == nil || a.triggerConflict.key != key {
		return nil, fmt.Errorf("trigger keyword conflict is not ready")
	}
	return snapshotTriggerConflictPreviewLocked(a.triggerConflict), nil
}

func snapshotTriggerConflictPreviewLocked(state *triggerConflictPreviewState) *triggerConflictPreviewSnapshot {
	if state == nil {
		return nil
	}
	initial := make(map[string]string, len(state.initial))
	for key, value := range state.initial {
		initial[key] = value
	}
	return &triggerConflictPreviewSnapshot{
		formFieldsSnapshot: snapshotFormFieldsLocked(&state.formFieldsState),
		key:                state.key,
		keyword:            state.keyword,
		title:              state.title,
		message:            state.message,
		pluginIcons:        append([]woxImage(nil), state.pluginIcons...),
		initial:            initial,
		saving:             state.saving,
		error:              state.error,
	}
}

func parseTriggerKeywords(value string) []string {
	parts := strings.Split(value, ",")
	keywords := make([]string, 0, len(parts))
	for _, part := range parts {
		if keyword := strings.TrimSpace(part); keyword != "" {
			keywords = append(keywords, keyword)
		}
	}
	return keywords
}

// onTriggerConflictPreviewKey keeps editing portable and leaves query focus on Escape.
func (a *triggerConflictController) onTriggerConflictPreviewKey(event woxui.KeyEvent) bool {
	if !event.Down || event.Composing {
		return false
	}
	state := a.triggerConflict
	active := state != nil && state.active
	if !active {
		return false
	}
	if event.Key == woxui.KeyEscape {
		a.deactivateTriggerConflictPreview()
		return true
	}
	if event.Key == woxui.KeyEnter && event.Modifiers.HasPrimary() {
		a.submitTriggerConflictPreview()
		return true
	}
	switch event.Key {
	case woxui.KeyTab, woxui.KeyArrowDown:
		delta := 1
		if event.Key == woxui.KeyTab && event.Modifiers&woxui.KeyModifierShift != 0 {
			delta = -1
		}
		a.moveTriggerConflictFocus(delta)
	case woxui.KeyArrowUp:
		a.moveTriggerConflictFocus(-1)
	case woxui.KeyEnter:
		return true
	default:
		return false
	}
	return true
}

func (a *triggerConflictController) onTriggerConflictPreviewTextInput(_ woxui.TextInputEvent) bool {
	state := a.triggerConflict
	active := state != nil && state.active
	return active
}

func (a *triggerConflictController) editTriggerConflictKey(event woxui.KeyEvent) {
	if state := a.triggerConflict; state != nil && state.active && state.editor != nil && state.focused >= 0 && state.focused < len(state.definitions) {
		_, changed := handleFormEditorKey(state.editor, state.definitions[state.focused], event)
		if changed {
			syncFormFieldsEditorLocked(&state.formFieldsState)
			state.error = ""
		}
	}
	_ = a.window().Invalidate()
}

func (a *triggerConflictController) moveTriggerConflictFocus(delta int) {
	state := a.triggerConflict
	if state == nil || len(state.definitions) == 0 {
		return
	}
	syncFormFieldsEditorLocked(&state.formFieldsState)
	index := state.focused
	for step := 0; step < len(state.definitions); step++ {
		index = (index + delta + len(state.definitions)) % len(state.definitions)
		if formDefinitionFocusable(state.definitions[index]) {
			setFormFieldsFocusLocked(&state.formFieldsState, index)
			break
		}
	}
	textInput := state.editor != nil
	a.updateFormTextInput(textInput)
	_ = a.window().Invalidate()
}

func (a *triggerConflictController) focusTriggerConflictField(index int) {
	state := a.triggerConflict
	if state == nil || state.saving || index < 0 || index >= len(state.definitions) {
		return
	}
	syncFormFieldsEditorLocked(&state.formFieldsState)
	setFormFieldsFocusLocked(&state.formFieldsState, index)
	state.error = ""
	textInput := state.editor != nil
	a.updateFormTextInput(textInput)
	_ = a.window().Invalidate()
}

func (a *triggerConflictController) setTriggerConflictText(index int, value string) {
	changed := a.triggerConflict != nil && !a.triggerConflict.saving && setFormFieldsTextLocked(&a.triggerConflict.formFieldsState, index, value)
	if changed {
		a.triggerConflict.error = ""
	}
	if changed {
		_ = a.window().Invalidate()
	}
}

func (a *triggerConflictController) deactivateTriggerConflictPreview() {
	wasActive := a.triggerConflict != nil && a.triggerConflict.active
	if wasActive {
		syncFormFieldsEditorLocked(&a.triggerConflict.formFieldsState)
		a.triggerConflict.active = false
	}
	if !wasActive {
		return
	}
	a.restoreQueryTextInput()
	_ = a.window().Invalidate()
}

// submitTriggerConflictPreview persists only changed plugins through the existing settings endpoint.
func (a *triggerConflictController) submitTriggerConflictPreview() {
	state := a.triggerConflict
	if state == nil || state.saving {
		return
	}
	syncFormFieldsEditorLocked(&state.formFieldsState)
	changes := make(map[string]string)
	for _, pluginID := range state.pluginIDs {
		value := state.values[pluginID]
		keywords := parseTriggerKeywords(value)
		if len(keywords) == 0 {
			state.error = "Trigger keywords cannot be empty."
			_ = a.window().Invalidate()
			return
		}
		normalized := strings.Join(keywords, ",")
		if normalized != strings.Join(parseTriggerKeywords(state.initial[pluginID]), ",") {
			changes[pluginID] = normalized
		}
	}
	if len(changes) == 0 {
		state.active = false
		a.restoreQueryTextInput()
		_ = a.window().Invalidate()
		return
	}
	state.saving = true
	state.active = false
	state.error = ""
	state.revision++
	revision := state.revision
	pluginIDs := append([]string(nil), state.pluginIDs...)
	a.restoreQueryTextInput()
	_ = a.window().Invalidate()

	util.Go(a.lifecycleCtx, "save trigger keyword conflict", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var saveErr error
		for _, pluginID := range pluginIDs {
			value, changed := changes[pluginID]
			if !changed {
				continue
			}
			if err := a.services.UpdatePluginSettings(ctx, a.sessionID, pluginID, map[string]string{"TriggerKeywords": value}); err != nil {
				saveErr = fmt.Errorf("save %s: %w", pluginID, err)
				break
			}
		}
		if dispatchErr := a.runOnUI("apply trigger keyword conflict", func() {
			// A different query may have replaced this form during the save.
			if a.triggerConflict != state || state.revision != revision {
				return
			}
			state.saving = false
			if saveErr == nil {
				a.restartQueryOnUI()
				return
			}
			state.error = saveErr.Error()
			_ = a.window().Invalidate()
		}); dispatchErr != nil {
			util.GetLogger().Warn(a.lifecycleCtx, "dispatch trigger keyword conflict failed: "+diagnostic.ErrorKind(dispatchErr))
			return
		}
		if saveErr != nil {
			util.GetLogger().Warn(a.lifecycleCtx, "save trigger keyword conflict failed: "+diagnostic.ErrorKind(saveErr))
		}
	})
}
