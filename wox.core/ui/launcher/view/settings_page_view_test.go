package view

import (
	"math"
	"strings"
	"testing"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

func TestSettingsPageUsesSymmetricHorizontalInsets(t *testing.T) {
	page := SettingsPage(SettingsPageProps{Width: 1000, Height: 700}).(woxwidget.Container)
	if page.Padding.Left != 40 || page.Padding.Right != 8 || SettingsPageContentWidth(1000) != float32(920) {
		t.Fatalf("settings page geometry = padding %.0f/%.0f content %.0f, want 40/8/%.0f", page.Padding.Left, page.Padding.Right, SettingsPageContentWidth(1000), float32(920))
	}
	scroll := page.Child.(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
	if scroll.Width != float32(952) {
		t.Fatalf("settings page scroll width = %.0f, want the form column %.0f", scroll.Width, float32(920))
	}
}

func TestSettingsPageKeepsWideDashboardsOnTheFullInsetWidth(t *testing.T) {
	page := SettingsPage(SettingsPageProps{Width: 1000, Height: 700, SeparateSections: true}).(woxwidget.Container)
	scroll := page.Child.(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
	if scroll.Width != 952 || scroll.Content.(woxwidget.Container).Child.(woxwidget.Flex).Gap != 24 {
		t.Fatalf("expected a 952-unit dashboard viewport and 24-unit section spacing, width = %.0f", scroll.Width)
	}
}

func TestSettingsPageFormColumnUsesAvailableWidthWhenNarrow(t *testing.T) {
	if got := SettingsPageContentWidth(600); got != 520 {
		t.Fatalf("narrow settings form width = %.0f, want 520", got)
	}
}

func TestSettingsPageDefaultWindowLeavesNoFormMargin(t *testing.T) {
	page := SettingsPage(SettingsPageProps{
		Width: woxcomponent.SettingsWindowWidth - woxcomponent.SettingsRailWidth(woxcomponent.SettingsWindowWidth), Height: 700,
	}).(woxwidget.Container)
	scroll := page.Child.(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
	if scroll.Width != woxcomponent.SettingsWindowWidth-woxcomponent.SettingsRailMaxWidth-woxcomponent.SettingsPageHorizontalInset-8 {
		t.Fatalf("default settings scroll = %.0f, want the form column to fill the page", scroll.Width)
	}
}

func TestSettingRowAlignsFirstLabelWithInlineTableTitle(t *testing.T) {
	row := SettingRow(SettingRowProps{Title: "Enable proxy", Width: 800, Kind: "bool"}).(woxwidget.Container)
	label := row.Child.(woxwidget.Flex).Children[0].(woxwidget.Container)

	if top := row.Padding.Top + label.Padding.Top; top != 6 {
		t.Fatalf("setting label top offset = %v, want 6", top)
	}
}

func TestSettingRowSwitchUsesTheSameTrailingValueSlotAsDropdown(t *testing.T) {
	row := SettingRow(SettingRowProps{Title: "Enable proxy", Width: 800, Kind: "bool"}).(woxwidget.Container)
	value := row.Child.(woxwidget.Flex).Children[1].(woxwidget.Align)
	if value.Width != woxcomponent.SettingsChoiceControlWidth || value.Horizontal != 1 || value.Vertical != 0.5 {
		t.Fatalf("switch slot = width %.0f alignment %.1f/%.1f, want dropdown-aligned %.0f/1/0.5", value.Width, value.Horizontal, value.Vertical, woxcomponent.SettingsChoiceControlWidth)
	}
}

func TestSettingRowButtonUsesDropdownChrome(t *testing.T) {
	row := SettingRow(SettingRowProps{
		ID: "ShowDisplay", Title: "Screen", Value: "Primary · 5120×2880", Width: 800, Kind: "button",
		Theme: woxcomponent.ControlTheme{Text: woxui.Color{R: 255, G: 255, B: 255, A: 255}},
	}).(woxwidget.Container)
	field := focusedControlGesture(row.Child.(woxwidget.Flex).Children[1]).Child.(woxwidget.Container)
	if field.Color.A != 0 || field.BorderWidth != 1 || field.BorderColor.A != 80 {
		t.Fatalf("screen chooser chrome = fill %d border %.0f alpha %d, want an outlined dropdown", field.Color.A, field.BorderWidth, field.BorderColor.A)
	}
}

func TestSettingRowDropdownUsesThemeTextColor(t *testing.T) {
	want := woxui.Color{R: 12, G: 34, B: 56, A: 255}
	row := SettingRow(SettingRowProps{
		ID: "LaunchMode", Title: "Launch mode", Value: "Continue", Width: 800,
		Theme: woxcomponent.ControlTheme{Text: want, TextSecondary: woxui.Color{R: 255, A: 255}},
	}).(woxwidget.Container)
	field := focusedControlGesture(row.Child.(woxwidget.Flex).Children[1].(woxwidget.Keyed).Child).Child.(woxwidget.Container)
	value := field.Child.(woxwidget.Flex).Children[0].(woxwidget.Expanded).Child.(woxwidget.Align).Child.(woxwidget.TextBlock)

	if value.Color != want {
		t.Fatalf("dropdown value color = %#v, want theme result title %#v", value.Color, want)
	}
	wantBorder := want
	wantBorder.A = 80
	if field.BorderColor != wantBorder {
		t.Fatalf("dropdown outline = %#v, want value text %#v", field.BorderColor, wantBorder)
	}
	if value.Height != 18 || value.LineHeight != 18 {
		t.Fatalf("dropdown value slot = height %v line height %v, want 18/18", value.Height, value.LineHeight)
	}
}

// TestSettingRowWrapsHelpWithoutOverlappingNextRow covers translated text at mixed display scales.
func TestSettingRowWrapsHelpWithoutOverlappingNextRow(t *testing.T) {
	for _, scale := range []float32{1, 1.5, 2} {
		for _, width := range []float32{520, 700} {
			host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
				return woxwidget.Flex{Axis: woxwidget.Vertical, Children: []woxwidget.Widget{
					woxwidget.Keyed{Key: "long", Child: SettingRow(SettingRowProps{ID: "long", Title: "Input method", Description: strings.Repeat("Long translated description ", 16), Width: width, Kind: "bool"})},
					woxwidget.Keyed{Key: "next", Child: SettingRow(SettingRowProps{ID: "next", Title: "Next", Width: width, Kind: "bool"})},
				}}
			})
			host.AttachServices(actionSearchHostServices{})
			host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: width, Height: 1000}, PixelSize: woxui.PixelSize{Width: int(width * scale), Height: int(1000 * scale)}, Scale: scale})
			first, ok := host.BoundsForKey("long")
			next, nextOK := host.BoundsForKey("next")
			if !ok || !nextOK || first.Height <= woxcomponent.SettingsRowHeight || next.Y < first.Y+first.Height {
				t.Fatalf("width %v scale %v: wrapped row %+v overlaps next row %+v or failed to grow", width, scale, first, next)
			}
			host.Dispose()
		}
	}
}

