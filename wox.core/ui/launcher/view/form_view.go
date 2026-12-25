package view

import (
	"strings"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

const formAIModelControlHeight = woxcomponent.SettingsControlHeight

// FormPanelProps contains the prepared rows and actions rendered by a launcher form.
type FormPanelProps struct {
	Width          float32
	MaximumHeight  float32
	Padding        woxwidget.Insets
	Rows           []woxwidget.Widget
	KeepVisibleKey woxwidget.Key
	CancelLabel    string
	SaveLabel      string
	Theme          woxcomponent.ControlTheme
	OnCancel       func()
	OnSave         func()
}

// FormPanel builds the shared launcher form shell.
func FormPanel(props FormPanelProps) woxwidget.Widget {
	padding := props.Padding
	if padding == (woxwidget.Insets{}) {
		padding = woxwidget.Insets{Left: 14, Top: 10, Right: 14, Bottom: 10}
	}
	contentWidth := props.Width - padding.Left - padding.Right
	bodyMaximumHeight := max(float32(1), props.MaximumHeight-padding.Top-padding.Bottom-46)
	body := woxwidget.ScrollView{
		Key: "form-scroll", ID: "form-scroll", Width: contentWidth, MaxHeight: bodyMaximumHeight,
		KeepVisibleKey: props.KeepVisibleKey,
		Child:          woxwidget.Flex{Axis: woxwidget.Vertical, Children: props.Rows},
	}
	buttons := woxwidget.Align{Width: contentWidth, Height: 36, Horizontal: 1, Vertical: 0.5, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 12, Children: []woxwidget.Widget{
		woxcomponent.WoxButton(woxcomponent.ButtonProps{ID: "form-cancel", Label: props.CancelLabel, Variant: woxcomponent.ButtonSecondary, OnTap: props.OnCancel, Theme: props.Theme}),
		woxcomponent.WoxButton(woxcomponent.ButtonProps{ID: "form-save", Label: props.SaveLabel, Variant: woxcomponent.ButtonPrimary, OnTap: props.OnSave, Theme: props.Theme}),
	}}}
	return woxwidget.Container{
		Width: props.Width, Radius: 12, Floating: true, Color: props.Theme.Surface, BorderColor: props.Theme.Border, BorderWidth: 1,
		Padding: padding,
		Child:   woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 10, Children: []woxwidget.Widget{body, buttons}},
	}
}

// FormStaticFieldProps contains one non-interactive form row.
type FormStaticFieldProps struct {
	Width  float32
	Height float32
	Value  string
	Kind   string
	Theme  woxcomponent.ControlTheme
}

const (
	formStatsCardRadius     = float32(8)
	formStatsCardPadding    = float32(16)
	formStatsTitleGap       = float32(12)
	formStatsRowGap         = float32(8)
	formStatsRowHeight      = float32(24)
	formStatsOuterTopPad    = float32(16)
	formStatsOuterBottomPad = float32(12)
)

// FormStatsRow is one read-only label/value pair inside a stats card.
type FormStatsRow struct {
	Label string
	Value string
}

// FormStatsFieldProps contains one quiet key/value summary card.
type FormStatsFieldProps struct {
	Width  float32
	Height float32
	Title  string
	Rows   []FormStatsRow
	Theme  woxcomponent.ControlTheme
}

// FormStatsField builds a full-width read-only summary card for plugin settings.
func FormStatsField(props FormStatsFieldProps) woxwidget.Widget {
	rows := make([]woxwidget.Widget, 0, len(props.Rows))
	innerWidth := max(float32(0), props.Width)
	contentWidth := max(float32(0), innerWidth-formStatsCardPadding*2)
	for _, row := range props.Rows {
		rows = append(rows, woxwidget.Container{
			Width:  contentWidth,
			Height: formStatsRowHeight,
			Child: woxwidget.Flex{
				Axis: woxwidget.Horizontal, CrossAxisAlignment: woxwidget.CrossAxisCenter,
				Children: []woxwidget.Widget{
					woxwidget.Text{Value: row.Label, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: props.Theme.TextSecondary},
					woxwidget.Expanded{Child: woxwidget.Painter{}},
					woxwidget.Text{Value: row.Value, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsControlFontSize)}, Color: props.Theme.Text},
				},
			},
		})
	}
	card := woxwidget.Container{
		Width: innerWidth, Radius: formStatsCardRadius, Color: props.Theme.InputBackground,
		BorderColor: props.Theme.Border, BorderWidth: 1, Padding: woxwidget.UniformInsets(formStatsCardPadding),
		Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: formStatsTitleGap, Children: []woxwidget.Widget{
			woxwidget.Text{Value: props.Title, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsLabelFontSize), Weight: woxui.FontWeightSemibold}, Color: props.Theme.Text},
			woxwidget.Flex{Axis: woxwidget.Vertical, Gap: formStatsRowGap, Children: rows},
		}},
	}
	return woxwidget.Semantics{
		Role: woxui.AccessibilityRoleGroup, Label: props.Title,
		Child: woxwidget.Container{
			Width:   innerWidth,
			Height:  props.Height,
			Padding: woxwidget.Insets{Top: formStatsOuterTopPad, Bottom: formStatsOuterBottomPad},
			Child:   card,
		},
	}
}

// FormServiceAction is one button in a Wox-owned service status row.
type FormServiceAction struct {
	ID      string
	Label   string
	Primary bool
	Danger  bool
	Enabled bool
	OnTap   func()
}

// FormServiceFieldProps contains one service state and its lifecycle actions.
type FormServiceFieldProps struct {
	ID          string
	Width       float32
	Height      float32
	LabelWidth  float32
	Title       string
	Description string
	Status      string
	Detail      string
	Error       string
	Actions     []FormServiceAction
	Theme       woxcomponent.ControlTheme
	OnOpenLink  func(string)
}

