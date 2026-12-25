package view

import (
	"iter"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

const (
	ActionPanelContentWidth = 320
	ActionRowHeight         = 40
	// ActionHeaderHeight is the 18px CJK line already used by action labels.
	// A 16px Text slot clips the native ascent of 13px Chinese titles such as 操作.
	ActionHeaderHeight = 18
	// ActionHeaderGap separates the title from the first row. The title reads as a
	// section label through its size, color and this spacing, so it carries no hairline;
	// only group boundaries inside the list do.
	ActionHeaderGap          = 8
	ActionGroupDividerHeight = 16
	// ActionGroupHeaderHeight is the non-selectable section label slot inside the list.
	ActionGroupHeaderHeight = 28
	ActionSearchHeight      = 46
	MaxVisibleActions       = 8
	// ActionPanelTopGap keeps the floating panel below the query chrome.
	ActionPanelTopGap = 8
	// ActionPanelMargin is added to theme app padding for the overlay inset.
	ActionPanelMargin = 10
	// The adapter rasterizes at the same logical sizes after density and display scaling.
	ActionIconSize      = woxcomponent.ActionIconSize
	ActionBrandIconSize = 16
	ActionTailIconSize  = 18
)

// ActionItemKind distinguishes selectable actions from non-interactive group chrome.
type ActionItemKind uint8

const (
	ActionItemKindAction ActionItemKind = iota
	ActionItemKindSeparator
	ActionItemKindGroupHeader
	// Consecutive inline actions share a row but keep their own selection indices.
	ActionItemKindInline
)

// ActionItem contains resolved presentation data for one result action or group chrome.
type ActionItem struct {
	Kind         ActionItemKind
	Index        int
	ID           string
	Label        string
	Icon         *woxui.Image
	SelectedIcon *woxui.Image
	// IconSize is the painted glyph size. Zero keeps ActionIconSize; the leading slot stays aligned.
	IconSize     float32
	Tail         string
	TailIcon     *woxui.Image
	HotkeyLabels []string
}

// Equal compares every prepared visual field for one action item.
func (i ActionItem) Equal(other ActionItem) bool {
	if i.Kind != other.Kind || i.Index != other.Index || i.ID != other.ID || i.Label != other.Label || i.Icon != other.Icon || i.SelectedIcon != other.SelectedIcon || i.IconSize != other.IconSize || i.Tail != other.Tail || i.TailIcon != other.TailIcon || len(i.HotkeyLabels) != len(other.HotkeyLabels) {
		return false
	}
	for index := range i.HotkeyLabels {
		if i.HotkeyLabels[index] != other.HotkeyLabels[index] {
			return false
		}
	}
	return true
}

// ActionItemHeight returns the list-slot height for one action or group chrome.
func ActionItemHeight(item ActionItem) float32 {
	switch item.Kind {
	case ActionItemKindSeparator:
		return ActionGroupDividerHeight
	case ActionItemKindGroupHeader:
		return ActionGroupHeaderHeight
	default:
		return ActionRowHeight
	}
}

// actionPanelRows keeps sizing, painting and scroll targeting on the same row boundaries.
func actionPanelRows(all []ActionItem) iter.Seq[[]ActionItem] {
	return func(yield func([]ActionItem) bool) {
		items := all
		for len(items) > 0 {
			n := 1
			if items[0].Kind == ActionItemKindInline {
				for n < len(items) && items[n].Kind == ActionItemKindInline {
					n++
				}
			}
			if !yield(items[:n]) {
				return
			}
			items = items[n:]
		}
	}
}

// ActionPanelListHeight keeps headers and dividers inside the same viewport
// as plain actions so grouping cannot enlarge the launcher window.
func ActionPanelListHeight(items []ActionItem) float32 {
	const limit = MaxVisibleActions * ActionRowHeight
	var height float32
	for row := range actionPanelRows(items) {
		height += ActionItemHeight(row[0])
		if height >= limit {
			return limit
		}
	}
	return max(float32(ActionRowHeight), height)
}

// ActionsProps contains the action panel state and callbacks.
type ActionsProps struct {
	Revision          uint64
	ResultsRevision   uint64
	ToolbarRevision   uint64
	Window            *woxui.Window
	WindowWidth       float32
	WindowHeight      float32
	QueryHeight       float32
	ToolbarHeight     float32
	DensityScale      float32
	Theme             woxcomponent.Theme
	ActionHeader      woxui.Color
	ActionQueryText   woxui.Color
	ResultTail        woxui.Color
	SelectedTail      woxui.Color
	ActionQueryRadius float32
	ActionPadding     woxwidget.Insets
	BottomOffset      float32
	HeaderLabel       string
	NoMatchesLabel    string
	FilterHint        string
	Items             []ActionItem
	Selected          int
	Filter            string
	OnSelect          func(int)                 `boundary:"stable"`
	OnActivate        func()                    `boundary:"stable"`
	OnFilterChanged   func(string)              `boundary:"stable"`
	OnFilterKey       func(woxui.KeyEvent) bool `boundary:"stable"`
}

// Equal compares every render dependency for the floating action panel.
func (p ActionsProps) Equal(other ActionsProps) bool {
	if p.Revision != other.Revision || p.ResultsRevision != other.ResultsRevision || p.ToolbarRevision != other.ToolbarRevision || p.Window != other.Window || p.WindowWidth != other.WindowWidth || p.WindowHeight != other.WindowHeight || p.QueryHeight != other.QueryHeight || p.ToolbarHeight != other.ToolbarHeight || p.DensityScale != other.DensityScale || p.Theme != other.Theme || p.ActionHeader != other.ActionHeader || p.ActionQueryText != other.ActionQueryText || p.ResultTail != other.ResultTail || p.SelectedTail != other.SelectedTail || p.ActionQueryRadius != other.ActionQueryRadius || p.ActionPadding != other.ActionPadding || p.BottomOffset != other.BottomOffset || p.HeaderLabel != other.HeaderLabel || p.NoMatchesLabel != other.NoMatchesLabel || p.FilterHint != other.FilterHint || p.Selected != other.Selected || p.Filter != other.Filter || len(p.Items) != len(other.Items) {
		return false
	}
	for index := range p.Items {
		if !p.Items[index].Equal(other.Items[index]) {
			return false
		}
	}
	return true
}

// ActionPanelBaseHeight returns the non-list height used by launcher window sizing.
func ActionPanelBaseHeight(padding woxwidget.Insets) float32 {
	return ActionHeaderHeight + ActionHeaderGap + ActionSearchHeight + padding.Top + padding.Bottom
}

// ActionPanelWidth returns the floating panel width for the current launcher geometry.
func ActionPanelWidth(padding woxwidget.Insets, windowWidth float32) float32 {
	return min(float32(ActionPanelContentWidth)+padding.Left+padding.Right, max(float32(240), windowWidth-28))
}

// ActionPanelBottomOffset is the gap between the panel and the toolbar.
func ActionPanelBottomOffset(appPaddingBottom float32) float32 {
	return appPaddingBottom + ActionPanelMargin
}

// ActionPanelMaxHeight is the tallest overlay that still clears the query chrome
// and the bottom-anchored search field inset.
func ActionPanelMaxHeight(windowHeight, queryHeight, toolbarHeight, bottomOffset float32) float32 {
	return max(float32(100), windowHeight-queryHeight-toolbarHeight-bottomOffset-ActionPanelTopGap)
}

// actionPanelTailTextWidth sizes score text for the trailing gutter. Tests and
// closed windows fall back to a rune-width estimate so layout still reserves space.
func actionPanelTailTextWidth(window *woxui.Window, text string, fontSize float32) float32 {
	if window != nil {
		if metrics, err := window.MeasureText(text, woxui.TextStyle{Size: fontSize}); err == nil && metrics.Size.Width > 0 {
			return metrics.Size.Width
		}
	}
	return float32(len([]rune(text))) * max(fontSize, 1)
}

type actionsViewState struct {
	scrollController *woxwidget.ScrollController
}

// ActionsView creates the retained floating action picker and returns its geometry.
func ActionsView(props ActionsProps) (woxwidget.Widget, float32, float32) {
	panelWidth, _, panelHeight, _ := actionPanelGeometry(props)
	view := woxwidget.Stateful{
		Key: "actions-view", Type: (*actionsViewState)(nil), Widget: props,
		CreateState: func() woxwidget.State { return &actionsViewState{} },
	}
	return view, panelWidth, panelHeight
}

// ActionsBoundary composes the floating action panel. Scroll chrome stays outside
// any Boundary so WOX_DEBUG_REPAINT=verify does not compare a live scrollbar
// animation with a shadow rebuild at rest, which would rebuild the whole panel
// on every caret blink and report panel-sized idle damage.
func ActionsBoundary(props ActionsProps) (woxwidget.Widget, float32, float32) {
	return ActionsView(props)
}

// InitState creates the action list controller when the panel enters the Host tree.
func (s *actionsViewState) InitState(_ woxwidget.StateContext, _ any) {
	s.scrollController = woxwidget.NewScrollController(0)
}

// DidUpdateWidget preserves the action list controller across immutable prop updates.
func (s *actionsViewState) DidUpdateWidget(_ woxwidget.StateContext, _, _ any) {}

// Build keeps transient scrolling inside the action panel while selection remains controller-owned.
func (s *actionsViewState) Build(context woxwidget.StateContext, widget any) woxwidget.Widget {
	return buildActionsView(context, widget.(ActionsProps), s.scrollController)
}

// Dispose leaves controller detachment to the nested retained ScrollView.
func (s *actionsViewState) Dispose() {}

// actionPanelGeometry calculates the stable panel and list extents used by both the adapter and retained State.
func actionPanelGeometry(props ActionsProps) (panelWidth, innerWidth, panelHeight, listHeight float32) {
	panelWidth = ActionPanelWidth(props.ActionPadding, props.WindowWidth)
	innerWidth = max(float32(0), panelWidth-props.ActionPadding.Left-props.ActionPadding.Right)
	listHeight = ActionPanelListHeight(props.Items)
	panelHeight = ActionPanelBaseHeight(props.ActionPadding) + listHeight
	bottomOffset := props.BottomOffset
	if bottomOffset <= 0 {
		bottomOffset = ActionPanelBottomOffset(10)
	}
	panelHeight = min(panelHeight, ActionPanelMaxHeight(props.WindowHeight, props.QueryHeight, props.ToolbarHeight, bottomOffset))
	// Shrink the scroll viewport with the panel so the search field stays inside its bounds.
	listHeight = min(listHeight, max(float32(0), panelHeight-ActionPanelBaseHeight(props.ActionPadding)))
	return panelWidth, innerWidth, panelHeight, listHeight
}

// buildActionsView composes the current immutable action rows around the retained scroll controller.
func buildActionsView(context woxwidget.StateContext, props ActionsProps, scrollController *woxwidget.ScrollController) woxwidget.Widget {
	panelWidth, innerWidth, panelHeight, listHeight := actionPanelGeometry(props)
	actionTitleFontSize := scaledLauncherSize(woxcomponent.ActionTitleFontSize, props.DensityScale)
	iconSize := scaledLauncherSize(ActionIconSize, props.DensityScale)
	iconSlotSize := scaledLauncherSize(woxcomponent.ActionIconSlotSize, props.DensityScale)
	iconSlotWidth := iconSlotSize + woxcomponent.ActionIconSlotPadding
	actionFilterFontSize := scaledLauncherSize(woxcomponent.ActionFilterFontSize, props.DensityScale)
	emptyFontSize := scaledLauncherSize(woxcomponent.ListEmptyFontSize, props.DensityScale)
	headerLineHeight := scaledLauncherSize(ActionHeaderHeight, props.DensityScale)
	header := func(label string) woxwidget.TextBlock {
		style := woxcomponent.ActionHeaderStyle(label)
		style.Size = scaledLauncherSize(style.Size, props.DensityScale)
		return woxwidget.TextBlock{
			Value: label, Width: innerWidth, Height: headerLineHeight, LineHeight: headerLineHeight, MaxLines: 1, AlignmentY: 0.5,
			Style: style, Color: props.ActionHeader,
		}
	}
	var keepVisible *woxwidget.ScrollRange
	offset := float32(0)
	buildAction := func(item ActionItem, width float32) woxwidget.Widget {
		selected := item.Index == props.Selected
		background := woxui.Color{}
		foreground := props.Theme.ActionText
		if selected {
			keepVisible = &woxwidget.ScrollRange{Start: offset, End: offset + ActionRowHeight}
			background = props.Theme.ActionSelected
			foreground = props.Theme.ActionSelectedText
		}
		iconSource := item.Icon
		if selected && item.SelectedIcon != nil {
			iconSource = item.SelectedIcon
		}
		glyphSize := iconSize
		if item.IconSize > 0 {
			glyphSize = scaledLauncherSize(item.IconSize, props.DensityScale)
		}
		var icon woxwidget.Widget = woxwidget.Painter{}
		if iconSource != nil {
			icon = woxwidget.Image{Source: iconSource, Width: glyphSize, Height: glyphSize}
		}
		trailingWidth := float32(0)
		var trailing []woxwidget.Widget
		if item.Tail != "" {
			fontSize := scaledLauncherSize(woxcomponent.TailFontSize, props.DensityScale)
			textWidth := actionPanelTailTextWidth(props.Window, item.Tail, fontSize)
			slotWidth := textWidth + 15
			trailingWidth += slotWidth
			tailColor := props.ResultTail
			if selected {
				tailColor = props.SelectedTail
			}
			trailing = append(trailing, woxwidget.Align{Width: slotWidth, Height: ActionRowHeight, Vertical: 0.5, Child: woxwidget.Container{
				Width: slotWidth, Padding: woxwidget.Insets{Left: 10, Right: 5}, Child: woxwidget.Text{
					Value: item.Tail, Style: woxui.TextStyle{Size: fontSize}, Color: tailColor,
				},
			}})
		}
		if item.TailIcon != nil {
			iconSize := scaledLauncherSize(ActionTailIconSize, props.DensityScale)
			slotWidth := iconSize + 15
			trailingWidth += slotWidth
			trailing = append(trailing, woxwidget.Align{Width: slotWidth, Height: ActionRowHeight, Vertical: 0.5, Child: woxwidget.Container{
				Width: slotWidth, Padding: woxwidget.Insets{Left: 10, Right: 5}, Child: woxwidget.Image{Source: item.TailIcon, Width: iconSize, Height: iconSize},
			}})
		}
		if len(item.HotkeyLabels) > 0 {
			tailColor := props.ResultTail
			chipBackground := props.Theme.ActionBackground
			if selected {
				tailColor = props.Theme.ActionSelectedText
				chipBackground = props.Theme.ActionSelected
			}
			chip, chipWidth := woxcomponent.WoxHotkey(woxcomponent.HotkeyProps{
				Theme: &props.Theme, Selected: selected, PlatformSymbols: true,
				Labels: item.HotkeyLabels, Foreground: tailColor, Background: chipBackground,
				DensityScale: props.DensityScale, Window: props.Window,
			})
			hotkeyWidth := chipWidth + 15
			trailingWidth += hotkeyWidth
			trailing = append(trailing, woxwidget.Align{Width: hotkeyWidth, Height: ActionRowHeight, Vertical: 0.5, Child: woxwidget.Container{
				Width: hotkeyWidth, Padding: woxwidget.Insets{Left: 10, Right: 5}, Child: chip,
			}})
		}
		var hotkey woxwidget.Widget = woxwidget.Painter{}
		if len(trailing) == 1 {
			hotkey = trailing[0]
		} else if len(trailing) > 1 {
			hotkey = woxwidget.Align{Width: trailingWidth, Height: ActionRowHeight, Horizontal: 1, Vertical: 0.5, Child: woxwidget.Flex{
				Axis: woxwidget.Horizontal, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: trailing,
			}}
		}
		labelLineHeight := scaledLauncherSize(18, props.DensityScale)
		label := woxwidget.TextBlock{
			Value: item.Label, Height: labelLineHeight, LineHeight: labelLineHeight, MaxLines: 1, AlignmentY: 0.5,
			Style: woxui.TextStyle{Size: actionTitleFontSize}, Color: foreground,
		}
		content := woxwidget.Flex{Axis: woxwidget.Horizontal, CrossAxisAlignment: woxwidget.CrossAxisCenter}
		if item.Kind == ActionItemKindInline {
			label.ShrinkWrap = true
			label.HardEllipsis = true
			content.MainAxisAlignment = woxwidget.MainAxisCenter
			content.Gap = 6
			content.Children = []woxwidget.Widget{
				woxwidget.Align{Width: glyphSize, Height: ActionRowHeight, Vertical: 0.5, Child: icon},
				woxwidget.Flexible{Child: label},
			}
		} else {
			label.Width = max(float32(40), width-iconSlotWidth-trailingWidth)
			content.Children = []woxwidget.Widget{
				woxcomponent.ActionIconSlot(icon, iconSlotSize, ActionRowHeight),
				woxwidget.Align{Width: label.Width, Height: ActionRowHeight, Vertical: 0.5, Child: label},
				hotkey,
			}
		}
		activate := func() {
			if props.OnSelect != nil {
				props.OnSelect(item.Index)
			}
			if props.OnActivate != nil {
				props.OnActivate()
			}
		}
		automationID := "action-" + item.ID
		row := woxwidget.Gesture{
			ID: automationID,
			// Hover after layout follows a still pointer. Selecting on that path
			// would steal the default action when Ctrl/Cmd+J opens the panel
			// under an existing cursor. PointerMove is a real user motion.
			OnPointer: func(event woxui.PointerEvent) bool {
				if event.Kind == woxui.PointerMove && props.OnSelect != nil {
					props.OnSelect(item.Index)
				}
				return false
			},
			OnTap: activate,
			Child: woxwidget.Container{Width: width, Height: ActionRowHeight, Radius: props.Theme.ActionItemRadius, Color: background, Child: content},
		}
		semanticLabel := item.Label
		if item.Tail != "" {
			semanticLabel = item.Label + " " + item.Tail
		}
		return woxwidget.Semantics{
			Key: woxwidget.Key(automationID), AutomationID: automationID, Role: woxui.AccessibilityRoleMenuItem, Label: semanticLabel, Selected: selected,
			Actions: []woxui.AccessibilityAction{woxui.AccessibilityActionActivate},
			OnAction: func(action woxui.AccessibilityAction, _ string) error {
				if action == woxui.AccessibilityActionActivate {
					activate()
				}
				return nil
			},
			Child: row,
		}
	}
	rows := make([]woxwidget.Widget, 0, max(1, len(props.Items)))
	for group := range actionPanelRows(props.Items) {
		item := group[0]
		height := ActionItemHeight(item)
		switch item.Kind {
		case ActionItemKindSeparator:
			rows = append(rows, actionPanelDivider(innerWidth, props.Theme.ActionDividerColor()))
		case ActionItemKindGroupHeader:
			rows = append(rows, woxwidget.Align{Width: innerWidth, Height: height, Vertical: 0.8, Child: header(item.Label)})
		case ActionItemKindInline:
			const gap = 4
			width := (innerWidth - gap*float32(len(group)-1)) / float32(len(group))
			cells := make([]woxwidget.Widget, len(group))
			for i, action := range group {
				cells[i] = buildAction(action, width)
			}
			rows = append(rows, woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: gap, Children: cells})
		default:
			rows = append(rows, buildAction(item, innerWidth))
		}
		offset += height
	}
	if len(rows) == 0 {
		rows = append(rows, woxwidget.Align{
			Width: innerWidth, Height: ActionRowHeight, Horizontal: 0.5, Vertical: 0.5,
			Child: woxwidget.Text{Value: props.NoMatchesLabel, Style: woxui.TextStyle{Size: emptyFontSize}, Color: props.ActionHeader},
		})
	}
	// Let the scrollbar use the panel gutter while rows retain their themed width.
	panelPadding := props.ActionPadding
	panelPadding.Right = min(panelPadding.Right, max(float32(0), props.Theme.ActionBorderWidth-2))
	scrollWidth := innerWidth + props.ActionPadding.Right - panelPadding.Right
	actionList := woxcomponent.WoxScrollView(woxcomponent.ScrollViewProps{
		Key: "action-scroll", Controller: scrollController, KeepVisible: keepVisible, Width: scrollWidth, Height: listHeight,
		// Row heights are fixed. Supplying their extent avoids a geometry callback
		// that invalidates the unbounded scroll State whenever filtering resizes it.
		ContentHeight: max(float32(ActionRowHeight), offset),
		Content:       woxwidget.Flex{Axis: woxwidget.Vertical, Children: rows}, Theme: props.Theme.Controls, ThumbColor: props.ActionHeader,
	})
	searchTheme := props.Theme.Controls
	searchTheme.TextSecondary = woxcomponent.ActionSearchHintColor(props.ActionHeader)
	search := actionSearchBoundary(actionSearchProps{
		Width: innerWidth, Height: 40, Radius: props.ActionQueryRadius,
		Padding: woxwidget.Insets{Left: iconSlotWidth, Top: 9, Right: 8, Bottom: 9}, Background: props.Theme.ActionQueryBackground,
		IconSize: scaledLauncherSize(16, props.DensityScale), Hint: props.FilterHint,
		Style: woxui.TextStyle{Size: actionFilterFontSize}, TextColor: props.ActionQueryText, Filter: props.Filter,
		Window: props.Window, Theme: searchTheme, OnChanged: props.OnFilterChanged, OnKey: props.OnFilterKey,
	})
	content := woxwidget.Flex{Axis: woxwidget.Vertical, Children: []woxwidget.Widget{
		woxwidget.Align{Width: innerWidth, Height: ActionHeaderHeight, Vertical: 0.5, Child: header(props.HeaderLabel)},
		woxwidget.Container{Width: innerWidth, Height: ActionHeaderGap},
		actionList,
		woxwidget.Container{Width: innerWidth, Height: ActionSearchHeight, Padding: woxwidget.Insets{Top: 6}, Child: search},
	}}
	// Keep the floating material tint and outer edge independent from internal dividers.
	panel := woxwidget.Container{
		Width: panelWidth, Height: panelHeight, Radius: props.Theme.ActionContainerRadius, Floating: true,
		Color: props.Theme.ActionBackground, Surface: props.Theme.Surfaces.Get("ActionContainer"), BorderColor: props.Theme.ActionBorder, BorderWidth: props.Theme.ActionBorderWidth,
		Padding: panelPadding, Child: content,
	}
	// Keep non-interactive panel chrome opaque to pointer hit testing so native composition content cannot receive clicks through it.
	return woxwidget.Gesture{ID: "action-panel-surface", OnTap: func() {}, Child: panel}
}