func TestSettingRowTextBlurReportsFocusLossOnlyWhileEditing(t *testing.T) {
	focused, blurred := 0, 0
	row := SettingRow(SettingRowProps{
		ID: "HttpProxyUrl", Title: "Proxy URL", Kind: "text", Focused: true, Editing: woxui.TextEditingState{Text: "sdfdf"},
		OnFocus: func() { focused++ }, OnBlur: func() { blurred++ },
	}).(woxwidget.Container)
	input := row.Child.(woxwidget.Flex).Children[1].(woxwidget.Stateful).Widget.(woxcomponent.TextFieldProps)
	input.OnFocusChange(true)
	input.OnFocusChange(false)
	if focused != 1 || blurred != 1 {
		t.Fatalf("focus=%d blur=%d, want 1 and 1", focused, blurred)
	}

	idle := SettingRow(SettingRowProps{
		ID: "HttpProxyUrl", Kind: "text", OnBlur: func() { blurred++ },
	}).(woxwidget.Container)
	idleInput := idle.Child.(woxwidget.Flex).Children[1].(woxwidget.Stateful).Widget.(woxcomponent.TextFieldProps)
	idleInput.OnFocusChange(false)
	if blurred != 1 {
		t.Fatalf("blur=%d, want an idle field to ignore focus loss", blurred)
	}
}

