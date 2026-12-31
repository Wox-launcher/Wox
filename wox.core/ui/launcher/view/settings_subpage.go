package view

import (
	"wox/common/icons"
	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// SettingsSubpageHeader keeps the parent navigation visible alongside optional page actions.
func SettingsSubpageHeader(t component.ControlTheme, backID, backLabel, title string, onBack func(), action widget.Widget) widget.Widget {
	children := []widget.Widget{
		settingsIconButton(t, backID, backLabel, icons.ControlArrowLeft, false, onBack),
		widget.Expanded{Child: widget.TextBlock{Value: title, MaxLines: 1, HardEllipsis: true, Color: t.Text, Style: ui.TextStyle{Size: t.Scaled(component.SettingsPageTitleFontSize), Weight: ui.FontWeightSemibold}}},
	}
	if action != nil {
		children = append(children, action)
	}
	return widget.Flex{Axis: widget.Horizontal, Gap: t.Scaled(component.SettingsContentGap), CrossAxisAlignment: widget.CrossAxisCenter, Children: children}
}

// settingsIconButton gives compact settings actions a tooltip and keyboard focus ring.
func settingsIconButton(t component.ControlTheme, id, label, glyph string, disabled bool, activate func()) widget.Widget {
	color := t.TextSecondary
	if disabled {
		color = settingsColorAlpha(color, 80)
	}
	size := t.Scaled(component.SettingsControlHeight)
	button := component.WoxIconButton(component.IconButtonProps{ID: id, Label: label, Icon: component.IconGlyph(glyph, t.Scaled(16), color),
		Width: size, Height: size, Radius: t.Scaled(6), HoverBackground: t.Hover, FocusRingColor: t.Focus, Disabled: disabled, OnTap: activate})
	return component.WoxTooltip(component.TooltipProps{Key: widget.Key(id + "-hint"), Message: label, Theme: t, Child: button})
}
