package view

import (
	"strings"

	"wox/common/icons"
	widgetmodel "wox/common/widget"
	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/util"
)

// WidgetManagerEntry is one installed definition or one user-configured instance.
type WidgetManagerEntry struct {
	ID, InstanceID, Name, Provider string
	NameEn, ProviderEn             string
	Card                           WidgetCardProps
	Place                          func(target string, after bool)
	NewRow                         func()
	Remove                         func()
	Icon                           *ui.Image
	Activate                       func()
}

// matchesQuery searches both card and provider names in the display language and English.
func (item WidgetManagerEntry) matchesQuery(query string, usePinYin bool) bool {
	for _, name := range [...]string{item.Name, item.Provider, item.NameEn, item.ProviderEn} {
		if name != "" && util.IsStringMatch(name, query, usePinYin) {
			return true
		}
	}
	return false
}

type WidgetManagerProps struct {
	Width, Height                   float32
	Theme                           component.ControlTheme
	PreviewTheme                    component.Theme
	Title, Back                     string
	SearchLabel, NoMatches          string
	UsePinYin                       bool
	SearchIcon                      *ui.Image
	Window                          *ui.Window
	Layout, SettingsLabel, Library  string
	LayoutSummary, LibraryHint      string
	Empty, Add, Left, Right, Remove string
	NewRow                          string
	WidthLabel, DropRemove, Message string
	WindowInactive                  bool
	Pinned, Available               []WidgetManagerEntry
	Selected                        int
	Fields                          []widget.Widget
	Row                             widgetmodel.Layout
	OnResize                        func(divider, delta int)
	OnBack, OnRemove                func()
	OnMove                          func(int)
}

// WidgetManagerPage groups the selected instance's settings under its place in the layout.
func WidgetManagerPage(p WidgetManagerProps) widget.Widget {
	return widget.Stateful{Key: "widget-layout-editor", Type: (*widgetLayoutEditor)(nil), Widget: p, CreateState: func() widget.State { return &widgetLayoutEditor{} }}
}