// FormServiceField builds the same label/control/help layout used by switch rows.
func FormServiceField(props FormServiceFieldProps) woxwidget.Widget {
	row := []woxwidget.Widget{
		woxwidget.Text{Value: props.Status, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsControlFontSize), Weight: woxui.FontWeightSemibold}, Color: props.Theme.Text},
	}
	if tag := formServiceVersionLabel(props.Detail); tag != "" {
		row = append(row, woxcomponent.WoxTag(tag, props.Theme.TextSecondary, props.Theme))
	} else if detail := strings.TrimSpace(props.Detail); detail != "" {
		row = append(row, woxwidget.Text{Value: detail, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: props.Theme.TextSecondary})
	}
	row = append(row, woxwidget.Expanded{Child: woxwidget.Painter{}})
	for _, action := range props.Actions {
		row = append(row, woxcomponent.WoxButton(woxcomponent.ButtonProps{
			ID: "service-action-" + action.ID, Label: action.Label, Variant: woxcomponent.ButtonSecondary, Disabled: !action.Enabled, OnTap: action.OnTap, Theme: props.Theme,
		}))
	}
	control := woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 8, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: row}
	if props.Error != "" {
		control = woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 4, Children: []woxwidget.Widget{
			control,
			woxwidget.Semantics{Role: woxui.AccessibilityRoleText, Label: props.Error, LiveRegion: woxui.AccessibilityLiveRegionPolite, Child: woxwidget.Text{
				Value: props.Error, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: props.Theme.Error,
			}},
		}}
	}
	return woxwidget.Semantics{Role: woxui.AccessibilityRoleGroup, Label: props.Title, Description: props.Description, Child: formFieldLayout(
		props.ID, props.Title, props.Description, props.Width, props.Height, props.LabelWidth, control, woxcomponent.SettingsControlHeight, props.Theme, props.OnOpenLink, nil,
	)}
}

// formServiceVersionLabel turns an installed or pending version into a compact tag label.
func formServiceVersionLabel(detail string) string {
	detail = strings.TrimSpace(detail)
	if !formServiceVersionLike(detail) {
		return ""
	}
	if from, to, ok := strings.Cut(detail, " → "); ok {
		return formServiceVersionPrefix(from) + " → " + formServiceVersionPrefix(to)
	}
	return formServiceVersionPrefix(detail)
}

func formServiceVersionPrefix(version string) string {
	version = strings.TrimSpace(version)
	if version == "" || strings.HasPrefix(strings.ToLower(version), "v") {
		return version
	}
	return "v" + version
}

func formServiceVersionLike(detail string) bool {
	if from, to, ok := strings.Cut(detail, " → "); ok {
		return formServiceSingleVersionLike(from) && formServiceSingleVersionLike(to)
	}
	return formServiceSingleVersionLike(detail)
}

func formServiceSingleVersionLike(version string) bool {
	version = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(version)), "v")
	if version == "" || !strings.Contains(version, ".") {
		return false
	}
	for _, r := range version {
		if (r < '0' || r > '9') && r != '.' {
			return false
		}
	}
	return true
}

// FormStaticField builds a heading, label, spacer, or unsupported field row.
func FormStaticField(props FormStaticFieldProps) woxwidget.Widget {
	if props.Kind == "newline" {
		height := props.Height
		if height <= 0 {
			height = 12
		}
		return woxwidget.Painter{Width: props.Width, Height: height}
	}
	if props.Kind == "head" {
		// Compact form fields already supply one content gap before the divider.
		return woxwidget.Container{
			Width:   props.Width,
			Padding: woxwidget.Insets{Top: props.Theme.Scaled(woxcomponent.SettingsSectionGap) - props.Theme.Scaled(woxcomponent.SettingsContentGap)},
			Child: woxcomponent.WoxSectionHeader(woxcomponent.SectionHeaderProps{
				Label: props.Value, Width: props.Width, Theme: props.Theme,
			}),
		}
	}
	style := woxui.TextStyle{Size: props.Theme.Scaled(12)}
	color := props.Theme.TextSecondary
	padding := woxwidget.Insets{Top: 8}
	if props.Kind == "unsupported" {
		style = woxui.TextStyle{Size: props.Theme.Scaled(11)}
		padding.Top = 10
	}
	if props.Kind == "label" && props.Height <= 0 {
		// Allow dynamic status labels in plugin settings to wrap instead of overflowing horizontally.
		padding.Bottom = 4
		return woxwidget.Container{
			Width:   props.Width,
			Padding: padding,
			Child: woxwidget.TextBlock{
				Value:         props.Value,
				Width:         props.Width,
				MinLineHeight: props.Theme.Scaled(18),
				Style:         style,
				Color:         color,
			},
		}
	}
	height := props.Height
	if height <= 0 {
		height = 34
	}
	return woxwidget.Container{Width: props.Width, Height: height, Padding: padding, Child: woxwidget.Text{Value: props.Value, Style: style, Color: color}}
}

// FormModelFieldProps contains one model selector row.
type FormModelFieldProps struct {
	ID          string
	Label       string
	Description string
	Value       string
	Width       float32
	Height      float32
	LabelWidth  float32
	Focused     bool
	Theme       woxcomponent.ControlTheme
	OnTap       func(woxui.Rect)
	OnOpenLink  func(string)
}

// FormModelField builds the same compact outlined dropdown trigger used by Flutter.
func FormModelField(props FormModelFieldProps) woxwidget.Widget {
	controlWidth := formFieldControlWidth(props.Width, props.LabelWidth)
	control := woxcomponent.WoxDropdown(woxcomponent.DropdownProps{
		ID: props.ID, Label: props.Label, Value: props.Value, Width: controlWidth, Height: woxcomponent.SettingsControlHeight, Outline: formDropdownOutline(props.Focused, props.Theme),
		Foreground: props.Theme.Text, Secondary: props.Theme.TextSecondary, Theme: props.Theme, OnTapBounds: props.OnTap,
	})
	return formFieldLayout(props.ID, props.Label, props.Description, props.Width, props.Height, props.LabelWidth, control, woxcomponent.SettingsControlHeight, props.Theme, props.OnOpenLink, nil)
}

