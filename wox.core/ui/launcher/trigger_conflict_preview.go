package launcher

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	woxcomponent "wox/ui/launcher/component"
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
	ReadOnly        bool     `json:"ReadOnly"`
}

type triggerConflictPreviewData struct {
	Keyword          string                         `json:"Keyword"`
	Title            string                         `json:"Title"`
	Message          string                         `json:"Message"`
	Plugins          []triggerConflictPreviewPlugin `json:"Plugins"`
	ReservedKeywords map[string]string              `json:"ReservedKeywords"`
}

type triggerConflictPreviewState struct {
	formFieldsState
	key         string
	title       string
	message     string
	pluginIcons []woxImage
	initial     map[string]string
	reserved    map[string]string
	validation  triggerKeywordValidation
	saving      bool
	saveErrors  map[string]string
	revision    uint64
}

type triggerConflictPreviewSnapshot struct {
	formFieldsSnapshot
	title       string
	message     string
	pluginIcons []woxImage
	saving      bool
	canSave     bool
	duplicates  map[string]bool
	fieldErrors map[string]string
}

// Validation is replaced as a unit on each edit. The toolbar, inline button and
// submitted settings must agree on the same normalized values.
type triggerKeywordValidation struct {
	changes    map[string]string
	duplicates map[string]bool
	errors     map[string]string
}

func (v triggerKeywordValidation) canSave() bool {
	return len(v.changes) > 0 && len(v.errors) == 0
}

// validate checks every editable list against the draft, including read-only runtime owners.
func (state *triggerConflictPreviewState) validate(language *languageCatalog) {
	v := triggerKeywordValidation{changes: map[string]string{}, duplicates: map[string]bool{}, errors: map[string]string{}}
	owners := make(map[string]int)
	for i, field := range state.definitions {
		key := field.Value.Key
		keywords := splitPluginTriggerKeywords(state.values[key])
		value := strings.Join(keywords, ",")
		if !field.readOnly && value != state.initial[key] {
			v.changes[key] = value
		}
		if len(keywords) == 0 {
			v.errors[key] = language.translate("i18n:plugin_manager_trigger_keyword_conflict_empty")
		}
		for _, keyword := range keywords {
			if keyword == "*" {
				continue
			}
			owner, seen := owners[keyword]
			name, reserved := state.reserved[keyword]
			if !seen && !reserved {
				owners[keyword] = i
				continue
			}
			v.duplicates[keyword] = true
			if seen && owner == i {
				v.errors[key] = language.translate("i18n:ui_plugin_trigger_keyword_duplicate_in_plugin")
				continue
			}
			invalid := key
			if seen {
				other := state.definitions[owner]
				name = other.Value.Label
				// Point to the field that introduced a collision, never to a fixed owner.
				if field.readOnly || (v.changes[other.Value.Key] != "" && v.changes[key] == "") {
					invalid, name = other.Value.Key, field.Value.Label
				}
			}
			if v.errors[invalid] == "" {
				v.errors[invalid] = fmt.Sprintf(language.translate("i18n:ui_plugin_trigger_keyword_duplicate_in_other_plugin"), name)
			}
		}
	}
	state.validation = v
}

func (a *App) buildTriggerConflictPreview(result queryResult, preview queryPreview, palette uiPalette, width, height, imageScale float32) woxwidget.Widget {
	props := a.triggerConflictPreviewProps(result, preview, palette, width, height, imageScale)
	return previewview.QueryFormPreviewView(props)
}

