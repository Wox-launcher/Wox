package view

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"wox/common/icons"
	widgetmodel "wox/common/widget"
	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/ui/widgetview"
	"wox/util"
)

// WidgetLibraryCategory groups widget templates into high-level catalog filter pills.
type WidgetLibraryCategory string

const (
	WidgetCategoryAll     WidgetLibraryCategory = "all"
	WidgetCategoryMetrics WidgetLibraryCategory = "metrics"
	WidgetCategoryList    WidgetLibraryCategory = "list"
	WidgetCategoryMedia   WidgetLibraryCategory = "media"
	WidgetCategoryStatus  WidgetLibraryCategory = "status"
)

var widgetLibraryCategoryOrder = [...]WidgetLibraryCategory{
	WidgetCategoryMetrics,
	WidgetCategoryList,
	WidgetCategoryMedia,
	WidgetCategoryStatus,
}

func widgetLibraryCategory(template widgetmodel.Template) WidgetLibraryCategory {
	switch template {
	case widgetmodel.Stats, widgetmodel.Gauges, widgetmodel.Charts:
		return WidgetCategoryMetrics
	case widgetmodel.List:
		return WidgetCategoryList
	case widgetmodel.Media:
		return WidgetCategoryMedia
	case widgetmodel.Status, widgetmodel.Timer:
		return WidgetCategoryStatus
	default:
		return ""
	}
}

// WidgetManagerEntry is one installed definition or one user-configured instance.
type WidgetManagerEntry struct {
	ID, InstanceID, Name, Provider string
	NameEn, ProviderEn             string
	Description                    string
	AddedCount                     int
	Card                           WidgetCardProps
	PreviewFilter                  ui.PaintFilter
	Place                          func(target string, after bool)
	NewRow                         func()
	Remove                         func()
	Icon                           *ui.Image
	Activate                       func()
}

// matchesQuery searches card, provider, and description text in the display language and English.
func (item WidgetManagerEntry) matchesQuery(query string, usePinYin bool) bool {
	for _, name := range [...]string{item.Name, item.Provider, item.NameEn, item.ProviderEn, item.Description} {
		if name != "" && util.IsStringMatch(name, query, usePinYin) {
			return true
		}
	}
	return false
}

// WidgetLibraryLabels holds localized strings for the available widgets catalog.
type WidgetLibraryLabels struct {
	FilterAll     string
	FilterMetrics string
	FilterList    string
	FilterMedia   string
	FilterStatus  string
	Added         string
	AddedCount    string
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
	LibraryLabels                   WidgetLibraryLabels
	WindowInactive                  bool
	Pinned, Available               []WidgetManagerEntry
	Selected                        int
	Fields                          []widget.Widget
	Row                             widgetmodel.Layout
	OnResize                        func(divider, delta int)
	OnBack, OnRemove                func()
	OnMove                          func(int)

	// Dual-tab Homepage | Desktop mode.
	DesktopMode            bool
	HomepageTabLabel       string
	DesktopTabLabel        string
	OnSelectMode           func(desktop bool)
	DesktopEnabled         bool
	DesktopEnableLabel     string
	DesktopEnableTips      string
	DesktopLayoutTitle     string
	DesktopEmpty           string
	DesktopMaxReached      bool
	OnToggleDesktopEnabled func(bool)
	DesktopItems           []WidgetManagerDesktopItem
}

// WidgetManagerDesktopItem summarizes one pinned desktop widget instance in Settings.
type WidgetManagerDesktopItem struct {
	ID           string
	Name         string
	Provider     string
	Badges       []string
	Icon         *ui.Image
	Selected     bool
	OnSelect     func()
	OnDuplicate  func()
	OnRemove     func()
	DuplicateTip string
	RemoveTip    string
}

