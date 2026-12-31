package view

import (
	"slices"
	"strings"

	"wox/common"
	"wox/common/icons"
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

const ThemeListRowHeight = woxcomponent.SettingsCatalogRowHeight

const (
	themeCatalogDemoQueryFontSize    = float32(14)
	themeCatalogDemoTitleFontSize    = float32(13)
	themeCatalogDemoSubtitleFontSize = float32(11)
	themeCatalogDemoQueryHeight      = float32(40)
	themeCatalogDemoRowHeight        = float32(48)
	themeCatalogDemoRowGap           = float32(4)
	themeCatalogDemoToolbarHeight    = float32(36)
)

// ThemeCatalogItem contains resolved presentation data for one theme.
type ThemeCatalogItem struct {
	SourceIndex       int
	ID                string
	Name              string
	NameEn            string
	Author            string
	URL               string
	Version           string
	Description       string
	DescriptionEn     string
	IsSystem          bool
	IsInstalled       bool
	IsUpgradable      bool
	IsAuto            bool
	HasSwatch         bool
	ImageTheme        bool
	DynamicTheme      bool
	Active            bool
	Selected          bool
	PreviewTheme      woxcomponent.Theme
	LightPreviewTheme woxcomponent.Theme
	DarkPreviewTheme  woxcomponent.Theme
	Screenshot        *woxui.Image
	ScreenshotLoading bool
	OnScreenshot      func()
}

// AutoThemeEditorState is the installed-catalog create/edit canvas for one Auto theme.
type AutoThemeEditorState struct {
	Active       bool
	Overwrite    bool
	Name         woxui.TextEditingState
	NameFocused  bool
	LightThemeID string
	DarkThemeID  string
	HoverSlot    string
	PickerSlot   string
	Error        string
	Saving       bool
}

// ThemeSettingsProps contains theme catalog state, localized labels, and actions.
type ThemeSettingsProps struct {
	previewKey            woxwidget.Key
	Width                 float32
	Height                float32
	Theme                 woxcomponent.ControlTheme
	Mode                  string
	Message               string
	MessageError          bool
	Error                 string
	Operation             string
	UninstallArmed        string
	Items                 []ThemeCatalogItem
	Detail                *ThemeCatalogItem
	Search                woxui.TextEditingState
	SearchFocused         bool
	SearchPlaceholder     string
	UsePinYin             bool
	SystemSection         string
	ThirdPartySection     string
	FilterIcon            *woxui.Image
	FilterLabel           string
	FilterActive          bool
	FilterPanel           *CatalogFilterPanelProps
	OnFilter              func()
	LocateLabel           string
	EmptyLabel            string
	EmptyTitle            string
	EmptyDescription      string
	EmptyIcon             *woxui.Image
	WebsiteLabel          string
	InstallLabel          string
	ApplyLabel            string
	AppliedLabel          string
	UninstallLabel        string
	UpdateLabel           string
	PreviewLabel          string
	DescriptionLabel      string
	SystemLabel           string
	SystemIcon            *woxui.Image
	ImageThemeIcon        *woxui.Image
	DynamicThemeIcon      *woxui.Image
	DynamicThemeLabel     string
	ConfirmUninstallLabel string
	ImageMemoryLabel      string
	MemoryHint            string
	MemoryTooltip         string
	PreviewTitle          string
	PreviewAccessory      func(woxui.Color) woxwidget.Widget
	PreviewResults        []woxcomponent.LauncherDemoResult
	PreviewOpenLabel      string
	PreviewMoreLabel      string
	ActiveDetailTab       string
	Window                *woxui.Window
	LocateIcon            *woxui.Image
	ExternalIcon          *woxui.Image
	InstalledIcon         *woxui.Image
	InstalledSelectedIcon *woxui.Image
	Wallpaper             *woxui.Image
	WallpaperBlurred      *woxui.Image
	OnSelect              func(int)
	OnSearchKey           func(woxui.KeyEvent) bool
	OnSearchFocusChange   func(bool)
	OnSearchChanged       func(string)
	OnSetSearchValue      func(string) error
	OnClear               func()
	OnLocateCurrent       func()
	OnTooltip             func(bool, string, woxui.Rect)
	OnSelectDetailTab     func(string)
	OnOpenWebsite         func()
	OnOperation           func(string)
	CreateAutoLabel       string
	CreateAutoIcon        *woxui.Image
	EditAutoLabel         string
	ModifyAutoLabel       string
	AutoNamePlaceholder   string
	SaveAutoLabel         string
	CancelAutoLabel       string
	PickLightTitle        string
	PickDarkTitle         string
	AutoEditor            *AutoThemeEditorState
	AutoPickerThemes      []ThemeCatalogItem
	PickerSearchHint      string
	PickerEmptyLabel      string
	PickerCurrentLabel    string
	OnCreateAuto          func()
	OnEditAuto            func()
	OnCancelAuto          func()
	OnSaveAuto            func()
	OnAutoNameChanged     func(string)
	OnSetAutoName         func(string) error
	OnAutoNameFocusChange func(bool)
	OnAutoEditSlot        func(string)
	OnAutoPickTheme       func(string)
	OnCancelAutoPicker    func()
	// OverlayWidth and OverlayHeight size the Auto editor against the settings
	// window. The catalog page is narrower than the window because of the rail.
	OverlayWidth  float32
	OverlayHeight float32
}

// ThemeSettingsView uses the shared catalog column, divider, and expanded detail pane.
func ThemeSettingsView(props ThemeSettingsProps) woxwidget.Widget {
	listWidth := woxcomponent.SettingsCatalogListWidth(props.Width)
	detailWidth := max(float32(0), props.Width-listWidth-woxcomponent.SettingsCatalogDividerGutter)
	content := settingsCatalogSplit(themeList(props, listWidth, props.Height), themeDetail(props, detailWidth, props.Height), props.Height, props.Theme)
	return catalogFilterOverlay(content, "theme-filter", props.Width, props.Height, themeSearchWidth(props, listWidth), 0, props.FilterPanel)
}

func themeAutoOverlaySize(props ThemeSettingsProps) (float32, float32) {
	width, height := props.OverlayWidth, props.OverlayHeight
	if width <= 0 {
		width = props.Width
	}
	if height <= 0 {
		height = props.Height
	}
	return width, height
}

// ThemeAutoEditorOverlay centers the Auto editor on the settings window.
func ThemeAutoEditorOverlay(props ThemeSettingsProps) woxwidget.Widget {
	overlayWidth, overlayHeight := themeAutoOverlaySize(props)
	layers := []woxwidget.StackChild{{Child: themeAutoEditorDialog(props, overlayWidth, overlayHeight)}}
	if props.AutoEditor != nil && props.AutoEditor.PickerSlot != "" {
		layers = append(layers, woxwidget.StackChild{Child: themeAutoPickerDialog(props, overlayWidth, overlayHeight)})
	}
	return woxwidget.Stack{Width: overlayWidth, Height: overlayHeight, Children: layers}
}

func themeList(props ThemeSettingsProps, width, height float32) woxwidget.Widget {
	searchGap := props.Theme.Scaled(woxcomponent.SettingsBlockGap)
	viewportHeight := max(float32(0), height-woxcomponent.SettingsSearchHeight-searchGap)
	items := props.Items

	var list woxwidget.Widget
	if props.Message != "" {
		color := props.Theme.TextSecondary
		if props.MessageError {
			color = props.Theme.Error
		}
		list = woxwidget.Container{Width: width, Height: viewportHeight, Padding: woxwidget.Insets{Top: 18}, Child: woxwidget.TextBlock{
			Value: props.Message, Width: width, MaxLines: 3, Style: woxui.TextStyle{Size: props.Theme.Scaled(12)}, MinLineHeight: props.Theme.Scaled(18), Color: color,
		}}
	} else if len(items) == 0 {
		list = themeEmptyState(props, width, viewportHeight)
	} else {
		entries, keepVisible := themeListEntries(props)
		scroll := woxcomponent.ScrollViewProps{
			Key: "theme-list-scroll", Width: width, Height: viewportHeight, ReserveScrollbarSpace: true,
			KeepVisible: keepVisible, Theme: props.Theme, ThumbColor: props.Theme.Text,
		}
		rowWidth := scroll.ContentViewportWidth()
		rows := woxwidget.LazyList{
			Width: rowWidth, Viewport: viewportHeight, ItemCount: len(entries), ItemExtent: ThemeListRowHeight,
			ItemKey: func(index int) woxwidget.Key { return entries[index].key },
			ItemBuilder: func(index int) woxwidget.Widget {
				entry := entries[index]
				if entry.item == nil {
					return catalogSectionHeader(entry.key, entry.header, rowWidth, index > 0, nil, props.Theme)
				}
				return themeListRow(props, *entry.item, rowWidth)
			},
		}
		if props.Mode == "installed" {
			rows.ItemExtentAt = func(index int) float32 { return entries[index].height }
		}
		scroll.Content = rows
		list = woxcomponent.WoxScrollView(scroll)
	}

	return woxwidget.Flex{Axis: woxwidget.Vertical, Gap: searchGap, Children: []woxwidget.Widget{themeListToolbar(props, width), list}}
}

// Headers are presentation-only. Selection and activation keep the original catalog index.
type themeListEntry struct {
	key    woxwidget.Key
	header string
	item   *ThemeCatalogItem
	height float32
}

// Installed rows arrive in system-first order. Insert headings only for groups
// with matches and count their height when revealing the current theme.
func themeListEntries(props ThemeSettingsProps) ([]themeListEntry, *woxwidget.ScrollRange) {
	entries := make([]themeListEntry, 0, len(props.Items)+2)
	var selected *woxwidget.ScrollRange
	var offset float32
	for i := range props.Items {
		item := &props.Items[i]
		if props.Mode == "installed" && (i == 0 || item.IsSystem != props.Items[i-1].IsSystem) {
			key, label := woxwidget.Key("theme-list-section-third-party"), props.ThirdPartySection
			if item.IsSystem {
				key, label = "theme-list-section-system", props.SystemSection
			}
			height := catalogSectionHeight(i > 0)
			entries = append(entries, themeListEntry{key: key, header: label, height: height})
			offset += height
		}
		entries = append(entries, themeListEntry{key: woxwidget.Key("theme-list-" + item.ID), item: item, height: ThemeListRowHeight})
		if item.Selected {
			selected = &woxwidget.ScrollRange{Start: offset, End: offset + ThemeListRowHeight}
		}
		offset += ThemeListRowHeight
	}
	return entries, selected
}

func themeSearchWidth(props ThemeSettingsProps, width float32) float32 {
	if props.Mode == "installed" && props.OnCreateAuto != nil {
		return max(float32(0), width-woxcomponent.SettingsSearchHeight-props.Theme.Scaled(woxcomponent.SettingsContentGap))
	}
	return width
}

// themeListToolbar keeps Auto creation outside the search field.
func themeListToolbar(props ThemeSettingsProps, width float32) woxwidget.Widget {
	const size = woxcomponent.SettingsSearchHeight
	gap := props.Theme.Scaled(woxcomponent.SettingsContentGap)
	showCreate := props.Mode == "installed" && props.OnCreateAuto != nil
	width = themeSearchWidth(props, width)
	var actions []woxcomponent.SearchFieldAction
	if props.Mode != "store" {
		actions = append(actions, woxcomponent.SearchFieldAction{
			ID: "theme-locate-current", Label: props.LocateLabel, Icon: props.LocateIcon, Width: 32, IconSize: 18,
			OnTap: props.OnLocateCurrent, OnHoverAt: themeCatalogTooltip(props, props.LocateLabel),
		})
	}

	if props.OnFilter != nil {
		actions = append(actions, woxcomponent.SearchFieldAction{
			ID: "theme-filter", Label: props.FilterLabel, Icon: props.FilterIcon, Active: props.FilterActive,
			OnTap: props.OnFilter, OnHoverAt: themeCatalogTooltip(props, props.FilterLabel),
		})
	}

	searchField := woxcomponent.WoxSearchField(woxcomponent.SearchFieldProps{
		SearchIcon: woxcomponent.IconImage(icons.ControlSearch, 18, props.Theme.TextSecondary),
		ID:         "theme-search", Label: props.SearchPlaceholder, Width: width, Value: props.Search.Text, Focused: props.SearchFocused, Autofocus: true,
		Actions: actions, Window: props.Window, Theme: props.Theme, OnClear: props.OnClear,
		OnKey: props.OnSearchKey, OnFocusChange: props.OnSearchFocusChange, OnChanged: props.OnSearchChanged, OnSetValue: props.OnSetSearchValue,
	})
	if !showCreate {
		return searchField
	}
	createTooltip := themeCatalogTooltip(props, props.CreateAutoLabel)
	create := woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
		ID: "theme-create-auto", Label: props.CreateAutoLabel, Width: size, Height: size, Radius: 4,
		Icon:       woxwidget.Image{Source: props.CreateAutoIcon, Width: 16, Height: 16},
		Background: props.Theme.InputBackground, HoverBackground: woxcomponent.ControlHoverColor(props.Theme.InputBackground, props.Theme.ControlText),
		FocusRingColor: props.Theme.Focus, OnHoverAt: createTooltip,
		OnTap: func() {
			if createTooltip != nil {
				createTooltip(false, woxui.Rect{})
			}
			props.OnCreateAuto()
		},
	})
	return woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: gap, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{searchField, create}}
}

