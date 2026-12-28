package view

import (
	"fmt"
	"testing"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

func TestPluginSettingsPageUsesFlutterPaneSpacing(t *testing.T) {
	page := PluginSettingsPage(PluginSettingsPageProps{
		Width: 1000, Height: 700,
		List:   PluginListProps{Width: 260, Height: 660, Theme: woxcomponent.ControlTheme{}},
		Detail: PluginDetailProps{Width: 659, Height: 660, Theme: woxcomponent.ControlTheme{}},
		Theme:  woxcomponent.ControlTheme{},
	})

	container, ok := page.(woxwidget.Container)
	if !ok {
		t.Fatalf("page type = %T, want woxwidget.Container", page)
	}
	if container.Padding != woxwidget.UniformInsets(20) {
		t.Fatalf("page padding = %+v, want 20 on every edge", container.Padding)
	}
	panes := container.Child.(woxwidget.Flex)
	if len(panes.Children) != 3 {
		t.Fatalf("pane child count = %d, want list, divider, detail", len(panes.Children))
	}
	gutter := panes.Children[1].(woxwidget.Container)
	if gutter.Width != 21 || gutter.Padding.Left != 10 || gutter.Padding.Right != 10 || gutter.Child.(woxwidget.Container).Width != 1 {
		t.Fatalf("invalid catalog divider: %+v", gutter)
	}
}

func TestPluginSettingsFilterPanelAlignsWithFilterButton(t *testing.T) {
	page := PluginSettingsPage(PluginSettingsPageProps{
		Width: 1000, Height: 700,
		List:        PluginListProps{Width: 250, Height: 660, Theme: woxcomponent.ControlTheme{}},
		Detail:      PluginDetailProps{Width: 689, Height: 660, Theme: woxcomponent.ControlTheme{}},
		FilterPanel: &CatalogFilterPanelProps{Width: 360, Theme: woxcomponent.ControlTheme{}},
		Theme:       woxcomponent.ControlTheme{},
	}).(woxwidget.Stack)

	positioned := page.Children[2]
	if positioned.Left != 236 || positioned.Top != 64 {
		t.Fatalf("filter panel position = (%v, %v), want (236, 64) aligned to the trailing filter action", positioned.Left, positioned.Top)
	}
}

func TestPluginSettingsFilterPanelUsesAvailableWidth(t *testing.T) {
	page := PluginSettingsPage(PluginSettingsPageProps{
		Width: 600, Height: 700,
		List:        PluginListProps{Width: 250, Height: 660, Theme: woxcomponent.ControlTheme{}},
		Detail:      PluginDetailProps{Width: 289, Height: 660, Theme: woxcomponent.ControlTheme{}},
		FilterPanel: &CatalogFilterPanelProps{Width: 360, Theme: woxcomponent.ControlTheme{}},
		Theme:       woxcomponent.ControlTheme{},
	}).(woxwidget.Stack)

	positioned := page.Children[2]
	panel := positioned.Child.(woxwidget.FocusScope).Child.(woxwidget.Container)
	if positioned.Left != 228 || panel.Width != 360 {
		t.Fatalf("filter panel geometry = left %v width %v, want a 360-wide panel shifted to the 12px edge", positioned.Left, panel.Width)
	}
}

func TestPluginListSearchKeepsOnlyTheFilterAction(t *testing.T) {
	list := PluginList(PluginListProps{
		Width: 260, Height: 660, Placeholder: "Search 67 plugins",
		FilterLabel: "Filter", FilterIcon: &woxui.Image{}, OnFilter: func() {},
		Theme: woxcomponent.ControlTheme{Text: woxui.Color{A: 255}, SelectionBackground: woxui.Color{R: 1, G: 2, B: 3, A: 255}},
	})
	overlay := list.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Container).Child.(woxwidget.Stack).Children[1].Child.(woxwidget.Flex)
	if len(overlay.Children) != 4 {
		t.Fatalf("search overlay children = %d, want magnifier, spacer, filter, and trailing inset", len(overlay.Children))
	}
	filter := overlay.Children[2].(woxwidget.Align).Child.(woxwidget.Stateful)
	if filter.Key != "plugin-filter" {
		t.Fatalf("search action = %q, want filter", filter.Key)
	}
}

func TestPluginListLoadingUsesCenteredIndicator(t *testing.T) {
	loading := PluginList(PluginListProps{Width: 260, Height: 660, Message: "Loading"}).(woxwidget.Align)
	if loading.Width != 260 || loading.Height != 660 || loading.Horizontal != 0.5 || loading.Vertical != 0.5 {
		t.Fatalf("plugin list loading alignment = %#v, want centered", loading)
	}
	if indicator := loading.Child.(woxwidget.LoopAnimation); indicator.Key != "wox-loading-indicator" {
		t.Fatalf("plugin list loading child = %#v, want WoxLoadingIndicator", indicator)
	}
}

func TestPluginDetailUsesCatalogEmptyState(t *testing.T) {
	empty := PluginDetail(PluginDetailProps{Width: 600, Height: 700, EmptyTitle: "No plugins", EmptyDescription: "Refresh to load plugins", EmptyIcon: &woxui.Image{}}).(woxwidget.Align)
	if empty.Width != 600 || empty.Height != 700 || empty.Horizontal != 0.5 || empty.Vertical != 0.42 {
		t.Fatalf("plugin detail empty state = %#v, want the centered catalog empty state", empty)
	}
}

func TestPluginFilterPanelUsesLabeledDropdowns(t *testing.T) {
	panel := catalogFilterPanel("plugin-filter", CatalogFilterPanelProps{
		Width: 360, LabelWidth: 80,
		Fields: []CatalogFilterField{
			{ID: "enabled", Label: "Enabled Status", Value: "All"},
			{ID: "upgrade", Label: "Upgrade Status", Value: "All"},
			{ID: "type", Label: "Plugin Type", Value: "All"},
			{ID: "runtime", Label: "Plugin Runtime", Value: "All"},
		},
		ResetLabel: "Reset", ResetEnabled: true,
		Theme:  woxcomponent.ControlTheme{Surface: woxui.Color{R: 10, G: 20, B: 30, A: 120}, Border: woxui.Color{R: 90, G: 90, B: 90, A: 255}},
		OnOpen: func(string, woxui.Rect) {}, OnReset: func() {},
	}).(woxwidget.FocusScope).Child.(woxwidget.Container)

	if !panel.Floating || panel.Color != (woxui.Color{R: 10, G: 20, B: 30, A: 120}) || panel.BorderWidth != 1 || panel.Height != 240 {
		t.Fatalf("filter panel surface = floating %v color %#v border %v height %v, want a floating Surface surface with a hairline at 240px", panel.Floating, panel.Color, panel.BorderWidth, panel.Height)
	}
	rows := panel.Child.(woxwidget.Flex)
	if len(rows.Children) != 5 || rows.Gap != 12 {
		t.Fatalf("filter panel rows = %d gap %v, want four labeled dropdowns and a reset action with 12px gaps", len(rows.Children), rows.Gap)
	}
	row := rows.Children[0].(woxwidget.Flex)
	if row.CrossAxisAlignment != woxwidget.CrossAxisCenter || row.Gap != 12 {
		t.Fatalf("filter row alignment/gap = %v/%v, want centered 12px label/control pairing", row.CrossAxisAlignment, row.Gap)
	}
	if _, ok := row.Children[1].(woxwidget.Keyed); !ok {
		t.Fatalf("filter control = %T, want a keyed dropdown anchor", row.Children[1])
	}
	reset := rows.Children[4].(woxwidget.Align)
	if reset.Horizontal != 1 || reset.Vertical != 0.5 {
		t.Fatalf("reset alignment = (%v, %v), want trailing and vertically centered", reset.Horizontal, reset.Vertical)
	}
	if focusedControlGesture(reset.Child).ID != "plugin-filter-reset" {
		t.Fatal("filter panel must expose a trailing reset action")
	}
}

func TestPluginListSearchHasFilterActionOnly(t *testing.T) {
	list := PluginList(PluginListProps{
		Width: 260, Height: 660, Placeholder: "Search 67 plugins", FilterLabel: "Filter", FilterIcon: &woxui.Image{},
		OnFilter: func() {}, Theme: woxcomponent.ControlTheme{Text: woxui.Color{A: 255}},
	})
	search := list.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Container)
	overlay := search.Child.(woxwidget.Stack).Children[1].Child.(woxwidget.Flex)
	if len(overlay.Children) != 4 {
		t.Fatalf("search overlay children = %d, want magnifier, spacer, filter action, and trailing inset", len(overlay.Children))
	}
	action := overlay.Children[2].(woxwidget.Align).Child.(woxwidget.Stateful)
	if action.Key != "plugin-filter" {
		t.Fatalf("search action = %q, want only the filter button", action.Key)
	}
}

func TestPluginListSearchUsesSecondaryChrome(t *testing.T) {
	title := woxui.Color{R: 240, G: 244, B: 248, A: 255}
	list := PluginList(PluginListProps{
		Width: 260, Height: 660, Placeholder: "Search 67 plugins",
		Theme: woxcomponent.ControlTheme{Text: title, TextSecondary: woxui.Color{R: 255, A: 255}},
	})
	search := list.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Container)
	secondary := woxui.Color{R: 255, A: 255}
	wantBorder := secondary
	wantBorder.A = 100
	if search.BorderColor != wantBorder {
		t.Fatalf("plugin search border = %#v, want secondary %#v", search.BorderColor, wantBorder)
	}
	input := search.Child.(woxwidget.Stack).Children[0].Child.(woxwidget.Stateful).Widget.(woxcomponent.TextFieldProps)
	if input.Theme.TextSecondary != secondary || input.TextColor != title {
		t.Fatal("catalog search should use secondary hint and primary query text")
	}
}

func TestCatalogRowsShareScaledTypography(t *testing.T) {
	for _, scale := range []float32{0.9, 1, 1.2} {
		theme := woxcomponent.ControlTheme{DensityScale: scale, TextSecondary: woxui.Color{R: 128, A: 255}, SelectionText: woxui.Color{A: 255}}
		plugin := pluginListRow(PluginListItem{Name: "Plugin", Status: "Author", Selected: true}, PluginListProps{Width: 320, Theme: theme}, pluginListRowHeight)
		swatch := themeListRow(ThemeSettingsProps{Theme: theme}, ThemeCatalogItem{Name: "Theme", Author: "Author", Selected: true}, 320)
		for _, row := range []woxwidget.Widget{plugin, swatch} {
			title, metadata := catalogRowTexts(row)
			if title.Style.Size != theme.Scaled(14) || metadata.Style.Size != theme.Scaled(12) || title.Color != theme.SelectionText || metadata.Color != theme.TextSecondary {
				t.Fatalf("scale %g: title = %+v, metadata = %+v", scale, title, metadata)
			}
		}
	}
}

