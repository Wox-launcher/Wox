package view

import (
	"fmt"
	"slices"
	"strings"

	widgetmodel "wox/common/widget"
	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// PluginWidgetList shares the manager's static previews without creating widget instances.
func PluginWidgetList(items []widgetmodel.Declaration, tip string, width float32, theme component.ControlTheme) widget.Widget {
	items = slices.Clone(items)
	slices.SortStableFunc(items, func(a, b widgetmodel.Declaration) int { return strings.Compare(string(a.Name), string(b.Name)) })
	style := newTableSurfaceStyle(theme)
	rows := widget.Flex{Axis: widget.Vertical, Children: make([]widget.Widget, 0, len(items))}
	for i, d := range items {
		id := fmt.Sprintf("plugin-widgets-row-%d", i)
		row := pluginWidgetRow(d, id, width, theme)
		if i+1 < len(items) {
			row.BottomBorderColor = style.rowDivider
			row.BottomBorderWidth = tableSurfaceBorderWidth
		}
		rows.Children = append(rows.Children, row)
	}
	frame := widget.Container{
		Width: width, Radius: component.SettingsTableRadius, Color: style.bodyBackground,
		BorderColor: style.border, BorderWidth: tableSurfaceBorderWidth, Child: rows,
	}
	content := widget.Flex{
		Axis: widget.Vertical, Gap: theme.Scaled(component.SettingsContentGap),
		Children: []widget.Widget{pluginDetailCopy(tip, width, theme), frame},
	}
	return widget.Keyed{Key: "plugin-widgets-table", Child: widget.Container{
		Width: width, Padding: widget.Insets{Bottom: theme.Scaled(component.SettingsBlockGap)}, Child: content,
	}}
}

// pluginWidgetRow keeps long descriptions readable when a thumbnail would crowd the text.
func pluginWidgetRow(d widgetmodel.Declaration, id string, width float32, t component.ControlTheme) widget.Container {
	const minTextWidth = 160
	padding, gap := t.Scaled(12), t.Scaled(16)
	name, description := string(d.Name), string(d.Description)
	title := widget.TextBlock{
		Value: name, MinLineHeight: t.Scaled(18), Color: t.Text,
		Style: ui.TextStyle{Size: t.Scaled(component.SettingsLabelFontSize), Weight: ui.FontWeightSemibold},
	}
	text := widget.Flex{Axis: widget.Vertical, Gap: t.Scaled(component.SettingsDescriptionGap), Children: []widget.Widget{
		widget.Semantics{AutomationID: id + "-cell-0", Role: ui.AccessibilityRoleText, Value: name, Label: name, Child: title},
	}}
	if description != "" {
		text.Children = append(text.Children, widget.Semantics{
			AutomationID: id + "-cell-1", Role: ui.AccessibilityRoleText, Value: description, Label: description,
			Child: pluginDetailCopy(description, 0, t),
		})
	}
	row := widget.Container{Width: width, Padding: widget.UniformInsets(padding), Child: text}
	if !d.Template.Valid() {
		return row
	}
	preview := widgetCatalogThumbnail(t, WidgetCardProps{Declaration: d})
	preview.BorderWidth, preview.BorderColor = t.Scaled(1), settingsColorAlpha(t.Border, t.Border.A/2)
	thumbnail := widget.Keyed{Key: widget.Key(id + "-thumbnail"), Child: preview}
	if width-2*padding-gap-t.Scaled(widgetThumbnailWidth) < t.Scaled(minTextWidth) {
		row.Child = widget.Flex{Axis: widget.Vertical, Gap: t.Scaled(component.SettingsContentGap), Children: []widget.Widget{text, thumbnail}}
	} else {
		row.Child = widget.Flex{Axis: widget.Horizontal, Gap: gap, CrossAxisAlignment: widget.CrossAxisCenter, Children: []widget.Widget{widget.Expanded{Child: text}, thumbnail}}
	}
	return row
}