// themeCatalogTooltip anchors each catalog icon's localized label to its own hit area.
func themeCatalogTooltip(props ThemeSettingsProps, label string) func(bool, woxui.Rect) {
	if props.OnTooltip == nil || strings.TrimSpace(label) == "" {
		return nil
	}
	return func(inside bool, bounds woxui.Rect) {
		props.OnTooltip(inside, label, bounds)
	}
}

// themeEmptyState keeps the catalog list and detail pane visually consistent when no theme is available.
func themeEmptyState(props ThemeSettingsProps, width, height float32) woxwidget.Widget {
	title := props.EmptyTitle
	if title == "" && props.EmptyDescription == "" {
		title = props.EmptyLabel
	}
	return CatalogListEmptyState(CatalogListEmptyProps{
		Width: width, Height: height, Title: title, Description: props.EmptyDescription,
		Icon: props.EmptyIcon, Window: props.Window, Theme: props.Theme,
	})
}

// themeListRow builds one catalog entry so LazyList can keep offscreen theme rows unbuilt.
func themeListRow(props ThemeSettingsProps, item ThemeCatalogItem, width float32) woxwidget.Widget {
	background := woxui.Color{}
	titleColor := props.Theme.Text
	subtitleColor := props.Theme.TextSecondary
	if item.Selected {
		background = props.Theme.SelectionBackground
		titleColor = props.Theme.SelectionText
	}
	status := item.Author
	if props.Mode != "store" {
		status = strings.TrimSpace(item.Version + "  " + item.Author)
	}
	metadata := woxwidget.TextBlock{Value: status, MaxLines: 1, HardEllipsis: true, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsSecondaryFontSize)}, Color: subtitleColor}
	var indicators []woxwidget.Widget
	if item.ImageTheme && props.ImageThemeIcon != nil {
		indicators = append(indicators, catalogStatusHint("theme-list-image-"+item.ID, props.ImageThemeIcon, themeCatalogTooltip(props, props.ImageMemoryLabel)))
	}
	if item.DynamicTheme && props.DynamicThemeIcon != nil {
		indicators = append(indicators, catalogStatusHint("theme-list-dynamic-"+item.ID, props.DynamicThemeIcon, themeCatalogTooltip(props, props.DynamicThemeLabel)))
	}
	if props.Mode == "installed" {
		if item.IsSystem && props.SystemIcon != nil {
			indicators = append(indicators, catalogStatusHint("theme-list-system-"+item.ID, props.SystemIcon, themeCatalogTooltip(props, props.SystemLabel)))
		}
		// Selection follows the preview, while the green check stays with the applied theme.
		if item.Active && props.InstalledIcon != nil {
			indicators = append(indicators, catalogStatusHint("theme-list-active-"+item.ID, props.InstalledIcon, themeCatalogTooltip(props, props.AppliedLabel)))
		}
	}
	if props.Mode == "store" && item.IsInstalled {
		icon := props.InstalledIcon
		if item.Selected {
			icon = props.InstalledSelectedIcon
		}
		indicators = append(indicators, catalogStatusIcon(icon, 17))
	}
	return catalogListRow(woxcomponent.ListItemProps{
		ID: "theme-list-" + item.ID, Label: item.Name, Width: width, Height: ThemeListRowHeight,
		Background: &background, Selected: item.Selected, Theme: props.Theme,
		OnTap: func() {
			if props.OnSelect != nil {
				props.OnSelect(item.SourceIndex)
			}
		},
	}, themeListSwatch(props, item), titleColor, metadata, nil, indicators)
}

