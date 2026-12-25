package component

import (
	"strings"

	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// SectionLabelHeight excludes the one-unit divider and any inline actions.
const SectionLabelHeight = float32(36)

// SectionHeaderProps describes a divider and label between settings groups.
type SectionHeaderProps struct {
	Label       string
	Description string
	// Metadata sits next to the label, leaving the trailing edge for actions.
	Metadata    woxwidget.Widget
	Width       float32
	Action      woxwidget.Widget
	ActionWidth float32
	Theme       ControlTheme
}

// SettingsChromeLabel returns the painted section or navigation group label.
// Cased scripts keep the established 11/uppercase treatment. Scripts without
// case, such as CJK, stay at 13 semibold so the label remains visible.
func SettingsChromeLabel(label string) (string, float32) {
	if labelHasCase(label) {
		return strings.ToUpper(label), SettingsSectionTitleFontSize
	}
	return label, SettingsLabelFontSize
}

// WoxSectionHeader builds the shared settings section divider.
func WoxSectionHeader(props SectionHeaderProps) woxwidget.Widget {
	label, size := SettingsChromeLabel(props.Label)
	t := props.Theme
	titleStyle := woxui.TextStyle{Size: t.Scaled(size), Weight: woxui.FontWeightSemibold}
	labelHeight := t.Scaled(SectionLabelHeight)
	if props.Action != nil {
		// Leave room above and below a standard button, including its focus ring.
		labelHeight = t.Scaled(SettingsControlHeight + 10)
	}
	withMetadata := func(text woxwidget.Widget) woxwidget.Widget {
		if props.Metadata == nil {
			return text
		}
		return woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: t.Scaled(SettingsContentGap), CrossAxisAlignment: woxwidget.CrossAxisCenter,
			Children: []woxwidget.Widget{text, woxwidget.Flexible{Child: props.Metadata}}}
	}
	var title woxwidget.Widget = woxwidget.Align{Height: labelHeight, Vertical: 0.5, Child: withMetadata(woxwidget.Text{
		Value: label, Style: titleStyle, Color: t.TextSecondary,
	})}
	height := labelHeight + 1
	if props.Description != "" {
		// Let longer translations flow below the title within the space left by the actions.
		height = 0
		lineHeight := t.Scaled(18)
		title = woxwidget.Semantics{Role: woxui.AccessibilityRoleHeading, Label: props.Label, Description: props.Description, Child: woxwidget.Container{
			Padding: woxwidget.Insets{Top: t.Scaled(12), Bottom: t.Scaled(12)},
			Child: woxwidget.Wrap{Gap: t.Scaled(12), RunGap: t.Scaled(SettingsDescriptionGap), Children: []woxwidget.Widget{
				withMetadata(woxwidget.TextBlock{Value: label, Style: titleStyle, Color: t.Text, ShrinkWrap: true, MinLineHeight: lineHeight, AlignmentY: 0.5}),
				woxwidget.TextBlock{Value: props.Description, Style: woxui.TextStyle{Size: t.Scaled(SettingsSectionMetadataFontSize), Weight: woxui.FontWeightRegular}, Color: t.TextSecondary, ShrinkWrap: true, MinLineHeight: lineHeight, AlignmentY: 0.5},
			}},
		}}
	}
	children := []woxwidget.Widget{woxwidget.Expanded{Child: title}}
	if props.Action != nil {
		action := props.Action
		if props.ActionWidth > 0 {
			action = woxwidget.Constrained{MinWidth: props.ActionWidth, MaxWidth: props.ActionWidth, FillWidth: true, Child: action}
		}
		children = append(children, action)
	}
	return woxwidget.Container{Width: props.Width, Height: height, Child: woxwidget.Flex{Axis: woxwidget.Vertical, Children: []woxwidget.Widget{
		woxwidget.Container{Width: props.Width, Height: 1, Color: withAlpha(props.Theme.ChromeText, 26)},
		woxwidget.Container{Width: props.Width, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: children}},
	}}}
}