func (p WidgetManagerProps) categoryLabel(cat WidgetLibraryCategory) string {
	switch cat {
	case WidgetCategoryAll:
		if p.LibraryLabels.FilterAll != "" {
			return p.LibraryLabels.FilterAll
		}
		return "All"
	case WidgetCategoryMetrics:
		if p.LibraryLabels.FilterMetrics != "" {
			return p.LibraryLabels.FilterMetrics
		}
		return "Metrics"
	case WidgetCategoryList:
		if p.LibraryLabels.FilterList != "" {
			return p.LibraryLabels.FilterList
		}
		return "List"
	case WidgetCategoryMedia:
		if p.LibraryLabels.FilterMedia != "" {
			return p.LibraryLabels.FilterMedia
		}
		return "Media"
	case WidgetCategoryStatus:
		if p.LibraryLabels.FilterStatus != "" {
			return p.LibraryLabels.FilterStatus
		}
		return "Status"
	default:
		return string(cat)
	}
}

func (p WidgetManagerProps) addedLabel(count int) string {
	if count <= 0 {
		return ""
	}
	if count == 1 {
		if p.LibraryLabels.Added != "" {
			return p.LibraryLabels.Added
		}
		return "Added"
	}
	format := p.LibraryLabels.AddedCount
	if format == "" {
		format = "Added ×%d"
	}
	return fmt.Sprintf(format, count)
}

// WidgetManagerPage groups the selected instance's settings under its place in the layout.
func WidgetManagerPage(p WidgetManagerProps) widget.Widget {
	return widget.Stateful{Key: "widget-layout-editor", Type: (*widgetLayoutEditor)(nil), Widget: p, CreateState: func() widget.State { return &widgetLayoutEditor{} }}
}