// triggerConflictPreviewProps adds plugin identity and inline keyword emphasis to the shared query form.
func (a *App) triggerConflictPreviewProps(result queryResult, preview queryPreview, palette uiPalette, width, height, imageScale float32) previewview.QueryFormPreviewProps {
	props := a.queryFormProps(triggerConflictFormID, palette, width, height)
	state, err := a.conflicts.triggerConflictPreviewSnapshotFor(result, preview)
	if err != nil {
		props.FatalError = a.language.translate("i18n:ui_preview_unavailable")
		return props
	}
	props.Title, props.Message = state.title, state.message
	props.SaveDisabled = !state.canSave
	theme := props.Theme.Controls
	callbacks := formFieldCallbacks{
		focus:       a.conflicts.focusTriggerConflictField,
		setText:     a.conflicts.setTriggerConflictText,
		onKey:       a.conflicts.onTriggerConflictPreviewKey,
		fieldErrors: state.fieldErrors,
		richRuns: func(value string) []woxcomponent.TextFieldRichRun {
			return triggerKeywordHighlights(value, state.duplicates, theme)
		},
	}
	for _, icon := range state.pluginIcons {
		if icon.ImageType == "" || icon.ImageData == "" {
			continue
		}
		callbacks.labelIcon = func(index int) (*woxui.Image, bool) {
			if imageScale <= 0 || a.conflicts.imageForSurface == nil {
				return nil, true
			}
			pixels := physicalImageSize(int(theme.Scaled(launcherview.FormFieldLabelIconSize)), imageScale)
			return a.conflicts.imageForSurface(state.pluginIcons[index], pixels, theme.Background), true
		}
		break
	}
	a.populateQueryForm(&props, state.formFieldsSnapshot, callbacks, state.saving, a.conflicts.submitTriggerConflictPreview)
	return props
}

// triggerKeywordHighlights maps exact comma-delimited tokens to editor rune offsets,
// keeping punctuation, whitespace, selection and IME composition intact.
func triggerKeywordHighlights(value string, duplicates map[string]bool, theme woxcomponent.ControlTheme) []woxcomponent.TextFieldRichRun {
	if len(duplicates) == 0 {
		return nil
	}
	var runs []woxcomponent.TextFieldRichRun
	offset := 0
	for part := range strings.SplitSeq(value, ",") {
		keyword := strings.TrimSpace(part)
		if duplicates[keyword] {
			prefix, _, _ := strings.Cut(part, keyword)
			start := offset + utf8.RuneCountInString(prefix)
			background := theme.Warning
			background.A = 44
			runs = append(runs, woxcomponent.TextFieldRichRun{Start: start, End: start + utf8.RuneCountInString(keyword), Color: theme.Text, Background: background, BackgroundRadius: theme.Scaled(3), Underline: true})
		}
		offset += utf8.RuneCountInString(part) + 1
	}
	return runs
}

// activateTriggerConflictPreview decodes the plugin and keyword snapshots only once per result.
func (a *triggerConflictController) activateTriggerConflictPreview(result queryResult, preview queryPreview) error {
	key := queryFormPreviewKey(result, preview)
	if a.triggerConflict != nil && a.triggerConflict.key == key {
		return nil
	}
	a.deactivateTriggerConflictPreview()
	a.triggerConflict = nil
	var data triggerConflictPreviewData
	if err := json.Unmarshal([]byte(preview.PreviewData), &data); err != nil {
		return fmt.Errorf("decode trigger keyword conflict: %w", err)
	}
	definitions := make([]formDefinition, 0, len(data.Plugins))
	values := make(map[string]string, len(data.Plugins))
	initial := make(map[string]string, len(data.Plugins))
	pluginIcons := make([]woxImage, 0, len(data.Plugins))
	for _, item := range data.Plugins {
		if item.PluginID == "" {
			continue
		}
		label := item.PluginName
		if label == "" {
			label = item.PluginID
		}
		field := formDefinition{Type: "textbox", readOnly: item.ReadOnly, Value: formDefinitionValue{Key: item.PluginID, Label: label}}
		if item.ReadOnly {
			field.Value.Tooltip = "i18n:ui_plugin_trigger_keyword_dynamic_tooltip"
		}
		definitions = append(definitions, field)
		pluginIcons = append(pluginIcons, item.Icon)
		values[item.PluginID] = strings.Join(item.TriggerKeywords, ", ")
		initial[item.PluginID] = strings.Join(splitPluginTriggerKeywords(values[item.PluginID]), ",")
	}
	if len(definitions) == 0 {
		return fmt.Errorf("trigger keyword conflict has no valid plugin ids")
	}
	if data.Title == "" {
		data.Title = fmt.Sprintf(a.language.translate("i18n:plugin_manager_trigger_keyword_conflict_title"), data.Keyword)
	}
	if data.Message == "" {
		data.Message = fmt.Sprintf(a.language.translate("i18n:plugin_manager_trigger_keyword_conflict_resolution_message"), data.Keyword)
	}
	a.triggerConflict = &triggerConflictPreviewState{
		formFieldsState: newFormFieldsState(definitions, values, false),
		key:             key,
		title:           data.Title,
		message:         data.Message,
		pluginIcons:     pluginIcons,
		initial:         initial,
		reserved:        data.ReservedKeywords,
	}
	a.triggerConflict.validate(a.language)
	return nil
}