// themeListSwatch uses the same stable backdrop in the header and list, independent of selection.
func themeListSwatch(props ThemeSettingsProps, item ThemeCatalogItem) woxwidget.Widget {
	const size = common.ThemeSwatchSize
	if props.Mode == "store" && !item.HasSwatch && !item.IsAuto {
		return woxwidget.Container{Width: size, Height: size, Radius: common.ThemeSwatchRadius, Color: props.Theme.InputBackground}
	}
	var swatch woxwidget.Widget
	var needsFrame, hasOutline bool
	if item.IsAuto {
		light, dark := item.LightPreviewTheme, item.DarkPreviewTheme
		swatch = themeAutoSwatch(light, dark, size)
		needsFrame = themeSwatchNeedsFrame(light.Background, props.Theme.Background) || themeSwatchNeedsFrame(dark.Background, props.Theme.Background)
		_, lightWidth := themeSwatchOutline(light)
		_, darkWidth := themeSwatchOutline(dark)
		hasOutline = lightWidth > 0 || darkWidth > 0
	} else {
		swatch = themeSwatch(item.PreviewTheme, size)
		needsFrame = themeSwatchNeedsFrame(item.PreviewTheme.Background, props.Theme.Background)
		_, width := themeSwatchOutline(item.PreviewTheme)
		hasOutline = width > 0
	}
	if !needsFrame {
		return swatch
	}
	// Settings itself can be translucent. Keep the row selection from bleeding through glass swatches.
	backdrop := props.Theme.Background
	backdrop.A = 255
	backdrop = woxcomponent.ControlHoverColor(backdrop, props.Theme.Text)
	base := woxwidget.Container{Width: size, Height: size, Radius: common.ThemeSwatchRadius, Color: backdrop, Child: swatch}
	if hasOutline {
		return base
	}
	outline := props.Theme.TextSecondary
	outline.A = 72
	return woxwidget.PaintOverlay{Child: base, Paint: func(dl *woxui.DisplayList, bounds woxui.Rect) {
		dl.StrokeRoundedRect(bounds, common.ThemeSwatchRadius, 1, outline)
	}}
}

// A small luminance difference loses the tile edge, especially on glass and near-black themes.
func themeSwatchNeedsFrame(fill, background woxui.Color) bool {
	if fill.A < 255 {
		return true
	}
	a := catalogIconLuminance(fill.R, fill.G, fill.B)
	b := catalogIconLuminance(background.R, background.G, background.B)
	return (max(a, b)+0.05)/(min(a, b)+0.05) < 1.4
}

// themeStoreScreenshot keeps the entire screenshot visible, aligned to the description at the top.
func themeStoreScreenshot(props ThemeSettingsProps, theme ThemeCatalogItem, width, height float32) woxwidget.Widget {
	contentWidth := max(float32(0), width-2*woxcomponent.SettingsCatalogDetailInset)
	if contentWidth <= 0 || height <= 0 {
		return woxwidget.Container{}
	}
	if shot := theme.Screenshot; shot != nil && shot.Width > 0 && shot.Height > 0 {
		scale := min(contentWidth/float32(shot.Width), height/float32(shot.Height))
		var child woxwidget.Widget = woxwidget.Image{Source: shot, Width: float32(shot.Width) * scale, Height: float32(shot.Height) * scale, Radius: 8, Fit: woxwidget.ImageFitContain}
		if theme.OnScreenshot != nil {
			child = woxwidget.Gesture{ID: "theme-store-screenshot", Cursor: woxui.PointerCursorHand, OnTap: theme.OnScreenshot, Child: child}
		}
		return woxwidget.Align{Width: width, Height: height, Horizontal: 0.5, Child: child}
	}
	if theme.ScreenshotLoading {
		return woxwidget.Align{Width: width, Height: height, Horizontal: 0.5, Vertical: 0.5, Child: woxcomponent.WoxLoadingIndicator(24, props.Theme.Focus)}
	}
	return woxwidget.Container{Width: width, Height: height}
}

// themeDetailHeader scales the complete swatch, including authored borders and split auto themes.
func themeDetailHeader(props ThemeSettingsProps, item ThemeCatalogItem, width float32) woxwidget.Widget {
	const size = woxcomponent.SettingsCatalogDetailIconSize
	const scale = size / common.ThemeSwatchSize
	icon := woxwidget.Align{Width: size, Height: size, Horizontal: 0.5, Vertical: 0.5, Child: woxwidget.Transform{
		OriginX: 0.5, OriginY: 0.5, Matrix: woxui.ScaleTransform(scale, scale), Child: themeListSwatch(props, item),
	}}
	height := catalogHeaderHeight(props.Theme)
	gap := props.Theme.Scaled(woxcomponent.SettingsContentGap)
	buttons := themeActions(props, item)
	return woxwidget.TextLayoutBuilder{Build: func(_ woxui.Size, measure woxwidget.TextMeasurer) woxwidget.Widget {
		// Translated actions and uninstall confirmation can leave no space for the name.
		actions := woxwidget.Wrap{Gap: gap, RunGap: gap, Children: buttons}
		if measure != nil && woxwidget.MeasureStateless(measure, actions, width).Width+size+props.Theme.Scaled(148) > width {
			header := catalogDetailHeader(width, height, props.Theme, icon, item.Name, item.Version, item.Author, nil, woxwidget.Container{})
			return woxwidget.Flex{Axis: woxwidget.Vertical, Children: []woxwidget.Widget{header, actions}}
		}
		return catalogDetailHeader(width, height, props.Theme, icon, item.Name, item.Version, item.Author, nil, actions)
	}}
}

// themeDetailMeta keeps each artwork icon and the memory tag independently hoverable.
func themeDetailMeta(props ThemeSettingsProps, item ThemeCatalogItem, width float32) woxwidget.Widget {
	s := props.Theme.Scaled
	gap := s(woxcomponent.SettingsContentGap)
	var hint woxwidget.Widget = woxwidget.Container{}
	showHint := (item.ImageTheme || item.DynamicTheme) && props.MemoryHint != ""
	if showHint {
		var parts []woxwidget.Widget
		if item.ImageTheme && props.ImageThemeIcon != nil {
			parts = append(parts, woxwidget.Gesture{
				ID: "theme-detail-image", OnHoverAt: themeCatalogTooltip(props, props.ImageMemoryLabel),
				Child: woxwidget.Image{Source: props.ImageThemeIcon, Width: 16, Height: 16, Fit: woxwidget.ImageFitContain},
			})
		}
		if item.DynamicTheme && props.DynamicThemeIcon != nil {
			parts = append(parts, woxwidget.Gesture{
				ID: "theme-detail-dynamic", OnHoverAt: themeCatalogTooltip(props, props.DynamicThemeLabel),
				Child: woxwidget.Image{Source: props.DynamicThemeIcon, Width: 16, Height: 16, Fit: woxwidget.ImageFitContain},
			})
		}
		tagTheme := props.Theme
		tagTheme.Text = tagTheme.Warning
		parts = append(parts, woxwidget.Flexible{Child: woxwidget.Gesture{
			ID: "theme-detail-memory", OnHoverAt: themeCatalogTooltip(props, props.MemoryTooltip),
			Child: woxcomponent.WoxTag(props.MemoryHint, tagTheme.Warning, tagTheme),
		}})
		hint = woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: gap, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: parts}
	}
	if strings.TrimSpace(item.URL) == "" || props.OnOpenWebsite == nil {
		if !showHint {
			return nil
		}
		return hint
	}
	website := woxcomponent.WoxButton(woxcomponent.ButtonProps{
		ID: "theme-website", Label: props.WebsiteLabel, Icon: props.ExternalIcon, IconSize: 13, IconGap: 6,
		FontSize: woxcomponent.SettingsSecondaryFontSize, Padding: woxwidget.Insets{Left: 6, Right: 4}, Height: s(woxcomponent.SettingsControlHeight),
		Variant: woxcomponent.ButtonText, OnTap: props.OnOpenWebsite, Theme: props.Theme,
	})
	if showHint && width < s(320) {
		return woxwidget.Flex{Axis: woxwidget.Vertical, Gap: gap, Children: []woxwidget.Widget{hint, website}}
	}
	return woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: gap, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{woxwidget.Expanded{Child: hint}, website}}
}