func (s *widgetLayoutEditor) Build(ctx widget.StateContext, value any) widget.Widget {
	p := value.(WidgetManagerProps)
	t := p.Theme
	w := SettingsPageContentWidth(p.Width)
	gap := t.Scaled(component.SettingsContentGap)
	headerChildren := []widget.Widget{
		widgetManagerIconButton(t, "widget-settings-back", p.Back, icons.ControlArrowLeft, false, p.OnBack),
		widget.Expanded{Child: widget.TextBlock{Value: p.Title, MaxLines: 1, HardEllipsis: true, Color: t.Text, Style: ui.TextStyle{Size: t.Scaled(component.SettingsPageTitleFontSize), Weight: ui.FontWeightSemibold}}},
	}
	if p.OnSelectMode != nil {
		tabPad := t.Scaled(3)
		homeLabel := p.HomepageTabLabel
		if homeLabel == "" {
			homeLabel = "Homepage"
		}
		deskLabel := p.DesktopTabLabel
		if deskLabel == "" {
			deskLabel = "Desktop"
		}
		homeW := widgetLibraryFilterWidth(homeLabel, t)
		deskW := widgetLibraryFilterWidth(deskLabel, t)
		headerChildren = append(headerChildren, widget.Container{
			Radius: t.Scaled(8), Color: t.InputBackground, BorderColor: t.Border, BorderWidth: 1,
			Padding: widget.UniformInsets(tabPad),
			Child: widget.Flex{Axis: widget.Horizontal, Children: []widget.Widget{
				component.WoxSegmentedButton(component.SegmentedButtonProps{
					ID: "widget-tab-homepage", Label: homeLabel, Width: homeW,
					Selected: !p.DesktopMode, Theme: t,
					OnTap: func() { p.OnSelectMode(false) },
				}),
				component.WoxSegmentedButton(component.SegmentedButtonProps{
					ID: "widget-tab-desktop", Label: deskLabel, Width: deskW,
					Selected: p.DesktopMode, Theme: t,
					OnTap: func() { p.OnSelectMode(true) },
				}),
			}},
		})
	}
	header := widget.Flex{Axis: widget.Horizontal, Gap: gap, CrossAxisAlignment: widget.CrossAxisCenter, Children: headerChildren}
	section := func(title, description string, metadata, trailing widget.Widget) widget.Widget {
		return component.WoxSectionHeader(component.SectionHeaderProps{Label: title, Description: description, Metadata: metadata, Width: w, Action: trailing, Theme: t})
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
	var layout []widget.Widget
	if p.DesktopMode {
		toggle := component.WoxSwitch(component.SwitchProps{
			ID: "desktop-widget-enable", Label: p.DesktopEnableLabel, Value: p.DesktopEnabled, Theme: t,
			OnChange: func(v bool) {
				if p.OnToggleDesktopEnabled != nil {
					p.OnToggleDesktopEnabled(v)
				}
			},
		})
		enableField := component.WoxSettingField(component.SettingFieldProps{
			Label: p.DesktopEnableLabel, Description: p.DesktopEnableTips, Width: w,
			Child: toggle, Theme: t,
		})
		layout = append(layout, widget.Flex{Axis: widget.Vertical, Children: []widget.Widget{enableField, section(p.DesktopLayoutTitle, p.LayoutSummary, nil, nil)}})
		if len(p.DesktopItems) == 0 {
			layout = append(layout, widget.Container{
				Width: w, Height: t.Scaled(72), Radius: t.Scaled(8),
				Color: t.InputBackground, BorderColor: t.Border, BorderWidth: 1,
				Child: widget.Align{Width: w, Height: t.Scaled(72), Horizontal: .5, Vertical: .5,
					Child: widget.TextBlock{Value: p.DesktopEmpty, Color: t.TextSecondary, Style: ui.TextStyle{Size: t.Scaled(component.SettingsHelpFontSize)}}},
			})
		} else {
			for _, item := range p.DesktopItems {
				border := t.Border
				if item.Selected {
					border = t.Focus
				}
				iconSize := t.Scaled(32)
				mark := widget.Container{Width: iconSize, Height: iconSize, Radius: t.Scaled(8), Color: t.InputBackground,
					Child: widget.Align{Width: iconSize, Height: iconSize, Horizontal: .5, Vertical: .5,
						Child: widget.Image{Source: item.Icon, Width: iconSize - t.Scaled(8), Height: iconSize - t.Scaled(8), Fit: widget.ImageFitContain}}}
				titleRow := []widget.Widget{
					widget.Flexible{Child: widget.TextBlock{Value: item.Name, MaxLines: 1, HardEllipsis: true, ShrinkWrap: true, Color: t.Text, Style: ui.TextStyle{Size: t.Scaled(component.SettingsLabelFontSize), Weight: ui.FontWeightSemibold}}},
				}
				for _, badge := range item.Badges {
					titleRow = append(titleRow, component.WoxTag(badge, t.TextSecondary, t))
				}
				info := []widget.Widget{widget.Flex{Axis: widget.Horizontal, CrossAxisAlignment: widget.CrossAxisCenter, Gap: t.Scaled(6), Children: titleRow}}
				if item.Provider != "" {
					info = append(info, widget.TextBlock{Value: item.Provider, MaxLines: 1, HardEllipsis: true, Color: t.TextSecondary, Style: ui.TextStyle{Size: t.Scaled(component.SettingsSecondaryFontSize)}})
				}
				actions := []widget.Widget{
					widgetManagerIconButton(t, "desktop-widget-dup-"+item.ID, item.DuplicateTip, icons.ActionCopy, p.DesktopMaxReached, item.OnDuplicate),
					widgetManagerIconButton(t, "desktop-widget-rem-"+item.ID, item.RemoveTip, icons.ActionDelete, false, item.OnRemove),
				}
				rowContent := widget.Flex{Axis: widget.Horizontal, Gap: t.Scaled(10), CrossAxisAlignment: widget.CrossAxisCenter, Children: []widget.Widget{
					mark,
					widget.Expanded{Child: widget.Flex{Axis: widget.Vertical, Gap: t.Scaled(2), Children: info}},
					widget.Flex{Axis: widget.Horizontal, Gap: t.Scaled(4), CrossAxisAlignment: widget.CrossAxisCenter, Children: actions},
				}}
				layout = append(layout, component.WoxListItem(component.ListItemProps{
					ID: "desktop-widget-select-" + item.ID, Label: item.Name, Width: w, Height: t.Scaled(58),
					Padding: widget.Insets{Left: t.Scaled(12), Right: t.Scaled(10)}, Theme: t,
					Selected: item.Selected, BorderWidth: 1, BorderColor: border, OnTap: item.OnSelect,
					Child: widget.Align{Width: w - t.Scaled(22), Height: t.Scaled(58), Vertical: .5, Child: rowContent},
				}))
			}
		}
	} else {
		layout = []widget.Widget{
			section(p.Layout, p.LayoutSummary, nil, widget.Flex{Axis: widget.Horizontal, Gap: gap, CrossAxisAlignment: widget.CrossAxisCenter, Children: tools}),
			s.previewLayout(ctx, p, w, onDrag),
		}
	}

	presentCategories := widgetLibraryPresentCategories(p.Available)
	activeCategory := s.libraryCategory
	if activeCategory == "" || (activeCategory != WidgetCategoryAll && !slices.Contains(presentCategories, activeCategory)) {
		activeCategory = WidgetCategoryAll
	}
	query := strings.TrimSpace(s.libraryQuery)

	columns := 1
	if w >= 2*t.Scaled(336)+gap {
		columns = 2
	}
	cellWidth := (w - float32(columns-1)*gap) / float32(columns)
	cellHeight, cellInset := t.Scaled(62), t.Scaled(12)
	var tiles []widget.Widget
	for _, item := range p.Available {
		if activeCategory != WidgetCategoryAll && widgetLibraryCategory(item.Card.Declaration.Template) != activeCategory {
			continue
		}
		if query != "" && !item.matchesQuery(query, p.UsePinYin) {
			continue
		}
		disabled := count >= widgetmodel.MaxCards
		if p.DesktopMode {
			disabled = p.DesktopMaxReached
		}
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
			HoverBackground:   t.Accent,
			PressedBackground: settingsColorAlpha(t.Accent, 200),
			FocusRingColor:    t.Focus, Disabled: disabled,
			OnTap: func() { s.addLibraryWidget(ctx, p, item) },
		})
		if !disabled {
			plus = component.WoxTooltip(component.TooltipProps{Key: widget.Key(item.ID + "-hint"), Message: p.Add, Theme: t, Child: plus})
		}
		identity := component.WoxTooltip(component.TooltipProps{
			Key: widget.Key(item.ID + "-description"), Message: item.Description, Theme: t, DeferPressToParent: true,
			Child: widgetLibraryIdentity(t, item, p.addedLabel(item.AddedCount)),
		})
		content := widget.Flex{Axis: widget.Horizontal, CrossAxisAlignment: widget.CrossAxisCenter, Gap: gap, Children: []widget.Widget{
			widget.Expanded{Child: identity},
			widget.Keyed{Key: widget.Key(item.ID + "-thumbnail"), Child: item.filteredPreview(widgetCatalogThumbnail(t, item.Card))},
			plus,
		}}
		selected := s.selectedLibraryID == item.ID
		border := ui.Color{}
		if selected {
			border = t.Focus
		}
		var tile widget.Widget = component.WoxListItem(component.ListItemProps{ID: item.ID + "/card", Label: item.Name, Description: item.Description, Width: cellWidth, Height: cellHeight,
			Padding: widget.Insets{Left: cellInset, Right: cellInset}, Theme: t, Selected: selected, BorderWidth: 1, BorderColor: border,
			OnTap: func() { ctx.SetState(func() { s.selectedLibraryID = item.ID }) },
			Child: widget.Align{Width: cellWidth - 2*cellInset, Height: cellHeight, Vertical: .5, Child: content}})
		if !p.DesktopMode && count < widgetmodel.MaxCards {
			tile = widget.DragRegion{
				Key: widget.Key(item.ID + "-drag"), Scope: &s.scope, SourceKey: item.ID, SourceType: string(widgetLibrarySource),
				ExcludeDragStartKey: widget.Key(item.ID), OnDragFeedback: onDrag, Child: tile,
			}
		}
		tiles = append(tiles, tile)
	}

	var libraryCount widget.Widget
	if len(p.Available) > 0 {
		countText := fmt.Sprintf("%d", len(p.Available))
		if query != "" || activeCategory != WidgetCategoryAll {
			countText = fmt.Sprintf("%d / %d", len(tiles), len(p.Available))
		}
		libraryCount = widget.Semantics{AutomationID: "widget-library-count", Role: ui.AccessibilityRoleText, Label: countText,
			Child: widget.TextBlock{Value: countText, ShrinkWrap: true, MaxLines: 1, Color: t.TextSecondary, Style: ui.TextStyle{Size: t.Scaled(component.SettingsSectionMetadataFontSize)}}}
	}

	toolbar := s.libraryToolbar(ctx, p, presentCategories, activeCategory, w, gap)
	library := []widget.Widget{
		widget.Keyed{Key: "widget-library-heading", Child: section(p.Library, p.LibraryHint, libraryCount, nil)},
		toolbar,
	}
	for i := 0; i < len(tiles); i += columns {
		library = append(library, widget.Flex{Axis: widget.Horizontal, Gap: gap, Children: tiles[i:min(i+columns, len(tiles))]})
	}
	if (query != "" || activeCategory != WidgetCategoryAll) && len(tiles) == 0 {
		library = append(library, widget.TextBlock{Value: p.NoMatches, Color: t.TextSecondary, Style: ui.TextStyle{Size: t.Scaled(component.SettingsHelpFontSize)}})
	}
	children := []widget.Widget{header, widget.Flex{Axis: widget.Vertical, Gap: gap, Children: layout}}
	librarySection := widget.Flex{Axis: widget.Vertical, Gap: gap, Children: library}
	if len(p.Fields) > 0 {
		name, icon := s.selectedIdentity(p)
		var metadata widget.Widget
		if name != "" {
			var parts []widget.Widget
			if icon != nil {
				size := t.Scaled(14)
				parts = append(parts, widget.Image{Source: icon, Width: size, Height: size, Fit: widget.ImageFitContain})
			}
			parts = append(parts, widget.Flexible{Child: widget.TextBlock{Value: name, MaxLines: 1, ShrinkWrap: true, HardEllipsis: true,
				Color: t.TextSecondary, Style: ui.TextStyle{Size: t.Scaled(component.SettingsSectionMetadataFontSize)}}})
			metadata = component.WoxTooltip(component.TooltipProps{Key: "widget-instance-name", Message: name, Theme: t, OnlyWhenTruncated: true,
				Child: widget.Flex{Axis: widget.Horizontal, Gap: t.Scaled(4), CrossAxisAlignment: widget.CrossAxisCenter, Children: parts}})
		}
		fields := append([]widget.Widget{section(p.SettingsLabel, "", metadata, nil)}, p.Fields...)
		settings := widget.Semantics{AutomationID: "widget-instance-settings", Role: ui.AccessibilityRoleGroup, Label: p.SettingsLabel, Description: name, Child: widget.Flex{Axis: widget.Vertical, Children: fields}}
		// The last setting already supplies the space before the library divider.
		children = append(children, widget.Flex{Axis: widget.Vertical, Children: []widget.Widget{settings, librarySection}})
	} else {
		children = append(children, librarySection)
	}
	if p.Message != "" {
		children = append(children, widget.Semantics{Role: ui.AccessibilityRoleText, Label: p.Message, LiveRegion: ui.AccessibilityLiveRegionPolite,
			Child: widget.TextBlock{Value: p.Message, Color: t.Error, Style: ui.TextStyle{Size: t.Scaled(component.SettingsHelpFontSize)}}})
	}
	page := SettingsPage(SettingsPageProps{ID: "widget-manager", ScrollController: s.scroll, Width: p.Width, Height: p.Height, Theme: t, SeparateSections: true, Children: children})
	return s.dragSurface(ctx, p, page)
}

