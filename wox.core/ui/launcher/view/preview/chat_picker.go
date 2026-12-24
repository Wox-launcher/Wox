package preview

import (
	"wox/common/icons"
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// ChatModelFeatures keeps the visual columns independent of translated search text.
type ChatModelFeatures struct {
	Reasoning, Images, Tools, Warning  string
	Window, WindowTooltip, Description string
}

const chatModelIconsMinWidth = float32(264)

// ChatPickerSectionGap separates providers with whitespace and content types with a divider.
const ChatPickerSectionGap = float32(12)

// ChatCatalogFilter carries a localized category and its stable selection callback.
type ChatCatalogFilter struct {
	ID, Label string
	Selected  bool
	OnSelect  func()
}

// Anchor transient menus to their control, clamping to the visible composer
// when the history sidebar opens or a long model name pushes the anchor right.
func chatCatalogLeft(props ChatPreviewProps, innerWidth float32, catalog ChatCatalogProps) float32 {
	if !catalog.Picker {
		return (innerWidth - catalog.Width) / 2
	}
	left := (innerWidth - props.Input.Width) / 2
	free := max(0, props.Input.Width-catalog.Width)
	switch props.Panel {
	case "reasoning":
		sizes := chatToolbarLayout(props.Input)
		offset := sizes.inset + sizes.model + sizes.gap
		if props.Input.OnAttach != nil {
			offset += sizes.button + sizes.gap
		}
		if sizes.project > 0 {
			offset += sizes.project + sizes.gap
		}
		left += min(free, offset)
	case "context":
		left += free
	}
	return left
}

// ChatPickerHeight uses the same density-scaled header and padding as the picker.
func ChatPickerHeight(contentHeight, scale, available float32) float32 {
	return min(max(ChatScaledSize(scale, 40), contentHeight)+ChatPickerChromeHeight(scale), ChatScaledSize(scale, 420), max(0, available))
}

// ChatPickerChromeHeight sums rounded parts so density never introduces cumulative scroll drift.
func ChatPickerChromeHeight(scale float32) float32 {
	return 2*ChatScaledSize(scale, 10) + ChatScaledSize(scale, 32) + ChatScaledSize(scale, 6)
}

// chatPickerCatalog keeps the category/search header fixed above one complete scrolling list.
func chatPickerCatalog(props ChatCatalogProps) woxwidget.Widget {
	s := func(value float32) float32 { return ChatScaledSize(props.DensityScale, value) }
	width := max(float32(0), props.Width-s(20))
	viewport := max(float32(0), props.Height-ChatPickerChromeHeight(props.DensityScale))
	controls := props.Theme.Controls
	controls.DensityScale = props.DensityScale
	var header woxwidget.Widget
	if props.Search != nil {
		search := *props.Search
		if search.Label == "" {
			search.Label = search.Hint
		}
		search.Width, search.Height = width, s(32)
		search.Theme = controls
		search.Padding = woxwidget.Insets{Left: s(10), Right: s(10), Top: s(6), Bottom: s(6)}
		search.LineHeight = s(20)
		header = woxcomponent.WoxTextField(search)
	} else if len(props.Filters) == 0 && props.Label != "" {
		header = woxwidget.Container{Width: width, Height: s(32), Padding: woxwidget.Insets{Left: s(12), Right: s(12)},
			Child: woxwidget.Align{Vertical: 0.5, Child: woxwidget.TextBlock{Value: props.Label, Height: s(20), LineHeight: s(20), MaxLines: 1, AlignmentY: 0.5, Style: woxui.TextStyle{Size: s(woxcomponent.SettingsHelpFontSize), Weight: woxui.FontWeightSemibold}, Color: props.Theme.ResultSubtitle}}}
	} else {
		buttons := make([]woxwidget.Widget, 0, len(props.Filters))
		buttonWidth := min(s(72), max(0, (width-s(4)*float32(max(0, len(props.Filters)-1)))/float32(max(1, len(props.Filters)))))
		buttonPadding := woxwidget.Insets{}
		if len(props.Filters) > 3 {
			buttonPadding = woxwidget.Insets{Left: s(4), Right: s(4)}
		}
		for _, filter := range props.Filters {
			variant := woxcomponent.ButtonText
			if filter.Selected {
				variant = woxcomponent.ButtonSelected
			}
			buttons = append(buttons, woxcomponent.WoxButton(woxcomponent.ButtonProps{
				ID: filter.ID, Label: filter.Label, Width: buttonWidth, Height: s(32), Padding: buttonPadding,
				Variant: variant, Selected: filter.Selected, Theme: controls,
				OnTap: filter.OnSelect,
			}))
		}
		header = woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: s(4), Children: buttons}
	}
	rows := make([]woxwidget.Widget, 0, len(props.Items)*2)
	border := props.Theme.ResultSubtitle
	border.A = uint8(float32(border.A) * 0.18)
	section, group := "", ""
	modeCount := 0
	for modeCount < len(props.Items) && props.Items[modeCount].ModeChoice {
		modeCount++
	}
	if modeCount > 0 {
		// Present the switch horizontally so the check below belongs only to effort.
		buttons := make([]woxwidget.Widget, 0, modeCount)
		buttonWidth := max(0, width-s(4)*float32(modeCount-1)) / float32(modeCount)
		for _, mode := range props.Items[:modeCount] {
			variant := woxcomponent.ButtonText
			if mode.Current {
				variant = woxcomponent.ButtonSelected
			} else if mode.Selected {
				variant = woxcomponent.ButtonOutline
			}
			buttons = append(buttons, woxcomponent.WoxButton(woxcomponent.ButtonProps{
				ID: mode.SelectID, Label: mode.Title, Selected: mode.Current, Variant: variant, Theme: controls,
				Width: buttonWidth, Height: s(mode.RowHeight), Radius: s(7), Padding: woxwidget.Insets{Left: s(4), Right: s(4)},
				FontSize: woxcomponent.SettingsHelpFontSize, OnTap: mode.OnSelect,
			}))
		}
		rows = append(rows, woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: s(4), Children: buttons})
	}
	for _, item := range props.Items[modeCount:] {
		newSection := item.Kind != section
		if newSection {
			if section != "" {
				rows = append(rows, woxwidget.Align{Width: width, Height: s(ChatPickerSectionGap), Vertical: 0.5,
					Child: woxwidget.Container{Width: width, Height: 1, Color: border}})
			}
			section, group = item.Kind, ""
		}
		if item.SectionLabel != "" && newSection {
			sectionLine := s(16)
			inset := s(10)
			if item.Kind == "reasoning" || item.Kind == "context" {
				inset = s(12)
			}
			rows = append(rows, woxwidget.Container{Width: width, Height: s(28), Padding: woxwidget.Insets{Left: inset, Right: inset},
				Child: woxwidget.Align{Height: s(28), Vertical: 0.5, Child: woxwidget.TextBlock{Value: item.SectionLabel, Height: sectionLine, LineHeight: sectionLine, MaxLines: 1, AlignmentY: 0.5,
					Style: woxui.TextStyle{Size: s(woxcomponent.SettingsHelpFontSize), Weight: woxui.FontWeightSemibold}, Color: props.Theme.ResultSubtitle}}})
		}
		if item.Kind == "models" && item.GroupLabel != "" && item.GroupLabel != group {
			if group != "" {
				rows = append(rows, woxwidget.Container{Width: width, Height: s(ChatPickerSectionGap)})
			}
			group = item.GroupLabel
			// Keep the icon slot stable while the shared provider catalog/image is loading.
			var icon woxwidget.Widget = woxcomponent.SparklesGlyph(s(20), props.Theme.ResultSubtitle)
			if item.GroupIcon != nil {
				icon = woxwidget.Image{Source: item.GroupIcon, Width: s(20), Height: s(20)}
			}
			labelLine := s(20)
			label := []woxwidget.Widget{icon, woxwidget.Expanded{Child: woxwidget.TextBlock{Value: item.GroupLabel, Height: labelLine, LineHeight: labelLine, MaxLines: 1, AlignmentY: 0.5,
				Style: woxui.TextStyle{Size: s(woxcomponent.SettingsHelpFontSize), Weight: woxui.FontWeightSemibold}, Color: props.Theme.ResultSubtitle}}}
			rows = append(rows, woxwidget.Container{Width: width, Height: s(28), Padding: woxwidget.Insets{Left: s(10), Right: s(10)},
				Child: woxwidget.Align{Height: s(28), Vertical: 0.5, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, CrossAxisAlignment: woxwidget.CrossAxisCenter, Gap: s(8), Children: label}}})
		}
		item.DensityScale = props.DensityScale
		if item.Placeholder {
			rows = append(rows, woxwidget.Container{Width: width, Height: s(item.RowHeight), Padding: woxwidget.Insets{Left: s(38)},
				Child: woxwidget.Align{Height: s(item.RowHeight), Vertical: 0.5, Child: woxwidget.Text{
					Value: item.Title, Style: woxui.TextStyle{Size: s(woxcomponent.SettingsHelpFontSize)}, Color: props.Theme.ResultSubtitle}}})
			continue
		}
		rows = append(rows, ChatCatalogItem(item, width, s(item.RowHeight), props.Theme))
	}
	if len(rows) == 0 {
		rows = append(rows, woxwidget.Container{Width: width, Height: viewport, Padding: woxwidget.Insets{Left: s(10), Top: s(12)},
			Child: woxwidget.Text{Value: props.EmptyMessage, Style: woxui.TextStyle{Size: s(woxcomponent.SettingsHelpFontSize)}, Color: props.Theme.ResultSubtitle}})
	}
	return woxwidget.Container{Width: props.Width, Height: props.Height, Radius: s(12), Floating: true,
		Color: props.Theme.ActionBackground, BorderColor: border, BorderWidth: 1, Padding: woxwidget.UniformInsets(s(10)),
		Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: s(6), Children: []woxwidget.Widget{
			header,
			woxcomponent.WoxScrollView(woxcomponent.ScrollViewProps{
				Key: woxwidget.Key("chat-catalog-scroll-" + props.Key), Width: width, Height: viewport,
				ContentHeight: props.ContentHeight, Offset: props.Scroll, Theme: props.Theme.Controls,
				ThumbColor: props.Theme.ResultSubtitle, OnScroll: props.OnScroll,
				Content: woxwidget.Flex{Axis: woxwidget.Vertical, Children: rows},
			}),
		}}}
}

