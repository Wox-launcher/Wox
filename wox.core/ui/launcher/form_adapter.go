package launcher

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	woxcomponent "wox/ui/launcher/component"
	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"

	"github.com/shopspring/decimal"
)

type formFieldCallbacks struct {
	idPrefix         string
	labelWidth       float32
	stacked          bool
	settingsLayout   bool
	alignHotkeyRight bool
	hotkeyError      string
	imageScale       float32
	labelIcon        func(index int) (*woxui.Image, bool)
	richRuns         func(value string) []woxcomponent.TextFieldRichRun
	disabled         bool
	focus            func(index int)
	blur             func(index int)
	change           func(index, delta int)
	setText          func(index int, value string)
	// Settings owners opt into numeric controls and decide when a step persists.
	stepText          func(index int, value string)
	onKey             func(woxui.KeyEvent) bool
	openTable         func(index int)
	openChoice        func(index int, anchor woxui.Rect)
	openAIModelChoice func(index int, provider bool, anchor woxui.Rect)
	setAIModelName    func(index int, value string)
	finishAIModelEdit func(index int, value string)
	openAISettings    func()
	pickPath          func(index int)
	pickApp           func(index int)
	recordKey         func(index int)
	openModel         func(index int, anchor woxui.Rect)
	runServiceAction  func(actionID string)
	openLink          func(target string)
	serviceBusy       bool
	serviceError      string
	fieldErrors       map[string]string
}

// buildFormPanel maps action form state into the shared form view.
// formControlTheme applies Interface size to launcher forms without changing the shared launcher palette.
func (a *App) formControlTheme(snapshot viewSnapshot) woxcomponent.ControlTheme {
	theme := snapshot.palette.componentTheme().Controls
	theme.DensityScale = snapshot.densityMetrics.normalized().scale
	return theme
}

func (a *App) buildFormPanel(snapshot viewSnapshot, windowWidth float32) (woxwidget.Widget, float32, float32) {
	form := snapshot.form
	labelWidth := a.measureFormLabelWidth(form.action.Form, a.window, 60, 0)
	panelPadding := woxwidget.Insets{
		Left: snapshot.densityMetrics.scaled(14), Top: snapshot.densityMetrics.scaled(10),
		Right: snapshot.densityMetrics.scaled(14), Bottom: snapshot.densityMetrics.scaled(10),
	}
	panelMaximumWidth := snapshot.densityMetrics.scaled(formContentMaximumWidth) + panelPadding.Left + panelPadding.Right
	panelMaximumHeight := snapshot.densityMetrics.scaled(formContentMaximumHeight) + panelPadding.Top + panelPadding.Bottom
	panelWidth := min(panelMaximumWidth, max(float32(320), windowWidth-28))
	contentWidth := panelWidth - panelPadding.Left - panelPadding.Right
	rows := make([]woxwidget.Widget, 0, len(form.action.Form))
	for index, definition := range form.action.Form {
		rows = append(rows, woxwidget.Keyed{Key: formFieldRowKey("action-form", index), Child: a.buildFormDefinition(snapshot, index, definition, contentWidth, labelWidth, 0)})
	}
	panel := launcherview.FormPanel(launcherview.FormPanelProps{
		Width: panelWidth, MaximumHeight: panelMaximumHeight, Padding: panelPadding, Rows: rows,
		KeepVisibleKey: formFieldsKeepVisibleKey("action-form", form.formFieldsSnapshot),
		CancelLabel:    fmt.Sprintf("%s (Esc)", a.language.translate("i18n:ui_cancel")),
		SaveLabel:      fmt.Sprintf("%s (%s)", a.language.translate("i18n:ui_save"), strings.Join(formatHotkeyLabels(primaryHotkey("enter")), "+")),
		Theme:          a.formControlTheme(snapshot),
		OnCancel:       a.forms.closeFormAction, OnSave: a.forms.submitFormAction,
	})
	return panel, panelWidth, panelMaximumHeight
}