func TestPluginListBadgeUsesSharedMetadataStyle(t *testing.T) {
	activeColor := woxui.Color{R: 90, G: 100, B: 110, A: 255}
	inactiveColor := woxui.Color{R: 120, G: 130, B: 140, A: 255}
	title := woxui.Color{R: 240, G: 244, B: 248, A: 255}
	list := PluginList(PluginListProps{
		Width: 260, Height: 660,
		Entries: pluginListEntries(
			PluginListItem{ID: "clipboard", Name: "Clipboard", Status: "1.0.0", Badge: "System", Selected: true},
			PluginListItem{ID: "shell", Name: "Shell", Status: "1.0.0", Badge: "System"},
		),
		Theme: woxcomponent.ControlTheme{SelectionText: activeColor, AccentText: woxui.Color{A: 255}, TextSecondary: inactiveColor, Text: title},
	})

	column := list.(woxwidget.Container).Child.(woxwidget.Flex)
	props := column.Children[1].(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
	rows := props.Content.(woxwidget.LazyList)
	row := focusedControlGesture(rows.ItemBuilder(0)).Child.(woxwidget.Container)
	rowContent := row.Child.(woxwidget.Align).Child.(woxwidget.Flex)
	status := rowContent.Children[1].(woxwidget.Expanded).Child.(woxwidget.Clip).Child.(woxwidget.Flex).Children[1].(woxwidget.TextBlock)
	if status.Color != inactiveColor {
		t.Fatalf("selected plugin subtitle color = %#v, want %#v", status.Color, inactiveColor)
	}
	inactiveRow := focusedControlGesture(rows.ItemBuilder(1)).Child.(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Flex)
	inactiveStatus := inactiveRow.Children[1].(woxwidget.Expanded).Child.(woxwidget.Clip).Child.(woxwidget.Flex).Children[1].(woxwidget.TextBlock)
	if inactiveStatus.Color != inactiveColor {
		t.Fatalf("unselected plugin subtitle color = %#v, want %#v", inactiveStatus.Color, inactiveColor)
	}
	for _, content := range []woxwidget.Flex{rowContent, inactiveRow} {
		badge := content.Children[2].(woxwidget.Container)
		label := badge.Child.(woxwidget.TextBlock)
		if badge.Width != 0 || badge.Height != 22 || badge.Radius != 4 || badge.BorderWidth != 0 || badge.Color.A != 13 || label.Color != inactiveColor || label.Style.Size != 11 {
			t.Fatalf("System badge must retain secondary metadata styling and natural width: %+v / %+v", badge, label)
		}
		if content.CrossAxisAlignment != woxwidget.CrossAxisCenter {
			t.Fatal("metadata must remain vertically centered beside the title")
		}
	}
}

func TestPluginStoreInstalledIconUsesSelectionColor(t *testing.T) {
	installedIcon := &woxui.Image{}
	selectedInstalledIcon := &woxui.Image{}
	list := PluginList(PluginListProps{
		Width: 260, Height: 660, InstalledIcon: installedIcon, InstalledSelectedIcon: selectedInstalledIcon,
		Entries: pluginListEntries(
			PluginListItem{ID: "focus", Name: "Focus", ShowInstalledIcon: true, Selected: true},
			PluginListItem{ID: "arc", Name: "Arc", ShowInstalledIcon: true},
		),
		Theme: woxcomponent.ControlTheme{},
	})

	column := list.(woxwidget.Container).Child.(woxwidget.Flex)
	props := column.Children[1].(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
	rows := props.Content.(woxwidget.LazyList)
	selectedRow := focusedControlGesture(rows.ItemBuilder(0)).Child.(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Flex)
	inactiveRow := focusedControlGesture(rows.ItemBuilder(1)).Child.(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Flex)
	selected := selectedRow.Children[2].(woxwidget.Flex).Children[0].(woxwidget.Align).Child.(woxwidget.Image)
	inactive := inactiveRow.Children[2].(woxwidget.Flex).Children[0].(woxwidget.Align).Child.(woxwidget.Image)

	if selected.Source != selectedInstalledIcon || inactive.Source != installedIcon || selected.Width != 17 || selected.Height != 17 {
		t.Fatalf("installed icons = selected %p inactive %p size %.0fx%.0f", selected.Source, inactive.Source, selected.Width, selected.Height)
	}
}

func TestPluginListPreservesStoreMetricAtLargeDensity(t *testing.T) {
	item := PluginListItem{Status: "0.0.4  Wox-launcher", SortMetric: "↓ 2324"}
	style := woxui.TextStyle{Size: 1.2 * woxcomponent.SettingsSecondaryFontSize}
	metadata := pluginListMetadata(item, style, woxui.Color{A: 255}).(woxwidget.Flex)
	status := metadata.Children[0].(woxwidget.Flexible)
	status.Child = woxwidget.Keyed{Key: "status", Child: status.Child}
	metadata.Children[0] = status
	metadata.Children[1] = woxwidget.Keyed{Key: "metric", Child: metadata.Children[1]}

	const width = 160
	services := catalogTallFontServices{}
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return metadata })
	defer host.Dispose()
	host.AttachServices(services)
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: width, Height: 32}, PixelSize: woxui.PixelSize{Width: 400, Height: 80}, Scale: 2.5})
	metric, metricFound := host.BoundsForKey("metric")
	statusBounds, statusFound := host.BoundsForKey("status")
	metricSize, _ := services.MeasureText(item.SortMetric, style)
	statusSize, _ := services.MeasureText(item.Status, style)
	if !metricFound || metric.Width < metricSize.Size.Width || metric.X+metric.Width > width+0.01 {
		t.Fatalf("store metric bounds = %+v, want full width %g within %d", metric, metricSize.Size.Width, width)
	}
	if !statusFound || statusBounds.Width <= 0 || statusBounds.Width >= statusSize.Size.Width || statusBounds.X+statusBounds.Width > metric.X {
		t.Fatalf("status bounds = %+v, want shortened status before metric %+v", statusBounds, metric)
	}
}

func TestPluginListSearchHighlightKeepsSelectedFillAndAddsBorder(t *testing.T) {
	selected := woxui.Color{R: 60, G: 80, B: 100, A: 255}
	list := PluginList(PluginListProps{
		Width: 260, Height: 660,
		Entries: pluginListEntries(PluginListItem{ID: "clipboard", Name: "Clipboard", Selected: true, Highlighted: true}),
		Theme:   woxcomponent.ControlTheme{SelectionBackground: selected},
	})

	column := list.(woxwidget.Container).Child.(woxwidget.Flex)
	props := column.Children[1].(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
	row := focusedControlGesture(props.Content.(woxwidget.LazyList).ItemBuilder(0)).Child.(woxwidget.Container)
	if row.Color != selected {
		t.Fatalf("selected plugin fill = %#v, want selected color %#v", row.Color, selected)
	}
	if row.BorderWidth != 1 || row.BorderColor.A != 122 {
		t.Fatalf("plugin search highlight border = %#v at %v, want Flutter 0.48 alpha border", row.BorderColor, row.BorderWidth)
	}
}

func TestPluginListUsesSharedScrollbarWhenOverflowing(t *testing.T) {
	items := make([]PluginListItem, 10)
	for index := range items {
		items[index] = PluginListItem{ID: fmt.Sprint(index), Name: fmt.Sprint(index)}
	}
	list := PluginList(PluginListProps{Width: 260, Height: 300, Entries: pluginListEntries(items...), Theme: woxcomponent.ControlTheme{Text: woxui.Color{A: 255}}})
	column := list.(woxwidget.Container).Child.(woxwidget.Flex)
	scrollbar := column.Children[1].(woxwidget.Stateful)
	props := scrollbar.Widget.(woxcomponent.ScrollViewProps)

	if props.ContentHeight != 0 || props.ThumbColor.A != 255 {
		t.Fatalf("plugin scrollbar hint = %.0f color alpha %d, want measured shared scrollbar", props.ContentHeight, props.ThumbColor.A)
	}
}

func TestPluginDetailHeaderAlignsTitleWithIcon(t *testing.T) {
	header := pluginDetailHeader(PluginHeaderProps{
		Name: "Wox Query History", Version: "1.0.0", Author: "Wox Launcher",
	}, 600, 80, woxcomponent.ControlTheme{}).(woxwidget.Container)
	row := header.Child.(woxwidget.Flex)
	if len(row.Children) != 3 || row.CrossAxisAlignment != woxwidget.CrossAxisCenter {
		t.Fatal("header must center the icon, identity and management actions")
	}
	if icon := row.Children[0].(woxwidget.Container); icon.Width != 46 || icon.Height != 46 {
		t.Fatal("icon should span both identity rows")
	}
	identity := row.Children[1].(woxwidget.Expanded).Child.(woxwidget.Flex)
	title := identity.Children[0].(woxwidget.Flex)
	if identity.Axis != woxwidget.Vertical || len(identity.Children) != 2 || title.CrossAxisAlignment != woxwidget.CrossAxisCenter {
		t.Fatal("title and version must align above the author")
	}
	if title.Children[0].(woxwidget.Flexible).Child.(woxwidget.TextBlock).Value != "Wox Query History" || title.Children[1].(woxwidget.Text).Value != "1.0.0" {
		t.Fatal("detail header must keep the name and version")
	}
}

func TestPluginDetailHeaderShowsDisabledTag(t *testing.T) {
	warning := woxui.Color{R: 253, G: 186, B: 116, A: 255}
	theme := woxcomponent.ControlTheme{Warning: warning, DensityScale: 1.1}
	for _, label := range []string{"", "Disabled"} {
		header := pluginDetailHeader(PluginHeaderProps{Author: "Author", DisabledLabel: label}, 600, 80, theme).(woxwidget.Container)
		identity := header.Child.(woxwidget.Flex).Children[1].(woxwidget.Expanded).Child.(woxwidget.Flex)
		row := identity.Children[1].(woxwidget.Flex)
		if label == "" {
			if len(row.Children) != 1 {
				t.Fatal("enabled plugins must not show a disabled tag")
			}
			continue
		}
		if len(row.Children) != 2 {
			t.Fatal("disabled plugins must show a status tag")
		}
		tag := row.Children[1].(woxwidget.Container)
		text := tag.Child.(woxwidget.TextBlock)
		if text.Value != label || text.Color != warning || tag.Color.R != warning.R || tag.Height != theme.Scaled(22) {
			t.Fatalf("disabled tag = %#v, text = %#v", tag, text)
		}
	}
}

func TestPluginManagementButtonsUseIntrinsicWidth(t *testing.T) {
	actions := pluginOutlineActions([]PluginAction{{ID: "plugin-uninstall", Label: "Uninstall", Width: 124, Enabled: true}}, woxcomponent.ControlTheme{})
	button := focusedControlGesture(actions.(woxwidget.Flex).Children[0]).Child.(woxwidget.Container)

	if button.Width != 0 {
		t.Fatalf("plugin management button width = %v, want intrinsic width", button.Width)
	}
}

func TestPluginStoreChipCentersContent(t *testing.T) {
	chip := pluginStoreChip("Python", &woxui.Image{}, nil, woxcomponent.ControlTheme{}).(woxwidget.Flex)
	icon := chip.Children[0].(woxwidget.Align)
	if chip.CrossAxisAlignment != woxwidget.CrossAxisCenter || icon.Height != woxcomponent.SettingsControlHeight || icon.Vertical != 0.5 {
		t.Fatal("runtime label and icon must center alongside the website link")
	}
}

func TestPluginStoreHeaderCentersActionsWithoutDuplicateWebsite(t *testing.T) {
	store := pluginStoreDetail(PluginStoreDetailProps{WebsiteLabel: "Website", OnWebsite: func() {}, Management: []PluginAction{{ID: "disable", Label: "Disable", Enabled: true}}}, 800, 600, woxcomponent.ControlTheme{})
	header := store.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Container).Child.(woxwidget.Flex)
	if header.Axis != woxwidget.Horizontal || header.CrossAxisAlignment != woxwidget.CrossAxisCenter || len(header.Children) != 3 {
		t.Fatal("header must center actions alongside identity")
	}
	identity := header.Children[1].(woxwidget.Expanded).Child.(woxwidget.Flex)
	if len(identity.Children) != 2 {
		t.Fatal("identity must contain name and author only")
	}
	actions := header.Children[2].(woxwidget.Flex)
	if len(actions.Children) != 1 || focusedControlGesture(actions.Children[0]).ID != "disable" {
		t.Fatal("header must only expose management actions")
	}
}