func (s *widgetLayoutEditor) Build(ctx widget.StateContext, value any) widget.Widget {
	p := value.(WidgetManagerProps)
	t := p.Theme
	w := SettingsPageContentWidth(p.Width)
	gap := t.Scaled(8)
	header := widget.Flex{Axis: widget.Horizontal, Gap: gap, CrossAxisAlignment: widget.CrossAxisCenter, Children: []widget.Widget{
		widgetManagerIconButton(t, "widget-settings-back", p.Back, icons.ControlArrowLeft, false, p.OnBack),
		widget.Expanded{Child: widget.TextBlock{Value: p.Title, MaxLines: 1, HardEllipsis: true, Color: t.Text, Style: ui.TextStyle{Size: t.Scaled(component.SettingsPageTitleFontSize), Weight: ui.FontWeightSemibold}}},
	}}
	section := func(title, description string, trailing widget.Widget) widget.Widget {
		return component.WoxSectionHeader(component.SectionHeaderProps{Label: title, Description: description, Width: w, Action: trailing, Theme: t})
	}
	count := len(p.Pinned)
	var tools []widget.Widget
	if count > 1 {
		tools = append(tools, widgetManagerIconButton(t, "widget-settings-left", p.Left, icons.ControlArrowLeft, p.Selected <= 0, func() { p.OnMove(-1) }),
			widgetManagerIconButton(t, "widget-settings-right", p.Right, icons.ControlArrowRight, p.Selected >= count-1, func() { p.OnMove(1) }))
	}
	if count > 0 {
		tools = append(tools, widgetManagerIconButton(t, "widget-settings-remove", p.Remove, icons.ActionDelete, false, p.OnRemove))
	}
	onDrag := func(drag widget.DragFeedback) {
		s.drag = drag
		ctx.Invalidate()
	}
	layout := []widget.Widget{
		section(p.Layout, p.LayoutSummary, widget.Flex{Axis: widget.Horizontal, Gap: gap, CrossAxisAlignment: widget.CrossAxisCenter, Children: tools}),
		s.previewLayout(ctx, p, w, onDrag),
	}
	updateSearch := func(query string) { ctx.SetState(func() { s.libraryQuery = query }) }
	search := component.WoxSearchField(component.SearchFieldProps{
		ID: "widget-library-search", Label: p.SearchLabel, Value: s.libraryQuery, Width: min(max(0, w-settingRowHorizontalInset), t.Scaled(component.SettingsChoiceControlWidth)),
		Window: p.Window, SearchIcon: p.SearchIcon, Theme: t, OnChanged: updateSearch, OnClear: func() { updateSearch(""); ctx.RequestFocus("widget-library-search") },
	})
	searchRow := widget.Container{Width: w, Padding: widget.Insets{Right: settingRowHorizontalInset}, Child: widget.Flex{
		Axis: widget.Horizontal, MainAxisAlignment: widget.MainAxisEnd, Children: []widget.Widget{search},
	}}
	library := []widget.Widget{widget.Keyed{Key: "widget-library-heading", Child: section(p.Library, p.LibraryHint, nil)}, searchRow}
	query := strings.TrimSpace(s.libraryQuery)
	columns := 1
	// Keep enough room for the name alongside the fixed-width preview and add button.
	if w >= 2*t.Scaled(336)+gap {
		columns = 2
	}
	cellWidth := (w - float32(columns-1)*gap) / float32(columns)
	cellHeight, cellInset := t.Scaled(62), t.Scaled(12)
	var tiles []widget.Widget
	for _, item := range p.Available {
		if query != "" && !item.matchesQuery(query, p.UsePinYin) {
			continue
		}
		disabled := count >= widgetmodel.MaxCards
		plusIcon := component.IconGlyph(icons.ControlAdd, t.Scaled(14), t.Text)
		plusIdleIcon := component.IconGlyph(icons.ControlAdd, t.Scaled(14), t.TextSecondary)
		plusHoverIcon := component.IconGlyph(icons.ControlAdd, t.Scaled(14), t.AccentText)
		if disabled {
			plusIcon = component.IconGlyph(icons.ControlAdd, t.Scaled(14), settingsColorAlpha(t.TextSecondary, 100))
			plusIdleIcon = nil
			plusHoverIcon = nil
		}
		plusSize := t.Scaled(component.SettingsCompactControlHeight)
		plus := component.WoxIconButton(component.IconButtonProps{
			ID: item.ID, Label: p.Add + " · " + item.Name,
			Icon: plusIcon, IdleIcon: plusIdleIcon, HoverIcon: plusHoverIcon,
			Width: plusSize, Height: plusSize, Radius: plusSize / 2,
			Background: t.InputBackground, HoverBackground: t.Accent,
			PressedBackground: settingsColorAlpha(t.Accent, 200),
			FocusRingColor:    t.Focus, Disabled: disabled,
			OnTap: func() { s.addLibraryWidget(ctx, p, item) },
		})
		if !disabled {
			plus = component.WoxTooltip(component.TooltipProps{Key: widget.Key(item.ID + "-hint"), Message: p.Add, Theme: t, Child: plus})
		}
		content := widget.Flex{Axis: widget.Horizontal, CrossAxisAlignment: widget.CrossAxisCenter, Gap: gap, Children: []widget.Widget{
			widget.Expanded{Child: widgetManagerIdentity(t, item, t.Scaled(36), false)},
			widget.Keyed{Key: widget.Key(item.ID + "-thumbnail"), Child: widgetCatalogThumbnail(t, item.Card)},
			plus,
		}}
		selected := s.selectedLibraryID == item.ID
		border := ui.Color{}
		if selected {
			border = t.Focus
		}
		var tile widget.Widget = component.WoxListItem(component.ListItemProps{ID: item.ID + "/card", Label: item.Name, Width: cellWidth, Height: cellHeight,
			Padding: widget.Insets{Left: cellInset, Right: cellInset}, Theme: t, Selected: selected, BorderWidth: 1, BorderColor: border,
			OnTap: func() { ctx.SetState(func() { s.selectedLibraryID = item.ID }) },
			Child: widget.Align{Width: cellWidth - 2*cellInset, Height: cellHeight, Vertical: .5, Child: content}})
		if count < widgetmodel.MaxCards {
			tile = widget.DragRegion{Key: widget.Key(item.ID + "-drag"), Scope: &s.scope, SourceKey: item.ID, SourceType: string(widgetLibrarySource), OnDragFeedback: onDrag, Child: tile}
		}
		tiles = append(tiles, tile)
	}
	for i := 0; i < len(tiles); i += columns {
		library = append(library, widget.Flex{Axis: widget.Horizontal, Gap: gap, Children: tiles[i:min(i+columns, len(tiles))]})
	}
	if query != "" && len(tiles) == 0 {
		library = append(library, widget.TextBlock{Value: p.NoMatches, Color: t.TextSecondary, Style: ui.TextStyle{Size: t.Scaled(component.SettingsHelpFontSize)}})
	}
	children := []widget.Widget{header, widget.Flex{Axis: widget.Vertical, Gap: gap, Children: layout}}
	if len(p.Fields) > 0 {
		fields := append([]widget.Widget{section(p.SettingsLabel, "", nil)}, p.Fields...)
		children = append(children, widget.Semantics{AutomationID: "widget-instance-settings", Role: ui.AccessibilityRoleGroup, Label: p.SettingsLabel,
			Child: widget.Flex{Axis: widget.Vertical, Children: fields}})
	}
	children = append(children, widget.Flex{Axis: widget.Vertical, Gap: gap, Children: library})
	if p.Message != "" {
		children = append(children, widget.Semantics{Role: ui.AccessibilityRoleText, Label: p.Message, LiveRegion: ui.AccessibilityLiveRegionPolite,
			Child: widget.TextBlock{Value: p.Message, Color: t.Error, Style: ui.TextStyle{Size: t.Scaled(component.SettingsHelpFontSize)}}})
	}
	page := SettingsPage(SettingsPageProps{ID: "widget-manager", ScrollController: s.scroll, Width: p.Width, Height: p.Height, Theme: t, Gap: t.Scaled(24), Children: children})
	return s.dragSurface(ctx, p, page)
}