// FormAppFieldProps contains one application selector row.
type FormAppFieldProps struct {
	ID      string
	Label   string
	Name    string
	Detail  string
	Width   float32
	Height  float32
	Focused bool
	Theme   woxcomponent.ControlTheme
	OnTap   func()
}

// FormAppField builds an application selector row.
func FormAppField(props FormAppFieldProps) woxwidget.Widget {
	fieldWidth := props.Width - 142
	value := woxwidget.Gesture{ID: props.ID, OnTap: props.OnTap, Child: woxwidget.Container{
		Width: fieldWidth, Height: 42, Radius: 8, Color: formFieldBackground(props.Focused, props.Theme), Padding: woxwidget.Insets{Left: 12, Top: 7, Right: 12},
		Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 3, Children: []woxwidget.Widget{
			woxwidget.Text{Value: props.Name, Style: woxui.TextStyle{Size: props.Theme.Scaled(12), Weight: woxui.FontWeightSemibold}, Color: props.Theme.Text},
			woxwidget.Text{Value: props.Detail, Style: woxui.TextStyle{Size: props.Theme.Scaled(9)}, Color: props.Theme.TextSecondary},
		}},
	}}
	return woxwidget.Container{Width: props.Width, Height: props.Height, Padding: woxwidget.Insets{Top: 7}, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 10, Children: []woxwidget.Widget{
		formFieldLabel(props.Label, 132, 42, 11, props.Theme, woxui.FontWeightRegular), value,
	}}}
}

// HotkeyStatusPlacement puts recording/conflict text relative to the recorder.
type HotkeyStatusPlacement uint8

const (
	// HotkeyStatusAuto keeps the side hint: left in Settings, right in ordinary forms.
	HotkeyStatusAuto HotkeyStatusPlacement = iota
	HotkeyStatusLeft
	HotkeyStatusRight
	HotkeyStatusBelow
)

// FormHotkeyFieldProps contains one Flutter-parity hotkey recorder row.
type FormHotkeyFieldProps struct {
	ID                 string
	Label              string
	Description        string
	Value              string
	Labels             []string
	Placeholder        string
	Status             string
	FieldError         string
	StatusPlacement    HotkeyStatusPlacement
	Width              float32
	Height             float32
	LabelWidth         float32
	SettingsLayout     bool
	AlignRecorderRight bool
	Recording          bool
	Error              bool
	Hold               bool
	HoldPrefix         string
	Window             *woxui.Window
	Theme              woxcomponent.ControlTheme
	OnTap              func()
	OnFocusChange      func(bool)
	OnKey              func(woxui.KeyEvent) bool
	OnOpenLink         func(string)
}