func TestPluginDetailsShareDescriptionFirstLayout(t *testing.T) {
	form := &PluginFormProps{SectionLabel: "Settings", Rows: []woxwidget.Widget{woxwidget.Keyed{Key: "plugin-setting-row-1", Child: woxwidget.Container{Height: 800}}}, KeepVisibleKey: "plugin-setting-row-1"}
	keywords := &PluginFormProps{Rows: []woxwidget.Widget{woxwidget.Text{Value: "Keywords"}}}
	commands := &PluginFormProps{Rows: []woxwidget.Widget{woxwidget.Text{Value: "Commands"}}}
	metadata := &PluginMetadataProps{EmptyTitle: "No data access", EmptyDescription: "Redundant explanation"}
	description := PluginStoreDetailProps{ScrollID: "plugin-detail-example", Description: "Run shell commands", Runtime: "Go", Keywords: keywords, Commands: commands, Metadata: metadata, Error: "Operation failed"}
	for _, width := range []float32{340, 800} {
		for _, installed := range []bool{false, true} {
			props := PluginDetailProps{Width: width, Height: 500, Store: &description}
			if installed {
				props.Store = nil
				props.Editor = &PluginEditorProps{ScrollID: description.ScrollID, Form: form, DescriptionDetail: &description, Keywords: keywords, Commands: commands, Metadata: metadata, Error: description.Error}
			}
			page := PluginDetail(props).(woxwidget.Container)
			children := page.Child.(woxwidget.Flex).Children
			if len(children) != 2 {
				t.Fatal("want header and shared scroll without tabs")
			}
			scroll := children[1].(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
			if scroll.Key != "plugin-detail-example" || scroll.Height != 500-woxcomponent.SettingsCatalogHeaderHeight || scroll.Width != width-16 {
				t.Fatal("incorrect shared viewport")
			}
			if installed && scroll.KeepVisibleKey != form.KeepVisibleKey {
				t.Fatal("lost settings focus target")
			}
			if scroll.Width-scroll.Content.(woxwidget.Container).Width != 16 {
				t.Fatal("scrollbar must have a 16-unit gutter outside the content")
			}
			content := scroll.Content.(woxwidget.Container).Child.(woxwidget.Flex).Children
			privacy := content[len(content)-2].(woxwidget.Flex)
			if len(privacy.Children) != 1 {
				t.Fatal("no-access privacy copy must be a single sentence")
			}
			intro := content[0].(woxwidget.Container).Child.(woxwidget.Flex)
			if intro.Children[0].(woxwidget.Flex).Axis != woxwidget.Vertical {
				t.Fatal("description must sit above the metadata")
			}
			if intro.Children[0].(woxwidget.Flex).Children[0].(woxwidget.TextBlock).Value != description.Description {
				t.Fatal("description must appear first without a group heading")
			}
			want := 8
			if installed {
				want = 10
			}
			if len(content) != want {
				t.Fatalf("got %d content items, want %d", len(content), want)
			}
			if installed {
				header := content[1].(woxwidget.Container)
				if header.Height != 1+woxcomponent.SectionLabelHeight {
					t.Fatal("plugin groups must use the shared settings section header")
				}
				if content[2].(woxwidget.Flex).Children[0].(woxwidget.Keyed).Key != "plugin-setting-row-1" {
					t.Fatal("settings must immediately follow description")
				}
			}
			if content[len(content)-1].(woxwidget.TextBlock).Value != description.Error {
				t.Fatal("operation error must remain visible")
			}
		}
	}
}

func TestPluginDetailOmitsEmptySettingsAndCommands(t *testing.T) {
	page := pluginEditor(PluginEditorProps{Form: &PluginFormProps{EmptyTitle: "No settings"}, Commands: &PluginFormProps{EmptyTitle: "No commands"}, Tools: &PluginFormProps{EmptyTitle: "No tools"}, DescriptionDetail: &PluginStoreDetailProps{Description: "Description"}}, 600, 500, woxcomponent.ControlTheme{}).(woxwidget.Container)
	scroll := page.Child.(woxwidget.Flex).Children[1].(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
	if len(scroll.Content.(woxwidget.Container).Child.(woxwidget.Flex).Children) != 1 {
		t.Fatal("empty settings, commands, and tools must not create placeholder groups")
	}
}

func TestPluginEditorOrdersCommandsToolsAndWidgets(t *testing.T) {
	page := pluginEditor(PluginEditorProps{
		Commands:          &PluginFormProps{SectionLabel: "Commands", Rows: []woxwidget.Widget{woxwidget.Text{Value: "cmd"}}},
		Tools:             &PluginFormProps{SectionLabel: "Tools", Rows: []woxwidget.Widget{woxwidget.Text{Value: "tool"}}},
		Widgets:           &PluginFormProps{SectionLabel: "Widgets", Rows: []woxwidget.Widget{woxwidget.Text{Value: "Now playing"}}},
		DescriptionDetail: &PluginStoreDetailProps{Description: "Description"},
	}, 600, 500, woxcomponent.ControlTheme{}).(woxwidget.Container)
	content := page.Child.(woxwidget.Flex).Children[1].(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps).Content.(woxwidget.Container).Child.(woxwidget.Flex).Children
	if len(content) != 7 {
		t.Fatalf("content items = %d, want description plus command, tool and widget groups", len(content))
	}
	if pluginSectionHeaderLabel(t, content[1]) != "COMMANDS" {
		t.Fatal("commands must appear before tools")
	}
	if pluginSectionHeaderLabel(t, content[3]) != "TOOLS" {
		t.Fatal("tools must follow commands")
	}
	if pluginSectionHeaderLabel(t, content[5]) != "WIDGETS" {
		t.Fatal("widgets must follow tools")
	}
}

func pluginSectionHeaderLabel(t *testing.T, widget woxwidget.Widget) string {
	t.Helper()
	header := widget.(woxwidget.Container)
	if header.Height != 1+woxcomponent.SectionLabelHeight {
		t.Fatalf("section header height = %v, want the shared section height", header.Height)
	}
	title := header.Child.(woxwidget.Flex).Children[1].(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Expanded).Child.(woxwidget.Align).Child.(woxwidget.Text)
	return title.Value
}

func TestPluginMetadataDescriptionWrapsInsteadOfClipping(t *testing.T) {
	row := pluginMetadataRow(PluginMetadataItem{
		Title:       "Active window process ID",
		Description: "For example, when browsing a webpage this plugin reads the active window process ID.",
	}, 600, woxcomponent.ControlTheme{}).(woxwidget.Container)
	content := row.Child.(woxwidget.Flex).Children[0].(woxwidget.Container).Child.(woxwidget.Flex)
	title := content.Children[0].(woxwidget.TextBlock)
	description := content.Children[1].(woxwidget.TextBlock)
	if row.Height != 0 || content.Axis != woxwidget.Vertical || title.MaxLines != 0 || description.MaxLines != 0 || title.Width != 600 || description.Width != 600 {
		t.Fatal("privacy title and description must wrap at full width with intrinsic height")
	}

}

func TestFormTableInlineTitleMatchesFormLabelWeight(t *testing.T) {
	field := FormTableField(FormTableFieldProps{
		ID: "roots", Title: "Search Roots", Width: 720, Height: 220, InlineTitle: true,
		AddLabel: "Add", Theme: woxcomponent.ControlTheme{Text: woxui.Color{R: 240, G: 240, B: 240, A: 255}},
	})
	header := field.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Flex)
	title := header.Children[0].(woxwidget.Expanded).Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Constrained).Child.(woxwidget.Text)
	if title.Style.Size != 13 || title.Style.Weight != woxui.FontWeightRegular || title.Color.R != 240 {
		t.Fatalf("inline table title = size %.0f weight %v color %#v, want the shared 13 regular form label", title.Style.Size, title.Style.Weight, title.Color)
	}
}

func TestFormTableInlineTitleUsesHeaderWeight(t *testing.T) {
	field := FormTableField(FormTableFieldProps{
		ID: "query-hotkeys", Title: "Query Hotkeys", Width: 720, Height: 220, InlineTitle: true,
		HeaderWeight: woxui.FontWeightSemibold, AddLabel: "Add", Theme: woxcomponent.ControlTheme{},
	})
	header := field.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Flex)
	title := header.Children[0].(woxwidget.Expanded).Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Constrained).Child.(woxwidget.Text)
	if title.Style.Size != 13 || title.Style.Weight != woxui.FontWeightSemibold {
		t.Fatalf("settings table title = size %.0f weight %v, want 13 semibold", title.Style.Size, title.Style.Weight)
	}
}

func TestFormTableInlineHeaderShowsTemplateAndAddActions(t *testing.T) {
	field := FormTableField(FormTableFieldProps{
		ID: "commands", Title: "Commands", Width: 720, Height: 220, InlineTitle: true,
		SecondaryLabel: "From Templates", AddLabel: "Add", Theme: woxcomponent.ControlTheme{},
	})

	container := field.(woxwidget.Container)
	column := container.Child.(woxwidget.Flex)
	header := column.Children[0].(woxwidget.Flex)
	actions := header.Children[1].(woxwidget.Flex)
	if len(actions.Children) != 2 {
		t.Fatalf("header action count = %d, want template and add", len(actions.Children))
	}
	for index, action := range actions.Children {
		button := focusedControlGesture(action).Child.(woxwidget.Container)
		if button.Padding.Left != 12 || button.Padding.Right != 12 {
			t.Fatalf("header action %d horizontal padding = %+v, want shared compact padding", index, button.Padding)
		}
	}
}

func TestFormTableInlineHeaderAlignsAddButtonWithTableRightEdge(t *testing.T) {
	field := FormTableField(FormTableFieldProps{
		ID: "query-hotkeys", Title: "Query Hotkeys", Width: 720, Height: 220, InlineTitle: true,
		AddLabel: "Add", Theme: woxcomponent.ControlTheme{},
	})

	// Expanded on the title consumes the leftover width, so a content-sized action
	// row lands on the table's right edge. A fixed-width slot would align the same
	// way but caps the buttons, which clipped every non-English label.
	header := field.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Flex)
	if _, expanded := header.Children[0].(woxwidget.Expanded); !expanded {
		t.Fatalf("header title = %T, want Expanded so the actions sit on the table right edge", header.Children[0])
	}
	actions, ok := header.Children[1].(woxwidget.Flex)
	if !ok {
		t.Fatalf("header actions = %T, want an intrinsically sized row", header.Children[1])
	}
	if len(actions.Children) != 1 {
		t.Fatalf("header action count = %d, want only add", len(actions.Children))
	}
}

func TestFormTableInlineHeaderAlignsActionsWithTitleWhenDescriptionIsPresent(t *testing.T) {
	field := FormTableField(FormTableFieldProps{
		ID: "tray-queries", Title: "Tray Queries", Description: "Open a configured query from the tray.",
		Width: 720, Height: 220, InlineTitle: true, AddLabel: "Add", Theme: woxcomponent.ControlTheme{},
	})

	header := field.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Flex)
	if header.CrossAxisAlignment != woxwidget.CrossAxisStart || header.Gap != 16 {
		t.Fatalf("header alignment/gap = %v/%v, want top alignment with 16px action gap", header.CrossAxisAlignment, header.Gap)
	}
	left := header.Children[0].(woxwidget.Expanded).Child.(woxwidget.Container).Child.(woxwidget.Flex)
	description := left.Children[1].(woxwidget.TextBlock)
	if description.Height != 0 || description.MaxLines != 2 || description.MinLineHeight != 16 {
		t.Fatalf("description geometry = height %v, lines %d, line height %v; want intrinsic height up to two 16px lines", description.Height, description.MaxLines, description.LineHeight)
	}
	withoutDescription := FormTableFieldHeight(true, "", 1, 0)
	withDescription := FormTableFieldHeight(true, "Open a configured query from the tray.", 1, 0)
	if withDescription-withoutDescription != 24 {
		t.Fatalf("inline description height delta = %v, want 24px for the two-line header maximum", withDescription-withoutDescription)
	}
}

func TestReadonlyInlineTableOmitsEmptyHeader(t *testing.T) {
	field := FormTableField(FormTableFieldProps{
		ID: "plugin-commands", Width: 720, InlineTitle: true, ReadOnly: true,
		Columns: []FormTableColumn{{Label: "Name"}, {Label: "Description"}},
		Rows:    []FormTableRow{{Index: 0, Cells: []FormTableCell{{Text: "fix"}, {Text: "Fix selection"}}}},
		Theme:   woxcomponent.ControlTheme{},
	}).(woxwidget.Container)

	children := field.Child.(woxwidget.Flex).Children
	if len(children) != 1 {
		t.Fatalf("headerless readonly table children = %d, want only the grid", len(children))
	}
	if _, ok := children[0].(woxwidget.Stateful); !ok {
		t.Fatalf("headerless readonly table child = %T, want shared table grid", children[0])
	}
}