func themeDetail(props ThemeSettingsProps, width, height float32) woxwidget.Widget {
	if props.Detail == nil {
		return themeEmptyState(props, width, height)
	}
	item := *props.Detail
	const inset = woxcomponent.SettingsCatalogDetailInset
	innerWidth := max(float32(0), width-2*inset)
	s := props.Theme.Scaled
	gap := s(woxcomponent.SettingsContentGap)
	header := woxwidget.Container{Width: width, Padding: woxwidget.Insets{Left: inset, Right: inset}, Child: themeDetailHeader(props, item, innerWidth)}
	var details []woxwidget.Widget
	if description := strings.TrimSpace(item.Description); description != "" {
		details = append(details, woxwidget.TextBlock{Value: description, Width: innerWidth, MinLineHeight: s(20), Style: woxui.TextStyle{Size: s(13)}, Color: props.Theme.TextSecondary})
	}
	if meta := themeDetailMeta(props, item, innerWidth); meta != nil {
		details = append(details, meta)
	}
	children := []woxwidget.Widget{header}
	if len(details) > 0 {
		children = append(children, woxwidget.Container{Width: width, Padding: woxwidget.Insets{Left: inset, Right: inset, Top: gap, Bottom: gap}, Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: gap, Children: details}})
	}
	// The preview only receives the height remaining after translated metadata and any error.
	children = append(children, woxwidget.Expanded{Child: woxwidget.LayoutBuilder{Build: func(size woxui.Size) woxwidget.Widget {
		if props.Mode == "store" {
			return themeStoreScreenshot(props, item, width, size.Height)
		}
		return themePreviewTab(props, item, width, size.Height)
	}}})
	if props.Error != "" {
		children = append(children, woxwidget.Container{Width: width, Padding: woxwidget.Insets{Left: inset, Right: inset, Bottom: s(4)}, Child: woxwidget.TextBlock{
			Value: props.Error, Width: innerWidth, MinLineHeight: s(16), Style: woxui.TextStyle{Size: s(woxcomponent.SettingsHelpFontSize)}, Color: props.Theme.Error,
		}})
	}
	return woxwidget.Flex{Axis: woxwidget.Vertical, Children: children}
}

// Only the preview inputs participate in reuse while the picker scrolls above it.
type themePickerPreview struct {
	width, height float32
	props         ThemeSettingsProps
	item          ThemeCatalogItem
}

// Equal includes asynchronously loaded artwork and both halves of the editor preview.
func (p themePickerPreview) Equal(other themePickerPreview) bool {
	a, b := p.props, other.props
	return p.width == other.width && p.height == other.height &&
		p.item.ID == other.item.ID && p.item.IsAuto == other.item.IsAuto && p.item.IsSystem == other.item.IsSystem &&
		p.item.PreviewTheme == other.item.PreviewTheme && p.item.LightPreviewTheme == other.item.LightPreviewTheme && p.item.DarkPreviewTheme == other.item.DarkPreviewTheme &&
		a.Theme == b.Theme && a.Window == b.Window && a.Wallpaper == b.Wallpaper && a.WallpaperBlurred == b.WallpaperBlurred &&
		a.PreviewTitle == b.PreviewTitle && a.PreviewOpenLabel == b.PreviewOpenLabel && a.PreviewMoreLabel == b.PreviewMoreLabel &&
		a.ModifyAutoLabel == b.ModifyAutoLabel && a.AutoEditor.Saving == b.AutoEditor.Saving &&
		(a.OnAutoEditSlot == nil) == (b.OnAutoEditSlot == nil) && slices.Equal(a.PreviewResults, b.PreviewResults)
}

// themePreviewTab retains each obscured preview only for the lifetime of the nested picker.
func themePreviewTab(props ThemeSettingsProps, theme ThemeCatalogItem, width, height float32) woxwidget.Widget {
	const horizontalPadding = float32(20)
	const topPadding = float32(12)
	const bottomPadding = float32(24)
	stageSlotHeight := max(float32(0), height-topPadding-bottomPadding)
	stageSlotWidth := max(float32(0), width-horizontalPadding*2)
	stageWidth := stageSlotWidth
	// Taller than the wallpaper's 420/900 strip so the launcher card can sit high and show a full result list.
	stageHeight := stageWidth * 620 / 900
	if stageHeight > stageSlotHeight {
		stageHeight = stageSlotHeight
		stageWidth = stageHeight * 900 / 620
	}
	var stage woxwidget.Widget
	if editor := props.AutoEditor; editor != nil && editor.Active && editor.PickerSlot != "" && props.PreviewAccessory == nil {
		key := woxwidget.Key("theme-picker-catalog-preview")
		if theme.ID == "" {
			key = "theme-picker-editor-preview"
		}
		stage = woxwidget.Boundary[themePickerPreview]{
			Key: key, Props: themePickerPreview{width: stageWidth, height: stageHeight, props: props, item: theme},
			Build: func(p themePickerPreview) woxwidget.Widget {
				return themePreviewStage(p.props, p.item, p.width, p.height)
			},
		}
	} else {
		stage = themePreviewStage(props, theme, stageWidth, stageHeight)
	}
	return woxwidget.Container{Width: width, Height: height, Padding: woxwidget.Insets{Left: horizontalPadding, Top: topPadding, Right: horizontalPadding, Bottom: bottomPadding}, Child: woxwidget.Flex{
		Axis: woxwidget.Vertical, Gap: 12, Children: []woxwidget.Widget{
			woxwidget.Align{Width: stageSlotWidth, Height: stageSlotHeight, Horizontal: 0.5, Child: stage},
		},
	}}
}

// themePreviewStage shares the wallpaper and launcher without imposing the Settings tab's gutters on onboarding.
func themePreviewStage(props ThemeSettingsProps, theme ThemeCatalogItem, stageWidth, stageHeight float32) woxwidget.Stack {
	const previewInset = float32(20)
	stageRadius := 29 * stageWidth / 1440
	previewWidth := min(float32(780), max(float32(0), stageWidth-previewInset*2))
	previewHeight := max(float32(0), stageHeight-previewInset*2)
	var preview woxwidget.Widget
	props.previewKey = "catalog"
	if theme.ID == "" {
		props.previewKey = "editor"
	}
	if theme.IsAuto {
		auto := themeAutoCatalogPreview(props, theme.LightPreviewTheme, theme.DarkPreviewTheme, previewWidth, previewHeight)
		preview = auto
		inEditor := props.AutoEditor != nil && props.AutoEditor.Active
		onEditorCanvas := inEditor && theme.ID == ""
		if !theme.IsSystem && props.OnAutoEditSlot != nil && onEditorCanvas == inEditor {
			preview = themeAutoSlotEditOverlay(props, auto, theme.LightPreviewTheme, theme.DarkPreviewTheme)
		}
	} else {
		preview = themeCatalogPreview(props, theme.PreviewTheme, previewWidth, previewHeight)
	}
	stageChildren := []woxwidget.StackChild{{Child: woxwidget.Container{Width: stageWidth, Height: stageHeight, Radius: stageRadius, Color: props.Theme.InputBackground}}}
	if props.Wallpaper != nil {
		// Clip the wallpaper to the stage radius. A square blit leaves dark
		// corners outside the rounded border, even when the cache is pre-masked.
		stageChildren = append(stageChildren, woxwidget.StackChild{Child: woxwidget.Image{Source: props.Wallpaper, Width: stageWidth, Height: stageHeight, Radius: stageRadius}})
	}
	stageChildren = append(stageChildren,
		woxwidget.StackChild{Left: (stageWidth - previewWidth) / 2, Top: previewInset, Child: preview},
		woxwidget.StackChild{Child: woxwidget.Container{Width: stageWidth, Height: stageHeight, Radius: stageRadius, BorderColor: props.Theme.Border, BorderWidth: 1}},
	)
	return woxwidget.Stack{Width: stageWidth, Height: stageHeight, Children: stageChildren}
}