// FormHotkeyField builds the shared recorder row for form and built-in settings layouts.
func FormHotkeyField(props FormHotkeyFieldProps) woxwidget.Widget {
	description := props.Description
	if (props.Recording || props.Error) && props.Status != "" {
		description = strings.TrimSpace(description + " " + props.Status)
	}
	recorder, recorderWidth := woxcomponent.WoxHotkeyRecorder(woxcomponent.HotkeyRecorderProps{
		ID: props.ID, Labels: props.Labels, Placeholder: props.Placeholder, Focused: props.Recording, Error: props.Error || props.FieldError != "", Hold: props.Hold, HoldPrefix: props.HoldPrefix,
		Window: props.Window, Theme: props.Theme, OnFocusChange: props.OnFocusChange, OnKey: props.OnKey,
	})
	recorder = woxwidget.Semantics{
		Key: woxwidget.Key(props.ID), AutomationID: props.ID, Role: woxui.AccessibilityRoleButton, Label: props.Label, Description: description,
		Value:   props.Value,
		Actions: []woxui.AccessibilityAction{woxui.AccessibilityActionActivate},
		OnAction: func(action woxui.AccessibilityAction, _ string) error {
			if action == woxui.AccessibilityActionActivate && props.OnTap != nil {
				props.OnTap()
			}
			return nil
		},
		Child: woxwidget.Gesture{ID: props.ID, OnTap: props.OnTap, Child: recorder},
	}
	controlWidth := formFieldControlWidth(props.Width, props.LabelWidth)
	statusGap := float32(12)
	recorderSlot := woxwidget.Align{Width: recorderWidth, Height: woxcomponent.SettingsControlHeight, Vertical: 0.5, Child: recorder}
	recorderChild := woxwidget.StackChild{Child: recorderSlot}
	if props.AlignRecorderRight {
		recorderChild = woxwidget.StackChild{Right: 0, AnchorRight: true, Child: recorderSlot}
	}
	controlChildren := []woxwidget.StackChild{recorderChild}
	settingsLabelWidth := props.LabelWidth
	showStatus := (props.Recording || props.Error) && props.Status != ""
	placement := resolveHotkeyStatusPlacement(props)
	if props.SettingsLayout {
		const (
			edgeInset             = woxcomponent.SettingsFieldInset
			minimumLabelWidth     = float32(180)
			preferredControlWidth = woxcomponent.SettingsChoiceControlWidth
		)
		availableWidth := woxcomponent.SettingsFieldColumnsWidth(props.Width)
		if availableWidth < minimumLabelWidth {
			settingsLabelWidth = availableWidth
		} else {
			settingsLabelWidth = min(props.LabelWidth, max(minimumLabelWidth, availableWidth-preferredControlWidth))
		}
		// The settings field reserves a 2px inset on both sides, so keep the
		// responsive label, gap, and recorder column inside the field's content width.
		controlWidth = max(float32(0), availableWidth-settingsLabelWidth)
		controlChildren[0] = woxwidget.StackChild{Right: edgeInset, AnchorRight: true, Child: recorderSlot}
	}
	if showStatus && placement != HotkeyStatusBelow && controlWidth > recorderWidth+statusGap {
		status := hotkeyStatusText(props.Theme, props.Status, props.Error)
		if props.SettingsLayout && placement == HotkeyStatusLeft {
			const labelGap = woxcomponent.SettingsLabelControlGap
			recorderLeft := controlWidth - woxcomponent.SettingsFieldInset - recorderWidth
			hintLeft := -settingsLabelWidth - labelGap
			hintWidth := max(float32(0), recorderLeft-statusGap-hintLeft)
			// Flutter positions the hint from its actual render box. Clip Go's wider overflow area before the recorder so fallback glyphs cannot outpaint measured text bounds.
			controlChildren = append(controlChildren, woxwidget.StackChild{Left: hintLeft, Child: woxwidget.Align{Width: hintWidth, Height: woxcomponent.SettingsControlHeight, Vertical: 0.5, Child: woxwidget.Clip{
				Width: hintWidth, Height: 22, Child: woxwidget.Align{Width: hintWidth, Height: 22, Horizontal: 1, Vertical: 0.5, Child: status},
			}}})
		} else if placement == HotkeyStatusLeft {
			hintWidth := max(float32(0), controlWidth-recorderWidth-statusGap)
			controlChildren = append(controlChildren, woxwidget.StackChild{Left: 0, Child: woxwidget.Align{Width: hintWidth, Height: woxcomponent.SettingsControlHeight, Vertical: 0.5, Child: woxwidget.Clip{
				Width: hintWidth, Height: 22, Child: status,
			}}})
		} else {
			statusWidth := max(float32(0), controlWidth-recorderWidth-statusGap)
			controlChildren = append(controlChildren, woxwidget.StackChild{Left: recorderWidth + statusGap, Child: woxwidget.Align{Width: statusWidth, Height: woxcomponent.SettingsControlHeight, Vertical: 0.5, Child: status}})
		}
	}
	var control woxwidget.Widget = woxwidget.Stack{Width: controlWidth, Height: woxcomponent.SettingsControlHeight, Children: controlChildren}
	if props.SettingsLayout {
		return woxcomponent.WoxSettingField(woxcomponent.SettingFieldProps{
			Label: props.Label, Description: props.Description, Width: props.Width, LabelWidth: settingsLabelWidth,
			Child: control, Theme: props.Theme,
		})
	}
	if showStatus && placement == HotkeyStatusBelow {
		status := hotkeyStatusText(props.Theme, props.Status, props.Error)
		control = woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 4, Children: []woxwidget.Widget{
			control,
			woxwidget.TextBlock{
				Value: props.Status, Width: controlWidth, LineHeight: props.Theme.Scaled(18),
				Style: status.Style, Color: status.Color,
			},
		}}
	}
	control = formFieldControlWithError(props.ID, props.FieldError, control, props.Theme)
	return formFieldLayout(props.ID, props.Label, props.Description, props.Width, props.Height, props.LabelWidth, control, woxcomponent.SettingsControlHeight, props.Theme, props.OnOpenLink, props.Window)
}

// resolveHotkeyStatusPlacement maps Auto onto the legacy Settings-left / form-right hint.
func resolveHotkeyStatusPlacement(props FormHotkeyFieldProps) HotkeyStatusPlacement {
	if props.StatusPlacement != HotkeyStatusAuto {
		return props.StatusPlacement
	}
	if props.SettingsLayout || props.AlignRecorderRight {
		return HotkeyStatusLeft
	}
	return HotkeyStatusRight
}

// hotkeyStatusText keeps ordinary recording guidance quiet and makes conflicts stand out.
func hotkeyStatusText(theme woxcomponent.ControlTheme, value string, isError bool) woxwidget.Text {
	text := woxwidget.Text{Value: value, Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsHelpFontSize), Weight: woxui.FontWeightRegular}, Color: theme.TextSecondary}
	if isError {
		text.Color = theme.Error
		text.Style.Weight = woxui.FontWeightSemibold
	} else if text.Color.A == 0 {
		text.Color = theme.Text
	}
	return text
}

// FormSwitchFieldProps contains one Flutter-style plugin boolean row.
type FormSwitchFieldProps struct {
	Stacked     bool
	Window      *woxui.Window
	ID          string
	Label       string
	Description string
	Suffix      string
	Error       string
	Width       float32
	Height      float32
	LabelWidth  float32
	Checked     bool
	Theme       woxcomponent.ControlTheme
	OnChange    func(bool)
	OnOpenLink  func(string)
}

// FormButtonFieldProps is one settings row whose control is a button.
type FormButtonFieldProps struct {
	ID          string
	Label       string
	Description string
	ButtonID    string
	ButtonLabel string
	Disabled    bool
	Width       float32
	Height      float32
	LabelWidth  float32
	Theme       woxcomponent.ControlTheme
	OnTap       func()
	OnOpenLink  func(string)
}

// FormButtonField places a title on the left and a button on the right, with help text under the button.
func FormButtonField(props FormButtonFieldProps) woxwidget.Widget {
	button := woxcomponent.WoxButton(woxcomponent.ButtonProps{
		ID: props.ButtonID, Label: props.ButtonLabel, Variant: woxcomponent.ButtonSecondary,
		Disabled: props.Disabled, IntrinsicWidth: true, Height: woxcomponent.SettingsControlHeight,
		Theme: props.Theme, OnTap: props.OnTap,
	})
	control := woxwidget.Flex{Axis: woxwidget.Horizontal, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{button}}
	return formFieldLayout(props.ID, props.Label, props.Description, props.Width, props.Height, props.LabelWidth, control, woxcomponent.SettingsControlHeight, props.Theme, props.OnOpenLink, nil)
}