func TestFormTableInlineHeaderForwardsDemoHover(t *testing.T) {
	var gotKind string
	var gotInside bool
	var gotBounds woxui.Rect
	field := FormTableField(FormTableFieldProps{
		ID: "query-hotkeys", Title: "Query Hotkeys", Width: 720, Height: 220, InlineTitle: true,
		DemoKind: "query-hotkeys", DemoIcon: &woxui.Image{}, AddLabel: "Add", Theme: woxcomponent.ControlTheme{},
		OnDemoHover: func(kind string, inside bool, bounds woxui.Rect) {
			gotKind = kind
			gotInside = inside
			gotBounds = bounds
		},
	})

	header := field.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Flex)
	title := header.Children[0].(woxwidget.Expanded).Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Constrained).Child.(woxwidget.Flex)
	trigger := title.Children[1].(woxwidget.Semantics)
	if trigger.AutomationID != "settings-demo-query-hotkeys" {
		t.Fatalf("demo automation ID = %q", trigger.AutomationID)
	}
	bounds := woxui.Rect{X: 310, Y: 142, Width: 18, Height: 18}
	trigger.Child.(woxwidget.Gesture).OnHoverAt(true, bounds)
	if gotKind != "query-hotkeys" || !gotInside || gotBounds != bounds {
		t.Fatalf("demo hover = (%q, %v, %+v), want query-hotkeys at %+v", gotKind, gotInside, gotBounds, bounds)
	}
}

func TestFormTableMixedLayoutUsesMeasuredLabelWidth(t *testing.T) {
	field := FormTableField(FormTableFieldProps{
		ID: "commands", Title: "Commands", Width: 720, Height: 220, LabelWidth: 84,
		AddLabel: "Add", Theme: woxcomponent.ControlTheme{},
	})

	container := field.(woxwidget.Container)
	row := container.Child.(woxwidget.Flex)
	if row.Gap != 12 {
		t.Fatalf("label gap = %v, want Flutter's 12", row.Gap)
	}
	label := row.Children[0].(woxwidget.Container)
	if label.Width != 84 {
		t.Fatalf("label width = %v, want measured width 84", label.Width)
	}
	fieldColumn := row.Children[1].(woxwidget.Flex)
	actions := fieldColumn.Children[0].(woxwidget.Container)
	if actions.Width != 624 {
		t.Fatalf("field width = %v, want 720 - 84 - 12 = 624", actions.Width)
	}
	actionAlignment := actions.Child.(woxwidget.Align)
	if actionAlignment.Width != 624 || actionAlignment.Horizontal != 1 {
		t.Fatalf("mixed-layout add alignment = width %v alignment %v, want the table's right edge", actionAlignment.Width, actionAlignment.Horizontal)
	}
}

func TestFormTableMixedLayoutPlacesDescriptionBelowTable(t *testing.T) {
	field := FormTableField(FormTableFieldProps{
		ID: "commands", Title: "Commands", Description: "Configure custom commands.",
		Width: 720, Height: 272, LabelWidth: 84, AddLabel: "Add", Theme: woxcomponent.ControlTheme{},
	})

	row := field.(woxwidget.Container).Child.(woxwidget.Flex)
	title := row.Children[0].(woxwidget.Container).Child.(woxwidget.Text)
	if title.Value != "Commands" || title.Style.Size != 13 || title.Style.Weight != woxui.FontWeightRegular {
		t.Fatalf("mixed-layout title = %+v, want the shared form label", title)
	}
	fieldColumn := row.Children[1].(woxwidget.Flex)
	table := fieldColumn.Children[1].(woxwidget.Flex)
	if table.Gap != 4 {
		t.Fatalf("table tooltip gap = %v, want Flutter's 4", table.Gap)
	}
	if len(table.Children) != 1 {
		t.Fatalf("table child count = %d, want only the tooltip when the list is empty", len(table.Children))
	}
	description := table.Children[0].(woxwidget.TextBlock)
	if description.Value != "Configure custom commands." {
		t.Fatalf("table tooltip = %q", description.Value)
	}

	withoutDescription := FormTableFieldHeight(false, "", 0, 0)
	withDescription := FormTableFieldHeight(false, "Configure custom commands.", 0, 0)
	if withDescription-withoutDescription != 52 {
		t.Fatalf("description height delta = %v, want 52", withDescription-withoutDescription)
	}
}

func TestFormTableColumnWidthsMatchFlutterAndDoNotScale(t *testing.T) {
	columns := []FormTableColumn{
		{Label: "Alias", Width: 100},
		{Label: "Command", Tooltip: "Command help"},
		{Label: "Interpreter", Tooltip: "Interpreter help", Width: 120},
		{Label: "Working directory", Tooltip: "Directory help", Width: 180},
		{Label: "Enabled", Width: 60},
		{Label: "Silent", Tooltip: "Silent help", Width: 60},
	}

	widths := formTableColumnWidths(columns, 626)
	want := []float32{110, 110, 130, 190, 70, 70, 96}
	if len(widths) != len(want) {
		t.Fatalf("column width count = %d, want %d", len(widths), len(want))
	}
	for index := range want {
		if widths[index] != want[index] {
			t.Fatalf("column width %d = %v, want %v", index, widths[index], want[index])
		}
	}
}

func TestFormTablePinsOperationColumnBesideScrollableContent(t *testing.T) {
	props := FormTableFieldProps{
		ID: "commands", Width: 626, Height: 118, OperationLabel: "Operation", Theme: woxcomponent.ControlTheme{},
		Columns: []FormTableColumn{
			{Label: "Alias", Width: 100},
			{Label: "Command", Tooltip: "Command help"},
			{Label: "Interpreter", Tooltip: "Interpreter help", Width: 120},
			{Label: "Working directory", Tooltip: "Directory help", Width: 180},
			{Label: "Enabled", Width: 60},
			{Label: "Silent", Tooltip: "Silent help", Width: 60},
		},
		Rows: []FormTableRow{{Index: 0, Cells: make([]FormTableCell, 6)}},
	}

	grid := formTableGridFlex(t, buildFormTableGrid(props, props.Width, props.Height, newFormTableGridState()))
	header := grid.Children[0].(woxwidget.Flex)
	left := header.Children[0].(woxwidget.ScrollView)
	if !left.Horizontal {
		t.Fatal("table content should scroll horizontally")
	}
	if left.Width != 516 || left.ContentWidth != 680 {
		t.Fatalf("left table geometry = viewport %v, content %v; want 516 and 680", left.Width, left.ContentWidth)
	}
	operationHeader := header.Children[1].(woxwidget.Container)
	if operationHeader.Width != 110 {
		t.Fatalf("pinned operation width = %v, want 110", operationHeader.Width)
	}
}

func TestFormTableExpandsLastColumnBeforePinnedOperation(t *testing.T) {
	props := FormTableFieldProps{
		ID: "ignored-apps", Width: 626, Height: 118, OperationLabel: "Operation", Theme: woxcomponent.ControlTheme{},
		Columns: []FormTableColumn{{Label: "Application", Tooltip: "Application help"}},
		Rows:    []FormTableRow{{Index: 0, Cells: []FormTableCell{{Text: "Notes"}}}},
	}

	grid := formTableGridFlex(t, buildFormTableGrid(props, props.Width, props.Height, newFormTableGridState()))
	header := grid.Children[0].(woxwidget.Flex)
	left := header.Children[0].(woxwidget.ScrollView)
	leftHeader := left.Child.(woxwidget.Flex)
	column := leftHeader.Children[0].(woxwidget.Container)
	if column.Width != 516 || left.ContentWidth != 516 {
		t.Fatalf("expanded column geometry = column %v, content %v; want 516 and 516", column.Width, left.ContentWidth)
	}
	operation := header.Children[1].(woxwidget.Container)
	if operation.Width != 110 {
		t.Fatalf("operation column width = %v, want 110", operation.Width)
	}
}