// Prefer the preview's current heading so multiple instances of the same widget are distinguishable.
func (s *widgetLayoutEditor) selectedIdentity(p WidgetManagerProps) (string, *ui.Image) {
	if p.DesktopMode {
		for _, item := range p.DesktopItems {
			if item.Selected {
				return item.Name, item.Icon
			}
		}
		return "", nil
	}
	if p.Selected < 0 || p.Selected >= len(p.Pinned) {
		return "", nil
	}
	item := p.Pinned[p.Selected]
	card := item.Card
	d, snapshot := card.Declaration, card.Instance.Snapshot
	name, source := item.Name, d.Icon
	if d.HasListHeader() {
		name = cmp.Or(string(d.Title), name)
		source = cmp.Or(d.TitleIcon, source)
	}
	// Empty snapshots can use their title for setup instructions rather than an instance name.
	if snapshot != nil && !snapshot.Empty(d.Template) {
		if d.Template != widgetmodel.List {
			name = cmp.Or(snapshot.Title, name)
		}
		icon := snapshot.TitleIcon
		if d.Template == widgetmodel.Charts {
			pages := widgetview.Paginate(d.Template, snapshot, card.Instance.Width, s.firstItems[item.ID])
			first, _ := pages.Range()
			name, icon, _ = widgetview.ChartHeading(snapshot, first, name)
		}
		source = cmp.Or(icon, source)
	}
	if source != "" && card.Image != nil {
		if image := card.Image(source, p.Theme.Scaled(14)); image != nil {
			return name, image
		}
	}
	return name, item.Icon
}