// FormSwitchField builds a real switch instead of exposing the boolean as text.
func FormSwitchField(props FormSwitchFieldProps) woxwidget.Widget {
	var control woxwidget.Widget = woxcomponent.WoxSwitch(woxcomponent.SwitchProps{ID: props.ID, Label: props.Label, Value: props.Checked, OnChange: props.OnChange, Theme: props.Theme})
	if strings.TrimSpace(props.Suffix) != "" {
		control = woxwidget.Flex{
			Axis:               woxwidget.Horizontal,
			Gap:                8,
			CrossAxisAlignment: woxwidget.CrossAxisCenter,
			Children: []woxwidget.Widget{
				control,
				woxcomponent.WoxTag(props.Suffix, props.Theme.TextSecondary, props.Theme),
			},
		}
	}
	control = formFieldControlWithError(props.ID, props.Error, control, props.Theme)
	if props.Stacked {
		return stackedFormField(props.ID, props.Label, nil, false, props.Description, props.Width, control, props.Theme, props.OnOpenLink, props.Window)
	}
	return formFieldLayout(props.ID, props.Label, props.Description, props.Width, props.Height, props.LabelWidth, control, 24, props.Theme, props.OnOpenLink, nil)
}

// FormSelectFieldProps contains one outlined form dropdown.
type FormSelectFieldProps struct {
	Stacked     bool
	Window      *woxui.Window
	ID          string
	Label       string
	Description string
	Error       string
	Value       string
	Leading     *woxui.Image
	Width       float32
	Height      float32
	LabelWidth  float32
	Focused     bool
	Theme       woxcomponent.ControlTheme
	OnTap       func()
	OnChoiceTap func(woxui.Rect)
	OnOpenLink  func(string)
}

// FormSelectField builds an expanded dropdown with the same value and indicator split as Flutter.
func FormSelectField(props FormSelectFieldProps) woxwidget.Widget {
	controlWidth := formFieldControlWidth(props.Width, props.LabelWidth)
	controlHeight := woxcomponent.SettingsControlHeight
	if props.Stacked {
		controlWidth = props.Width
		controlHeight = props.Theme.Scaled(controlHeight)
	}
	control := woxcomponent.WoxDropdown(woxcomponent.DropdownProps{
		ID: props.ID, Label: props.Label, Value: props.Value, Leading: props.Leading, Width: controlWidth, Height: controlHeight, Outline: formDropdownOutline(props.Focused, props.Theme),
		Foreground: props.Theme.Text, Secondary: props.Theme.TextSecondary, Theme: props.Theme, OnTap: props.OnTap, OnTapBounds: props.OnChoiceTap,
	})
	control = formFieldControlWithError(props.ID, props.Error, control, props.Theme)
	if props.Stacked {
		return stackedFormField(props.ID, props.Label, nil, false, props.Description, props.Width, control, props.Theme, props.OnOpenLink, props.Window)
	}
	return formFieldLayout(props.ID, props.Label, props.Description, props.Width, props.Height, props.LabelWidth, control, controlHeight, props.Theme, props.OnOpenLink, nil)
}

// FormAIModelFieldProps contains Flutter's two-part provider/model selector state.
type FormAIModelFieldProps struct {
	ID                 string
	Label              string
	Description        string
	Error              string
	Provider           string
	Model              string
	ModelNameHint      string
	ProviderIcon       *woxui.Image
	ModelIcon          *woxui.Image
	EditIcon           *woxui.Image
	ListIcon           *woxui.Image
	ManageIcon         *woxui.Image
	ManageLabel        string
	ModelsAvailable    bool
	Width              float32
	Height             float32
	LabelWidth         float32
	Focused            bool
	Window             *woxui.Window
	Theme              woxcomponent.ControlTheme
	OnProviderTap      func(woxui.Rect)
	OnModelTap         func(woxui.Rect)
	OnModelNameChanged func(string)
	OnFinishEdit       func(string)
	OnEditModeChanged  func(bool)
	OnManageModels     func()
	OnOpenLink         func(string)
}

// FormAIModelField retains only edit-mode and text interaction state; the committed model stays in the form.
func FormAIModelField(props FormAIModelFieldProps) woxwidget.Widget {
	return woxwidget.Stateful{
		Key: woxwidget.Key(props.ID + "-ai-model"), Type: (*formAIModelFieldState)(nil), Widget: props,
		CreateState: func() woxwidget.State { return &formAIModelFieldState{} },
	}
}

type formAIModelFieldState struct {
	editing    bool
	controller *woxwidget.TextEditingController
	focusNode  *woxwidget.FocusNode
}

func (s *formAIModelFieldState) InitState(_ woxwidget.StateContext, widget any) {
	props := widget.(FormAIModelFieldProps)
	s.controller = woxwidget.NewTextEditingController(props.Model)
	s.focusNode = woxwidget.NewFocusNode()
}

func (s *formAIModelFieldState) DidUpdateWidget(_ woxwidget.StateContext, oldWidget, newWidget any) {
	oldProps := oldWidget.(FormAIModelFieldProps)
	props := newWidget.(FormAIModelFieldProps)
	if !s.editing && oldProps.Model != props.Model {
		s.controller.SetText(props.Model, false)
	}
}