// themeCatalogPreview reuses the shared launcher demo so catalog cards show v2 chrome.
func themeCatalogPreview(props ThemeSettingsProps, theme woxcomponent.Theme, width, height float32) woxwidget.Widget {
	if width <= 0 || height <= 0 {
		return woxwidget.Container{Width: max(float32(0), width), Height: max(float32(0), height)}
	}
	return woxwidget.Align{Width: width, Height: height, Horizontal: 0.5, Vertical: 0, Child: themeCatalogDemoWindow(props, theme, width, height)}
}

// themeCatalogDemoWindow resolves accessories separately for light and dark variants.
func themeCatalogDemoWindow(props ThemeSettingsProps, theme woxcomponent.Theme, width, height float32) woxwidget.Clip {
	theme.Controls.DensityScale = props.Theme.DensityScale
	var accessory woxwidget.Widget
	if props.PreviewAccessory != nil {
		accessory = props.PreviewAccessory(theme.ResultSubtitle)
	}
	// The split preview shares its examples. Tint fallback glyphs independently on each side.
	results := slices.Clone(props.PreviewResults)
	for i := range results {
		if results[i].Glyph != "" {
			results[i].GlyphColor = theme.ResultTitle
		}
	}
	return woxcomponent.LauncherDemoWindow(woxcomponent.LauncherDemoProps{
		PreviewKey:     props.previewKey,
		QueryAccessory: accessory,
		Width:          width, Height: height, Window: props.Window, Backdrop: props.WallpaperBlurred, Background: theme.Background, Theme: theme, Opacity: 1,
		Query: props.PreviewTitle, Results: results, ShowQuery: true, ShowToolbar: true,
		PrimaryAction: props.PreviewOpenLabel, ActionCopy: props.PreviewOpenLabel, ActionMore: props.PreviewMoreLabel,
		QueryFontSize: props.Theme.Scaled(themeCatalogDemoQueryFontSize), ResultTitleFontSize: props.Theme.Scaled(themeCatalogDemoTitleFontSize), ResultSubtitleFontSize: props.Theme.Scaled(themeCatalogDemoSubtitleFontSize),
		QueryHeight: themeCatalogDemoQueryHeight, RowHeight: themeCatalogDemoRowHeight, RowGap: themeCatalogDemoRowGap, ToolbarHeight: themeCatalogDemoToolbarHeight,
	})
}

// themeAutoCatalogPreview cuts two full launcher demos along the same diagonal as the Auto swatch.
func themeAutoCatalogPreview(props ThemeSettingsProps, light, dark woxcomponent.Theme, width, height float32) woxwidget.Stack {
	if width <= 0 || height <= 0 {
		return woxwidget.Stack{Width: max(float32(0), width), Height: max(float32(0), height)}
	}
	slot := props.previewKey
	props.previewKey = slot + "/light"
	lightWindow := themeCatalogDemoWindow(props, light, width, height)
	props.previewKey = slot + "/dark"
	darkWindow := themeCatalogDemoWindow(props, dark, width, height)
	// The demo shrinks to its result count. Do not extend the seam into the wallpaper.
	height = min(lightWindow.Height, darkWindow.Height)
	windowRadius, borderColor, borderWidth := themePreviewWindowChrome(dark, width, height)
	// Shear only the clipping rectangle. Undo the shear inside it so text, images
	// and chrome keep their original positions on both sides of the diagonal.
	half := func(window woxwidget.Clip, originX float32) woxwidget.Widget {
		slope := height / width
		content := woxwidget.Transform{OriginX: originX, Matrix: woxui.AffineTransform{A: 1, B: slope, D: 1}, Child: window}
		return woxwidget.Transform{OriginX: originX, Matrix: woxui.AffineTransform{A: 1, B: -slope, D: 1},
			Child: woxwidget.Clip{Width: width, Height: height, Child: content}}
	}
	return woxwidget.Stack{Width: width, Height: height, Children: []woxwidget.StackChild{
		{Child: half(lightWindow, 0)},
		{Child: half(darkWindow, 1)},
		{Child: woxwidget.Painter{Width: width, Height: height, Paint: func(dl *woxui.DisplayList, bounds woxui.Rect) {
			drawThemeDiagonalLine(dl, bounds, 2)
		}}},
		{Child: woxwidget.Container{
			Width: width, Height: height, Radius: windowRadius, BorderColor: borderColor, BorderWidth: borderWidth,
		}},
	}}
}

// themePreviewWindowChrome mirrors the shared launcher demo's authored outline and corners.
func themePreviewWindowChrome(theme woxcomponent.Theme, width, height float32) (float32, woxui.Color, float32) {
	radius := float32(12)
	if theme.AppBorderRadius != nil {
		radius = float32(*theme.AppBorderRadius)
	}
	radius = min(max(float32(0), radius), min(width, height)/2)
	color, borderWidth := theme.PreviewSplit, float32(1)
	if theme.AppBorderColor != nil {
		color = *theme.AppBorderColor
	}
	if theme.AppBorderWidth != nil {
		borderWidth = float32(*theme.AppBorderWidth)
	}
	return radius, color, borderWidth
}

// themeCatalogRowText keeps every preview result title vertically centered.
func themeCatalogRowText(width float32, title string, titleColor woxui.Color, theme woxcomponent.ControlTheme) woxwidget.Widget {
	return woxwidget.Clip{Width: width, Height: 42, Child: woxwidget.Align{Width: width, Height: 42, Vertical: 0.5, Child: woxwidget.Text{Value: title, Style: woxui.TextStyle{Size: theme.Scaled(13)}, Color: titleColor}}}
}

// themeCatalogToolbar mirrors Flutter's installed-theme preview footer.
func themeCatalogToolbar(props ThemeSettingsProps, theme woxcomponent.Theme, width float32, paintBackground bool) woxwidget.Widget {
	const height = float32(40)
	const horizontalPadding = float32(10)
	labelStyle := woxui.TextStyle{Size: props.Theme.Scaled(14)}
	keycap, _ := woxcomponent.WoxHotkey(woxcomponent.HotkeyProps{
		Theme: &theme, Toolbar: true, Primary: true, Labels: []string{"Enter"}, PlatformSymbols: true, Foreground: theme.ToolbarText, Background: theme.ToolbarBackground,
		Compact: true, DensityScale: props.Theme.DensityScale, Window: props.Window,
	})
	labelColor := theme.ToolbarText
	if theme.ToolbarPrimaryFontColor != nil {
		labelColor = *theme.ToolbarPrimaryFontColor
	}

	action := woxwidget.Container{Height: 28, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: props.Theme.Scaled(8), CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
		woxwidget.Text{Value: props.PreviewOpenLabel, Style: labelStyle, Color: labelColor},
		keycap,
	}}}
	background := woxui.Color{}
	if paintBackground {
		background = theme.ToolbarBackground
	}
	body := woxwidget.Container{Width: width, Height: height, Radius: 8, Color: background, Padding: woxwidget.Insets{Left: horizontalPadding, Top: 6, Right: horizontalPadding, Bottom: 6}, Child: woxwidget.Flex{
		Axis: woxwidget.Horizontal, MainAxisAlignment: woxwidget.MainAxisEnd, Children: []woxwidget.Widget{action},
	}}
	if !paintBackground {
		return body
	}
	return woxwidget.Stack{Width: width, Height: height, Children: []woxwidget.StackChild{
		{Child: body},
		{Child: woxwidget.Container{Width: width, Height: 1, Color: themeAlpha(theme.ToolbarText, 26)}},
	}}
}

