package launcher

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"
	"wox/util/diagnostic"

	woxcomponent "wox/ui/launcher/component"
	previewview "wox/ui/launcher/view/preview"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
)

type queryRequirementPreviewRequirement struct {
	SettingKey string `json:"SettingKey"`
	Message    string `json:"Message"`
}

type queryRequirementPreviewData struct {
	PluginID           string                               `json:"PluginId"`
	PluginName         string                               `json:"PluginName"`
	Title              string                               `json:"Title"`
	Message            string                               `json:"Message"`
	Requirements       []queryRequirementPreviewRequirement `json:"Requirements"`
	SettingDefinitions []formDefinition                     `json:"SettingDefinitions"`
	Values             map[string]string                    `json:"Values"`
}

type requirementFormState struct {
	formFieldsState
	key         string
	pluginID    string
	title       string
	message     string
	saving      bool
	error       string
	fieldErrors map[string]string
	revision    uint64
}

type requirementFormSnapshot struct {
	formFieldsSnapshot
	key         string
	pluginID    string
	title       string
	message     string
	saving      bool
	error       string
	fieldErrors map[string]string
	modelsError string
}

type aiModel struct {
	Name          string `json:"Name"`
	Provider      string `json:"Provider"`
	ProviderAlias string `json:"ProviderAlias"`
}

// requirementPreviewHeight keeps the previous guidance viewport available for long
// instructions even when the user sets a very small result count.
func (a *App) requirementPreviewHeight(result queryResult, palette uiPalette, width, resultLimit int) int {
	limit := max(resultLimit, int(a.appearance.densityMetrics.scaled(360)))
	bounds := woxcomponent.LauncherContentBounds(float32(width), float32(limit), palette.AppContentInset, palette.Surfaces)
	props := a.requirementPreviewProps(result, result.Preview, palette, bounds.Width)
	if props.FatalError != "" {
		return limit
	}
	return min(limit, int(math.Ceil(float64(props.PreferredHeight()))))
}

// buildRequirementPreview uses the actual viewport after the launcher has applied its height limit.
func (a *App) buildRequirementPreview(result queryResult, preview queryPreview, palette uiPalette, width, height float32) woxwidget.Widget {
	props := a.requirementPreviewProps(result, preview, palette, width)
	props.Height = height
	return previewview.RequirementPreviewView(props)
}

// requirementPreviewProps builds the same rows for window measurement and rendering.
func (a *App) requirementPreviewProps(result queryResult, preview queryPreview, palette uiPalette, width float32) previewview.RequirementPreviewProps {
	props := previewview.RequirementPreviewProps{Width: width, Theme: palette.componentTheme(), Window: a.window}
	props.Theme.Controls.DensityScale = a.appearance.densityMetrics.normalized().scale
	form, err := a.requirements.requirementFormSnapshotFor(result, preview)
	if err != nil {
		props.FatalError = err.Error()
		return props
	}
	props.Title, props.Message = form.title, form.message
	props.Error = form.error
	if props.Error == "" && form.modelsError != "" && hasFormDefinitionType(form.definitions, "selectAIModel") {
		props.Error = fmt.Sprintf(a.language.translate("i18n:plugin_query_requirement_models_error"), form.modelsError)
	}
	props.EmptyMessage = a.language.translate("i18n:ui_plugin_no_settings")
	props.Saving = form.saving
	if form.saving {
		props.SaveLabel = a.language.translate("i18n:ui_saving")
	} else {
		props.SaveLabel = a.language.translate("i18n:plugin_query_requirement_settings_save")
		props.SaveHotkey = primaryHotkey("enter")
	}
	props.OnSubmit = a.requirements.submitRequirementForm
	props.OnOpenLink = a.requirements.openRequirementFormLink
	callbacks := formFieldCallbacks{
		idPrefix: "requirement-form", stacked: true, focus: a.requirements.focusRequirementFormField, change: a.requirements.changeRequirementFormChoice,
		setText: a.requirements.setRequirementFormText, onKey: a.requirements.onRequirementFormKey, openTable: a.openRequirementFormTable,
		openLink: props.OnOpenLink, pickPath: a.requirements.pickRequirementFormPath, fieldErrors: form.fieldErrors,
	}
	props.Rows = make([]woxwidget.Widget, 0, len(form.definitions))
	contentWidth := props.ContentWidth()
	for index, definition := range form.definitions {
		row := a.buildFormField(form.formFieldsSnapshot, callbacks, props.Theme.Controls, index, definition, contentWidth, 0)
		// Scroll to the control and its validation message. Specialized editors such as
		// tables own their entire row and do not have a separate help section.
		key := woxwidget.Key(fmt.Sprintf("%s-field-%d-control", callbacks.idPrefix, index))
		if !formDefinitionTextEditable(definition) && definition.Type != "checkbox" && definition.Type != "select" && definition.Type != "selectAIModel" {
			row = woxwidget.Keyed{Key: key, Child: row}
		}
		if form.active && form.focused == index {
			props.KeepVisibleKey = key
		}
		props.Rows = append(props.Rows, row)
	}
	return props
}