func (s *widgetLayoutEditor) libraryToolbar(ctx widget.StateContext, p WidgetManagerProps, presentCategories []WidgetLibraryCategory, activeCategory WidgetLibraryCategory, w, gap float32) widget.Widget {
	t := p.Theme
	updateSearch := func(query string) { ctx.SetState(func() { s.libraryQuery = query }) }
	searchWidth := min(max(0, w), t.Scaled(component.SettingsChoiceControlWidth))
	search := component.WoxSearchField(component.SearchFieldProps{
		ID: "widget-library-search", Label: p.SearchLabel, Value: s.libraryQuery, Width: searchWidth,
		Window: p.Window, SearchIcon: p.SearchIcon, Theme: t, OnChanged: updateSearch, OnClear: func() { updateSearch(""); ctx.RequestFocus("widget-library-search") },
	})
	if len(presentCategories) < 2 {
		return widget.Container{Width: w, Child: widget.Flex{
			Axis: widget.Horizontal, MainAxisAlignment: widget.MainAxisEnd, Children: []widget.Widget{search},
		}}
	}

	categories := make([]WidgetLibraryCategory, 0, 1+len(presentCategories))
	categories = append(categories, WidgetCategoryAll)
	categories = append(categories, presentCategories...)
	filterButtons := make([]widget.Widget, 0, len(categories))
	filterPad := t.Scaled(3)
	filtersWidth := 2 * filterPad
	for _, cat := range categories {
		label := p.categoryLabel(cat)
		btnW := widgetLibraryFilterWidth(label, t)
		filtersWidth += btnW
		selectedCat := cat
		filterButtons = append(filterButtons, component.WoxSegmentedButton(component.SegmentedButtonProps{
			ID: "widget-library-filter-" + string(selectedCat), Label: label, Width: btnW,
			Selected: selectedCat == activeCategory, Theme: t,
			OnTap: func() { ctx.SetState(func() { s.libraryCategory = selectedCat }) },
		}))
	}

	if filtersWidth+gap+searchWidth <= w {
		filters := widget.Container{
			Radius: t.Scaled(8), Color: t.InputBackground, BorderColor: t.Border, BorderWidth: 1,
			Padding: widget.UniformInsets(filterPad),
			Child:   widget.Flex{Axis: widget.Horizontal, Children: filterButtons},
		}
		return widget.Container{Width: w, Child: widget.Flex{
			Axis: widget.Horizontal, CrossAxisAlignment: widget.CrossAxisCenter, Gap: gap,
			Children: []widget.Widget{filters, widget.Expanded{Child: widget.Container{}}, search},
		}}
	}

	// Stack filter chips above the search field on narrow viewports so neither clips.
	filtersWrap := widget.Container{
		Width: w, Radius: t.Scaled(8), Color: t.InputBackground, BorderColor: t.Border, BorderWidth: 1,
		Padding: widget.UniformInsets(filterPad),
		Child:   widget.Wrap{Gap: t.Scaled(4), RunGap: t.Scaled(4), Children: filterButtons},
	}
	return widget.Flex{Axis: widget.Vertical, Gap: gap, Children: []widget.Widget{
		filtersWrap,
		widget.Container{Width: w, Child: widget.Flex{Axis: widget.Horizontal, MainAxisAlignment: widget.MainAxisEnd, Children: []widget.Widget{search}}},
	}}
}