// chatPickerItem separates the active model check from keyboard selection and pointer hover.
func chatPickerItem(item ChatCatalogItemProps, width, height float32, theme woxcomponent.Theme, hovered bool, onHover func(bool)) woxwidget.Widget {
	s := func(value float32) float32 { return ChatScaledSize(item.DensityScale, value) }
	background, foreground := woxui.Color{}, theme.PreviewText
	if item.Selected {
		background, foreground = theme.SelectedBackground, theme.SelectedTitle
	} else if hovered {
		background = theme.SelectedBackground
		background.A = uint8(float32(background.A) * 0.5)
	}
	labelLine := s(20)
	label := woxwidget.TextBlock{Value: item.Title, HardEllipsis: item.Kind == "models", Height: labelLine, LineHeight: labelLine, MaxLines: 1, AlignmentY: 0.5, Style: woxui.TextStyle{Size: s(woxcomponent.SettingsControlFontSize)}, Color: foreground}
	texts := []woxwidget.Widget{chatProjectTitle(item.SelectID, label, item.ProjectWarning, item.DensityScale)}
	if item.Kind == "skills" && item.Subtitle != "" {
		texts = append(texts, woxwidget.TextBlock{Value: item.Subtitle, Height: s(16), LineHeight: s(16), MaxLines: 1, AlignmentY: 0.5, Style: woxui.TextStyle{Size: s(woxcomponent.SettingsHelpFontSize)}, Color: theme.ResultSubtitle})
	}
	content := []woxwidget.Widget{}
	if item.Kind == "models" {
		// The provider icon gutter doubles as the check slot, leaving the right columns stationary.
		var check woxwidget.Widget
		if item.Current {
			check = woxcomponent.CheckGlyph(s(16), foreground)
		}
		content = append(content, woxwidget.Align{Width: s(16), Height: labelLine, Horizontal: 0.5, Vertical: 0.5, Child: check})
	} else if item.Icon != nil {
		content = append(content, woxwidget.Image{Source: item.Icon, Width: s(20), Height: s(20)})
	} else if item.Kind == "skills" {
		content = append(content, woxcomponent.ExtensionGlyph(s(18), foreground))
	}
	var title woxwidget.Widget = woxwidget.Flex{Axis: woxwidget.Vertical, MainAxisAlignment: woxwidget.MainAxisCenter, Gap: s(2), Children: texts}
	if item.Kind == "models" {
		showIcons := width >= s(chatModelIconsMinWidth)
		label := item.Title
		if !showIcons && item.Features.Description != "" {
			label += " · " + item.Features.Description
		}
		title = chatModelTooltip(item, "name", label, showIcons, title)
	}
	content = append(content, woxwidget.Expanded{Child: title})
	if item.Kind == "models" {
		secondary := theme.ResultSubtitle
		if item.Selected && theme.SelectedSubtitle.A != 0 {
			secondary = theme.SelectedSubtitle
		}
		if item.Features.Description != "" {
			content = append(content, chatModelColumns(item, width, secondary, theme.ErrorText))
		}
	} else if item.Current {
		content = append(content, woxcomponent.CheckGlyph(s(16), foreground))
	}
	return woxwidget.Semantics{AutomationID: item.SelectID, Role: woxui.AccessibilityRoleListItem, Label: item.Title,
		Description: item.Subtitle + " " + item.Features.Description + item.ProjectWarning.description(), Selected: item.Selected, Actions: []woxui.AccessibilityAction{woxui.AccessibilityActionActivate},
		Child: woxwidget.Gesture{ID: item.SelectID, OnTap: item.OnSelect, OnHover: onHover, CoverHover: item.Kind == "models" || item.ProjectWarning != nil,
			Child: woxwidget.Container{Width: width, Height: height, Radius: s(7), Color: background,
				Padding: woxwidget.Insets{Left: s(12), Right: s(12)},
				Child:   woxwidget.Align{Height: height, Vertical: 0.5, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, CrossAxisAlignment: woxwidget.CrossAxisCenter, Gap: s(10), Children: content}}}}}
}