// openRequirementFormLink opens Markdown links from query-requirement help text.
func (a *requirementController) openRequirementFormLink(target string) {
	if a.window() == nil {
		return
	}
	if err := a.window().OpenExternalURL(target); err != nil {
		ctx := a.lifecycleCtx
		if ctx == nil {
			ctx = context.Background()
		}
		util.GetLogger().Error(ctx, fmt.Sprintf("open query requirement link failed: %s", diagnostic.ErrorKind(err)))
	}
}

// requirementPreviewDataAndKey validates the payload and derives its stable controller identity.
func requirementPreviewDataAndKey(result queryResult, preview queryPreview) (queryRequirementPreviewData, string, error) {
	var data queryRequirementPreviewData
	if err := json.Unmarshal([]byte(preview.PreviewData), &data); err != nil {
		return queryRequirementPreviewData{}, "", fmt.Errorf("decode requirement settings: %w", err)
	}
	if data.PluginID == "" {
		return queryRequirementPreviewData{}, "", fmt.Errorf("requirement settings are missing PluginId")
	}
	hash := sha256.Sum256([]byte(preview.PreviewData))
	return data, fmt.Sprintf("%s|%s|%x", result.QueryID, result.ID, hash), nil
}

// activateRequirementPreview prepares form state and optional model data before rendering.
func (a *requirementController) activateRequirementPreview(result queryResult, preview queryPreview) error {
	data, key, err := requirementPreviewDataAndKey(result, preview)
	if err != nil {
		return err
	}
	changed := a.requirementForm != nil && a.requirementForm.key != key
	if changed {
		a.deactivateRequirementForm()
	}

	if a.requirementForm == nil || a.requirementForm.key != key {
		fields := newFormFieldsState(data.SettingDefinitions, data.Values, false)
		a.requirementForm = &requirementFormState{
			formFieldsState: fields,
			key:             key,
			pluginID:        data.PluginID,
			title:           data.Title,
			message:         data.Message,
		}
	}
	if models := a.aiSettings().Models(); len(models) > 0 {
		applyAIModelOptionsLocked(&a.requirementForm.formFieldsState, models)
	}
	requestModels := hasFormDefinitionType(a.requirementForm.definitions, "selectAIModel") && !a.aiSettings().ModelsLoaded() && !a.aiSettings().ModelsLoading()
	if requestModels {
		a.aiSettings().SetModelsLoading(true)
	}

	if requestModels {
		util.Go(a.lifecycleCtx, "load AI models for requirement preview", a.loadAIModels)
	}
	return nil
}

// requirementFormSnapshotFor returns only the state prepared by the lifecycle coordinator.
func (a *requirementController) requirementFormSnapshotFor(result queryResult, preview queryPreview) (*requirementFormSnapshot, error) {
	_, key, err := requirementPreviewDataAndKey(result, preview)
	if err != nil {
		return nil, err
	}
	if a.requirementForm == nil || a.requirementForm.key != key {
		return nil, fmt.Errorf("requirement settings are not ready")
	}
	return snapshotRequirementFormLocked(a.requirementForm, a.aiSettings().ModelsError()), nil
}