// actionPanelDivider is the centered hairline between action groups.
func actionPanelDivider(width float32, color woxui.Color) woxwidget.Widget {
	return woxwidget.Align{
		Width: width, Height: ActionGroupDividerHeight, Vertical: 0.5,
		Child: woxwidget.Container{Width: width, Height: 1, Color: color},
	}
}

type actionSearchProps struct {
	Width      float32
	Height     float32
	Radius     float32
	Padding    woxwidget.Insets
	Background woxui.Color
	Style      woxui.TextStyle
	TextColor  woxui.Color
	Filter     string
	Hint       string
	IconSize   float32
	Window     *woxui.Window
	Theme      woxcomponent.ControlTheme
	OnChanged  func(string)              `boundary:"stable"`
	OnKey      func(woxui.KeyEvent) bool `boundary:"stable"`
}

// Equal compares every render dependency for the retained action filter.
func (p actionSearchProps) Equal(other actionSearchProps) bool {
	return p.Width == other.Width && p.Height == other.Height && p.Radius == other.Radius && p.Padding == other.Padding && p.Background == other.Background && p.Style == other.Style && p.TextColor == other.TextColor && p.Filter == other.Filter && p.Hint == other.Hint && p.IconSize == other.IconSize && p.Window == other.Window && p.Theme == other.Theme
}