func widgetLibraryPresentCategories(available []WidgetManagerEntry) []WidgetLibraryCategory {
	var present []WidgetLibraryCategory
	for _, cat := range widgetLibraryCategoryOrder {
		for _, item := range available {
			if widgetLibraryCategory(item.Card.Declaration.Template) == cat {
				present = append(present, cat)
				break
			}
		}
	}
	return present
}

func widgetLibraryFilterWidth(label string, t component.ControlTheme) float32 {
	width := float32(22)
	for _, r := range label {
		if r > 127 {
			width += 12
		} else {
			width += 7
		}
	}
	return t.Scaled(min(110, max(44, width)))
}

// Keep the provider visible even when a long widget name is truncated.
func widgetLibraryIdentity(t component.ControlTheme, item WidgetManagerEntry, addedLabel string) widget.Widget {
	size := t.Scaled(28)
	mark := widget.Image{Source: item.Icon, Width: size, Height: size, Fit: widget.ImageFitContain}
	title := widget.TextBlock{Value: item.Name, MaxLines: 1, HardEllipsis: true, Color: t.Text, Style: ui.TextStyle{Size: t.Scaled(component.SettingsLabelFontSize), Weight: ui.FontWeightSemibold}}
	var titleRow widget.Widget = title
	if addedLabel != "" {
		title.ShrinkWrap = true
		titleRow = widget.Flex{Axis: widget.Horizontal, CrossAxisAlignment: widget.CrossAxisCenter, Gap: t.Scaled(6), Children: []widget.Widget{
			widget.Flexible{Child: title},
			widget.Keyed{Key: widget.Key(item.ID + "-added"), Child: component.WoxTag(addedLabel, t.TextSecondary, t)},
		}}
	}
	lines := []widget.Widget{titleRow}
	if item.Provider != "" {
		lines = append(lines, widget.TextBlock{Value: item.Provider, MaxLines: 1, HardEllipsis: true, Color: t.TextSecondary, Style: ui.TextStyle{Size: t.Scaled(component.SettingsSecondaryFontSize)}})
	}
	return widget.Flex{Axis: widget.Horizontal, Gap: t.Scaled(10), CrossAxisAlignment: widget.CrossAxisCenter, Children: []widget.Widget{
		mark,
		widget.Expanded{Child: widget.Flex{Axis: widget.Vertical, Gap: t.Scaled(2), Children: lines}},
	}}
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
