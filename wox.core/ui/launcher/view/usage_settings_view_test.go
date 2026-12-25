package view

import (
	"testing"
	"time"

	"wox/common/icons"
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

func chineseUsageHeaderProps() UsageSettingsProps {
	return UsageSettingsProps{
		Title: "使用情况",
		Periods: []UsagePeriod{
			{ID: "7d", Label: "最近 7 天"},
			{ID: "30d", Label: "最近 30 天"},
			{ID: "365d", Label: "最近一年"},
			{ID: "all", Label: "自安装以来"},
		},
	}
}

// Check the mounted controls rather than assuming a fixed header or button height.
func TestUsageSummaryHeaderLayout(t *testing.T) {
	for _, density := range []float32{0.9, 1, 1.1, 1.2} {
		for _, dpi := range []float32{1, 1.5, 2} {
			for _, width := range []float32{956, 490, 380} {
				props := chineseUsageHeaderProps()
				props.Theme.DensityScale = density
				props.Width, props.Height = width, 760
				props.ActivityTitle, props.HeatmapLess, props.HeatmapMore = "Wox 打开", "少", "多"
				props.Days = []UsageDay{{Date: "2025-12-31"}, {Date: "2026-01-01", Count: 12}}
				props.TopAppsTitle, props.TopPluginsTitle = "常用应用", "常用插件"
				props.TopApps = []UsageRankingItem{{Name: "Microsoft Remote Desktop", Count: 123456}}
				props.TopPlugins = []UsageRankingItem{{Name: "系统插件指示器", Count: 88}}
				props.KPIs = []UsageKPI{{Label: "Wox 打开次数", Value: 1756, Primary: true}, {Label: "应用启动", Value: 39}, {Label: "使用的应用", Value: 16}, {Label: "操作", Value: 1241}}
				host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return UsageSettingsView(props) })
				host.AttachServices(actionSearchHostServices{})
				if err := host.SetRepaintDebugMode(woxwidget.RepaintDebugCounts); err != nil {
					t.Fatal(err)
				}
				host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: width, Height: 760}, PixelSize: woxui.PixelSize{Width: int(width * dpi), Height: int(760 * dpi)}, Scale: dpi})
				_, hasShare := host.BoundsForKey("usage-share-x")
				first, firstOK := host.BoundsForKey("usage-period-7d")
				last, lastOK := host.BoundsForKey("usage-period-all")
				diagnostics := host.Snapshot().Diagnostics
				host.Dispose()
				if hasShare || len(diagnostics) > 0 || !firstOK || !lastOK || last.X+last.Width > width-woxcomponent.SettingsPageHorizontalInset {
					t.Fatalf("width %g density %g DPI %g: share %v first %+v last %+v diagnostics %v", width, density, dpi, hasShare, first, last, diagnostics)
				}
				if first.Height != props.Theme.Scaled(woxcomponent.SettingsControlHeight) || last.Height != first.Height {
					t.Fatalf("density %g filter heights %g/%g", density, first.Height, last.Height)
				}
				if width == 956 && (first.Y != woxcomponent.SettingsPageTopInset+props.Theme.Scaled(3) || last.Y != first.Y || first.X+last.X+last.Width != width) {
					t.Fatalf("expected centered filter on title row: %+v %+v", first, last)
				}
				if width == 380 && first.Y < woxcomponent.SettingsPageTopInset+props.Theme.Scaled(28) {
					t.Fatalf("expected filter below title at width %g: %+v", width, first)
				}
			}
		}
	}
}

func TestUsagePeriodSelectorKeepsUnselectedOptionInteractive(t *testing.T) {
	theme := woxcomponent.ControlTheme{TextSecondary: woxui.Color{R: 220, G: 230, B: 240, A: 255}}
	selector := usagePeriodSelector(UsageSettingsProps{
		Theme:   theme,
		Periods: []UsagePeriod{{ID: "7d", Label: "最近 7 天", Selected: false, OnSelect: func() {}}, {ID: "30d", Label: "最近 30 天", Selected: true}},
	}, 500, nil)
	row := selector.Child.(woxwidget.Wrap)
	button := row.Children[0].(woxwidget.Semantics)
	gesture := focusedControlGesture(button)
	if button.Disabled || gesture.OnHoverAt == nil || gesture.OnTap == nil {
		t.Fatal("unselected usage period should remain interactive")
	}
}