func (s *formAIModelFieldState) Build(context woxwidget.StateContext, widget any) woxwidget.Widget {
	props := widget.(FormAIModelFieldProps)
	controlWidth := formFieldControlWidth(props.Width, props.LabelWidth)
	editWidth := woxcomponent.SettingsControlHeight
	gap := float32(8)
	selectorsWidth := max(float32(0), controlWidth-editWidth-gap)
	providerWidth := max(float32(90), (selectorsWidth-gap)/3)
	modelWidth := max(float32(120), selectorsWidth-gap-providerWidth)
	outline := formDropdownOutline(props.Focused, props.Theme)

	provider := woxcomponent.WoxDropdown(woxcomponent.DropdownProps{
		ID: props.ID + "-provider", Label: props.Label + " provider", Value: props.Provider, Leading: props.ProviderIcon,
		Width: providerWidth, Height: formAIModelControlHeight, Outline: outline, Foreground: props.Theme.Text, Secondary: props.Theme.TextSecondary,
		Theme: props.Theme, OnTapBounds: props.OnProviderTap,
	})
	var model woxwidget.Widget
	if s.editing {
		model = woxcomponent.WoxTextField(woxcomponent.TextFieldProps{
			ID: props.ID + "-name", Label: props.Label, Hint: props.ModelNameHint, Width: modelWidth, Height: formAIModelControlHeight, Radius: 4,
			Padding: woxwidget.Insets{Left: 10, Top: 6, Right: 9, Bottom: 6}, Transparent: true, BorderColor: formFieldOutline(props.Focused, props.Theme), BorderWidth: 1,
			Style: woxui.TextStyle{Size: 13}, Controller: s.controller, FocusNode: s.focusNode, Autofocus: true, MaxLines: 1, Window: props.Window, Theme: props.Theme,
			OnChanged: props.OnModelNameChanged,
		})
	} else {
		model = woxcomponent.WoxDropdown(woxcomponent.DropdownProps{
			ID: props.ID + "-model", Label: props.Label + " model", Value: props.Model, Leading: props.ModelIcon,
			Width: modelWidth, Height: formAIModelControlHeight, Outline: outline, Foreground: props.Theme.Text, Secondary: props.Theme.TextSecondary,
			Theme: props.Theme, OnTapBounds: props.OnModelTap,
		})
	}

	hoverBackground := props.Theme.TextSecondary
	hoverBackground.A = 26
	var action woxwidget.Widget
	// With no selected model the edit-name control is dead. Offer AI settings instead
	// so the paperclip/link next to "Not selected" actually does something.
	if props.OnManageModels != nil && !s.editing && (props.Model == "" || !props.ModelsAvailable) {
		label := props.ManageLabel
		if label == "" {
			label = "Open AI settings"
		}
		action = woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
			ID: props.ID + "-manage", Label: label, Icon: woxwidget.Image{Source: props.ManageIcon, Width: 18, Height: 18},
			Width: editWidth, Height: formAIModelControlHeight, Radius: 4, HoverBackground: hoverBackground, FocusRingColor: props.Theme.Focus,
			OnTap: props.OnManageModels,
		})
	} else {
		icon := props.EditIcon
		buttonLabel := "Edit model name"
		if s.editing {
			icon = props.ListIcon
			buttonLabel = "Choose a configured model"
		}
		toggleEditing := func() {
			if s.editing && props.OnFinishEdit != nil {
				props.OnFinishEdit(s.controller.Text())
			}
			if props.OnEditModeChanged != nil {
				props.OnEditModeChanged(!s.editing)
			}
			context.SetState(func() { s.editing = !s.editing })
		}
		action = woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
			ID: props.ID + "-edit", Label: buttonLabel, Icon: woxwidget.Image{Source: icon, Width: 18, Height: 18},
			Width: editWidth, Height: formAIModelControlHeight, Radius: 4, HoverBackground: hoverBackground, FocusRingColor: props.Theme.Focus,
			Disabled: !props.ModelsAvailable || props.Model == "", OnTap: toggleEditing,
		})
	}
	control := woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: gap, Children: []woxwidget.Widget{provider, model, action}}
	return formFieldLayout(props.ID, props.Label, props.Description, props.Width, props.Height, props.LabelWidth, formFieldControlWithError(props.ID, props.Error, control, props.Theme), formAIModelControlHeight, props.Theme, props.OnOpenLink, props.Window)
}

func (s *formAIModelFieldState) Dispose() {}

// Form field label icon metrics for rows that display a leading icon beside the label.
const (
	FormFieldLabelIconSize = float32(20)
	FormFieldLabelIconGap  = float32(8)
)

// FormTextFieldProps contains one editable form row.
type FormTextFieldProps struct {
	Stepper      woxcomponent.NumberStepper
	Stacked      bool
	ID           string
	Label        string
	LabelIcon    *woxui.Image
	RichRuns     []woxcomponent.TextFieldRichRun
	Disabled     bool
	HasLabelIcon bool
	Description  string
	Error        string
	Suffix       string
	Width        float32
	Height       float32
	LabelWidth   float32
	State        woxui.TextEditingState
	Controller   *woxwidget.TextEditingController
	Focused      bool
	Protected    bool
	MaxLines     int
	Window       *woxui.Window
	Theme        woxcomponent.ControlTheme
	OnFocus      func()
	OnBlur       func()
	OnChanged    func(string)
	OnKey        func(woxui.KeyEvent) bool
	OnBrowse     func()
	BrowseLabel  string
	OnOpenLink   func(string)
}