// actionSearchBoundary retains the action filter so caret blinks and text-field
// invalidations stay inside the input instead of walking to a full-width ancestor.
func actionSearchBoundary(props actionSearchProps) woxwidget.Widget {
	return woxwidget.Boundary[actionSearchProps]{
		Key: "launcher-actions-search-boundary", Label: "actions:search", Props: props,
		Build: func(props actionSearchProps) woxwidget.Widget {
			field := woxcomponent.WoxTextField(woxcomponent.TextFieldProps{
				ID: "action-search", Label: props.Hint, Hint: props.Hint, Width: props.Width, Height: props.Height, Radius: props.Radius,
				Padding: props.Padding, Background: props.Background, Style: props.Style, TextColor: props.TextColor,
				Value: props.Filter, Focused: true, Autofocus: true, DisableHover: true, MaxLines: 1,
				Window: props.Window, Theme: props.Theme, OnChanged: props.OnChanged, OnKey: props.OnKey,
			})
			// A non-interactive overlay keeps the entire search slot clickable.
			return woxwidget.Stack{Width: props.Width, Height: props.Height, Children: []woxwidget.StackChild{
				{Child: field},
				{Left: woxcomponent.ActionIconLeft, Child: woxwidget.Align{
					Width: props.Padding.Left - woxcomponent.ActionIconSlotPadding, Height: props.Height, Horizontal: 0.5, Vertical: 0.5,
					Child: woxcomponent.SearchGlyph(props.IconSize, props.Theme.TextSecondary),
				}},
			}}
		},
	}
}