func themeCatalogRowHeight(available float32, count int) float32 {
	if count == 0 {
		return 0
	}
	return min(float32(60), max(float32(42), available/float32(count)))
}

// themeAutoSwatch mirrors Flutter's compact diagonal AUTO theme icon.
func themeAutoSwatch(light, dark woxcomponent.Theme, size float32) woxwidget.Widget {
	return woxwidget.Painter{Width: size, Height: size, Paint: func(displayList *woxui.DisplayList, bounds woxui.Rect) {
		fillThemeDiagonalPolygon(displayList, themeRoundedRectPoints(bounds, common.ThemeSwatchRadius), bounds, light.Background, dark.Background)
		query := woxui.Rect{X: bounds.X + common.ThemeSwatchInset, Y: bounds.Y + common.ThemeSwatchAutoQueryTop, Width: max(float32(0), bounds.Width-common.ThemeSwatchInset*2), Height: common.ThemeSwatchQueryHeight}
		result := woxui.Rect{X: bounds.X + common.ThemeSwatchInset, Y: bounds.Y + common.ThemeSwatchResultTop, Width: max(float32(0), bounds.Width-common.ThemeSwatchInset*2), Height: common.ThemeSwatchResultHeight}
		fillThemeDiagonalRect(displayList, query, bounds, light.QueryBackground, dark.QueryBackground)
		fillThemeDiagonalRect(displayList, result, bounds, light.SelectedBackground, dark.SelectedBackground)
		separator := woxui.Rect{X: bounds.X + common.ThemeSwatchInset, Y: bounds.Y + common.ThemeSwatchSeparatorTop, Width: max(float32(0), bounds.Width-common.ThemeSwatchInset*2), Height: common.ThemeSwatchSeparatorHeight}
		indicator := woxui.Rect{X: result.X, Y: result.Y, Width: common.ThemeSwatchIndicatorWidth, Height: result.Height}
		lightSeparator, lightThickness, _, _ := light.QuerySeparator()
		darkSeparator, darkThickness, _, _ := dark.QuerySeparator()
		if lightThickness <= 0 {
			lightSeparator = woxui.Color{}
		}
		if darkThickness <= 0 {
			darkSeparator = woxui.Color{}
		}
		fillThemeDiagonalRect(displayList, separator, bounds, lightSeparator, darkSeparator)
		lightIndicator, darkIndicator := light.ResultIndicator(), dark.ResultIndicator()
		if lightIndicator.Width <= 0 {
			lightIndicator.Color = woxui.Color{}
		}
		if darkIndicator.Width <= 0 {
			darkIndicator.Color = woxui.Color{}
		}
		fillThemeDiagonalRect(displayList, indicator, bounds, lightIndicator.Color, darkIndicator.Color)
		drawThemeDiagonalLine(displayList, bounds, common.ThemeSwatchAutoLineWidth)
		if color, width := themeSwatchOutline(dark); width > 0 {
			displayList.StrokeRoundedRect(bounds, common.ThemeSwatchRadius, width, color)
		} else if color, width := themeSwatchOutline(light); width > 0 {
			displayList.StrokeRoundedRect(bounds, common.ThemeSwatchRadius, width, color)
		}
	}}
}

// themeRoundedRectPoints approximates Flutter's clipped 8px swatch corners with one portable convex path.
func themeRoundedRectPoints(bounds woxui.Rect, radius float32) []woxui.Point {
	radius = min(max(float32(0), radius), min(bounds.Width, bounds.Height)/2)
	if radius == 0 {
		return []woxui.Point{{X: bounds.X, Y: bounds.Y}, {X: bounds.X + bounds.Width, Y: bounds.Y}, {X: bounds.X + bounds.Width, Y: bounds.Y + bounds.Height}, {X: bounds.X, Y: bounds.Y + bounds.Height}}
	}
	const half = float32(0.5)
	const near = float32(0.134)
	const far = float32(0.866)
	left, top := bounds.X, bounds.Y
	right, bottom := bounds.X+bounds.Width, bounds.Y+bounds.Height
	return []woxui.Point{
		{X: right - radius, Y: top}, {X: right - radius*half, Y: top + radius*near}, {X: right - radius*near, Y: top + radius*half}, {X: right, Y: top + radius},
		{X: right, Y: bottom - radius}, {X: right - radius*near, Y: bottom - radius*half}, {X: right - radius*half, Y: bottom - radius*near}, {X: right - radius, Y: bottom},
		{X: left + radius, Y: bottom}, {X: left + radius*half, Y: bottom - radius*near}, {X: left + radius*near, Y: bottom - radius*half}, {X: left, Y: bottom - radius},
		{X: left, Y: top + radius}, {X: left + radius*near, Y: top + radius*half}, {X: left + radius*half, Y: top + radius*near}, {X: left + radius, Y: top},
	}
}

// fillThemeDiagonalRect clips one surface against both halves of the AUTO preview diagonal.
func fillThemeDiagonalRect(displayList *woxui.DisplayList, rect, splitBounds woxui.Rect, light, dark woxui.Color) {
	fillThemeDiagonalPolygon(displayList, themeDiagonalRectPoints(rect, splitBounds), splitBounds, light, dark)
}

// fillThemeDiagonalPolygon paints both AUTO colors inside one convex surface.
func fillThemeDiagonalPolygon(displayList *woxui.DisplayList, points []woxui.Point, splitBounds woxui.Rect, light, dark woxui.Color) {
	if points := themeDiagonalPolygon(points, splitBounds, true); len(points) >= 3 {
		displayList.FillConvexPolygon(points, light)
	}
	if points := themeDiagonalPolygon(points, splitBounds, false); len(points) >= 3 {
		displayList.FillConvexPolygon(points, dark)
	}
}

// themeDiagonalRectPoints limits a rectangular preview surface to its visible bounds.
func themeDiagonalRectPoints(rect, splitBounds woxui.Rect) []woxui.Point {
	if rect.Width <= 0 || rect.Height <= 0 || splitBounds.Width <= 0 || splitBounds.Height <= 0 {
		return nil
	}
	left := max(rect.X, splitBounds.X)
	top := max(rect.Y, splitBounds.Y)
	right := min(rect.X+rect.Width, splitBounds.X+splitBounds.Width)
	bottom := min(rect.Y+rect.Height, splitBounds.Y+splitBounds.Height)
	if right <= left || bottom <= top {
		return nil
	}
	rect = woxui.Rect{X: left, Y: top, Width: right - left, Height: bottom - top}
	return []woxui.Point{{X: rect.X, Y: rect.Y}, {X: rect.X + rect.Width, Y: rect.Y}, {X: rect.X + rect.Width, Y: rect.Y + rect.Height}, {X: rect.X, Y: rect.Y + rect.Height}}
}