func TestFormTableBodyScrollsAllRowsBeforeOuterPage(t *testing.T) {
	rows := make([]FormTableRow, 8)
	for index := range rows {
		rows[index] = FormTableRow{Index: index, Cells: []FormTableCell{{Text: "row"}}}
	}
	props := FormTableFieldProps{
		ID: "commands", Width: 626, Height: tableSurfaceHeaderHeight + tableSurfaceRowHeight*3,
		Columns: []FormTableColumn{{Label: "Name", Width: 180}}, Rows: rows, Theme: woxcomponent.ControlTheme{},
	}

	grid := formTableGridFlex(t, buildFormTableGrid(props, props.Width, props.Height, newFormTableGridState()))
	body := grid.Children[1].(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
	if body.Height != tableSurfaceRowHeight*3 || body.ContentHeight != tableSurfaceRowHeight*8 {
		t.Fatalf("vertical body geometry = viewport %v, content %v; want %v and %v", body.Height, body.ContentHeight, tableSurfaceRowHeight*3, tableSurfaceRowHeight*8)
	}
	bodyRow := body.Content.(woxwidget.Flex)
	left := bodyRow.Children[0].(woxwidget.ScrollView)
	renderedRows := left.Child.(woxwidget.LazyList)
	if renderedRows.ItemCount != len(rows) || renderedRows.ItemExtent != tableSurfaceRowHeight {
		t.Fatalf("lazy row list = count %d extent %v, want %d rows of %v", renderedRows.ItemCount, renderedRows.ItemExtent, len(rows), tableSurfaceRowHeight)
	}
}

func TestFormTableOperationCellSupportsSpecializedTrailingActions(t *testing.T) {
	icon := &woxui.Image{}
	props := FormTableFieldProps{
		ID: "ai-skills", HideEditAction: true, HideCloneAction: true,
		DeleteLabel: "Delete", DeleteIcon: icon, Theme: woxcomponent.ControlTheme{},
	}
	row := FormTableRow{
		Index: 4, ReadOnly: true,
		TrailingActions: []FormTableRowAction{{
			ID: "open-folder", Label: "Open folder", Icon: icon, OnTap: func() {},
		}},
	}

	cell := formTableOperationCell(props, row, 130, false).(woxwidget.Container)
	actions := cell.Child.(woxwidget.Align).Child.(woxwidget.Flex)
	if len(actions.Children) != 2 {
		t.Fatalf("skills operation count = %d, want delete and open-folder", len(actions.Children))
	}
	deleteButton := formTableOperationIconButton(actions.Children[0])
	openButton := formTableOperationIconButton(actions.Children[1])
	if !deleteButton.Disabled || deleteButton.OnTap != nil {
		t.Fatal("read-only skill delete action should be disabled")
	}
	if openButton.Disabled || openButton.OnTap == nil {
		t.Fatal("read-only skill open-folder action should remain enabled")
	}
}

func TestFormTableOperationCellPutsLeadingActionsFirst(t *testing.T) {
	icon := &woxui.Image{}
	tapped := false
	props := FormTableFieldProps{
		ID: "keywords", EditLabel: "Edit", CloneLabel: "Clone", DeleteLabel: "Delete",
		EditIcon: icon, CloneIcon: icon, DeleteIcon: icon, Theme: woxcomponent.ControlTheme{Text: woxui.Color{A: 255}},
	}
	row := FormTableRow{
		Index: 0,
		LeadingActions: []FormTableRowAction{{
			ID: "test-query", Label: "Test this keyword", Icon: icon, OnTap: func() { tapped = true },
		}},
	}

	cell := formTableOperationCell(props, row, 142, false).(woxwidget.Container)
	actions := cell.Child.(woxwidget.Align).Child.(woxwidget.Flex)
	if len(actions.Children) != 4 {
		t.Fatalf("keyword operation count = %d, want test, edit, clone, and delete", len(actions.Children))
	}
	testButton := formTableOperationIconButton(actions.Children[0])
	if testButton.ID != "keywords-row-0-test-query" || testButton.Label != "Test this keyword" || testButton.OnTap == nil {
		t.Fatalf("leading test action = %+v", testButton)
	}
	testButton.OnTap()
	if !tapped {
		t.Fatal("leading test action should keep its tap")
	}
	if formTableOperationIconButton(actions.Children[1]).ID != "keywords-row-0-edit" {
		t.Fatal("edit should stay after the leading test action")
	}
}

func TestReadonlyFormTableShowsLeadingActionsWithoutMutatingControls(t *testing.T) {
	icon := &woxui.Image{}
	props := FormTableFieldProps{
		ID: "plugin-commands", ReadOnly: true, OperationLabel: "Operation",
		EditLabel: "Edit", CloneLabel: "Clone", DeleteLabel: "Delete",
		EditIcon: icon, CloneIcon: icon, DeleteIcon: icon, Theme: woxcomponent.ControlTheme{Text: woxui.Color{A: 255}},
		Columns: []FormTableColumn{{Label: "Name", Width: 120}, {Label: "Description"}},
		Rows: []FormTableRow{{
			Index: 0, Cells: []FormTableCell{{Text: "fav"}, {Text: "Favorites"}},
			LeadingActions: []FormTableRowAction{{ID: "test-query", Label: "Test this command", Icon: icon, OnTap: func() {}}},
		}},
	}
	if !formTableShowsOperations(props) {
		t.Fatal("read-only command table with a test action should keep the operation column")
	}
	if got := formTableOperationColumnWidth(props); got < formTableOperationWidth {
		t.Fatalf("command operation width = %.0f, want room for the Operation header", got)
	}

	cell := formTableOperationCell(props, props.Rows[0], formTableOperationColumnWidth(props), false).(woxwidget.Container)
	actions := cell.Child.(woxwidget.Align).Child.(woxwidget.Flex)
	if len(actions.Children) != 1 {
		t.Fatalf("command operation count = %d, want only the test action", len(actions.Children))
	}
	testButton := formTableOperationIconButton(actions.Children[0])
	if testButton.ID != "plugin-commands-row-0-test-query" || testButton.Disabled || testButton.OnTap == nil {
		t.Fatalf("command test action = %+v", testButton)
	}

	grid := formTableGridFlex(t, buildFormTableGrid(props, 626, 118, newFormTableGridState()))
	header := grid.Children[0].(woxwidget.Flex)
	if len(header.Children) != 2 {
		t.Fatalf("command header children = %d, want data columns and operations", len(header.Children))
	}
	operation := header.Children[1].(woxwidget.Container)
	if operation.Width != formTableOperationWidth {
		t.Fatalf("command operation header width = %v, want the standard Operation column", operation.Width)
	}
}

func TestFormTableOperationColumnGrowsForLeadingActions(t *testing.T) {
	icon := &woxui.Image{}
	props := FormTableFieldProps{
		ID: "keywords", Width: 626, Height: 118, OperationLabel: "Operation", Theme: woxcomponent.ControlTheme{},
		Columns: []FormTableColumn{{Label: "Keyword"}},
		Rows: []FormTableRow{{
			Index: 0, Cells: []FormTableCell{{Text: "cb"}},
			LeadingActions: []FormTableRowAction{{ID: "test-query", Label: "Test this keyword", Icon: icon, OnTap: func() {}}},
		}},
	}
	want := formTableOperationColumnWidth(props)
	if want <= formTableOperationWidth {
		t.Fatalf("operation width = %.0f, want more than the standard 3-action cluster", want)
	}
	grid := formTableGridFlex(t, buildFormTableGrid(props, props.Width, props.Height, newFormTableGridState()))
	operation := grid.Children[0].(woxwidget.Flex).Children[1].(woxwidget.Container)
	if operation.Width != want {
		t.Fatalf("pinned operation width = %v, want %v", operation.Width, want)
	}
}

func TestFormTableDataCellDoesNotOpenEditor(t *testing.T) {
	cell := formTableDataCell(FormTableFieldProps{Theme: woxcomponent.ControlTheme{}}, FormTableCell{Text: "value"}, 120)
	if _, interactive := cell.(woxwidget.Gesture); interactive {
		t.Fatal("plain table cells must not open the row editor")
	}
}

func TestFormTableTypographyMatchesSharedTokens(t *testing.T) {
	props := FormTableFieldProps{ID: "commands", EmptyLabel: "No rows", Theme: woxcomponent.ControlTheme{}}
	headerCell := formTableHeaderCell(props, FormTableColumn{Label: "Name"}, 120, 0).(woxwidget.Container)
	headerAlign := headerCell.Child.(woxwidget.Align)
	header := headerAlign.Child.(woxwidget.Flex).Children[0].(woxwidget.TextBlock)
	body := formTableDataCellContent(t, formTableDataCell(props, FormTableCell{Text: "Translate"}, 120)).(woxwidget.TextBlock)
	empty := formTableEmptyLabel(t, formTableEmptyState(props, 240, woxcomponent.SettingsControlHeight))

	if header.Style.Size != woxcomponent.TableHeaderFontSize || header.Style.Weight != woxui.FontWeightRegular || body.Style.Size != woxcomponent.TableBodyFontSize || empty.Style.Size != woxcomponent.TableEmptyFontSize {
		t.Fatalf("table typography = size %v weight %v / %v / %v, want regular %v/%v/%v", header.Style.Size, header.Style.Weight, body.Style.Size, empty.Style.Size, woxcomponent.TableHeaderFontSize, woxcomponent.TableBodyFontSize, woxcomponent.TableEmptyFontSize)
	}
	if headerCell.Padding.Top != 0 || headerAlign.Height != tableSurfaceHeaderHeight || headerAlign.Vertical != 0.5 {
		t.Fatalf("table header alignment = padding %#v slot %#v, want a full-height centered slot", headerCell.Padding, headerAlign)
	}
}

func TestFormTableOperationIncludesEditCloneAndDelete(t *testing.T) {
	icon := &woxui.Image{}
	props := FormTableFieldProps{
		ID: "commands", EditLabel: "Edit", CloneLabel: "Clone", DeleteLabel: "Delete",
		EditIcon: icon, CloneIcon: icon, DeleteIcon: icon, Theme: woxcomponent.ControlTheme{Text: woxui.Color{A: 255}, Error: woxui.Color{R: 210, A: 255}},
	}
	cell := formTableOperationCell(props, FormTableRow{Index: 3}, 130, false).(woxwidget.Container)
	actions := cell.Child.(woxwidget.Align).Child.(woxwidget.Flex)
	if len(actions.Children) != 3 {
		t.Fatalf("operation action count = %d, want edit, clone, and delete", len(actions.Children))
	}
	for index, action := range actions.Children {
		button := formTableOperationIconButton(action)
		if button.Width != woxcomponent.SettingsCompactControlHeight || button.Height != woxcomponent.SettingsCompactControlHeight || button.HoverBackground.A == 0 {
			t.Fatalf("operation action %d = %+v, want hoverable compact icon button", index, button)
		}
		if index < 2 && button.OnHoverAt != nil {
			t.Fatalf("operation action %d unexpectedly exposes a tooltip hover callback", index)
		}
	}
}

func TestFormTableDeleteDialogMatchesFlutterActions(t *testing.T) {
	dialog := FormTableDeleteDialog(FormTableDeleteDialogProps{
		Width: 912, Height: 768, Message: "Are you sure?", CancelLabel: "Cancel", DeleteLabel: "Delete", Theme: woxcomponent.ControlTheme{},
	}).(woxwidget.Stateful)
	panel := dialog.Widget.(woxcomponent.DialogProps)
	if panel.Width != 270 || panel.Height != 116 || panel.Radius != 20 {
		t.Fatalf("delete dialog geometry = %vx%v radius %v, want 270x116 radius 20", panel.Width, panel.Height, panel.Radius)
	}
	content := panel.Child.(woxwidget.Flex)
	actionsFooter := content.Children[1].(woxwidget.Container)
	if actionsFooter.Height != SettingsDialogActionsHeight || actionsFooter.Padding.Top != SettingsDialogActionsHeight-settingsDialogActionHeight {
		t.Fatalf("delete footer = height %v padding %+v, want shared settings actions", actionsFooter.Height, actionsFooter.Padding)
	}
	actions := actionsFooter.Child.(woxwidget.Align)
	if actions.Horizontal != 1 {
		t.Fatal("delete actions should stay right-aligned")
	}
	buttons := actions.Child.(woxwidget.Flex)
	if len(buttons.Children) != 2 {
		t.Fatalf("delete dialog action count = %d, want cancel and delete", len(buttons.Children))
	}
	for _, child := range buttons.Children {
		container := focusedControlGesture(child).Child.(woxwidget.Container)
		if container.Width != 0 {
			t.Fatalf("delete action width = %v, want content-sized Cancel/Delete labels", container.Width)
		}
	}
}

func TestPluginStoreScreenshotPreservesAspectRatioFromContentWidth(t *testing.T) {
	screenshot := &woxui.Image{Width: 1600, Height: 900}
	widget := pluginStoreScreenshot(PluginStoreDetailProps{Screenshot: screenshot}, 580, woxcomponent.ControlTheme{})
	frame := widget.(woxwidget.Gesture).Child.(woxwidget.Container)
	image := frame.Child.(woxwidget.Image)
	wantHeight := float32(580) * 900 / 1600

	if frame.Width != 580 || frame.Height != wantHeight {
		t.Fatalf("screenshot frame = %vx%v, want content-width aspect ratio 580x%v", frame.Width, frame.Height, wantHeight)
	}
	if image.Radius != 8 || image.Fit != woxwidget.ImageFitContain || image.Width != frame.Width || image.Height != frame.Height {
		t.Fatalf("screenshot image = %#v, want contain fit matching the frame", image)
	}
}

// The placeholder shares the screenshot slot but must not offer an image action.
func TestPluginStoreScreenshotPlaceholder(t *testing.T) {
	const label = "No screenshots provided"
	theme := woxcomponent.ControlTheme{Text: woxui.Color{R: 240, A: 255}, TextSecondary: woxui.Color{R: 150, A: 255}}
	if pluginStoreScreenshot(PluginStoreDetailProps{}, 540, theme) != nil {
		t.Fatal("missing screenshot without a store caption should not allocate space")
	}
	for _, density := range []float32{0.9, 1, 1.1, 1.2} {
		theme.DensityScale = density
		body := pluginStoreDescriptionContent(PluginStoreDetailProps{Description: "Open projects", ScreenshotPlaceholder: label}, 260, theme).(woxwidget.Flex)
		if len(body.Children) != 2 {
			t.Fatal("expected one placeholder after the description")
		}
		node := body.Children[1].(woxwidget.Semantics)
		frame := node.Child.(woxwidget.Container)
		align := frame.Child.(woxwidget.Align)
		caption := align.Child.(woxwidget.Flex).Children[1].(woxwidget.TextBlock)
		if node.Label != label || len(node.Actions) > 0 || caption.Value != label || !caption.Centered || caption.Color != theme.TextSecondary || frame.Width != 260 || frame.Height != theme.Scaled(120) || align.Vertical != 0.5 {
			t.Fatalf("unexpected store placeholder at density %v", density)
		}
	}
}

func TestPluginStoreScreenshotShowsLoadingIndicatorBeforeImageArrives(t *testing.T) {
	widget := pluginStoreScreenshot(PluginStoreDetailProps{ScreenshotLoading: true}, 580, woxcomponent.ControlTheme{Focus: woxui.Color{R: 1, G: 2, B: 3, A: 255}})
	loading := widget.(woxwidget.Align)
	if loading.Width != 580 || loading.Height != 48 || loading.Horizontal != 0.5 || loading.Vertical != 0.5 {
		t.Fatalf("screenshot loading align = %#v, want a compact centered placeholder", loading)
	}
	indicator := loading.Child.(woxwidget.LoopAnimation)
	if indicator.Key != "wox-loading-indicator" {
		t.Fatalf("screenshot loading child = %#v, want WoxLoadingIndicator", indicator)
	}
}

// pluginDetailChips collects both wrapping metadata and the trailing website action.
func pluginDetailChips(body woxwidget.Flex) []woxwidget.Widget {
	metadata := body.Children[0].(woxwidget.Flex).Children[1].(woxwidget.Flex)
	chips := metadata.Children[0].(woxwidget.Expanded).Child.(woxwidget.Wrap).Children
	return append(chips, metadata.Children[1:]...)
}

func TestPluginStoreDescriptionOmitsEmptyRuntimeChip(t *testing.T) {
	body := pluginStoreDescriptionContent(PluginStoreDetailProps{
		Description: "View cloud sync status", WebsiteChipLabel: "GitHub",
	}, 580, woxcomponent.ControlTheme{}).(woxwidget.Flex)
	chips := pluginDetailChips(body)
	if len(chips) != 1 {
		t.Fatalf("metadata chips = %#v, want only the website chip for native Go plugins", chips)
	}
}

func TestPluginStoreDescriptionKeepsHostRuntimeChip(t *testing.T) {
	body := pluginStoreDescriptionContent(PluginStoreDetailProps{
		Description: "Workouts", Runtime: "Python", WebsiteChipLabel: "GitHub",
	}, 580, woxcomponent.ControlTheme{}).(woxwidget.Flex)
	chips := pluginDetailChips(body)
	if len(chips) != 2 || chips[0].(woxwidget.Gesture).ID != "plugin-runtime" {
		t.Fatalf("metadata chips = %#v, want the Python runtime chip", chips)
	}
}

func TestPluginStoreDescriptionFitsWrappedLinesAtLargeDensity(t *testing.T) {
	const width = 90
	const height = 100
	theme := woxcomponent.ControlTheme{DensityScale: 1.2, Text: woxui.Color{A: 255}}
	props := PluginStoreDetailProps{Description: "Show quotas. Stay ready."}
	body := pluginStoreDescriptionContent(props, width, theme).(woxwidget.Flex)
	intro := body.Children[0].(woxwidget.Flex)
	intro.Children[0] = woxwidget.Keyed{Key: "description", Child: intro.Children[0]}

	services := catalogTallFontServices{}
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return intro })
	defer host.Dispose()
	host.AttachServices(services)
	draw := &woxui.DisplayList{}
	host.Frame(draw, woxui.FrameInfo{Size: woxui.Size{Width: width, Height: height}, PixelSize: woxui.PixelSize{Width: 225, Height: 250}, Scale: 2.5})
	metrics, _ := services.MeasureText("Mg", woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsPageDescriptionFontSize)})
	bounds, found := host.BoundsForKey("description")
	if !found || draw.TextDrawCount() < 2 || bounds.Height < float32(draw.TextDrawCount())*metrics.Size.Height {
		t.Fatalf("description bounds = %+v for %d lines, want at least two full %g-unit line boxes", bounds, draw.TextDrawCount(), metrics.Size.Height)
	}
}