// TestSettingsScrollbarUsesRightGutter preserves content width across window sizes.
func TestSettingsScrollbarUsesRightGutter(t *testing.T) {
	for _, width := range []float32{600, 880, 1100} {
		page := SettingsPage(SettingsPageProps{Width: width, Height: 700}).(woxwidget.Container)
		scroll := page.Child.(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
		content := scroll.Content.(woxwidget.Container)
		if content.Width != width-80 || scroll.Width-content.Width != 32 || page.Padding.Left+scroll.Width != width-8 {
			t.Fatalf("width %v: content %v, scroll %v, padding %+v", width, content.Width, scroll.Width, page.Padding)
		}
	}
}

// TestSettingRestartActionAlignsWithSwitch covers long labels and mixed display scaling.
func TestSettingRestartActionAlignsWithSwitch(t *testing.T) {
	for _, scale := range []float32{1, 1.5, 2.5} {
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
			return SettingRow(SettingRowProps{
				ID: "rendering", Title: "Software rendering", Width: 520, Kind: "bool", OnTap: func() {},
				ControlAction: woxwidget.Keyed{Key: "restart", Child: woxcomponent.WoxButton(woxcomponent.ButtonProps{Label: "Перезапустить Wox", OnTap: func() {}})},
			})
		})
		host.AttachServices(actionSearchHostServices{})
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 520, Height: 200}, PixelSize: woxui.PixelSize{Width: int(520 * scale), Height: int(200 * scale)}, Scale: scale})
		button, ok := host.BoundsForKey("restart")
		toggle, toggleOK := host.BoundsForKey("setting-switch-rendering")
		if !ok || !toggleOK || button.X+button.Width > toggle.X || toggle.X+toggle.Width > 520 || math.Abs(float64(button.Y+button.Height/2-toggle.Y-toggle.Height/2)) > 1 {
			t.Fatalf("scale=%v: restart=%+v switch=%+v", scale, button, toggle)
		}
		host.Dispose()
	}
}

// Short rows use the same density rhythm for switches, choices and action-free headings.
func TestSettingsPageRowAndSectionDensity(t *testing.T) {
	for _, density := range []float32{0.9, 1, 1.1, 1.2} {
		theme := woxcomponent.ControlTheme{DensityScale: density}
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
			return woxwidget.Flex{Axis: woxwidget.Vertical, Children: []woxwidget.Widget{
				woxwidget.Keyed{Key: "header", Child: woxcomponent.WoxSectionHeader(woxcomponent.SectionHeaderProps{Label: "启动", Width: 700, Theme: theme})},
				woxwidget.Keyed{Key: "switch", Child: SettingRow(SettingRowProps{ID: "auto", Title: "Autostart", Description: "Start at login", Kind: "bool", Width: 700, Theme: theme})},
				woxwidget.Keyed{Key: "choice", Child: SettingRow(SettingRowProps{ID: "mode", Title: "Launch mode", Width: 700, Theme: theme})},
			}}
		})
		host.AttachServices(actionSearchHostServices{})
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 700, Height: 300}, PixelSize: woxui.PixelSize{Width: 1400, Height: 600}, Scale: 2})
		for key, want := range map[woxwidget.Key]float32{"header": 1 + theme.Scaled(36), "switch": theme.Scaled(56), "choice": theme.Scaled(56)} {
			if bounds, ok := host.BoundsForKey(key); !ok || bounds.Height != want {
				t.Fatalf("density %v: %s bounds %+v, want height %v", density, key, bounds, want)
			}
		}
		host.Dispose()
	}
}

