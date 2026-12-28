package view

import (
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// catalogListRow keeps the two text lines flexible while reserving the trailing status group.
func catalogListRow(row woxcomponent.ListItemProps, icon woxwidget.Widget, titleColor woxui.Color, metadata, badge woxwidget.Widget, indicators []woxwidget.Widget) woxwidget.Widget {
	title := woxwidget.TextBlock{Value: row.Label, MaxLines: 1, HardEllipsis: true, Style: woxui.TextStyle{Size: row.Theme.Scaled(woxcomponent.SettingsCatalogTitleFontSize)}, Color: titleColor}
	children := []woxwidget.Widget{
		icon,
		woxwidget.Expanded{Child: woxwidget.Clip{SizeToChild: true, Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 3, Children: []woxwidget.Widget{title, metadata}}}},
	}
	if badge != nil {
		children = append(children, badge)
	}
	if len(indicators) > 0 {
		children = append(children, woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 3, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: indicators})
	}
	radius := float32(6)
	row.Radius = &radius
	row.Padding = woxwidget.Insets{Left: 6, Right: 6}
	row.Child = woxwidget.Align{Height: row.Height, Vertical: 0.5, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 10, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: children}}
	return woxcomponent.WoxListItem(row)
}

// catalogStatusIcon centers catalog artwork in a stable hover target without tinting it.
func catalogStatusIcon(image *woxui.Image, size float32) woxwidget.Align {
	return woxwidget.Align{Width: 20, Height: 44, Horizontal: 0.5, Vertical: 0.5, Child: woxwidget.Image{Source: image, Width: size, Height: size, Fit: woxwidget.ImageFitContain}}
}

// Status hints own hover, but pressing their icons still selects the catalog row.
func catalogStatusHint(id string, image *woxui.Image, onHover func(bool, woxui.Rect)) woxwidget.Gesture {
	return woxwidget.Gesture{ID: id, Child: catalogStatusIcon(image, 16), OnHoverAt: onHover, DeferPressToParent: true}
}

func catalogHeaderHeight(theme woxcomponent.ControlTheme) float32 {
	return max(woxcomponent.SettingsCatalogHeaderHeight, theme.Scaled(woxcomponent.SettingsCatalogHeaderHeight))
}

// catalogDetailHeader keeps short names beside their version and gives actions priority over long metadata.
func catalogDetailHeader(width, height float32, theme woxcomponent.ControlTheme, icon woxwidget.Widget, name, version, author string, extras []woxwidget.Widget, actions woxwidget.Widget) woxwidget.Container {
	secondary := woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsSecondaryFontSize)}
	title := woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 10, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
		woxwidget.Flexible{Child: woxwidget.TextBlock{Value: name, MaxLines: 1, ShrinkWrap: true, HardEllipsis: true, Style: woxui.TextStyle{Size: theme.Scaled(20), Weight: woxui.FontWeightSemibold}, Color: theme.InputText}},
		woxwidget.Text{Value: version, Style: secondary, Color: theme.TextSecondary},
	}}
	authorItems := []woxwidget.Widget{woxwidget.Flexible{Child: woxwidget.TextBlock{Value: author, MaxLines: 1, ShrinkWrap: true, HardEllipsis: true, Style: secondary, Color: theme.TextSecondary}}}
	metadata := woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 8, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: append(authorItems, extras...)}
	identity := woxwidget.Flex{Axis: woxwidget.Vertical, Gap: theme.Scaled(woxcomponent.SettingsDescriptionGap), Children: []woxwidget.Widget{title, metadata}}
	return woxwidget.Container{Width: width, Height: height, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 10, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
		icon, woxwidget.Expanded{Child: identity}, actions,
	}}}
}

const catalogSectionTrail = float32(12)

// The first group fits flush under search. Later groups have space above the title.
func catalogSectionHeight(lead bool) float32 {
	height := woxcomponent.SettingsNavGroupHeight + catalogSectionTrail
	if lead {
		height += woxcomponent.SettingsNavGroupLead
	}
	return height
}

// catalogSectionHeader uses the same compact heading as the Settings rail.
func catalogSectionHeader(key woxwidget.Key, title string, width float32, lead bool, mark woxwidget.Widget, theme woxcomponent.ControlTheme) woxwidget.Widget {
	label, size := woxcomponent.SettingsChromeLabel(title)
	text := woxwidget.Text{
		Value: label, Style: woxui.TextStyle{Size: size, Weight: woxui.FontWeightSemibold}, Color: theme.TextSecondary,
	}
	var content woxwidget.Widget = text
	if mark != nil {
		content = woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 6, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{mark, text}}
	}
	row := woxwidget.Container{
		Width: width, Height: woxcomponent.SettingsNavGroupHeight, Padding: woxwidget.Insets{Left: 6, Right: 6},
		Child: woxwidget.Align{Height: woxcomponent.SettingsNavGroupHeight, Vertical: 0.5, Child: content},
	}
	padding := woxwidget.Insets{Bottom: catalogSectionTrail}
	if lead {
		padding.Top = woxcomponent.SettingsNavGroupLead
	}
	row = woxwidget.Container{Width: width, Padding: padding, Child: row}
	return woxwidget.Semantics{
		Key: key, AutomationID: string(key),
		Role: woxui.AccessibilityRoleGroup, Label: title, Child: row,
	}
}