func TestPluginStoreDescriptionUsesLoadingPlaceholderWithoutBlankPanel(t *testing.T) {
	body := pluginStoreDescriptionContent(PluginStoreDetailProps{
		Name: "Stride", Description: "Workouts", Author: "Wox-launcher", Version: "0.0.1", Runtime: "Python",
		ScreenshotLoading: true,
	}, 580, woxcomponent.ControlTheme{Focus: woxui.Color{A: 255}}).(woxwidget.Flex)
	children := body.Children
	if len(children) != 2 {
		t.Fatalf("description children = %d, want description, metadata, and loading placeholder", len(children))
	}
	if description := children[0].(woxwidget.Flex).Children[0].(woxwidget.TextBlock); description.Value != "Workouts" || description.MaxLines != 0 {
		t.Fatal("description must retain the plugin text without repeating its name or author")
	}
	if _, ok := children[1].(woxwidget.Align); !ok {
		t.Fatal("expected compact loading placeholder")
	}

}

func TestPluginScreenshotFollowsInstalledSettingsButStaysAboveStoreDetails(t *testing.T) {
	for _, loading := range []bool{false, true} {
		for _, installed := range []bool{false, true} {
			description := PluginStoreDetailProps{Description: "Description", ScreenshotLoading: loading}
			if !loading {
				description.Screenshot = &woxui.Image{Width: 640, Height: 480}
			}
			props := PluginDetailProps{Width: 600, Height: 500, Store: &description}
			if installed {
				props.Store = nil
				props.Editor = &PluginEditorProps{DescriptionDetail: &description, Form: &PluginFormProps{Rows: []woxwidget.Widget{woxwidget.Text{Value: "Setting"}}}}
			}
			page := PluginDetail(props).(woxwidget.Container)
			scroll := page.Child.(woxwidget.Flex).Children[1].(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
			content := scroll.Content.(woxwidget.Container).Child.(woxwidget.Flex).Children
			intro := content[0].(woxwidget.Container).Child.(woxwidget.Flex)
			if installed {
				if len(intro.Children) != 1 || len(content) != 4 {
					t.Fatal("installed screenshot must follow the settings")
				}
			} else if len(intro.Children) != 2 || len(content) != 1 {
				t.Fatal("store screenshot must remain with the description")
			}
			if description.ScreenshotLoading != loading || (!loading && description.Screenshot == nil) {
				t.Fatal("layout must not mutate source props")
			}
		}
	}
}

func pluginListEntries(items ...PluginListItem) []PluginListEntry {
	entries := make([]PluginListEntry, len(items))
	for index, item := range items {
		entries[index] = PluginListEntry{ID: item.ID, Item: item}
	}
	return entries
}

func pluginListScroll(list woxwidget.Widget) woxcomponent.ScrollViewProps {
	column := list.(woxwidget.Container).Child.(woxwidget.Flex)
	return column.Children[1].(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
}

func pluginListLazyList(list woxwidget.Widget) woxwidget.LazyList {
	switch content := pluginListScroll(list).Content.(type) {
	case woxwidget.LazyList:
		return content
	case woxwidget.Stateful:
		return content.Widget.(woxwidget.LazyList)
	default:
		panic(fmt.Sprintf("plugin list content = %T", content))
	}
}

func TestPluginListSectionsUseCompactHeadersAndVariableExtent(t *testing.T) {
	secondary := woxui.Color{R: 120, G: 130, B: 140, A: 255}
	entries := []PluginListEntry{
		{ID: "enabled", Header: "Enabled"},
		{ID: "clipboard", Item: PluginListItem{ID: "clipboard", Name: "Clipboard"}},
		{ID: "disabled", Header: "Disabled"},
		{ID: "shell", Item: PluginListItem{ID: "shell", Name: "Shell", Selected: true}},
	}
	list := PluginList(PluginListProps{
		Width: 260, Height: 660, Entries: entries,
		Theme: woxcomponent.ControlTheme{TextSecondary: secondary},
	})
	rows := pluginListLazyList(list)
	if rows.ItemCount != 4 || rows.ItemExtentAt == nil {
		t.Fatalf("grouped list = count %d extentAt %v", rows.ItemCount, rows.ItemExtentAt != nil)
	}
	if got := rows.ItemExtentAt(0); got != woxcomponent.SettingsNavGroupHeight+catalogSectionTrail {
		t.Fatalf("first header extent = %v, want %v", got, woxcomponent.SettingsNavGroupHeight+catalogSectionTrail)
	}
	if got := rows.ItemExtentAt(1); got != pluginListRowHeight {
		t.Fatalf("plugin row extent = %v, want %v", got, pluginListRowHeight)
	}
	wantDisabled := woxcomponent.SettingsNavGroupHeight + woxcomponent.SettingsNavGroupLead + catalogSectionTrail
	if got := rows.ItemExtentAt(2); got != wantDisabled {
		t.Fatalf("following header extent = %v, want %v", got, wantDisabled)
	}

	header := rows.ItemBuilder(0).(woxwidget.Semantics)
	if header.Role != woxui.AccessibilityRoleGroup || header.Label != "Enabled" || header.AutomationID != "plugin-list-section-enabled" {
		t.Fatalf("enabled header = %#v", header)
	}
	headerFrame := header.Child.(woxwidget.Container)
	if headerFrame.Padding.Bottom != catalogSectionTrail {
		t.Fatalf("header trail = %v, want %v", headerFrame.Padding.Bottom, catalogSectionTrail)
	}
	label := headerFrame.Child.(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Text)
	if label.Value != "ENABLED" || label.Style.Size != woxcomponent.SettingsSectionTitleFontSize || label.Style.Weight != woxui.FontWeightSemibold || label.Color != secondary {
		t.Fatalf("enabled header label = %#v", label)
	}
	follow := rows.ItemBuilder(2).(woxwidget.Semantics).Child.(woxwidget.Container)
	if follow.Padding.Top != woxcomponent.SettingsNavGroupLead || follow.Padding.Bottom != catalogSectionTrail {
		t.Fatalf("disabled header padding = %#v", follow.Padding)
	}
}

func TestPluginListSectionHeaderShowsStoreIcon(t *testing.T) {
	icon := &woxui.Image{}
	secondary := woxui.Color{R: 120, G: 130, B: 140, A: 255}
	list := PluginList(PluginListProps{
		Width: 260, Height: 660,
		Entries: []PluginListEntry{
			{ID: "wox", Header: "Wox Store", HasHeaderIcon: true, HeaderIcon: icon},
			{ID: "clipboard", Item: PluginListItem{ID: "clipboard", Name: "Clipboard"}},
		},
		Theme: woxcomponent.ControlTheme{TextSecondary: secondary},
	})
	header := pluginListLazyList(list).ItemBuilder(0).(woxwidget.Semantics)
	if header.Label != "Wox Store" {
		t.Fatalf("header label = %q", header.Label)
	}
	row := header.Child.(woxwidget.Container).Child.(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Flex)
	if row.Gap != 6 || len(row.Children) != 2 {
		t.Fatalf("header content = %#v", row)
	}
	mark := row.Children[0].(woxwidget.Image)
	if mark.Source != icon || mark.Width != PluginListSectionIconSize || mark.Height != PluginListSectionIconSize {
		t.Fatalf("store mark = %#v", mark)
	}
	label := row.Children[1].(woxwidget.Text)
	if label.Value != "WOX STORE" || label.Color != secondary {
		t.Fatalf("store title = %#v", label)
	}
}

func TestPluginListKeepVisibleAccountsForSectionHeaders(t *testing.T) {
	list := PluginList(PluginListProps{
		Width: 260, Height: 660,
		Entries: []PluginListEntry{
			{ID: "enabled", Header: "Enabled"},
			{ID: "clipboard", Item: PluginListItem{ID: "clipboard", Name: "Clipboard"}},
			{ID: "disabled", Header: "Disabled"},
			{ID: "shell", Item: PluginListItem{ID: "shell", Name: "Shell", Selected: true}},
		},
		Theme: woxcomponent.ControlTheme{},
	})
	scroll := pluginListScroll(list)
	start := woxcomponent.SettingsNavGroupHeight + catalogSectionTrail + pluginListRowHeight + woxcomponent.SettingsNavGroupHeight + woxcomponent.SettingsNavGroupLead + catalogSectionTrail
	if scroll.KeepVisible == nil || scroll.KeepVisible.Start != start || scroll.KeepVisible.End != start+pluginListRowHeight {
		t.Fatalf("keep visible = %#v, want [%v, %v]", scroll.KeepVisible, start, start+pluginListRowHeight)
	}
}

func TestPluginListResolvesIconsForVisibleRowsOnly(t *testing.T) {
	const count = 40
	entries := make([]PluginListEntry, count)
	for index := range entries {
		id := fmt.Sprintf("plugin-%d", index)
		entries[index] = PluginListEntry{ID: id, Item: PluginListItem{ID: id, Name: id}}
	}
	preset := &woxui.Image{}
	entries[0].Item.Icon = preset
	resolved := map[string]int{}
	icon := &woxui.Image{}
	height := woxcomponent.SettingsSearchHeight + woxcomponent.SettingsBlockGap + pluginListRowHeight*3
	list := PluginList(PluginListProps{
		Width: 260, Height: height, Entries: entries,
		ResolveIcon: func(id string) *woxui.Image {
			resolved[id]++
			return icon
		},
		Theme: woxcomponent.ControlTheme{Text: woxui.Color{A: 255}},
	})
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return list })
	host.AttachServices(translatedLabelHostServices{})
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 260, Height: height}})
	host.Dispose()
	if resolved["plugin-0"] != 0 {
		t.Fatalf("preset icon was decoded %d times", resolved["plugin-0"])
	}
	if len(resolved) == 0 || len(resolved) >= count-1 {
		t.Fatalf("resolved %d of %d catalog icons, want only the visible window", len(resolved), count-1)
	}
}