// Child hover anchors keep the row's selection gesture and hover highlight intact.
func chatModelTooltip(item ChatCatalogItemProps, id, label string, truncatedOnly bool, child woxwidget.Widget) woxwidget.Widget {
	if item.OnTooltip == nil || label == "" {
		return child
	}
	return woxwidget.Gesture{ID: item.SelectID + "-" + id, DeferPressToParent: true, HoverOnlyWhenTextTruncated: truncatedOnly,
		OnHoverAt: func(inside bool, bounds woxui.Rect) {
			if inside {
				item.OnTooltip(true, label, bounds)
			} else {
				item.OnTooltip(false, "", bounds)
			}
		}, Child: child}
}

// Empty slots keep every feature in the same column without creating dead hover targets.
func chatModelColumns(item ChatCatalogItemProps, width float32, color, warning woxui.Color) woxwidget.Widget {
	s := func(n float32) float32 { return ChatScaledSize(item.DensityScale, n) }
	features := item.Features
	var columns []woxwidget.Widget
	if features.Warning != "" {
		columns = append(columns, chatModelTooltip(item, "warning", features.Warning, false, woxcomponent.ErrorGlyph(s(14), warning)))
	}
	gap := s(8)
	if width < s(320) {
		gap = s(4)
	}
	showIcons := width >= s(chatModelIconsMinWidth)
	if showIcons {
		for _, feature := range []struct{ label, icon string }{
			{features.Reasoning, icons.ControlBrain},
			{features.Images, icons.ControlImage},
			{features.Tools, icons.ControlBuild},
		} {
			slot := woxwidget.Align{Width: s(16), Height: s(20), Horizontal: 0.5, Vertical: 0.5}
			if feature.label != "" {
				slot.Child = woxcomponent.IconGlyph(feature.icon, s(15), color)
			}
			columns = append(columns, chatModelTooltip(item, feature.icon, feature.label, false, slot))
		}
	}
	if features.Window != "" || showIcons {
		window := woxwidget.Align{Width: s(48), Height: s(20), Horizontal: 1, Vertical: 0.5,
			Child: woxwidget.TextBlock{Value: features.Window, ShrinkWrap: true, Height: s(20), LineHeight: s(20), MaxLines: 1, AlignmentY: 0.5,
				Style: woxui.TextStyle{Size: s(woxcomponent.TailFontSize)}, Color: color}}
		columns = append(columns, chatModelTooltip(item, "window", features.WindowTooltip, false, window))
	}
	return woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: gap, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: columns}
}