// FormTextField builds a shared text input row with an optional directory picker.
func FormTextField(props FormTextFieldProps) woxwidget.Widget {
	fieldWidth := formFieldControlWidth(props.Width, props.LabelWidth)
	if props.Stacked {
		fieldWidth = props.Width
	}
	inputWidth := fieldWidth
	browseLabel := props.BrowseLabel
	browseWidth := float32(0)
	if props.OnBrowse != nil {
		if browseLabel == "" {
			browseLabel = "Browse"
		}
		browseWidth = formBrowseButtonWidth(browseLabel)
		inputWidth = max(float32(80), fieldWidth-browseWidth-8)
	}
	suffixWidth := float32(0)
	if props.Suffix != "" {
		suffixWidth = formSuffixWidth(props.Window, props.Suffix, props.Theme)
		inputWidth = max(float32(60), inputWidth-suffixWidth-8)
	}
	controlHeight := woxcomponent.SettingsControlHeight
	lineHeight := float32(20)
	padding := woxwidget.Insets{Left: 10, Top: 6, Right: 9, Bottom: 6}
	if props.Stacked {
		controlHeight = props.Theme.Scaled(controlHeight)
		lineHeight = props.Theme.Scaled(lineHeight)
		padding.Top, padding.Bottom = props.Theme.Scaled(6), props.Theme.Scaled(6)
	}
	fieldHeight := controlHeight
	if props.MaxLines > 1 {
		fieldHeight = padding.Top + padding.Bottom + 2 + float32(min(props.MaxLines, 8))*lineHeight
	}
	field := woxcomponent.TextFieldProps{
		ID: props.ID, Label: props.Label, Width: inputWidth, Height: fieldHeight, Radius: 4,
		Padding: padding, LineHeight: lineHeight, Transparent: true,
		BorderColor: formFieldOutline(props.Focused, props.Theme), BorderWidth: 1,
		Style: woxui.TextStyle{Size: woxcomponent.SettingsControlFontSize}, Value: props.State.Text, Controller: props.Controller, Focused: props.Focused, Protected: props.Protected,
		RichRuns: props.RichRuns, Disabled: props.Disabled,
		MaxLines: props.MaxLines, Window: props.Window, Theme: props.Theme, OnChanged: props.OnChanged, OnKey: props.OnKey,
		OnFocusChange: func(focused bool) {
			if focused && props.OnFocus != nil {
				props.OnFocus()
			}
			if !focused && props.OnBlur != nil {
				props.OnBlur()
			}
		},
	}
	var input woxwidget.Widget
	if props.Stepper.Next != nil {
		input = woxcomponent.WoxNumberField(field, props.Stepper)
	} else {
		input = woxcomponent.WoxTextField(field)
	}
	var valueField woxwidget.Widget = input
	if props.Suffix != "" {
		valueField = woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 8, Children: []woxwidget.Widget{
			input,
			woxwidget.Align{Width: suffixWidth, Height: fieldHeight, Vertical: 0.5, Child: woxwidget.Text{
				Value: props.Suffix, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsControlFontSize)}, Color: props.Theme.Text,
			}},
		}}
	}
	if props.OnBrowse != nil {
		valueField = woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 8, Children: []woxwidget.Widget{
			valueField,
			woxcomponent.WoxButton(woxcomponent.ButtonProps{
				ID: props.ID + "-browse", Label: browseLabel, Width: browseWidth, Height: controlHeight,
				Variant: woxcomponent.ButtonSecondary, OnTap: props.OnBrowse, Theme: props.Theme,
			}),
		}}
	}
	valueField = formFieldControlWithError(props.ID, props.Error, valueField, props.Theme)
	if props.Stacked {
		return stackedFormField(props.ID, props.Label, props.LabelIcon, props.HasLabelIcon, props.Description, props.Width, valueField, props.Theme, props.OnOpenLink, props.Window)
	}
	return formFieldLayoutWithIcon(props.ID, props.Label, props.LabelIcon, props.HasLabelIcon, props.Description, props.Width, props.Height, props.LabelWidth, valueField, fieldHeight, props.Theme, props.OnOpenLink, props.Window)
}

// stackedFormField keeps the label, control and validation together even when the help spans a whole viewport.
func stackedFormField(id, label string, labelIcon *woxui.Image, hasLabelIcon bool, description string, width float32, control woxwidget.Widget, theme woxcomponent.ControlTheme, onOpenLink func(string), window *woxui.Window) woxwidget.Widget {
	var children []woxwidget.Widget
	if label != "" {
		children = append(children, formRowLabel(label, labelIcon, hasLabelIcon, width, theme.Scaled(24), woxui.FontWeightMedium, theme))
	}
	// Give the scroll target its own node so an omitted label cannot replace the input's focus key.
	group := woxwidget.Keyed{Key: woxwidget.Key(id + "-control"), Child: woxwidget.Flex{
		Axis: woxwidget.Vertical, Gap: theme.Scaled(woxcomponent.SettingsDescriptionGap), Children: append(children, control),
	}}
	if strings.TrimSpace(description) == "" {
		return group
	}
	return woxwidget.Flex{Axis: woxwidget.Vertical, Gap: theme.Scaled(8), Children: []woxwidget.Widget{
		group, woxcomponent.WoxFormHelp(id+"-description", description, width, theme, window, onOpenLink),
	}}
}

// formBrowseButtonWidth sizes the directory picker so the path field and button share one full control row.
func formBrowseButtonWidth(label string) float32 {
	return max(float32(62), min(float32(96), float32(len([]rune(label)))*8+24))
}

// formSuffixWidth sizes a unit label so translated suffixes such as "items" stay visible.
func formSuffixWidth(window *woxui.Window, suffix string, theme woxcomponent.ControlTheme) float32 {
	style := woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsControlFontSize)}
	if window != nil {
		if metrics, err := window.MeasureText(suffix, style); err == nil && metrics.Size.Width > 0 {
			return metrics.Size.Width
		}
	}
	width := float32(0)
	for _, r := range suffix {
		if r <= 0x7F {
			width += 8
		} else {
			width += theme.Scaled(woxcomponent.SettingsControlFontSize)
		}
	}
	return max(float32(1), width)
}

