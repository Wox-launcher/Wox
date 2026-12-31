package view

import (
	"strings"

	"wox/common/icons"
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
)

const (
	themeAutoPickerRowHeight = float32(48)
	themeAutoPickerSearchID  = "theme-auto-picker-search"
)

// ThemeAutoPickerProps contains the overlay used to replace one Auto theme endpoint.
type ThemeAutoPickerProps struct {
	OverlayWidth      float32
	OverlayHeight     float32
	Window            *woxui.Window
	Theme             woxcomponent.ControlTheme
	Title             string
	SearchPlaceholder string
	UsePinYin         bool
	EmptyLabel        string
	CancelLabel       string
	Themes            []ThemeCatalogItem
	CurrentID         string
	SystemIcon        *woxui.Image
	ImageThemeIcon    *woxui.Image
	DynamicThemeIcon  *woxui.Image
	CurrentIcon       *woxui.Image
	OnSystemHover     func(bool, woxui.Rect)
	OnImageHover      func(bool, woxui.Rect)
	OnDynamicHover    func(bool, woxui.Rect)
	OnCurrentHover    func(bool, woxui.Rect)
	OnChoose          func(string)
	OnCancel          func()
}

// ThemeAutoPickerView builds a searchable theme list over the installed catalog.
func ThemeAutoPickerView(props ThemeAutoPickerProps) woxwidget.Widget {
	return woxwidget.Stateful{
		Key: "theme-auto-picker", Type: (*themeAutoPickerState)(nil), Widget: props,
		CreateState: func() woxwidget.State { return &themeAutoPickerState{} },
	}
}

type themeAutoPickerState struct {
	queryController  *woxwidget.TextEditingController
	scrollController *woxwidget.ScrollController
	// The keyboard cursor can move without changing the checked endpoint.
	cursorID string
}

// InitState keeps the draft query and scroll offset local to this dialog.
func (s *themeAutoPickerState) InitState(_ woxwidget.StateContext, widget any) {
	s.queryController = woxwidget.NewTextEditingController("")
	s.scrollController = woxwidget.NewScrollController(0)
	s.cursorID = widget.(ThemeAutoPickerProps).CurrentID
}

func (s *themeAutoPickerState) DidUpdateWidget(_ woxwidget.StateContext, _, _ any) {}
func (s *themeAutoPickerState) Dispose()                                           {}

// matches filters indices instead of copying the light and dark palettes.
func (s *themeAutoPickerState) matches(themes []ThemeCatalogItem, usePinYin bool) ([]int, int) {
	query := strings.TrimSpace(s.queryController.Text())
	visible := make([]int, 0, len(themes))
	cursor := 0
	for i := range themes {
		item := &themes[i]
		if query != "" && !themeAutoPickerMatchesQuery(item, query, usePinYin) {
			continue
		}
		if item.ID == s.cursorID {
			cursor = len(visible)
		}
		visible = append(visible, i)
	}
	return visible, cursor
}

// themeAutoPickerMatchesQuery aligns picker search with theme and plugin catalog matching.
func themeAutoPickerMatchesQuery(item *ThemeCatalogItem, query string, usePinYin bool) bool {
	for _, text := range [...]string{item.Name, item.NameEn, item.ID, item.Author, item.Description, item.DescriptionEn} {
		if text != "" && util.IsStringMatch(text, query, usePinYin) {
			return true
		}
	}
	return false
}

// onKey handles list navigation without taking focus from the search field.
func (s *themeAutoPickerState) onKey(context woxwidget.StateContext, props ThemeAutoPickerProps, event woxui.KeyEvent) bool {
	if !event.Down || event.Composing || event.Modifiers != 0 {
		return false
	}
	if event.Key != woxui.KeyArrowUp && event.Key != woxui.KeyArrowDown && event.Key != woxui.KeyEnter {
		return false
	}
	// A commit and Enter may arrive before the next layout updates the visible rows.
	matches, current := s.matches(props.Themes, props.UsePinYin)
	if len(matches) == 0 {
		return true
	}
	if event.Key == woxui.KeyEnter {
		if props.OnChoose != nil {
			props.OnChoose(props.Themes[matches[current]].ID)
		}
		return true
	}
	step := 1
	if event.Key == woxui.KeyArrowUp {
		step = -1
	}
	next := (current + step + len(matches)) % len(matches)
	context.SetState(func() { s.cursorID = props.Themes[matches[next]].ID })
	return true
}