func (a *App) buildFormDefinition(snapshot viewSnapshot, index int, definition formDefinition, width, labelWidth, height float32) woxwidget.Widget {
	callbacks := formFieldCallbacks{idPrefix: "action-form", fieldErrors: snapshot.form.errors, labelWidth: labelWidth, focus: a.forms.focusFormField, change: a.forms.changeFormChoice, setText: a.forms.setFormText, onKey: a.forms.onFormKey, openTable: a.openActionFormTable, pickPath: a.forms.pickFormActionPath, recordKey: a.forms.recordActionFormHotkey}
	return a.buildFormField(snapshot.form.formFieldsSnapshot, callbacks, a.formControlTheme(snapshot), index, definition, width, height)
}

// measureFormLabelWidth mirrors Flutter's measured label column while allowing each form surface to keep its own bounds.
func (a *App) measureFormLabelWidth(definitions []formDefinition, window *woxui.Window, minimum, maximum float32) float32 {
	width := minimum
	if window == nil {
		return width
	}
	style := woxui.TextStyle{Size: woxcomponent.ControlTheme{DensityScale: a.appearance.densityMetrics.normalized().scale}.Scaled(13)}
	for _, definition := range definitions {
		labelKey := definition.Value.Label
		if labelKey == "" {
			labelKey = definition.Value.Title
		}
		if definition.Type == "table" {
			labelKey = formTableTitle(definition)
		}
		label := strings.TrimSpace(a.language.translate(labelKey))
		if label == "" {
			continue
		}
		if metrics, err := window.MeasureText(label, style); err == nil {
			width = max(width, metrics.Size.Width+8)
		}
	}
	if maximum > 0 {
		width = min(width, maximum)
	}
	return width
}

// buildFormField translates one private form definition into a reusable field view.
func (a *App) buildFormField(fields formFieldsSnapshot, callbacks formFieldCallbacks, palette woxcomponent.ControlTheme, index int, definition formDefinition, width, height float32) woxwidget.Widget {
	value := definition.Value
	switch definition.Type {
	case "stats":
		rows := make([]launcherview.FormStatsRow, 0, len(value.Rows))
		for _, row := range value.Rows {
			rows = append(rows, launcherview.FormStatsRow{Label: a.language.translate(row.Label), Value: row.Value})
		}
		return launcherview.FormStatsField(launcherview.FormStatsFieldProps{
			Width: width, Height: height, Title: a.language.translate(value.Title), Rows: rows, Theme: palette,
		})
	case "fileIndexService":
		actions := make([]launcherview.FormServiceAction, 0, len(value.Actions))
		for _, action := range value.Actions {
			actionID := action.ID
			actions = append(actions, launcherview.FormServiceAction{
				ID: action.ID, Label: a.language.translate(action.Label), Primary: action.Primary, Danger: action.Danger, Enabled: action.Enabled && !callbacks.serviceBusy,
				OnTap: func() {
					if callbacks.runServiceAction != nil {
						callbacks.runServiceAction(actionID)
					}
				},
			})
		}
		return launcherview.FormServiceField(launcherview.FormServiceFieldProps{
			ID: fmt.Sprintf("%s-field-%d", callbacks.idPrefix, index), Width: width, Height: height, LabelWidth: callbacks.labelWidth, Title: a.language.translate(value.Title), Description: a.language.translate(value.Description),
			Status: a.language.translate(value.Status), Detail: value.Detail, Error: callbacks.serviceError, Actions: actions, Theme: palette,
			OnOpenLink: callbacks.openLink,
		})
	case "head", "label", "newline":
		return launcherview.FormStaticField(launcherview.FormStaticFieldProps{Width: width, Height: height, Value: a.language.translate(value.Content), Kind: definition.Type, Theme: palette})
	case "textbox", "password", "dirPath", "filePath":
		return a.buildFormTextbox(fields, callbacks, palette, index, definition, width, height)
	case "checkbox":
		return a.buildFormChoice(fields, callbacks, palette, index, definition, width, height, fields.values[value.Key] == "true", "", nil)
	case "hotkey":
		return a.buildFormHotkey(fields, callbacks, palette, index, definition, width, height)
	case "app":
		return a.buildFormApp(fields, callbacks, palette, index, definition, width, height)
	case "selectAIModel":
		if callbacks.openAIModelChoice != nil {
			return a.buildFormAIModelField(fields, callbacks, palette, index, definition, width, height)
		}
		fallthrough
	case "select":
		selectedLabel := fields.values[value.Key]
		if definition.Type == "select" && value.IsMulti && callbacks.idPrefix == "plugin-settings" {
			labels := []string{}
			for _, selected := range strings.Split(selectedLabel, ",") {
				selected = strings.TrimSpace(selected)
				if selected == "" {
					continue
				}
				label := selected
				for _, option := range value.Options {
					if option.Value == selected {
						label = a.language.translate(option.Label)
						break
					}
				}
				labels = append(labels, label)
			}
			return a.buildFormChoice(fields, callbacks, palette, index, definition, width, height, false, strings.Join(labels, ", "), nil)
		}
		var selectedIcon *woxui.Image
		for _, option := range value.Options {
			if option.Value == selectedLabel {
				selectedLabel = a.language.translate(option.Label)
				if option.Icon.ImageType != "" && option.Icon.ImageData != "" {
					selectedIcon = a.imageForSurface(option.Icon, physicalImageSize(18, callbacks.imageScale), palette.Background)
				}
				break
			}
		}
		return a.buildFormChoice(fields, callbacks, palette, index, definition, width, height, false, selectedLabel, selectedIcon)
	case "table":
		return a.formTables.buildFormTableField(fields, callbacks, palette, index, definition, width, height)
	case "ocrModel":
		return a.buildFormModelField(fields, callbacks, palette, index, definition, width, height)
	default:
		return launcherview.FormStaticField(launcherview.FormStaticFieldProps{Width: width, Height: height, Value: fmt.Sprintf("Unsupported form field: %s", definition.Type), Kind: "unsupported", Theme: palette})
	}
}