func snapshotRequirementFormLocked(state *requirementFormState, modelsError string) *requirementFormSnapshot {
	if state == nil {
		return nil
	}
	return &requirementFormSnapshot{
		formFieldsSnapshot: snapshotFormFieldsLocked(&state.formFieldsState),
		key:                state.key,
		pluginID:           state.pluginID,
		title:              state.title,
		message:            state.message,
		saving:             state.saving,
		error:              state.error,
		fieldErrors:        cloneFormTableFieldErrors(state.fieldErrors),
		modelsError:        modelsError,
	}
}

func hasFormDefinitionType(definitions []formDefinition, definitionType string) bool {
	for _, definition := range definitions {
		if definition.Type == definitionType {
			return true
		}
	}
	return false
}

// loadAIModels shares the core model catalog between requirement and plugin setting forms.
// Delegates the fetch+sort+cache to the AI settings controller and applies the App-side side
// effects (refreshing requirement/plugin/table row forms that consume selectAIModel options,
// and resetting the chat-preview model panel selection) through the onLoaded callback so the
// controller stays free of *App references.
func (a *App) loadAIModels() {
	a.aiSettings.LoadAIModels(context.Background(), a.services, a.sessionID, func(models []aiModel) {
		if models == nil {
			util.GetLogger().Warn(a.lifecycleCtx, "load AI models for requirement form failed")
			a.invalidateChatSurfaces()
			return
		}
		if a.requirements.requirementForm != nil {
			applyAIModelOptionsLocked(&a.requirements.requirementForm.formFieldsState, models)
		}
		if pluginForm := a.pluginSettings.Form(); pluginForm != nil {
			applyAIModelOptionsLocked(&pluginForm.formFieldsState, models)
		}
		for _, tableEditor := range []*formTableEditorState{a.formTables.launcherEditor, a.formTables.settingsEditor} {
			if tableEditor != nil && tableEditor.rowForm != nil {
				applyAIModelOptionsLocked(tableEditor.rowForm, models)
				a.formTables.refreshAICommandFields(tableEditor, "")
			}
		}
		if a.formTables.settingsEditor != nil {
			a.settingsWindow.invalidateSettingsWindow()
		}
		if a.chat.chatPreview != nil && (a.chat.chatPreview.panel == "models" || a.chat.chatPreview.panel == chatCommandPanel) {
			a.chat.chatPreview.panelSelected = 0
			if a.chat.chatPreview.panel == "models" {
				for index, item := range a.chat.commandPaletteItems() {
					if item.current {
						a.chat.chatPreview.panelSelected = index
						break
					}
				}
			}
			a.chat.chatPreview.panelScroll = 0
			a.chat.chatPreview.panelViewport = 0
		}
		a.invalidateChatSurfaces()
	})
}

// applyAIModelOptionsLocked materializes model structs as the JSON strings expected by plugin settings.
func applyAIModelOptionsLocked(fields *formFieldsState, models []aiModel) {
	for index := range fields.definitions {
		definition := &fields.definitions[index]
		if definition.Type != "selectAIModel" {
			continue
		}
		options := make([]formOption, 0, len(models)+1)
		current := fields.values[definition.Value.Key]
		currentFound := current == ""
		for _, model := range models {
			encoded, err := json.Marshal(model)
			if err != nil {
				continue
			}
			value := string(encoded)
			if value == current {
				currentFound = true
			}
			options = append(options, formOption{Label: aiModelLabel(model), Value: value})
		}
		if !currentFound {
			var persisted aiModel
			label := current
			if json.Unmarshal([]byte(current), &persisted) == nil {
				label = aiModelLabel(persisted)
			}
			options = append([]formOption{{Label: label, Value: current}}, options...)
		}
		definition.Value.Options = options
	}
}