func TestPluginListOmitsVariableExtentWithoutSectionHeaders(t *testing.T) {
	rows := pluginListLazyList(PluginList(PluginListProps{
		Width: 260, Height: 660,
		Entries: pluginListEntries(PluginListItem{ID: "store", Name: "Store"}),
		Theme:   woxcomponent.ControlTheme{},
	}))
	if rows.ItemExtentAt != nil {
		t.Fatal("a catalog without section headers must keep a fixed-extent LazyList")
	}
}

func TestPluginListDisabledRowsUseSecondaryText(t *testing.T) {
	title := woxui.Color{R: 240, G: 244, B: 248, A: 255}
	secondary := woxui.Color{R: 120, G: 130, B: 140, A: 255}
	selected := woxui.Color{R: 90, G: 100, B: 110, A: 255}
	rows := pluginListLazyList(PluginList(PluginListProps{
		Width: 260, Height: 660,
		Entries: pluginListEntries(
			PluginListItem{ID: "on", Name: "On", Status: "1.0.0", Selected: true},
			PluginListItem{ID: "off", Name: "Off", Status: "1.0.0", Disabled: true, Selected: true},
		),
		Theme: woxcomponent.ControlTheme{Text: title, TextSecondary: secondary, SelectionText: selected},
	}))
	enabledName, enabledStatus := catalogRowTexts(rows.ItemBuilder(0))
	if enabledName.Color != selected || enabledStatus.Color != secondary {
		t.Fatalf("enabled selected colors = %#v %#v, want selection title and secondary subtitle", enabledName.Color, enabledStatus.Color)
	}
	disabledName, disabledStatus := catalogRowTexts(rows.ItemBuilder(1))
	if disabledName.Color != secondary || disabledStatus.Color != secondary {
		t.Fatalf("disabled selected colors = %#v %#v, want secondary text so the name stays gray", disabledName.Color, disabledStatus.Color)
	}
}

func catalogRowTexts(row woxwidget.Widget) (woxwidget.TextBlock, woxwidget.TextBlock) {
	content := focusedControlGesture(row).Child.(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Flex)
	texts := content.Children[1].(woxwidget.Expanded).Child.(woxwidget.Clip).Child.(woxwidget.Flex)
	return texts.Children[0].(woxwidget.TextBlock), texts.Children[1].(woxwidget.TextBlock)
}

// TestCatalogTagsFitTranslatedLabels guards against fixed-width badge slots clipping metadata.
func TestCatalogTagsFitTranslatedLabels(t *testing.T) {
	services := translatedLabelHostServices{}
	for _, scale := range []float32{0.9, 1, 1.5} {
		for _, label := range []string{"System", "系统", "Системный"} {
			theme := woxcomponent.ControlTheme{DensityScale: scale}
			plugin := pluginListRow(PluginListItem{Name: "Plugin", Badge: label}, PluginListProps{Width: 260, Theme: theme}, 60)
			row := focusedControlGesture(plugin).Child.(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Flex)
			row.Children[2] = woxwidget.Semantics{Key: "tag", Child: row.Children[2]}
			host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return row })
			host.AttachServices(services)
			host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 248, Height: 44}, Scale: 1.5, PixelSize: woxui.PixelSize{Width: 372, Height: 66}})
			bounds, ok := host.BoundsForKey("tag")
			host.Dispose()
			metrics, _ := services.MeasureText(label, woxui.TextStyle{Size: theme.Scaled(woxcomponent.TagFontSize)})
			if !ok || bounds.Width != metrics.Size.Width+2*theme.Scaled(7) || bounds.X+bounds.Width > 248 || bounds.Height != theme.Scaled(22) {
				t.Fatalf("scale %v label %q: metadata clipped or overflowed: %+v", scale, label, bounds)
			}
		}
	}
}

func TestPluginDetailHeaderShowsStatisticsAfterAuthor(t *testing.T) {
	icon := &woxui.Image{Width: 14, Height: 14}
	statistics := []PluginHeaderStatistic{{ID: "stars", Value: "0", Icon: icon}, {ID: "downloads", Value: "1234", Icon: icon}}
	for _, store := range []bool{false, true} {
		var header woxwidget.Container
		if store {
			page := pluginStoreDetail(PluginStoreDetailProps{Author: "Author", Statistics: statistics}, 600, 500, woxcomponent.ControlTheme{}).(woxwidget.Container)
			header = page.Child.(woxwidget.Flex).Children[0].(woxwidget.Container)
		} else {
			header = pluginDetailHeader(PluginHeaderProps{Author: "Author", Statistics: statistics}, 600, 80, woxcomponent.ControlTheme{}).(woxwidget.Container)
		}
		identity := header.Child.(woxwidget.Flex).Children[1].(woxwidget.Expanded).Child.(woxwidget.Flex)
		row := identity.Children[1].(woxwidget.Flex)
		if len(row.Children) != 3 || row.Children[0].(woxwidget.Flexible).Child.(woxwidget.TextBlock).Value != "Author" {
			t.Fatalf("store=%v: author row = %#v", store, row.Children)
		}
		for i, want := range statistics {
			gesture := row.Children[i+1].(woxwidget.Gesture)
			items := gesture.Child.(woxwidget.Flex).Children
			if gesture.ID != "plugin-statistic-"+want.ID || len(items) != 2 || items[0].(woxwidget.Image).Source != icon || items[1].(woxwidget.Text).Value != want.Value {
				t.Fatalf("store=%v: statistic = %#v", store, gesture)
			}
		}
	}
}

func TestPluginHeaderStatisticsFitBesideLongAuthor(t *testing.T) {
	icon := &woxui.Image{Width: 14, Height: 14}
	for _, scale := range []float32{0.9, 1, 1.1} {
		theme := woxcomponent.ControlTheme{DensityScale: scale}
		header := pluginDetailHeader(PluginHeaderProps{Author: "A very long plugin author name", Statistics: []PluginHeaderStatistic{
			{ID: "stars", Value: "123", Icon: icon}, {ID: "downloads", Value: "12345", Icon: icon},
		}}, 260, 80, theme).(woxwidget.Container)
		identity := header.Child.(woxwidget.Flex).Children[1].(woxwidget.Expanded).Child.(woxwidget.Flex)
		row := identity.Children[1].(woxwidget.Flex)
		row.Children[1] = woxwidget.Semantics{Key: "stars", Child: row.Children[1]}
		row.Children[2] = woxwidget.Semantics{Key: "downloads", Child: row.Children[2]}
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return row })
		host.AttachServices(translatedLabelHostServices{})
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 180, Height: 32}})
		for _, key := range []woxwidget.Key{"stars", "downloads"} {
			bounds, ok := host.BoundsForKey(key)
			if !ok || bounds.Width <= 0 || bounds.X+bounds.Width > 180 {
				t.Fatalf("scale %v: %s bounds = %+v, present %v", scale, key, bounds, ok)
			}
		}
		host.Dispose()
	}
}

func TestPluginMetadataRowRendersEntriesOnePerLine(t *testing.T) {
	row := pluginMetadataRow(PluginMetadataItem{
		Title:       "Network access",
		Description: "Allowed to send HTTP requests through Wox only to:",
		Entries:     []string{"api.gallery.example", "images.gallery.example"},
	}, 360, woxcomponent.ControlTheme{}).(woxwidget.Container)
	outerFlex := row.Child.(woxwidget.Flex)
	content := outerFlex.Children[0].(woxwidget.Container).Child.(woxwidget.Flex)
	if len(content.Children) != 3 {
		t.Fatalf("metadata content children = %d, want 3 (title, description, entries box)", len(content.Children))
	}
	entriesBox, ok := content.Children[2].(woxwidget.Container)
	if !ok {
		t.Fatalf("entries child = %T, want woxwidget.Container", content.Children[2])
	}
	entriesFlex := entriesBox.Child.(woxwidget.Flex)
	if len(entriesFlex.Children) != 2 {
		t.Fatalf("entries count = %d, want 2", len(entriesFlex.Children))
	}
	if entriesFlex.Children[0].(woxwidget.TextBlock).Value != "api.gallery.example" {
		t.Fatalf("first entry = %q", entriesFlex.Children[0].(woxwidget.TextBlock).Value)
	}
	if entriesFlex.Children[1].(woxwidget.TextBlock).Value != "images.gallery.example" {
		t.Fatalf("second entry = %q", entriesFlex.Children[1].(woxwidget.TextBlock).Value)
	}
}

func TestPluginWasmGreenShieldInListAndDetail(t *testing.T) {
	shield := &woxui.Image{}
	installed := &woxui.Image{}

	list := PluginList(PluginListProps{
		Width: 260, Height: 660, SandboxedIcon: shield, InstalledIcon: installed,
		Entries: pluginListEntries(
			PluginListItem{ID: "meter", Name: "Meter", ShowSandboxedIcon: true, ShowInstalledIcon: true},
			PluginListItem{ID: "notes", Name: "Notes", ShowSandboxedIcon: true, ShowInstalledIcon: false},
		),
		Theme: woxcomponent.ControlTheme{},
	})
	rows := list.(woxwidget.Container).Child.(woxwidget.Flex).Children[1].(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps).Content.(woxwidget.LazyList)

	rowWithInstalled := focusedControlGesture(rows.ItemBuilder(0)).Child.(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Flex)
	if len(rowWithInstalled.Children) != 3 || len(rowWithInstalled.Children[2].(woxwidget.Flex).Children) != 2 {
		t.Fatalf("row with sandboxed+installed children = %d, want grouped indicators", len(rowWithInstalled.Children))
	}
	shieldGesture := rowWithInstalled.Children[2].(woxwidget.Flex).Children[0].(woxwidget.Gesture)
	if shieldGesture.ID != "plugin-list-sandboxed-meter" {
		t.Fatalf("sandboxed gesture ID = %q, want plugin-list-sandboxed-meter", shieldGesture.ID)
	}
	shieldImg := shieldGesture.Child.(woxwidget.Align).Child.(woxwidget.Image)
	if shieldImg.Source != shield || shieldImg.Width != 16 || shieldImg.Height != 16 {
		t.Fatalf("sandboxed list image = %+v, want 16x16 shield", shieldImg)
	}

	rowWithoutInstalled := focusedControlGesture(rows.ItemBuilder(1)).Child.(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Flex)
	if len(rowWithoutInstalled.Children) != 3 {
		t.Fatalf("row with sandboxed only children = %d, want 3", len(rowWithoutInstalled.Children))
	}
	if rowWithoutInstalled.Children[2].(woxwidget.Flex).Children[0].(woxwidget.Gesture).ID != "plugin-list-sandboxed-notes" {
		t.Fatalf("sandboxed gesture ID = %q, want plugin-list-sandboxed-notes", rowWithoutInstalled.Children[2].(woxwidget.Flex).Children[0].(woxwidget.Gesture).ID)
	}

	detail := pluginStoreDescriptionContent(PluginStoreDetailProps{
		Description: "Meter readings", Runtime: "Wox WASM", SandboxedLabel: "Sandboxed", SandboxedIcon: shield, WebsiteChipLabel: "GitHub",
	}, 580, woxcomponent.ControlTheme{}).(woxwidget.Flex)
	chips := pluginDetailChips(detail)
	if len(chips) != 3 {
		t.Fatalf("detail metadata chips = %d, want 3", len(chips))
	}
	detailShieldGesture := chips[1].(woxwidget.Gesture)
	if detailShieldGesture.ID != "plugin-sandboxed" {
		t.Fatalf("detail sandboxed gesture ID = %q, want plugin-sandboxed", detailShieldGesture.ID)
	}
	detailShieldImg := detailShieldGesture.Child.(woxwidget.Align).Child.(woxwidget.Image)
	if detailShieldImg.Source != shield || detailShieldImg.Width != 16 || detailShieldImg.Height != 16 {
		t.Fatalf("detail sandboxed image = %+v, want 16x16 shield", detailShieldImg)
	}
}