// themeDiagonalPolygon clips a convex surface to one AUTO preview half-plane.
func themeDiagonalPolygon(points []woxui.Point, splitBounds woxui.Rect, light bool) []woxui.Point {
	if len(points) < 3 || splitBounds.Width <= 0 || splitBounds.Height <= 0 {
		return nil
	}
	value := func(point woxui.Point) float32 {
		return (point.X-splitBounds.X)*splitBounds.Height + (point.Y-splitBounds.Y)*splitBounds.Width - splitBounds.Width*splitBounds.Height
	}
	inside := func(v float32) bool {
		if light {
			return v <= 0
		}
		return v >= 0
	}
	clipped := make([]woxui.Point, 0, 5)
	appendPoint := func(point woxui.Point) {
		if len(clipped) == 0 || clipped[len(clipped)-1] != point {
			clipped = append(clipped, point)
		}
	}
	for index, current := range points {
		next := points[(index+1)%len(points)]
		currentValue, nextValue := value(current), value(next)
		currentInside, nextInside := inside(currentValue), inside(nextValue)
		if currentInside {
			appendPoint(current)
		}
		if currentInside != nextInside {
			t := currentValue / (currentValue - nextValue)
			appendPoint(woxui.Point{X: current.X + (next.X-current.X)*t, Y: current.Y + (next.Y-current.Y)*t})
		}
	}
	if len(clipped) > 1 && clipped[0] == clipped[len(clipped)-1] {
		clipped = clipped[:len(clipped)-1]
	}
	return clipped
}

// themeDiagonalRectPolygon retains the rectangle helper used by focused geometry checks.
func themeDiagonalRectPolygon(rect, splitBounds woxui.Rect, light bool) []woxui.Point {
	return themeDiagonalPolygon(themeDiagonalRectPoints(rect, splitBounds), splitBounds, light)
}

// drawThemeDiagonalLine separates the light and dark preview halves with Flutter's subtle dark rule.
func drawThemeDiagonalLine(displayList *woxui.DisplayList, bounds woxui.Rect, width float32) {
	half := width / 2
	displayList.FillConvexPolygon([]woxui.Point{
		{X: bounds.X + bounds.Width - half, Y: bounds.Y},
		{X: bounds.X + bounds.Width + half, Y: bounds.Y},
		{X: bounds.X + half, Y: bounds.Y + bounds.Height},
		{X: bounds.X - half, Y: bounds.Y + bounds.Height},
	}, woxui.Color{A: 38})
}

func themeActions(props ThemeSettingsProps, theme ThemeCatalogItem) []woxwidget.Widget {
	busy := props.Operation != ""
	button := func(id, label, operation string, disabled bool) woxwidget.Widget {
		if props.Operation == operation+":"+theme.ID {
			label += "…"
		}
		variant := woxcomponent.ButtonSecondary
		if operation == "install" || operation == "upgrade" || (operation == "apply" && !theme.IsUpgradable) {
			variant = woxcomponent.ButtonPrimary
		}
		return woxcomponent.WoxButton(woxcomponent.ButtonProps{ID: id, Label: label, IntrinsicWidth: true, Height: props.Theme.Scaled(woxcomponent.SettingsControlHeight), Disabled: busy || disabled, Variant: variant, OnTap: func() {
			if props.OnOperation != nil {
				props.OnOperation(operation)
			}
		}, Theme: props.Theme})
	}
	if !theme.IsInstalled {
		return []woxwidget.Widget{button("theme-install", props.InstallLabel, "install", false)}
	}
	buttons := make([]woxwidget.Widget, 0, 3)
	if theme.IsUpgradable {
		buttons = append(buttons, button("theme-upgrade", props.UpdateLabel, "upgrade", false))
	}
	label := props.ApplyLabel
	if theme.Active {
		label = props.AppliedLabel
	}
	buttons = append(buttons, button("theme-apply", label, "apply", theme.Active))
	if theme.IsAuto && !theme.IsSystem && props.OnEditAuto != nil {
		buttons = append(buttons, woxcomponent.WoxButton(woxcomponent.ButtonProps{
			ID: "theme-edit-auto", Label: props.EditAutoLabel, IntrinsicWidth: true, Height: props.Theme.Scaled(woxcomponent.SettingsControlHeight), Disabled: busy,
			Variant: woxcomponent.ButtonSecondary, OnTap: props.OnEditAuto, Theme: props.Theme,
		}))
	}
	if !theme.IsSystem {
		label := props.UninstallLabel
		if props.UninstallArmed == theme.ID {
			label = props.ConfirmUninstallLabel
		}
		buttons = append(buttons, button("theme-uninstall", label, "uninstall", false))
	}
	return buttons
}

func themeSwatch(theme woxcomponent.Theme, size float32) woxwidget.Widget {
	innerWidth := max(float32(0), size-common.ThemeSwatchInset*2)
	borderColor, borderWidth := themeSwatchOutline(theme)
	resultTop := common.ThemeSwatchResultTop
	children := []woxwidget.StackChild{
		{Left: common.ThemeSwatchInset, Top: common.ThemeSwatchAutoQueryTop, Child: woxwidget.Container{Width: innerWidth, Height: common.ThemeSwatchQueryHeight, Radius: common.ThemeSwatchQueryRadius, Color: theme.QueryBackground}},
		{Left: common.ThemeSwatchInset, Top: resultTop, Child: woxwidget.Container{Width: innerWidth, Height: common.ThemeSwatchResultHeight, Radius: common.ThemeSwatchResultRadius, Color: theme.SelectedBackground}},
	}
	separator, thickness, _, _ := theme.QuerySeparator()
	if thickness > 0 && separator.A > 0 {
		children = append(children, woxwidget.StackChild{Left: common.ThemeSwatchInset, Top: common.ThemeSwatchSeparatorTop, Child: woxwidget.Container{Width: innerWidth, Height: common.ThemeSwatchSeparatorHeight, Color: separator}})
	}
	indicator := theme.ResultIndicator()
	if indicator.Width > 0 && indicator.Color.A > 0 {
		children = append(children, woxwidget.StackChild{Left: common.ThemeSwatchInset, Top: resultTop, Child: woxwidget.Container{Width: common.ThemeSwatchIndicatorWidth, Height: common.ThemeSwatchResultHeight, Color: indicator.Color}})
	}
	return woxwidget.Container{Width: size, Height: size, Radius: common.ThemeSwatchRadius, Color: theme.Background, BorderColor: borderColor, BorderWidth: borderWidth, Child: woxwidget.Stack{Width: size, Height: size, Children: children}}
}

func themeSwatchOutline(theme woxcomponent.Theme) (woxui.Color, float32) {
	if !theme.AppWindowChrome || theme.AppBorderColor == nil || theme.AppBorderColor.A == 0 {
		return woxui.Color{}, 0
	}
	if theme.AppBorderWidth != nil && *theme.AppBorderWidth <= 0 {
		return woxui.Color{}, 0
	}
	if theme.AppBorderWidth == nil && theme.AppBorderColor.A < 200 {
		return woxui.Color{}, 0
	}
	width := common.ThemeSwatchOutlineWidthDefault
	if theme.AppBorderWidth != nil {
		width = common.ThemeSwatchOutlineWidth(*theme.AppBorderWidth)
	}
	return *theme.AppBorderColor, width
}

func themeAutoEditorDialog(props ThemeSettingsProps, overlayWidth, overlayHeight float32) woxwidget.Widget {
	panelWidth := min(float32(720), max(float32(0), overlayWidth-64))
	panelHeight := min(float32(640), max(float32(0), overlayHeight-56))
	title := props.CreateAutoLabel
	if props.AutoEditor != nil && props.AutoEditor.Overwrite {
		title = props.EditAutoLabel
	}
	innerWidth := max(float32(0), panelWidth-48)
	innerHeight := max(float32(0), panelHeight-48)
	return woxcomponent.WoxDialog(woxcomponent.DialogProps{
		ID: "theme-auto-editor-dialog", Label: title, Width: panelWidth, Height: panelHeight,
		OverlayWidth: overlayWidth, OverlayHeight: overlayHeight, BackdropID: "theme-auto-editor-backdrop", BackdropAlpha: 210,
		Solid: true, Radius: 16, Padding: woxwidget.UniformInsets(24), Theme: props.Theme, InitialFocus: "theme-auto-name", OnEscape: props.OnCancelAuto,
		Child: themeAutoEditor(props, innerWidth, innerHeight),
	})
}