// buildFormAIModelField maps the JSON-backed model value into Flutter's provider and model controls.
func (a *App) buildFormAIModelField(fields formFieldsSnapshot, callbacks formFieldCallbacks, palette woxcomponent.ControlTheme, index int, definition formDefinition, width, height float32) woxwidget.Widget {
	models := aiModelsFromOptions(definition.Value.Options)
	selected := aiModel{}
	_ = json.Unmarshal([]byte(fields.values[definition.Value.Key]), &selected)
	providerLabel := selected.Provider
	if selected.ProviderAlias != "" {
		providerLabel = selected.ProviderAlias
	}
	if providerLabel == "" {
		providerLabel = a.language.translate("i18n:ui_ai_model_selector_not_selected")
	}
	modelLabel := selected.Name
	if modelLabel == "" {
		modelLabel = a.language.translate("i18n:ui_ai_model_selector_not_selected")
	}

	var providerIcon *woxui.Image
	for _, provider := range a.aiSettings.ProviderCatalog() {
		if provider.Name == selected.Provider {
			providerIcon = a.imageForSurface(provider.Icon, physicalImageSize(18, callbacks.imageScale), palette.Background)
			break
		}
	}
	foreground := palette.Text
	return launcherview.FormAIModelField(launcherview.FormAIModelFieldProps{
		ID: fmt.Sprintf("%s-field-%d", callbacks.idPrefix, index), Label: a.language.translate(definition.Value.Label), Description: a.language.translate(definition.Value.Tooltip),
		Error:    callbacks.fieldErrors[definition.Value.Key],
		Provider: providerLabel, Model: modelLabel, ProviderIcon: providerIcon, ModelIcon: providerIcon, ModelsAvailable: len(models) > 0,
		ModelNameHint: a.language.translate("i18n:ui_ai_model_selector_model_name"),
		ManageLabel:   a.language.translate("i18n:ui_ai_model_selector_open_ai_settings"),
		Width:         width, Height: height, LabelWidth: callbacks.labelWidth, Focused: fields.active && fields.focused == index,
		EditIcon:   a.imageForTint(settingControlIconSource("edit"), &foreground, physicalImageSize(18, callbacks.imageScale)),
		ListIcon:   a.imageForTint(settingControlIconSource("list"), &foreground, physicalImageSize(18, callbacks.imageScale)),
		ManageIcon: a.imageForTint(settingControlIconSource("link"), &foreground, physicalImageSize(18, callbacks.imageScale)),
		Window:     a.formFieldNativeWindow(callbacks.idPrefix), Theme: palette,
		OnOpenLink:         callbacks.openLink,
		OnManageModels:     callbacks.openAISettings,
		OnProviderTap:      func(anchor woxui.Rect) { callbacks.openAIModelChoice(index, true, anchor) },
		OnModelTap:         func(anchor woxui.Rect) { callbacks.openAIModelChoice(index, false, anchor) },
		OnModelNameChanged: func(value string) { callbacks.setAIModelName(index, value) },
		OnFinishEdit:       func(value string) { callbacks.finishAIModelEdit(index, value) },
		OnEditModeChanged:  func(bool) { callbacks.focus(index) },
	})
}