// triggerConflictPreviewSnapshotFor returns only the draft belonging to this result.
func (a *triggerConflictController) triggerConflictPreviewSnapshotFor(result queryResult, preview queryPreview) (*triggerConflictPreviewSnapshot, error) {
	if a.triggerConflict == nil || a.triggerConflict.key != queryFormPreviewKey(result, preview) {
		return nil, fmt.Errorf("trigger keyword conflict is not ready")
	}
	return snapshotTriggerConflictPreviewLocked(a.triggerConflict), nil
}

// Initial conflicts are already described by the header and highlights. Report
// field errors once the user has changed the normalized draft.
func snapshotTriggerConflictPreviewLocked(state *triggerConflictPreviewState) *triggerConflictPreviewSnapshot {
	errors := state.saveErrors
	if len(state.validation.changes) > 0 && len(state.validation.errors) > 0 {
		errors = state.validation.errors
	}
	return &triggerConflictPreviewSnapshot{
		formFieldsSnapshot: snapshotFormFieldsLocked(&state.formFieldsState),
		title:              state.title,
		message:            state.message,
		pluginIcons:        slices.Clone(state.pluginIcons),
		saving:             state.saving,
		canSave:            state.validation.canSave(),
		duplicates:         maps.Clone(state.validation.duplicates),
		fieldErrors:        maps.Clone(errors),
	}
}

// focusFirstConflictField starts editing at the first configurable plugin.
func (a *triggerConflictController) focusFirstConflictField() {
	state := a.triggerConflict
	if state == nil || state.saving || state.active {
		return
	}
	if index := nextQueryFormField(state.definitions, -1, 1); index >= 0 {
		a.requestConflictFieldFocus(index)
	}
}

func (a *triggerConflictController) requestConflictFieldFocus(index int) {
	requestQueryFormFocus(a.host(), triggerConflictFormID, a.focusTriggerConflictField, index)
}

// onTriggerConflictPreviewKey mirrors the single-line query requirement editor.
func (a *triggerConflictController) onTriggerConflictPreviewKey(event woxui.KeyEvent) bool {
	state := a.triggerConflict
	if !event.Down || event.Composing || state == nil {
		return false
	}
	if event.Key == woxui.KeyEnter && (event.Modifiers.HasPrimary() || event.Modifiers == 0 && state.active) {
		if !event.Repeat {
			a.submitTriggerConflictPreview()
		}
		return true
	}
	if !state.active {
		return false
	}
	if event.Key == woxui.KeyEscape {
		a.deactivateTriggerConflictPreview()
		return true
	}
	return queryFormTextKey(event, false, a.moveTriggerConflictFocus)
}

func (a *triggerConflictController) onTriggerConflictPreviewTextInput(_ woxui.TextInputEvent) bool {
	return a.triggerConflict != nil && a.triggerConflict.active
}

// moveTriggerConflictFocus skips any plugin whose trigger is owned by a runtime registration.
func (a *triggerConflictController) moveTriggerConflictFocus(delta int) {
	state := a.triggerConflict
	if index := nextQueryFormField(state.definitions, state.focused, delta); index >= 0 {
		a.requestConflictFieldFocus(index)
	}
}