// Both lists must reserve the same space for real icons and unavailable historical entries.
func TestUsageRankingRowCentersNameAndIcon(t *testing.T) {
	for _, fallback := range []string{icons.UsageApps, icons.UsageExtension} {
		for _, source := range []*woxui.Image{nil, {}} {
			item := UsageRankingItem{Name: "Wox", Count: 12345, Icon: source}
			row := usageRankingRow(0, item, fallback, woxcomponent.ControlTheme{}).(woxwidget.Align)
			content := row.Child.(woxwidget.Flex)
			icon := content.Children[1].(woxwidget.Image)
			name := content.Children[2].(woxwidget.Expanded).Child.(woxwidget.Stateful).Widget.(woxcomponent.TooltipProps)
			if row.Vertical != 0.5 || content.CrossAxisAlignment != woxwidget.CrossAxisCenter || icon.Source == nil || (source != nil && icon.Source != source) || icon.Height != UsageRankingIconSize || icon.Width != icon.Height {
				t.Fatalf("unexpected %s icon or alignment: %+v", fallback, icon)
			}
			if !name.OnlyWhenTruncated || name.Message != item.Name || content.Children[0].(woxwidget.TextBlock).Value != "1" || content.Children[3].(woxwidget.Text).Value != "12,345" {
				t.Fatalf("unexpected ranking fields: %+v", content.Children)
			}
		}
	}
}

// Verify that the primary count is the only emphasized value, including in stacked layouts.
func TestUsageSummaryHierarchy(t *testing.T) {
	props := UsageSettingsProps{Theme: woxcomponent.ControlTheme{Text: woxui.Color{R: 255}, TextSecondary: woxui.Color{R: 150}},
		KPIs: []UsageKPI{{Value: 1234567, Primary: true}, {Value: 39}, {Value: 16}, {Value: 1241}}}
	for width, columns := range map[float32]int{876: 4, 500: 2, 260: 1} {
		grid := usageKPIGrid(props, width).(woxwidget.TextLayoutBuilder).Build(woxui.Size{}, actionSearchHostServices{}).(woxwidget.Grid)
		primary := grid.Children[0].(woxwidget.Flex).Children[1].(woxwidget.Text)
		if grid.Columns != columns || primary.Value != "1,234,567" || primary.Color != props.Theme.Text {
			t.Fatalf("width %g columns %d primary %+v", width, grid.Columns, primary)
		}
		for _, child := range grid.Children[1:] {
			count := child.(woxwidget.Flex).Children[1].(woxwidget.Text)
			if count.Style.Size >= primary.Style.Size || count.Color != props.Theme.TextSecondary {
				t.Fatalf("competing count %+v", count)
			}
		}
	}
}

// A rolling year can start in the last week of December or exactly on the first of a month.
func TestUsageHeatmapMonthLabels(t *testing.T) {
	for _, startDay := range []int{1, 25, 31} {
		props := UsageSettingsProps{MonthLabels: []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}}
		start := time.Date(2023, 12, startDay, 0, 0, 0, 0, time.UTC)
		end := start.AddDate(1, 0, 0)
		for day := start; !day.After(end); day = day.AddDate(0, 0, 1) {
			props.Days = append(props.Days, UsageDay{Date: day.Format(time.DateOnly)})
		}
		for width, interval := range map[float32]int{836: 1, 260: 2} {
			chart := usageHeatmap(props, width).(woxwidget.Flex)
			labels := chart.Children[0].(woxwidget.TextLayoutBuilder).Build(woxui.Size{}, actionSearchHostServices{}).(woxwidget.Stack)
			if len(labels.Children) != 12/interval {
				t.Fatalf("start %s: got %d months", start, len(labels.Children))
			}
			right := float32(0)
			for i, child := range labels.Children {
				label := child.Child.(woxwidget.Text)
				if child.Left < right || label.Value != props.MonthLabels[i*interval] {
					t.Fatalf("start %s width %g: label %s at %g after %g", start, width, label.Value, child.Left, right)
				}
				right = child.Left + usageTextWidth(actionSearchHostServices{}, label.Value, label.Style)
			}
			if right > width || labels.Width > width+0.01 {
				t.Fatalf("labels exceed %g: %g / %g", width, right, labels.Width)
			}
		}
	}
}

func TestUsageSettingsViewUsesSharedPageWithScrollbar(t *testing.T) {
	page := UsageSettingsView(UsageSettingsProps{Width: 800, Height: 600})
	container := page.(woxwidget.Container)
	if container.Padding.Left != 40 || container.Padding.Right != 8 {
		t.Fatalf("usage page horizontal insets = %.0f/%.0f, want 40/8", container.Padding.Left, container.Padding.Right)
	}
	scroll, ok := container.Child.(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
	if !ok || scroll.HideScrollbar || scroll.Key != "usage-page-scroll" {
		t.Fatalf("usage page scroll = %#v, want the shared settings page ScrollView with the shared fading scrollbar", container.Child)
	}
}