func aiModelsFromOptions(options []formOption) []aiModel {
	models := make([]aiModel, 0, len(options))
	for _, option := range options {
		var model aiModel
		if json.Unmarshal([]byte(option.Value), &model) == nil && strings.TrimSpace(model.Name) != "" && strings.TrimSpace(model.Provider) != "" {
			models = append(models, model)
		}
	}
	return models
}

func (a *App) buildFormModelField(fields formFieldsSnapshot, callbacks formFieldCallbacks, palette woxcomponent.ControlTheme, index int, definition formDefinition, width, height float32) woxwidget.Widget {
	selectedID := fields.values[definition.Value.Key]
	selectedLabel := selectedID
	for _, option := range definition.Value.Options {
		if modelOptionID(option) != selectedID {
			continue
		}
		selectedLabel = modelOptionLabel(option)
		break
	}
	if strings.TrimSpace(selectedLabel) == "" {
		selectedLabel = a.language.translate("i18n:ui_ai_model_selector_not_selected")
	}
	return launcherview.FormModelField(launcherview.FormModelFieldProps{
		ID: fmt.Sprintf("%s-field-%d", callbacks.idPrefix, index), Label: a.language.translate(definition.Value.Label), Description: a.language.translate(definition.Value.Tooltip), Value: selectedLabel,
		Width: width, Height: height, LabelWidth: callbacks.labelWidth, Focused: fields.active && fields.focused == index, Theme: palette,
		OnOpenLink: callbacks.openLink,
		OnTap: func(anchor woxui.Rect) {
			callbacks.focus(index)
			if callbacks.openModel != nil {
				callbacks.openModel(index, anchor)
			}
		},
	})
}

func (a *App) buildFormApp(fields formFieldsSnapshot, callbacks formFieldCallbacks, palette woxcomponent.ControlTheme, index int, definition formDefinition, width, height float32) woxwidget.Widget {
	var app ignoredHotkeyApp
	_ = json.Unmarshal([]byte(fields.values[definition.Value.Key]), &app)
	name := app.Name
	if strings.TrimSpace(name) == "" {
		name = "Select application"
	}
	detail := app.Path
	if strings.TrimSpace(detail) == "" {
		detail = app.Identity
	}
	return launcherview.FormAppField(launcherview.FormAppFieldProps{
		ID: fmt.Sprintf("%s-field-%d", callbacks.idPrefix, index), Label: a.language.translate(definition.Value.Label), Name: name, Detail: compactFormTableText(detail, 64),
		Width: width, Height: height, Focused: fields.active && fields.focused == index, Theme: palette,
		OnTap: func() {
			callbacks.focus(index)
			if callbacks.pickApp != nil {
				callbacks.pickApp(index)
			}
		},
	})
}