// TestSettingsRoutesSharePageFrame guards against per-route padding and scrollbar calculations.
func TestSettingsRoutesSharePageFrame(t *testing.T) {
	const width, height = 956, 760
	for _, density := range []float32{0.9, 1, 1.1, 1.2} {
		theme := woxcomponent.ControlTheme{DensityScale: density}
		pages := map[string]woxwidget.Widget{
			"ai":        AISettingsView(AISettingsProps{Width: width, Height: height, Theme: theme}),
			"data":      DataSettingsView(DataSettingsProps{Width: width, Height: height, Theme: theme}),
			"cloud":     CloudSettingsPage(CloudSettingsPageProps{Width: width, Height: height, Theme: theme, Account: CloudAccountProps{LoggedIn: true}}),
			"privacy":   PrivacySettingsView(PrivacySettingsProps{Width: width, Height: height, Theme: theme}),
			"runtime":   RuntimeSettingsView(RuntimeSettingsProps{Width: width, Height: height, Theme: theme}),
			"processes": PluginProcessesView(PluginProcessesProps{Width: width, Height: height, Theme: theme}),
			"usage":     UsageSettingsView(UsageSettingsProps{Width: width, Height: height, Theme: theme}),
			"about":     AboutSettingsView(AboutSettingsProps{Width: width, Height: height, Theme: theme}),
		}
		for name, root := range pages {
			page := root.(woxwidget.Container)
			scroll := page.Child.(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
			content := scroll.Content.(woxwidget.Container)
			if page.Padding != (woxwidget.Insets{Left: 40, Top: 34, Right: 8, Bottom: 24}) || scroll.Height != height-58 || scroll.Width != width-48 || content.Width != width-80 {
				t.Errorf("%s density %v: padding %+v, viewport %vx%v, content width %v", name, density, page.Padding, scroll.Width, scroll.Height, content.Width)
			}
		}
	}
}

// TestSettingsTableSpacing measures actual table positions, including wrapped help and the search target wrapper.
func TestSettingsTableSpacing(t *testing.T) {
	for _, density := range []float32{0.9, 1, 1.1, 1.2} {
		theme := woxcomponent.ControlTheme{DensityScale: density}
		for _, scale := range []float32{1, 1.5, 2} {
			table := func(id string, index int) AISettingsTable {
				return AISettingsTable{Index: index, Field: FormTableFieldProps{
					ID: id, Width: 620, Theme: theme, Title: "Tools", Description: "First line\nSecond line\nThird line", InlineTitle: true, ReadOnly: true,
					Columns: []FormTableColumn{{Label: "Name"}}, Rows: []FormTableRow{{Cells: []FormTableCell{{}}}},
				}}
			}
			host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
				return AISettingsView(AISettingsProps{Width: 700, Height: 800, Theme: theme, Title: "AI", Description: "First line\nSecond line", Selected: 1, Tables: []AISettingsTable{table("first", 0), table("second", 1)}})
			})
			host.AttachServices(actionSearchHostServices{})
			host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 700, Height: 800}, PixelSize: woxui.PixelSize{Width: int(700 * scale), Height: int(800 * scale)}, Scale: scale})
			first, ok := host.BoundsForKey("ai-settings-table-0")
			body, bodyOK := host.BoundsForKey("first-columns-body")
			second, secondOK := host.BoundsForKey("ai-settings-table-1")
			host.Dispose()
			minHeader := theme.Scaled(26) + theme.Scaled(4) + 2*theme.Scaled(18) + theme.Scaled(24)
			minTableHeader := theme.Scaled(20) + theme.Scaled(4) + 3*theme.Scaled(16) + theme.Scaled(8)
			if !ok || !bodyOK || !secondOK || first.Y < 34+minHeader || body.Y-first.Y < minTableHeader+newTableSurfaceStyle(theme).headerHeight || second.Y-body.Y-body.Height != theme.Scaled(20) {
				t.Errorf("density %v scale %v: first %+v body %+v second %+v", density, scale, first, body, second)
			}
		}
	}
}

// TestCatalogSearchSpacing ensures both lists leave exactly the room occupied by the search field and gap.
func TestCatalogSearchSpacing(t *testing.T) {
	for _, density := range []float32{0.9, 1, 1.1, 1.2} {
		theme := woxcomponent.ControlTheme{DensityScale: density}
		const height = 720
		lists := []woxwidget.Flex{
			PluginList(PluginListProps{Width: 300, Height: height, Theme: theme, Entries: []PluginListEntry{{}}}).(woxwidget.Container).Child.(woxwidget.Flex),
			themeList(ThemeSettingsProps{Mode: "store", Theme: theme, Items: []ThemeCatalogItem{{ID: "theme"}}}, 300, height).(woxwidget.Flex),
			themeList(ThemeSettingsProps{Mode: "installed", Theme: theme, Items: []ThemeCatalogItem{{ID: "theme"}}, OnCreateAuto: func() {}}, 300, height).(woxwidget.Flex),
		}
		for _, list := range lists {
			scroll := list.Children[1].(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
			if list.Gap != theme.Scaled(20) || scroll.Height+list.Gap+woxcomponent.SettingsSearchHeight != height {
				t.Errorf("%s density %v: gap %v viewport %v", scroll.Key, density, list.Gap, scroll.Height)
			}
		}
	}
}