// focusTriggerConflictField preserves the current editor when the host confirms a focus request.
func (a *triggerConflictController) focusTriggerConflictField(index int) {
	state := a.triggerConflict
	if state == nil || state.saving || index < 0 || index >= len(state.definitions) || !formDefinitionFocusable(state.definitions[index]) || state.active && state.focused == index {
		return
	}
	syncFormFieldsEditorLocked(&state.formFieldsState)
	setFormFieldsFocusLocked(&state.formFieldsState, index)
	a.updateFormTextInput(true)
	_ = a.window().Invalidate()
}

// setTriggerConflictText revalidates all owners because editing one plugin can resolve another row.
func (a *triggerConflictController) setTriggerConflictText(index int, value string) {
	state := a.triggerConflict
	if state == nil || state.saving || index < 0 || index >= len(state.definitions) || state.definitions[index].readOnly {
		return
	}
	if setFormFieldsTextLocked(&state.formFieldsState, index, value) {
		state.saveErrors = nil
		state.validate(a.language)
		_ = a.window().Invalidate()
	}
}

// deactivateTriggerConflictPreview leaves edits intact when focus returns to the query.
func (a *triggerConflictController) deactivateTriggerConflictPreview() {
	state := a.triggerConflict
	if state == nil || !state.active {
		return
	}
	syncFormFieldsEditorLocked(&state.formFieldsState)
	state.active = false
	a.restoreQueryTextInput()
	_ = a.window().Invalidate()
}

// submitTriggerConflictPreview writes only valid changes. Capture the write order
// before leaving the UI thread so a replaced draft cannot affect the pending save.
func (a *triggerConflictController) submitTriggerConflictPreview() {
	state := a.triggerConflict
	if state == nil || state.saving {
		return
	}
	syncFormFieldsEditorLocked(&state.formFieldsState)
	state.validate(a.language)
	if !state.validation.canSave() {
		if len(state.validation.changes) > 0 {
			if index := firstFormFieldErrorIndex(state.definitions, state.validation.errors); index >= 0 {
				a.requestConflictFieldFocus(index)
			}
		}
		_ = a.window().Invalidate()
		return
	}
	changes := state.validation.changes
	var ids []string
	for _, field := range state.definitions {
		if _, changed := changes[field.Value.Key]; changed {
			ids = append(ids, field.Value.Key)
		}
	}
	state.saving = true
	state.active = false
	state.saveErrors = nil
	state.revision++
	revision := state.revision
	a.restoreQueryTextInput()
	_ = a.window().Invalidate()
	util.Go(a.lifecycleCtx, "save trigger keyword conflict", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var saveErr error
		saved := 0
		for _, id := range ids {
			saveErr = a.services.UpdatePluginSettings(ctx, a.sessionID, id, map[string]string{"TriggerKeywords": changes[id]})
			if saveErr != nil {
				break
			}
			saved++
		}
		if dispatchErr := a.runOnUI("apply trigger keyword conflict", func() {
			if a.triggerConflict != state || state.revision != revision {
				return
			}
			state.saving = false
			if saveErr == nil {
				a.restartQueryOnUI()
				return
			}
			// Each settings write commits separately. A retry must compare against
			// the values already persisted, including when the user undoes an edit.
			for _, id := range ids[:saved] {
				state.initial[id] = changes[id]
			}
			state.validate(a.language)
			state.saveErrors = map[string]string{ids[saved]: fmt.Sprintf(a.language.translate("i18n:plugin_manager_trigger_keyword_conflict_save_failed"), saveErr.Error())}
			if index := firstFormFieldErrorIndex(state.definitions, state.saveErrors); index >= 0 {
				a.requestConflictFieldFocus(index)
			}
			_ = a.window().Invalidate()
		}); dispatchErr != nil {
			util.GetLogger().Warn(a.lifecycleCtx, "dispatch trigger keyword conflict failed: "+diagnostic.ErrorKind(dispatchErr))
		}
		if saveErr != nil {
			util.GetLogger().Warn(a.lifecycleCtx, "save trigger keyword conflict failed: "+diagnostic.ErrorKind(saveErr))
		}
	})
}