func (a *App) buildFormHotkey(fields formFieldsSnapshot, callbacks formFieldCallbacks, palette woxcomponent.ControlTheme, index int, definition formDefinition, width, height float32) woxwidget.Widget {
	value := fields.values[definition.Value.Key]
	presentation := a.hotkeyRecording.hotkeyRecordingFieldStatus(callbacks.idPrefix, index)
	if !presentation.Active && callbacks.hotkeyError != "" {
		presentation.Status = callbacks.hotkeyError
		presentation.Error = true
	}
	if presentation.Active {
		value = presentation.Value
	}
	hold := strings.HasPrefix(strings.TrimSpace(value), "hold:")
	placeholder := a.language.translate("i18n:ui_hotkey_click_to_set")
	if presentation.Active {
		placeholder = a.language.translate("i18n:ui_hotkey_recording")
	}
	placement := launcherview.HotkeyStatusBelow
	if callbacks.settingsLayout {
		placement = launcherview.HotkeyStatusLeft
	}
	return launcherview.FormHotkeyField(launcherview.FormHotkeyFieldProps{
		ID: fmt.Sprintf("%s-field-%d", callbacks.idPrefix, index), Label: a.language.translate(definition.Value.Label), Description: a.language.translate(definition.Value.Tooltip),
		Value: value, Labels: formatHotkeyLabels(value), Placeholder: placeholder, Status: presentation.Status, StatusPlacement: placement, Recording: presentation.Active, Error: presentation.Error,
		FieldError: callbacks.fieldErrors[definition.Value.Key],
		Hold:       hold, HoldPrefix: a.language.translate("i18n:ui_hotkey_hold_prefix"),
		Width: width, Height: height, LabelWidth: callbacks.labelWidth, SettingsLayout: callbacks.settingsLayout, AlignRecorderRight: callbacks.alignHotkeyRight,
		Window: a.formFieldNativeWindow(callbacks.idPrefix), Theme: palette,
		OnOpenLink: callbacks.openLink,
		OnTap: func() {
			callbacks.focus(index)
			if callbacks.recordKey != nil {
				callbacks.recordKey(index)
			}
		},
		OnKey: callbacks.onKey,
		OnFocusChange: func(focused bool) {
			if focused {
				callbacks.focus(index)
				if callbacks.recordKey != nil {
					callbacks.recordKey(index)
				}
				return
			}
			if a.hotkeyRecording.hotkeyRecordingFieldStatus(callbacks.idPrefix, index).Active {
				a.hotkeyRecording.stopHotkeyRecording()
			}
		},
	})
}

func (a *App) buildFormChoice(fields formFieldsSnapshot, callbacks formFieldCallbacks, palette woxcomponent.ControlTheme, index int, definition formDefinition, width, height float32, checked bool, selectedLabel string, selectedIcon *woxui.Image) woxwidget.Widget {
	if definition.Type == "checkbox" {
		return launcherview.FormSwitchField(launcherview.FormSwitchFieldProps{
			Stacked: callbacks.stacked, Window: a.formFieldNativeWindow(callbacks.idPrefix),
			ID: fmt.Sprintf("%s-field-%d", callbacks.idPrefix, index), Label: a.language.translate(definition.Value.Label), Description: a.language.translate(definition.Value.Tooltip), Suffix: a.language.translate(definition.Value.Suffix),
			Error: callbacks.fieldErrors[definition.Value.Key], Width: width, Height: height, LabelWidth: callbacks.labelWidth, Checked: checked, Theme: palette,
			OnOpenLink: callbacks.openLink,
			OnChange: func(bool) {
				callbacks.focus(index)
				callbacks.change(index, 1)
			},
		})
	}
	props := launcherview.FormSelectFieldProps{
		Stacked: callbacks.stacked, Window: a.formFieldNativeWindow(callbacks.idPrefix),
		ID: fmt.Sprintf("%s-field-%d", callbacks.idPrefix, index), Label: a.language.translate(definition.Value.Label), Description: a.language.translate(definition.Value.Tooltip),
		Error: callbacks.fieldErrors[definition.Value.Key], Value: selectedLabel, Leading: selectedIcon,
		Width: width, Height: height, LabelWidth: callbacks.labelWidth, Focused: fields.active && fields.focused == index, Theme: palette,
		OnOpenLink: callbacks.openLink,
		OnTap: func() {
			callbacks.focus(index)
			callbacks.change(index, 1)
		},
	}
	if callbacks.openChoice != nil {
		props.OnTap = nil
		props.OnChoiceTap = func(anchor woxui.Rect) { callbacks.openChoice(index, anchor) }
	}
	return launcherview.FormSelectField(props)
}