func themeAutoEditor(props ThemeSettingsProps, width, height float32) woxwidget.Widget {
	editor := props.AutoEditor
	const headerHeight = float32(80)
	const inset = woxcomponent.SettingsCatalogDetailInset
	innerWidth := max(float32(0), width-2*inset)
	name := woxcomponent.WoxSettingTextField(woxcomponent.TextFieldProps{
		ID: "theme-auto-name", Label: props.AutoNamePlaceholder, Hint: props.AutoNamePlaceholder, Width: max(float32(0), innerWidth-180),
		Value: editor.Name.Text, Focused: editor.NameFocused, Window: props.Window, Theme: props.Theme,
		OnChanged: props.OnAutoNameChanged, OnSetValue: props.OnSetAutoName, OnFocusChange: props.OnAutoNameFocusChange,
	})
	busy := editor.Saving || props.Operation != ""
	actions := woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 8, Children: []woxwidget.Widget{
		woxcomponent.WoxButton(woxcomponent.ButtonProps{ID: "theme-auto-cancel", Label: props.CancelAutoLabel, IntrinsicWidth: true, Disabled: editor.Saving, Variant: woxcomponent.ButtonSecondary, OnTap: props.OnCancelAuto, Theme: props.Theme}),
		woxcomponent.WoxButton(woxcomponent.ButtonProps{ID: "theme-auto-save", Label: props.SaveAutoLabel, IntrinsicWidth: true, Disabled: busy, Variant: woxcomponent.ButtonPrimary, OnTap: props.OnSaveAuto, Theme: props.Theme}),
	}}
	header := woxwidget.Container{Width: width, Height: headerHeight, Padding: woxwidget.Insets{Left: inset, Right: inset}, Child: woxwidget.Align{Height: headerHeight, Vertical: 0.5, Child: woxwidget.Flex{
		Axis: woxwidget.Horizontal, Gap: 12, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
			woxwidget.Expanded{Child: name},
			actions,
		},
	}}}
	bodyHeight := max(float32(0), height-headerHeight)
	light := themeAutoEditorVariant(props, editor.LightThemeID, true)
	dark := themeAutoEditorVariant(props, editor.DarkThemeID, false)
	preview := themePreviewTab(props, ThemeCatalogItem{IsAuto: true, LightPreviewTheme: light, DarkPreviewTheme: dark}, width, bodyHeight)
	var body woxwidget.Widget = preview
	if editor.Error != "" {
		body = woxwidget.Stack{Width: width, Height: bodyHeight, Children: []woxwidget.StackChild{
			{Child: body},
			{Left: 16, Right: 16, Bottom: 4, AnchorBottom: true, StretchWidth: true, Child: woxwidget.TextBlock{Value: editor.Error, Height: 44, MaxLines: 2, Style: woxui.TextStyle{Size: props.Theme.Scaled(11)}, Color: props.Theme.Error}},
		}}
	}
	return woxwidget.Flex{Axis: woxwidget.Vertical, Children: []woxwidget.Widget{header, woxwidget.Container{Width: width, Height: bodyHeight, Child: body}}}
}

func themeAutoEditorVariant(props ThemeSettingsProps, id string, light bool) woxcomponent.Theme {
	for _, item := range props.Items {
		if item.ID == id {
			if item.IsAuto {
				break
			}
			return item.PreviewTheme
		}
	}
	for _, item := range props.AutoPickerThemes {
		if item.ID == id {
			return item.PreviewTheme
		}
	}
	if light {
		return woxcomponent.Theme{Background: woxui.Color{R: 245, G: 245, B: 245, A: 255}, QueryBackground: woxui.Color{R: 232, G: 232, B: 232, A: 255}, QueryText: woxui.Color{A: 255}, ResultTitle: woxui.Color{A: 255}}
	}
	return woxcomponent.Theme{Background: woxui.Color{R: 43, G: 43, B: 43, A: 255}, QueryBackground: woxui.Color{R: 61, G: 61, B: 61, A: 255}, QueryText: woxui.Color{R: 255, G: 255, B: 255, A: 255}, ResultTitle: woxui.Color{R: 255, G: 255, B: 255, A: 255}}
}

// Anchor both actions to the rendered launcher, which can be shorter than its wallpaper.
func themeAutoSlotEditOverlay(props ThemeSettingsProps, preview woxwidget.Stack, lightTheme, darkTheme woxcomponent.Theme) woxwidget.Widget {
	width, height := preview.Width, preview.Height
	busy := props.AutoEditor != nil && props.AutoEditor.Saving
	button := func(id string, horizontal, vertical float32, slot string, previewTheme woxcomponent.Theme) woxwidget.StackChild {
		return woxwidget.StackChild{Child: woxwidget.Align{Width: width, Height: height, Horizontal: horizontal, Vertical: vertical, Child: woxcomponent.WoxButton(woxcomponent.ButtonProps{
			ID: id, Label: props.ModifyAutoLabel, IntrinsicWidth: true, Disabled: busy, FontWeight: woxui.FontWeightSemibold,
			Variant: woxcomponent.ButtonOutlinedSurface, OnTap: func() {
				if props.OnAutoEditSlot != nil {
					props.OnAutoEditSlot(slot)
				}
			}, Theme: themeAutoEditButtonTheme(previewTheme, props.Theme),
		})}}
	}
	return woxwidget.Stack{Width: width, Height: height, Children: []woxwidget.StackChild{
		{Child: preview},
		button("theme-auto-edit-light", 0.22, 0.22, "light", lightTheme),
		button("theme-auto-edit-dark", 0.78, 0.78, "dark", darkTheme),
	}}
}

// themeAutoEditButtonTheme paints a solid Modify chip with a hairline in that half's text color.
func themeAutoEditButtonTheme(preview woxcomponent.Theme, base woxcomponent.ControlTheme) woxcomponent.ControlTheme {
	theme := base
	fill := preview.Background
	if fill.A == 0 {
		fill = preview.QueryBackground
	}
	fill.A = 255
	text := preview.ResultTitle
	if text.A == 0 {
		text = preview.QueryText
	}
	if text.A == 0 {
		text = woxui.Color{A: 255}
	}
	text.A = 255
	theme.Surface = fill
	theme.BodyText = text
	theme.InputBackground = fill
	theme.Text = text
	theme.ControlText = text
	return theme
}

func themeAutoSlotAt(point woxui.Point, size woxui.Size) string {
	if size.Width <= 0 || size.Height <= 0 {
		return ""
	}
	value := point.X*size.Height + point.Y*size.Width - size.Width*size.Height
	if value <= 0 {
		return "light"
	}
	return "dark"
}

func themeAutoPickerDialog(props ThemeSettingsProps, overlayWidth, overlayHeight float32) woxwidget.Widget {
	title, current := props.PickLightTitle, props.AutoEditor.LightThemeID
	if props.AutoEditor.PickerSlot == "dark" {
		title, current = props.PickDarkTitle, props.AutoEditor.DarkThemeID
	}
	return ThemeAutoPickerView(ThemeAutoPickerProps{
		OverlayWidth: overlayWidth, OverlayHeight: overlayHeight, Window: props.Window, Theme: props.Theme,
		Title: title, SearchPlaceholder: props.PickerSearchHint, EmptyLabel: props.PickerEmptyLabel, CancelLabel: props.CancelAutoLabel,
		UsePinYin: props.UsePinYin,
		CurrentID: current, CurrentIcon: props.InstalledIcon, ImageThemeIcon: props.ImageThemeIcon, SystemIcon: props.SystemIcon,
		DynamicThemeIcon: props.DynamicThemeIcon, OnDynamicHover: themeCatalogTooltip(props, props.DynamicThemeLabel),
		OnSystemHover: themeCatalogTooltip(props, props.SystemLabel), OnImageHover: themeCatalogTooltip(props, props.ImageMemoryLabel),
		OnCurrentHover: themeCatalogTooltip(props, props.PickerCurrentLabel),
		Themes:         props.AutoPickerThemes, OnChoose: props.OnAutoPickTheme, OnCancel: props.OnCancelAutoPicker,
	})
}

func themeAlpha(color woxui.Color, alpha uint8) woxui.Color {
	color.A = alpha
	return color
}