func aiModelLabel(model aiModel) string {
	provider := model.Provider
	if model.ProviderAlias != "" {
		provider = model.ProviderAlias
	}
	if provider == "" {
		return model.Name
	}
	return provider + " / " + model.Name
}

// onRequirementFormKey keeps navigation and editing inside the inline form while it owns focus.
func (a *requirementController) onRequirementFormKey(event woxui.KeyEvent) bool {
	if !event.Down || event.Composing {
		return false
	}
	state := a.requirementForm
	if state == nil {
		return false
	}
	if event.Key == woxui.KeyEnter && event.Modifiers.HasPrimary() {
		a.submitRequirementForm()
		return true
	}
	if !state.active {
		return false
	}
	focused := state.focused
	fieldType := ""
	multiline := false
	if focused >= 0 && focused < len(state.definitions) {
		fieldType = state.definitions[focused].Type
		multiline = fieldType == "textbox" && state.definitions[focused].Value.MaxLines > 1
	}
	if event.Key == woxui.KeyEscape {
		a.deactivateRequirementForm()
		return true
	}
	textEditable := fieldType == "textbox" || fieldType == "password" || fieldType == "dirPath" || fieldType == "filePath"
	if textEditable {
		switch event.Key {
		case woxui.KeyTab:
			delta := 1
			if event.Modifiers&woxui.KeyModifierShift != 0 {
				delta = -1
			}
			a.moveRequirementFormFocus(delta)
			return true
		case woxui.KeyArrowDown:
			if !multiline {
				a.moveRequirementFormFocus(1)
				return true
			}
		case woxui.KeyArrowUp:
			if !multiline {
				a.moveRequirementFormFocus(-1)
				return true
			}
		case woxui.KeyEnter:
			return !multiline
		}
		return false
	}
	switch event.Key {
	case woxui.KeyTab, woxui.KeyArrowDown:
		if event.Key == woxui.KeyArrowDown && multiline {
			a.editRequirementFormKey(event)
			break
		}
		delta := 1
		if event.Key == woxui.KeyTab && event.Modifiers&woxui.KeyModifierShift != 0 {
			delta = -1
		}
		a.moveRequirementFormFocus(delta)
	case woxui.KeyArrowUp:
		if multiline {
			a.editRequirementFormKey(event)
		} else {
			a.moveRequirementFormFocus(-1)
		}
	case woxui.KeyArrowLeft:
		if fieldType == "select" || fieldType == "selectAIModel" {
			a.changeRequirementFormChoice(focused, -1)
		} else {
			a.editRequirementFormKey(event)
		}
	case woxui.KeyArrowRight:
		if fieldType == "select" || fieldType == "selectAIModel" {
			a.changeRequirementFormChoice(focused, 1)
		} else {
			a.editRequirementFormKey(event)
		}
	case woxui.KeySpace, woxui.KeyEnter:
		if event.Key == woxui.KeyEnter && multiline {
			a.editRequirementFormKey(event)
		} else if fieldType == "table" {
			a.openRequirementFormTable(focused)
		} else if fieldType == "checkbox" || fieldType == "select" || fieldType == "selectAIModel" {
			a.changeRequirementFormChoice(focused, 1)
		}
	default:
		a.editRequirementFormKey(event)
	}
	return true
}

// onRequirementFormTextInput forwards committed and composing input from every native backend.
func (a *requirementController) onRequirementFormTextInput(_ woxui.TextInputEvent) bool {
	state := a.requirementForm
	active := state != nil && state.active
	return active
}

func (a *requirementController) editRequirementFormKey(event woxui.KeyEvent) {
	if state := a.requirementForm; state != nil && state.active && state.editor != nil && state.focused >= 0 && state.focused < len(state.definitions) {
		_, changed := handleFormEditorKey(state.editor, state.definitions[state.focused], event)
		if changed {
			syncFormFieldsEditorLocked(&state.formFieldsState)
			state.error = ""
		}
	}
	_ = a.window().Invalidate()
}