func TestPluginMetadataRowRendersActionEntries(t *testing.T) {
	clicked := false
	row := pluginMetadataRow(PluginMetadataItem{
		Title:       "Custom network domains",
		Description: "User-approved domains:",
		ActionEntries: []PluginMetadataActionEntry{
			{ID: "revoke-blog", Label: "blog.example.com", ActionLabel: "Revoke", OnAction: func() { clicked = true }},
		},
	}, 360, woxcomponent.ControlTheme{}).(woxwidget.Container)
	content := row.Child.(woxwidget.Flex).Children[0].(woxwidget.Container).Child.(woxwidget.Flex)
	if len(content.Children) != 3 {
		t.Fatalf("metadata content children = %d, want 3", len(content.Children))
	}
	box := content.Children[2].(woxwidget.Container).Child.(woxwidget.Flex)
	if len(box.Children) != 1 {
		t.Fatalf("action entries count = %d, want 1", len(box.Children))
	}
	entryRow := box.Children[0].(woxwidget.Flex)
	label := entryRow.Children[0].(woxwidget.Expanded).Child.(woxwidget.TextBlock)
	if label.Value != "blog.example.com" {
		t.Fatalf("entry label = %q, want blog.example.com", label.Value)
	}
	btn := entryRow.Children[1].(woxwidget.Semantics)
	if btn.Label != "Revoke" || btn.AutomationID != "revoke-blog" {
		t.Fatalf("action button = %+v, want Revoke", btn)
	}
	_ = clicked
}

func TestPluginMetadataNoticeSuppressesEmptyTitleAndWraps(t *testing.T) {
	icon := &woxui.Image{Width: 16, Height: 16}
	for _, tc := range []struct {
		width float32
		scale float32
	}{
		{width: 340, scale: 1.0},
		{width: 340, scale: 1.2},
		{width: 800, scale: 1.0},
	} {
		theme := woxcomponent.ControlTheme{
			Background:      woxui.Color{R: 22, G: 22, B: 26, A: 255},
			InputBackground: woxui.Color{R: 255, G: 255, B: 255, A: 10},
			Border:          woxui.Color{R: 255, G: 255, B: 255, A: 40},
			Text:            woxui.Color{R: 245, G: 245, B: 247, A: 255},
			TextSecondary:   woxui.Color{R: 168, G: 168, B: 179, A: 255},
			Warning:         woxui.Color{R: 253, G: 186, B: 116, A: 255},
			DensityScale:    tc.scale,
		}
		metadata := &PluginMetadataProps{
			Header: "PRIVACY",
			Notice: &PluginMetadataNotice{
				AutomationID: "plugin-privacy-unsandboxed-notice",
				Title:        "Not sandboxed (Wox Node.js)",
				Description:  "Runs outside the Wox sandbox.",
				Icon:         icon,
			},
			Items: []PluginMetadataItem{
				{Title: "Large Language Model (LLM)", Description: "Uses LLM"},
			},
			EmptyTitle: "This plugin requires no data access",
		}
		page := pluginEditor(PluginEditorProps{
			ScrollID: "plugin-detail-node",
			Metadata: metadata,
		}, tc.width, 500, theme).(woxwidget.Container)
		scroll := page.Child.(woxwidget.Flex).Children[1].(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
		content := scroll.Content.(woxwidget.Container).Child.(woxwidget.Flex).Children
		privacy := content[1].(woxwidget.Flex)
		if len(privacy.Children) != 2 {
			t.Fatalf("width=%v scale=%v: got %d privacy children, want 2 (notice + 1 item, no EmptyTitle)", tc.width, tc.scale, len(privacy.Children))
		}
		sem, ok := privacy.Children[0].(woxwidget.Semantics)
		if !ok || sem.AutomationID != "plugin-privacy-unsandboxed-notice" || sem.Label != metadata.Notice.Title || sem.Value != metadata.Notice.Description {
			t.Fatalf("notice semantics = %#v", privacy.Children[0])
		}
		box := sem.Child.(woxwidget.Container)
		if box.Color != theme.InputBackground || box.BorderColor != theme.Border {
			t.Fatalf("notice surface = bg %#v border %#v, want neutral InputBackground/Border", box.Color, box.BorderColor)
		}
		innerWidth := tc.width - 32
		if box.Width != innerWidth {
			t.Fatalf("notice width = %v, want %v", box.Width, innerWidth)
		}
		flex := box.Child.(woxwidget.Flex).Children[1].(woxwidget.Expanded).Child.(woxwidget.Flex)
		body := flex.Children[1].(woxwidget.TextBlock)
		if body.MaxLines != 0 || body.Style.Size != theme.Scaled(woxcomponent.SettingsHelpFontSize) {
			t.Fatalf("notice body = %#v, want unlimited wrap at scaled help size", body)
		}
	}
}

func TestPluginListAndStoreDetailRenderWidgetsBadgeAndSection(t *testing.T) {
	widgetIcon := &woxui.Image{Width: 16, Height: 16}
	list := PluginList(PluginListProps{
		Width: 280, Height: 400, Placeholder: "Search",
		WidgetsIcon: widgetIcon,
		Entries: []PluginListEntry{
			{ID: "clock", Item: PluginListItem{ID: "clock", Name: "Clock", ShowWidgetsIcon: true, SourceIcon: widgetIcon}},
		},
		Theme: woxcomponent.ControlTheme{Text: woxui.Color{A: 255}, TextSecondary: woxui.Color{A: 180}},
	})
	rows := list.(woxwidget.Container).Child.(woxwidget.Flex).Children[1].(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps).Content.(woxwidget.LazyList)
	row := focusedControlGesture(rows.ItemBuilder(0)).Child.(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Flex)
	if len(row.Children) != 3 {
		t.Fatalf("row with widgets icon children = %d, want 3", len(row.Children))
	}
	if row.Children[2].(woxwidget.Flex).Children[0].(woxwidget.Gesture).ID != "plugin-list-widgets-clock" {
		t.Fatalf("widgets gesture ID = %q, want plugin-list-widgets-clock", row.Children[2].(woxwidget.Flex).Children[0].(woxwidget.Gesture).ID)
	}

	indicators := row.Children[2].(woxwidget.Flex).Children
	if len(indicators) != 2 || indicators[1].(woxwidget.Gesture).ID != "plugin-list-source-clock" {
		t.Fatal("the source mark should appear alongside the widget badge")
	}

	detail := pluginStoreDescriptionContent(PluginStoreDetailProps{
		Description: "World clock", Runtime: "Wox WASM", WidgetsIcon: widgetIcon, WebsiteChipLabel: "GitHub",
	}, 580, woxcomponent.ControlTheme{}).(woxwidget.Flex)
	chips := pluginDetailChips(detail)
	if len(chips) != 3 || chips[1].(woxwidget.Gesture).ID != "plugin-widgets-badge" {
		t.Fatalf("detail metadata chips = %d, want runtime + widgets badge + website", len(chips))
	}

	storePage := pluginStoreDetail(PluginStoreDetailProps{
		Name: "Clock", ScrollID: "plugin-detail-clock", Description: "World clock",
		Widgets: &PluginFormProps{SectionLabel: "Widgets", Rows: []woxwidget.Widget{woxwidget.Text{Value: "World Clock"}}},
	}, 600, 500, woxcomponent.ControlTheme{}).(woxwidget.Container)
	scroll := storePage.Child.(woxwidget.Flex).Children[1].(woxwidget.Stateful)
	content := scroll.Widget.(woxcomponent.ScrollViewProps).Content.(woxwidget.Container).Child.(woxwidget.Flex)
	var foundWidgetsHeader, foundWidgetRow bool
	var walk func(w woxwidget.Widget)
	walk = func(w woxwidget.Widget) {
		switch node := w.(type) {
		case woxwidget.Text:
			if node.Value == "WIDGETS" {
				foundWidgetsHeader = true
			}
			if node.Value == "World Clock" {
				foundWidgetRow = true
			}
		case woxwidget.Container:
			walk(node.Child)
		case woxwidget.Align:
			walk(node.Child)
		case woxwidget.Expanded:
			walk(node.Child)
		case woxwidget.Flex:
			for _, c := range node.Children {
				walk(c)
			}
		}
	}
	walk(content)
	if !foundWidgetsHeader || !foundWidgetRow {
		t.Fatalf("store detail must render Widgets header and rows (header=%v row=%v)", foundWidgetsHeader, foundWidgetRow)
	}
}

// TestPluginListShowsSystemIconWithHover checks that system plugins use a trailing icon that forwards hover events.
func TestPluginListShowsSystemIconWithHover(t *testing.T) {
	systemIcon := &woxui.Image{Width: 16, Height: 16}
	hovers := 0
	row := pluginListRow(PluginListItem{ID: "sys", Name: "Sys", ShowSystemIcon: true}, PluginListProps{
		Width: 260, SystemIcon: systemIcon, OnSystemHover: func(bool, woxui.Rect) { hovers++ },
	}, 60)
	content := focusedControlGesture(row).Child.(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Flex)
	icon := content.Children[len(content.Children)-1].(woxwidget.Flex).Children[0].(woxwidget.Gesture)
	if icon.ID != "plugin-list-system-sys" || icon.Child.(woxwidget.Align).Child.(woxwidget.Image).Source != systemIcon {
		t.Fatalf("system icon gesture = %+v, want trailing plugin-list-system-sys image", icon)
	}
	icon.OnHoverAt(true, woxui.Rect{})
	if hovers != 1 {
		t.Fatalf("system icon hover callbacks = %d, want 1", hovers)
	}
	if len(content.Children) != 3 {
		t.Fatalf("system row has %d children, want icon, text and system icon only", len(content.Children))
	}
}

// Narrow detail panes should move the secondary action below the primary one.
func TestPluginInstallGuideLayout(t *testing.T) {
	for _, density := range []float32{0.9, 1, 1.1, 1.2} {
		for _, width := range []float32{240, 540} {
			theme := woxcomponent.ControlTheme{DensityScale: density}
			props := PluginStoreDetailProps{Description: "Sample", ScreenshotLoading: true, InstallGuide: &PluginInstallGuideProps{
				Title: "Plugin installed", Hint: "In Wox, type {keyword} and press {space} to use this plugin.", Keyword: "sample", Space: "Space",
				ActionLabel: "Try now", HotkeyLabel: "Set a keyboard shortcut", OnHotkey: func() {},
			}}
			body := pluginStoreDescriptionContent(props, width, theme).(woxwidget.Flex)
			if len(body.Children) != 3 {
				t.Fatal("missing installation guide")
			}
			body.Children[1] = woxwidget.Keyed{Key: "card", Child: body.Children[1]}
			body.Children[2] = woxwidget.Keyed{Key: "preview", Child: body.Children[2]}
			host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return body })
			defer host.Dispose()
			host.AttachServices(catalogTallFontServices{})
			for _, dpi := range []float32{1, 1.5, 2} {
				host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: width, Height: 600}, PixelSize: woxui.PixelSize{Width: int(width * dpi), Height: int(600 * dpi)}, Scale: dpi})
				card, _ := host.BoundsForKey("card")
				preview, _ := host.BoundsForKey("preview")
				if preview.Y <= card.Y+card.Height || card.Width != width {
					t.Fatalf("guide %+v must fit above preview %+v", card, preview)
				}
				for _, id := range []woxwidget.Key{"plugin-install-close", "plugin-install-action", "plugin-install-hotkey"} {
					b, ok := host.BoundsForKey(id)
					if !ok || b.Width <= 0 || b.X < card.X || b.X+b.Width > card.X+card.Width || b.Y+b.Height > card.Y+card.Height {
						t.Fatalf("%s bounds %+v outside %+v", id, b, card)
					}
				}
			}
		}
	}
}