// widgetManagerIdentity keeps the provider visible in the library and gives narrow layout slots more space for the name.
func widgetManagerIdentity(t component.ControlTheme, item WidgetManagerEntry, size float32, compact bool) widget.Widget {
	iconSize := size - t.Scaled(8)
	mark := widget.Container{Width: size, Height: size, Radius: t.Scaled(8), Color: t.InputBackground, Child: widget.Align{Width: size, Height: size, Horizontal: .5, Vertical: .5,
		Child: widget.Image{Source: item.Icon, Width: iconSize, Height: iconSize, Fit: widget.ImageFitContain}}}
	lines := []widget.Widget{widget.TextBlock{Value: item.Name, MaxLines: 1, HardEllipsis: true, Color: t.Text, Style: ui.TextStyle{Size: t.Scaled(component.SettingsLabelFontSize), Weight: ui.FontWeightSemibold}}}
	if !compact && item.Provider != "" {
		lines = append(lines, widget.TextBlock{Value: item.Provider, MaxLines: 1, HardEllipsis: true, Color: t.TextSecondary, Style: ui.TextStyle{Size: t.Scaled(component.SettingsSecondaryFontSize)}})
	}
	return widget.Flex{Axis: widget.Horizontal, Gap: t.Scaled(10), CrossAxisAlignment: widget.CrossAxisCenter, Children: []widget.Widget{mark, widget.Expanded{Child: widget.Flex{Axis: widget.Vertical, Gap: t.Scaled(2), Children: lines}}}}
}

func widgetManagerIconButton(t component.ControlTheme, id, label, glyph string, disabled bool, activate func()) widget.Widget {
	color := t.TextSecondary
	if disabled {
		color = settingsColorAlpha(color, 80)
	}
	size := t.Scaled(component.SettingsControlHeight)
	button := component.WoxIconButton(component.IconButtonProps{ID: id, Label: label, Icon: component.IconGlyph(glyph, t.Scaled(16), color),
		Width: size, Height: size, Radius: t.Scaled(6), HoverBackground: t.Hover, FocusRingColor: t.Focus, Disabled: disabled, OnTap: activate})
	return component.WoxTooltip(component.TooltipProps{Key: widget.Key(id + "-hint"), Message: label, Theme: t, Child: button})
}