// Build keeps the title, search and actions outside the lazy viewport.
func (s *themeAutoPickerState) Build(context woxwidget.StateContext, widget any) woxwidget.Widget {
	props := widget.(ThemeAutoPickerProps)
	const padding = float32(24)
	panelWidth := min(float32(520), max(float32(0), props.OverlayWidth-64))
	panelHeight := min(float32(560), max(float32(0), props.OverlayHeight-56))
	width := max(float32(0), panelWidth-2*padding)
	scale := props.Theme.Scaled
	title := woxwidget.TextBlock{Value: props.Title, Height: scale(24), AlignmentY: 0.5, MaxLines: 1, HardEllipsis: true, Style: woxui.TextStyle{Size: scale(16), Weight: woxui.FontWeightSemibold}, Color: props.Theme.Text}
	queryChanged := func(string) {
		context.SetState(func() {
			s.cursorID = ""
			s.scrollController.JumpTo(0)
		})
	}
	search := woxcomponent.WoxSearchField(woxcomponent.SearchFieldProps{
		ID: themeAutoPickerSearchID, Label: props.SearchPlaceholder, Width: width, Controller: s.queryController,
		SearchIcon: woxcomponent.IconImage(icons.ControlSearch, 18, props.Theme.TextSecondary),
		Value:      s.queryController.Text(), Autofocus: true, Window: props.Window, Theme: props.Theme,
		OnChanged: queryChanged,
		OnClear: func() {
			s.queryController.SetText("", false)
			queryChanged("")
			context.RequestFocus(themeAutoPickerSearchID)
		},
		OnKey: func(event woxui.KeyEvent) bool {
			return s.onKey(context, props, event)
		},
	})
	visible, cursor := s.matches(props.Themes, props.UsePinYin)
	var list woxwidget.Widget = woxwidget.Align{Horizontal: 0.5, Vertical: 0.5, Child: woxwidget.Text{Value: props.EmptyLabel, Style: woxui.TextStyle{Size: scale(13)}, Color: props.Theme.TextSecondary}}
	if len(visible) > 0 {
		height := scale(themeAutoPickerRowHeight)
		scroll := woxcomponent.ScrollViewProps{
			Key: "theme-auto-picker-scroll", Width: width, FillHeight: true, Controller: s.scrollController,
			ReserveScrollbarSpace: true, ContentHeight: height * float32(len(visible)), ThumbColor: props.Theme.TextSecondary, Theme: props.Theme,
			KeepVisible: &woxwidget.ScrollRange{Start: float32(cursor) * height, End: float32(cursor+1) * height},
		}
		rowWidth := scroll.ContentViewportWidth()
		scroll.Content = woxwidget.LazyList{
			Width: rowWidth, ItemCount: len(visible), ItemExtent: height, Overscan: 1,
			ItemKey: func(i int) woxwidget.Key { return woxwidget.Key("theme-auto-pick-" + props.Themes[visible[i]].ID) },
			ItemBuilder: func(i int) woxwidget.Widget {
				return themeAutoPickerRow(props, props.Themes[visible[i]], rowWidth, height, i == cursor)
			},
		}
		list = woxcomponent.WoxScrollView(scroll)
	}
	cancel := woxwidget.Align{Width: width, Height: scale(woxcomponent.SettingsControlHeight), Horizontal: 1, Child: woxcomponent.WoxButton(woxcomponent.ButtonProps{
		ID: "theme-auto-picker-cancel", Label: props.CancelLabel, IntrinsicWidth: true, Height: scale(woxcomponent.SettingsControlHeight), Variant: woxcomponent.ButtonSecondary, OnTap: props.OnCancel, Theme: props.Theme,
	})}
	gap := scale(settingsDialogActionGap)
	return woxcomponent.WoxDialog(woxcomponent.DialogProps{
		ID: "theme-auto-picker-dialog", Label: props.Title, Width: panelWidth, Height: panelHeight,
		OverlayWidth: props.OverlayWidth, OverlayHeight: props.OverlayHeight, BackdropID: "theme-auto-picker-backdrop", BackdropAlpha: 210,
		Solid: true, Radius: 16, Padding: woxwidget.UniformInsets(padding), Theme: props.Theme, InitialFocus: themeAutoPickerSearchID, OnEscape: props.OnCancel,
		Child: woxwidget.Flex{Axis: woxwidget.Vertical, Children: []woxwidget.Widget{
			title, woxwidget.Container{Height: gap}, search, woxwidget.Container{Height: scale(woxcomponent.SettingsContentGap)},
			woxwidget.Expanded{Child: list}, woxwidget.Container{Height: gap}, cancel,
		}},
	})
}

// themeAutoPickerRow shares catalog artwork while keeping the search field in charge of keyboard navigation.
func themeAutoPickerRow(props ThemeAutoPickerProps, item ThemeCatalogItem, width, height float32, selected bool) woxwidget.Widget {
	background, foreground := woxui.Color{}, props.Theme.Text
	if selected {
		background, foreground = props.Theme.SelectionBackground, props.Theme.SelectionText
	}
	children := []woxwidget.Widget{
		themeListSwatch(ThemeSettingsProps{Theme: props.Theme, Mode: "installed"}, item),
		woxwidget.Expanded{Child: woxwidget.TextBlock{Value: item.Name, MaxLines: 1, HardEllipsis: true, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsCatalogTitleFontSize)}, Color: foreground}},
	}
	var indicators []woxwidget.Widget
	if item.ImageTheme && props.ImageThemeIcon != nil {
		indicators = append(indicators, catalogStatusHint("theme-auto-pick-image-"+item.ID, props.ImageThemeIcon, props.OnImageHover))
	}
	if item.DynamicTheme && props.DynamicThemeIcon != nil {
		indicators = append(indicators, catalogStatusHint("theme-auto-pick-dynamic-"+item.ID, props.DynamicThemeIcon, props.OnDynamicHover))
	}
	if item.IsSystem && props.SystemIcon != nil {
		indicators = append(indicators, catalogStatusHint("theme-auto-pick-system-"+item.ID, props.SystemIcon, props.OnSystemHover))
	}
	if item.ID == props.CurrentID && props.CurrentIcon != nil {
		indicators = append(indicators, catalogStatusHint("theme-auto-pick-current-"+item.ID, props.CurrentIcon, props.OnCurrentHover))
	}
	if len(indicators) > 0 {
		children = append(children, woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 3, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: indicators})
	}
	radius := float32(6)
	id := item.ID
	return woxcomponent.WoxListItem(woxcomponent.ListItemProps{
		ID: "theme-auto-pick-" + id, Label: item.Name, Width: width, Height: height, Radius: &radius, Theme: props.Theme,
		Background: &background, Selected: selected, SkipFocus: true, Padding: woxwidget.Insets{Left: 8, Right: 6},
		Child: woxwidget.Align{Height: height, Vertical: 0.5, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 10, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: children}},
		OnTap: func() {
			if props.OnChoose != nil {
				props.OnChoose(id)
			}
		},
	})
}