func (a *App) buildFormTextbox(fields formFieldsSnapshot, callbacks formFieldCallbacks, palette woxcomponent.ControlTheme, index int, definition formDefinition, width, height float32) woxwidget.Widget {
	focused := fields.active && fields.focused == index
	state := fields.editing
	var controller *woxwidget.TextEditingController
	if !focused {
		state = woxui.TextEditingState{Text: fields.values[definition.Value.Key]}
	} else {
		controller = fields.editor
	}
	maxLines := min(8, max(1, definition.Value.MaxLines))
	var onBrowse func()
	if definition.Type == "dirPath" || definition.Type == "filePath" {
		onBrowse = func() {
			if callbacks.pickPath != nil {
				callbacks.pickPath(index)
			}
		}
	}
	var labelIcon *woxui.Image
	var hasLabelIcon bool
	if callbacks.labelIcon != nil {
		labelIcon, hasLabelIcon = callbacks.labelIcon(index)
	}
	var richRuns []woxcomponent.TextFieldRichRun
	if callbacks.richRuns != nil {
		richRuns = callbacks.richRuns(state.Text)
	}
	var stepper woxcomponent.NumberStepper
	if definition.Type == "textbox" && maxLines == 1 && callbacks.stepText != nil {
		for _, rule := range definition.Value.Validators {
			if rule.Type == "is_number" && (rule.Value.IsInteger || rule.Value.IsFloat) {
				stepper.Next = func(delta int) (string, bool) { return formNumberStep(state.Text, rule.Value, delta) }
				stepper.OnStep = func(value string) { callbacks.stepText(index, value) }
				break
			}
		}
	}
	return launcherview.FormTextField(launcherview.FormTextFieldProps{
		Stepper: stepper,
		Stacked: callbacks.stacked, RichRuns: richRuns, Disabled: callbacks.disabled || definition.readOnly,
		ID: fmt.Sprintf("%s-field-%d", callbacks.idPrefix, index), Label: a.language.translate(definition.Value.Label), LabelIcon: labelIcon, HasLabelIcon: hasLabelIcon, Description: a.language.translate(definition.Value.Tooltip), Suffix: a.language.translate(definition.Value.Suffix),
		Error: callbacks.fieldErrors[definition.Value.Key], Width: width, Height: height, LabelWidth: callbacks.labelWidth,
		State: state, Controller: controller, Focused: focused, Protected: definition.Type == "password", MaxLines: maxLines,
		Window: a.formFieldNativeWindow(callbacks.idPrefix), Theme: palette, OnBrowse: onBrowse, BrowseLabel: a.language.translate("i18n:ui_runtime_browse"),
		OnOpenLink: callbacks.openLink,
		OnFocus:    func() { callbacks.focus(index) },
		OnBlur: func() {
			if callbacks.blur != nil {
				callbacks.blur(index)
			}
		},
		OnChanged: func(value string) {
			if callbacks.setText != nil {
				callbacks.setText(index, value)
			}
		},
		OnKey: callbacks.onKey,
	})
}

// formNumberStep never rewrites an empty optional value until the user steps it.
// Start bounded fields at their minimum, preserving signed plugin settings.
func formNumberStep(value string, rule formValidatorValue, delta int) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		if rule.HasRange {
			return strconv.Itoa(rule.Min), delta > 0
		}
		value = "0"
	}
	if rule.IsInteger {
		n, err := strconv.Atoi(value)
		if err != nil || (delta < 0 && n == math.MinInt) || (delta > 0 && n == math.MaxInt) {
			return "", false
		}
		n += delta
		if rule.HasRange && (n < rule.Min || n > rule.Max) {
			return "", false
		}
		return strconv.Itoa(n), true
	}
	n, err := strconv.ParseFloat(value, 64)
	next := n + float64(delta)
	if err != nil || math.IsNaN(next) || math.IsInf(next, 0) || next == n {
		return "", false
	}
	// Keep the editable value decimal when stepping across zero (e.g. 1.1 - 1).
	return decimal.NewFromFloat(n).Add(decimal.NewFromInt(int64(delta))).String(), true
}