func (a *requirementController) moveRequirementFormFocus(delta int) {
	state := a.requirementForm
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

func (a *requirementController) focusRequirementFormField(index int) {
	state := a.requirementForm
	if state == nil || index < 0 || index >= len(state.definitions) || !formDefinitionFocusable(state.definitions[index]) || state.saving {
		return
	}
	syncFormFieldsEditorLocked(&state.formFieldsState)
	setFormFieldsFocusLocked(&state.formFieldsState, index)
	state.error = ""
	textInput := state.editor != nil
	a.updateFormTextInput(textInput)
	_ = a.window().Invalidate()
}

func (a *requirementController) changeRequirementFormChoice(index, delta int) {
	state := a.requirementForm
	if state == nil || !state.active || state.saving {
		return
	}
	changeFormFieldsChoiceLocked(&state.formFieldsState, index, delta)
	state.error = ""
	if state.fieldErrors != nil && index >= 0 && index < len(state.definitions) {
		delete(state.fieldErrors, state.definitions[index].Value.Key)
	}
	a.updateFormTextInput(false)
	_ = a.window().Invalidate()
}

func (a *requirementController) setRequirementFormText(index int, value string) {
	changed := a.requirementForm != nil && !a.requirementForm.saving && setFormFieldsTextLocked(&a.requirementForm.formFieldsState, index, value)
	if changed {
		a.requirementForm.error = ""
		if a.requirementForm.fieldErrors != nil && index >= 0 && index < len(a.requirementForm.definitions) {
			delete(a.requirementForm.fieldErrors, a.requirementForm.definitions[index].Value.Key)
		}
	}
	if changed {
		_ = a.window().Invalidate()
	}
}

// pickRequirementFormPath fills a required path without saving the form prematurely.
func (a *requirementController) pickRequirementFormPath(index int) {
	state := a.requirementForm
	if state == nil || !state.active || state.saving || index < 0 || index >= len(state.definitions) {
		return
	}
	definition := state.definitions[index]
	if definition.Type != "filePath" && definition.Type != "dirPath" {
		return
	}
	path, err := a.window().PickFile(formPathDialogOptions(definition))
	if a.requirementForm != state {
		return
	}
	if err != nil {
		state.error = err.Error()
		_ = a.window().Invalidate()
	} else if path != "" {
		a.setRequirementFormText(index, path)
	}
}

// deactivateRequirementForm returns IME ownership to the launcher query without losing edits.
func (a *requirementController) deactivateRequirementForm() {
	wasActive := a.requirementForm != nil && a.requirementForm.active
	if wasActive {
		syncFormFieldsEditorLocked(&a.requirementForm.formFieldsState)
		a.requirementForm.active = false
	}
	if !wasActive {
		return
	}
	a.restoreQueryTextInput()
	_ = a.window().Invalidate()
}

// validateFormFieldErrors returns the first failing validator message for each field key.
func validateFormFieldErrors(definitions []formDefinition, values map[string]string) map[string]string {
	errors := map[string]string{}
	for _, definition := range definitions {
		key := definition.Value.Key
		if key == "" {
			continue
		}
		value := values[key]
		for _, validator := range definition.Value.Validators {
			switch validator.Type {
			case "not_empty":
				if strings.TrimSpace(value) == "" {
					errors[key] = "i18n:ui_validator_value_can_not_be_empty"
				}
			case "is_number":
				if message := validateFormNumber(value, validator.Value); message != "" {
					errors[key] = message
				}
			case "is_url":
				if !isAbsoluteHTTPURL(value) {
					errors[key] = "i18n:ui_validator_must_be_url"
				}
			}
			if _, exists := errors[key]; exists {
				break
			}
		}
	}
	if len(errors) == 0 {
		return nil
	}
	return errors
}

func isAbsoluteHTTPURL(value string) bool {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil || parsed.Host == "" {
		return false
	}
	return strings.EqualFold(parsed.Scheme, "http") || strings.EqualFold(parsed.Scheme, "https")
}

func firstFormFieldErrorIndex(definitions []formDefinition, errors map[string]string) int {
	if len(errors) == 0 {
		return -1
	}
	for index, definition := range definitions {
		if errors[definition.Value.Key] != "" {
			return index
		}
	}
	return -1
}

// validateFormFields implements the validator subset shared by core query requirements.
func validateFormFields(definitions []formDefinition, values map[string]string) string {
	errors := validateFormFieldErrors(definitions, values)
	for _, definition := range definitions {
		if message := errors[definition.Value.Key]; message != "" {
			return message
		}
	}
	return ""
}

// validateFormNumber checks optional/required numeric fields and optional inclusive ranges.
func validateFormNumber(value string, rule formValidatorValue) string {
	trimmed := strings.TrimSpace(value)
	if rule.Optional && trimmed == "" {
		return ""
	}
	if rule.IsInteger {
		parsed, err := strconv.Atoi(trimmed)
		if err != nil {
			return "i18n:ui_validator_must_be_integer"
		}
		if rule.HasRange && (parsed < rule.Min || parsed > rule.Max) {
			if rule.ErrorKey != "" {
				return rule.ErrorKey
			}
			return "i18n:ui_validator_must_be_number"
		}
		return ""
	}
	if rule.IsFloat {
		if _, err := strconv.ParseFloat(trimmed, 64); err != nil {
			return "i18n:ui_validator_must_be_number"
		}
	}
	return ""
}

func editableFormKeys(definitions []formDefinition) []string {
	keys := make([]string, 0, len(definitions))
	seen := make(map[string]struct{})
	for _, definition := range definitions {
		if !formDefinitionValueEditable(definition) {
			continue
		}
		key := definition.Value.Key
		if key == "" {
			continue
		}
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		keys = append(keys, key)
	}
	return keys
}

// submitRequirementForm validates and persists the compact form before issuing a fresh query ID.
func (a *requirementController) submitRequirementForm() {
	state := a.requirementForm
	if state == nil || state.saving {
		return
	}
	syncFormFieldsEditorLocked(&state.formFieldsState)
	if fieldErrors := a.translateFormTableFieldErrors(validateFormFieldErrors(state.definitions, state.values)); len(fieldErrors) > 0 {
		formKey := state.key
		if a.requirementForm != nil && a.requirementForm.key == formKey {
			a.requirementForm.fieldErrors = fieldErrors
			a.requirementForm.error = ""
			if index := firstFormFieldErrorIndex(state.definitions, fieldErrors); index >= 0 {
				// Keep the editor bound to the focused field before the next value sync.
				a.focusRequirementFormField(index)
				if a.host() != nil {
					a.host().RequestFocus(woxwidget.Key(fmt.Sprintf("requirement-form-field-%d", index)))
				}
			}
		}
		_ = a.window().Invalidate()
		return
	}
	values := make(map[string]string, len(state.values))
	for key, value := range state.values {
		values[key] = value
	}
	keys := editableFormKeys(state.definitions)
	state.saving = true
	state.error = ""
	state.fieldErrors = nil
	state.active = false
	state.revision++
	revision := state.revision
	pluginID := state.pluginID
	a.restoreQueryTextInput()
	_ = a.window().Invalidate()

	util.Go(a.lifecycleCtx, "save query requirement settings", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		updates := make(map[string]string, len(keys))
		for _, key := range keys {
			updates[key] = values[key]
		}
		saveErr := a.services.UpdatePluginSettings(ctx, a.sessionID, pluginID, updates)
		if dispatchErr := a.runOnUI("apply query requirement settings", func() {
			// A different query may have replaced this form during the save.
			if a.requirementForm != state || state.revision != revision {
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
			util.GetLogger().Warn(a.lifecycleCtx, "dispatch query requirement settings failed: "+diagnostic.ErrorKind(dispatchErr))
			return
		}
		if saveErr != nil {
			util.GetLogger().Warn(a.lifecycleCtx, "save query requirement settings failed: "+diagnostic.ErrorKind(saveErr))
		}
	})
}