// formFieldControlWithError places a field-scoped validation message under the control.
func formFieldControlWithError(id, message string, control woxwidget.Widget, theme woxcomponent.ControlTheme) woxwidget.Widget {
	if strings.TrimSpace(message) == "" {
		return control
	}
	errorText := woxwidget.TextBlock{
		Value: message, MinLineHeight: theme.Scaled(16),
		Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: theme.Error,
	}
	if id != "" {
		errorTextWidget := woxwidget.Semantics{
			AutomationID: id + "-error", Role: woxui.AccessibilityRoleText, Label: message, Value: message,
			LiveRegion: woxui.AccessibilityLiveRegionPolite, Child: errorText,
		}
		return woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 4, Children: []woxwidget.Widget{control, errorTextWidget}}
	}
	return woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 4, Children: []woxwidget.Widget{control, errorText}}
}

func formFieldLayout(id, label, description string, width, height, labelWidth float32, control woxwidget.Widget, controlHeight float32, theme woxcomponent.ControlTheme, onOpenLink func(string), window *woxui.Window) woxwidget.Widget {
	return formFieldLayoutWithIcon(id, label, nil, false, description, width, height, labelWidth, control, controlHeight, theme, onOpenLink, window)
}

func formFieldLayoutWithIcon(id, label string, labelIcon *woxui.Image, hasLabelIcon bool, description string, width, height, labelWidth float32, control woxwidget.Widget, controlHeight float32, theme woxcomponent.ControlTheme, onOpenLink func(string), window *woxui.Window) woxwidget.Widget {
	if labelWidth <= 0 {
		labelWidth = 132
	}
	const gap = float32(12)
	rightChildren := []woxwidget.Widget{control}
	if description != "" {
		var descriptionWidget woxwidget.Widget = woxwidget.TextBlock{
			Value: description, MinLineHeight: theme.Scaled(18),
			Style: woxui.TextStyle{Size: theme.Scaled(11)}, Color: theme.TextSecondary,
		}
		if onOpenLink != nil {
			markdownTheme := theme
			markdownTheme.BodyText = theme.TextSecondary
			descriptionWidget = woxcomponent.WoxMarkdown(woxcomponent.MarkdownProps{
				ID: id + "-description", Document: woxcomponent.ParseMarkdown(description), Width: formFieldControlWidth(width, labelWidth),
				FontSize: theme.Scaled(11), BlockGap: 4, ExcludeLinkFocus: true, Theme: markdownTheme, Window: window, OnOpenLink: onOpenLink,
			})
		}
		rightChildren = append(rightChildren, descriptionWidget)
	}
	padding := woxwidget.Insets{}
	if height <= 0 {
		padding.Bottom = theme.Scaled(woxcomponent.SettingsContentGap)
	}
	// Center the first label line on the control and let wrapped lines grow the row.
	labelHeight := theme.Scaled(min(controlHeight, woxcomponent.SettingsControlHeight))
	labelWidget := formRowLabel(label, labelIcon, hasLabelIcon, labelWidth, labelHeight, woxui.FontWeightRegular, theme)
	return woxwidget.Container{Width: width, Height: height, Padding: padding, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: gap, Children: []woxwidget.Widget{
		labelWidget,
		woxwidget.Expanded{Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: theme.Scaled(woxcomponent.SettingsDescriptionGap), Children: rightChildren}},
	}}}
}

// formRowLabel keeps the first line aligned with the icon while long names wrap.
func formRowLabel(label string, icon *woxui.Image, reserveIcon bool, width, height float32, weight woxui.FontWeight, theme woxcomponent.ControlTheme) woxwidget.Widget {
	text := woxwidget.TextBlock{Width: width, MinLineHeight: height, AlignmentY: 0.5, Value: label,
		Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsLabelFontSize), Weight: weight}, Color: theme.Text}
	if !reserveIcon && icon == nil {
		return text
	}
	size, gap := theme.Scaled(FormFieldLabelIconSize), FormFieldLabelIconGap
	text.Width = max(0, width-size-gap)
	// Reserve the same slot while the plugin icon is decoding.
	var leading woxwidget.Widget = woxwidget.Painter{Width: size, Height: size}
	if icon != nil {
		leading = woxwidget.Image{Source: icon, Width: size, Height: size, Fit: woxwidget.ImageFitContain}
	}
	return woxwidget.Container{Width: width, Child: woxwidget.Flex{
		Axis: woxwidget.Horizontal, Gap: gap, CrossAxisAlignment: woxwidget.CrossAxisStart,
		Children: []woxwidget.Widget{
			woxwidget.Align{Width: size, Height: height, Horizontal: 0.5, Vertical: 0.5, Child: leading}, text,
		},
	}}
}

func formFieldControlWidth(width, labelWidth float32) float32 {
	if labelWidth <= 0 {
		labelWidth = 132
	}
	return max(float32(0), width-labelWidth-12)
}

func formFieldLabel(label string, width, height, top float32, theme woxcomponent.ControlTheme, weight woxui.FontWeight) woxwidget.Widget {
	return woxwidget.Container{Width: width, Height: height, Padding: woxwidget.Insets{Top: top}, Child: woxwidget.Text{
		Value: label, Style: woxui.TextStyle{Size: theme.Scaled(13), Weight: weight}, Color: theme.Text,
	}}
}

// Only override the shared dropdown chrome while the form owns keyboard focus.
func formDropdownOutline(focused bool, theme woxcomponent.ControlTheme) woxui.Color {
	if focused {
		return formFieldOutline(true, theme)
	}
	return woxui.Color{}
}

func formFieldOutline(focused bool, theme woxcomponent.ControlTheme) woxui.Color {
	if focused {
		return settingsColorAlpha(theme.Text, 220)
	}
	return settingsColorAlpha(theme.Text, 80)
}

func formFieldBackground(focused bool, theme woxcomponent.ControlTheme) woxui.Color {
	if focused {
		return theme.SelectionBackground
	}
	return theme.InputBackground
}
