package view

import (
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// catalogFilterOverlay anchors the panel to the final 30-unit action inside the
// search field's four-unit inset. Theme pages already sit inside the catalog padding.
func catalogFilterOverlay(content woxwidget.Widget, id string, width, height, searchWidth, inset float32, panel *CatalogFilterPanelProps) woxwidget.Widget {
	if panel == nil {
		return content
	}
	left := inset + max(float32(0), searchWidth-34)
	props := *panel
	props.Width = min(panel.Width, max(float32(0), width-left-12))
	if props.Width < 360 {
		props.Width = min(panel.Width, max(float32(0), width-24))
		left = min(max(float32(12), left), max(float32(12), width-props.Width-12))
	}
	return woxwidget.Stack{Width: width, Height: height, Children: []woxwidget.StackChild{
		{Child: content},
		{Child: woxwidget.Gesture{ID: id + "-dismiss", OnTap: props.OnDismiss, Child: woxwidget.Container{Width: width, Height: height}}},
		{Left: left, Top: inset + woxcomponent.SettingsSearchHeight + 4, Child: catalogFilterPanel(id, props)},
	}}
}

// CatalogFilterField describes one exclusive catalog filter dropdown.
type CatalogFilterField struct {
	ID    string
	Label string
	Value string
}

// CatalogFilterPanelProps contains the anchored advanced-filter surface.
type CatalogFilterPanelProps struct {
	Width        float32
	LabelWidth   float32
	Fields       []CatalogFilterField
	ResetLabel   string
	ResetEnabled bool
	Theme        woxcomponent.ControlTheme
	OnOpen       func(string, woxui.Rect)
	OnReset      func()
	OnDismiss    func()
}

// catalogFilterPanel builds the catalog filter popover above the split view.
func catalogFilterPanel(id string, props CatalogFilterPanelProps) woxwidget.Widget {
	const rowGap = float32(12)
	const horizontalPadding = float32(16)
	rowHeight := woxcomponent.SettingsControlHeight
	innerWidth := max(float32(0), props.Width-horizontalPadding*2)
	labelWidth := min(max(float32(50), props.LabelWidth), innerWidth-woxcomponent.SettingsChoiceControlWidth-12)
	controlWidth := max(float32(120), innerWidth-labelWidth-12)
	rows := make([]woxwidget.Widget, 0, len(props.Fields))
	for _, field := range props.Fields {
		rows = append(rows, catalogFilterSelectRow(id, field, labelWidth, controlWidth, rowHeight, props))
	}
	if props.ResetLabel != "" || props.OnReset != nil {
		rows = append(rows, woxwidget.Align{Width: innerWidth, Height: rowHeight, Horizontal: 1, Vertical: 0.5, Child: woxcomponent.WoxButton(woxcomponent.ButtonProps{
			ID: id + "-reset", Label: props.ResetLabel, Disabled: !props.ResetEnabled, Variant: woxcomponent.ButtonSecondary,
			OnTap: props.OnReset, Theme: props.Theme,
		})})
	}
	height := horizontalPadding*2 + float32(len(rows))*rowHeight + float32(max(0, len(rows)-1))*rowGap
	return woxwidget.FocusScope{Key: woxwidget.Key(id + "-panel"), Modal: true, Child: woxwidget.Container{
		Width: props.Width, Height: height, Radius: 8, Floating: true, Color: props.Theme.Surface, BorderColor: props.Theme.Border, BorderWidth: 1,
		Padding: woxwidget.UniformInsets(horizontalPadding), Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: rowGap, Children: rows},
	}}
}

// Prefix both the control and the keyboard anchor to keep catalog focus scopes independent.
func catalogFilterSelectRow(prefix string, field CatalogFilterField, labelWidth, controlWidth, height float32, props CatalogFilterPanelProps) woxwidget.Widget {
	id := prefix + "-" + field.ID
	onOpen := func(anchor woxui.Rect) {
		if props.OnOpen != nil {
			props.OnOpen(field.ID, anchor)
		}
	}
	return woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 12, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
		woxwidget.Container{Width: labelWidth, Height: height, Child: woxwidget.Align{Height: height, Vertical: 0.5, Child: woxwidget.Text{
			Value: field.Label, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsLabelFontSize)}, Color: props.Theme.Text,
		}}},
		woxwidget.Keyed{Key: SettingChoiceAnchorKey(id), Child: woxcomponent.WoxDropdown(woxcomponent.DropdownProps{
			ID: id, Label: field.Label, Value: field.Value, Width: controlWidth, Height: height,
			Foreground: props.Theme.Text, Secondary: props.Theme.TextSecondary, Theme: props.Theme, OnTapBounds: onOpen,
		})},
	}}
}
