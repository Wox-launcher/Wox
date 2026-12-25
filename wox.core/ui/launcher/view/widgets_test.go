package view

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"wox/common/icons"
	widgetmodel "wox/common/widget"
	"wox/i18n"
	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/ui/widgetview"
	"wox/ui/woxview"

	"github.com/stretchr/testify/require"
)

// A cached metric displays the age of the source update, independently of the snapshot delivery.
func TestWidgetMetricUpdateAge(t *testing.T) {
	langs := i18n.GetI18nManager()
	previous := langs.GetCurrentLangCode()
	require.NoError(t, langs.UpdateLang(t.Context(), i18n.LangCodeZhCn))
	t.Cleanup(func() { require.NoError(t, langs.UpdateLang(context.Background(), previous)) })
	now := time.Now()
	for _, tc := range []struct {
		age   time.Duration
		label string
		next  time.Duration
	}{
		{45 * time.Second, "刚刚", 15 * time.Second},
		{5*time.Minute + 30*time.Second, "5 分钟前", 30 * time.Second},
		{2*time.Hour + 20*time.Minute, "2 小时前", 40 * time.Minute},
		{49 * time.Hour, "2 天前", 23 * time.Hour},
	} {
		t.Run(tc.label, func(t *testing.T) {
			s := &widgetmodel.Snapshot{InstanceId: "rates", UpdatedAtMs: now.Add(-tc.age).UnixMilli(), Stats: []widgetmodel.Metric{{Label: "USD/CNY", Value: "6.67"}}}
			p := WidgetCardProps{Instance: widgetmodel.Instance{Id: s.InstanceId, UpdatedAt: now, Snapshot: s},
				Declaration: widgetmodel.Declaration{Name: "常用汇率", Template: widgetmodel.Stats}, Width: 180, Height: 68,
				Pages: widgetview.Paginate(widgetmodel.Stats, s, 3, 0)}
			host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetCard(p) })
			defer host.Dispose()
			host.AttachServices(actionSearchHostServices{})
			frame := ui.FrameInfo{Size: ui.Size{Width: 180, Height: 68}, PixelSize: ui.PixelSize{Width: 360, Height: 136}, Scale: 2}
			matches := func(n ui.AccessibilityNode) bool { return n.Role == ui.AccessibilityRoleText && n.Label == tc.label }
			host.Frame(&ui.DisplayList{}, frame)
			require.Empty(t, host.Snapshot().Diagnostics)
			require.True(t, slices.ContainsFunc(host.Snapshot().Tree.Nodes, matches))
			require.True(t, slices.ContainsFunc(host.Snapshot().Tree.Nodes, func(n ui.AccessibilityNode) bool {
				return matches(n) && n.Description == tc.label+"更新（"+now.Add(-tc.age).Format(time.DateTime)+"）"
			}))
			require.Equal(t, tc.next, nextWidgetAgeChange(tc.age))
			s.UpdatedAtMs = 0
			host.Frame(&ui.DisplayList{}, frame)
			require.False(t, slices.ContainsFunc(host.Snapshot().Tree.Nodes, matches))
			_, found := host.BoundsForKey("widget-rates-updated/trigger")
			require.False(t, found)
		})
	}
}

// Result snapshots retain their relative wording even when widget headings use compact units.
func TestSnapshotAgeTextEnglish(t *testing.T) {
	langs := i18n.GetI18nManager()
	previous := langs.GetCurrentLangCode()
	require.NoError(t, langs.UpdateLang(t.Context(), i18n.LangCodeEnUs))
	t.Cleanup(func() { require.NoError(t, langs.UpdateLang(context.Background(), previous)) })
	require.Equal(t, "just now", snapshotAgeText(0))
	require.Equal(t, "7 min ago", snapshotAgeText(7*time.Minute))
}

// The age hint follows refreshed data and leaves card selection and previews intact.
func TestWidgetGaugeAgeTooltip(t *testing.T) {
	langs := i18n.GetI18nManager()
	previous := langs.GetCurrentLangCode()
	require.NoError(t, langs.UpdateLang(t.Context(), i18n.LangCodeEnUs))
	t.Cleanup(func() { require.NoError(t, langs.UpdateLang(context.Background(), previous)) })
	synctest.Test(t, func(t *testing.T) {
		updated := time.Now().Add(-7 * time.Minute)
		s := &widgetmodel.Snapshot{InstanceId: "usage", UpdatedAtMs: updated.UnixMilli(), Gauges: []widgetmodel.Metric{{Label: "Week", Value: "87%"}}}
		selected := false
		p := WidgetCardProps{Instance: widgetmodel.Instance{Id: s.InstanceId, Snapshot: s}, Declaration: widgetmodel.Declaration{Name: "Usage", Template: widgetmodel.Gauges},
			Width: 160, Height: 68, Pages: widgetview.Paginate(widgetmodel.Gauges, s, 3, 0), OnSelect: func() { selected = true }}
		host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetCard(p) })
		defer host.Dispose()
		host.AttachServices(actionSearchHostServices{})
		render := func() {
			host.Frame(&ui.DisplayList{}, ui.FrameInfo{Size: ui.Size{Width: 400, Height: 200}, PixelSize: ui.PixelSize{Width: 600, Height: 300}, Scale: 1.5})
		}
		render()
		const trigger = "widget-usage-updated/trigger"
		bounds, ok := host.BoundsForKey(trigger)
		require.True(t, ok)
		require.Equal(t, float32(widgetCardHeaderHeight), bounds.Height)
		pos := ui.Point{X: bounds.X + bounds.Width - 1, Y: bounds.Y + 1}
		host.Pointer(ui.PointerEvent{Kind: ui.PointerMove, Position: pos})
		require.False(t, host.HasOverlay())
		time.Sleep(widgetHoverTooltipDelay)
		checkHint := func(relative string) {
			t.Helper()
			render()
			render()
			require.False(t, host.HasInteractiveOverlay())
			require.True(t, slices.ContainsFunc(host.Snapshot().Tree.Nodes, func(n ui.AccessibilityNode) bool {
				return n.AutomationID == "widget-usage-updated/hint" && n.Label == "Last updated "+relative+" ("+updated.Format(time.DateTime)+")"
			}))
		}
		checkHint("7 minutes ago")
		updated = time.Now()
		s.UpdatedAtMs = updated.UnixMilli()
		checkHint("just now")
		host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: pos})
		host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: pos})
		require.True(t, selected)
		p.Preview = true
		render()
		_, ok = host.BoundsForKey(trigger)
		require.False(t, ok)
	})
}

func TestWidgetStatsMetricAccessories(t *testing.T) {
	metrics := []widgetmodel.Metric{{
		Id:          "yesterday-dau",
		Label:       "Yesterday DAU",
		Value:       "922",
		Accessories: []widgetmodel.TextSpan{{Text: "+9.1%", Tone: widgetmodel.Positive}},
	}}
	p := WidgetCardProps{
		Declaration: widgetmodel.Declaration{Template: widgetmodel.Stats},
		Theme: component.ControlTheme{
			Text:          ui.Color{R: 255, G: 255, B: 255, A: 255},
			TextSecondary: ui.Color{R: 160, G: 160, B: 160, A: 255},
			Success:       ui.Color{G: 220, A: 255},
		},
	}
	const width, height = 180, 44
	body, readings := widgetMetrics(p, metrics, width, height)
	require.Contains(t, readings, "+9.1%")
	host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return body })
	defer host.Dispose()
	host.AttachServices(actionSearchHostServices{})
	dl := &ui.DisplayList{}
	host.Frame(dl, ui.FrameInfo{Size: ui.Size{Width: width, Height: height}, PixelSize: ui.PixelSize{Width: width, Height: height}, Scale: 1})
	require.Empty(t, host.Snapshot().Diagnostics)
	renderer, err := ui.NewSoftwareRenderer(width, height)
	require.NoError(t, err)
	require.NoError(t, renderer.Render(dl))
	pixels := renderer.RGBA()
	hasGreen := false
	for y := range height {
		for x := range width {
			c := pixels.RGBAAt(x, y)
			if c.G > 150 && c.R < 80 {
				hasGreen = true
				break
			}
		}
		if hasGreen {
			break
		}
	}
	require.True(t, hasGreen, "expected positive accessory to paint green pixels")
}

// Each ring ends its column, with a wider gutter when neighboring readings have room.
func TestWidgetGaugeGrouping(t *testing.T) {
	metrics := []widgetmodel.Metric{{Label: "Week · Gemini", Value: "52.8%"}, {Label: "5H", Value: "75.3%"}, {Label: "Week · Claude", Value: "100%"}}
	full := 1.0
	for i := range metrics {
		metrics[i].Fraction = &full
		metrics[i].Color.Value = "#00ff00"
	}
	p := WidgetCardProps{Declaration: widgetmodel.Declaration{Template: widgetmodel.Gauges},
		Theme: component.ControlTheme{Text: ui.Color{R: 255, A: 255}, TextSecondary: ui.Color{R: 255, A: 255}}}
	const height = 38
	for _, tc := range []struct{ width, count, gap int }{{360, 3, 16}, {480, 3, 48}, {362, 2, 56}, {190, 2, 16}, {160, 1, 0}} {
		body, _ := widgetMetrics(p, metrics[:tc.count], float32(tc.width), height)
		host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return body })
		host.AttachServices(actionSearchHostServices{})
		dl := &ui.DisplayList{}
		host.Frame(dl, ui.FrameInfo{Size: ui.Size{Width: float32(tc.width), Height: height}, PixelSize: ui.PixelSize{Width: tc.width, Height: height}, Scale: 1})
		require.Empty(t, host.Snapshot().Diagnostics)
		require.Equal(t, tc.count, dl.ImageDrawCount())
		host.Dispose()
		renderer, err := ui.NewSoftwareRenderer(tc.width, height)
		require.NoError(t, err)
		require.NoError(t, renderer.Render(dl))
		pixels := renderer.RGBA()
		cellWidth := float32(tc.width-(tc.count-1)*tc.gap) / float32(tc.count)
		previousRingEnd := -1
		for i := range tc.count {
			start, end := i*tc.width/tc.count, (i+1)*tc.width/tc.count
			textStart, textEnd, ringStart, ringEnd := end, -1, end, -1
			for x := start; x < end; x++ {
				for y := range height {
					if pixels.RGBAAt(x, y).R > 128 {
						textStart, textEnd = min(textStart, x), max(textEnd, x)
						break
					}
				}
				if pixels.RGBAAt(x, height/2).G > 128 {
					ringStart, ringEnd = min(ringStart, x), max(ringEnd, x)
				}
			}
			require.Less(t, textStart, textEnd)
			require.Less(t, textEnd, ringStart)
			require.Less(t, ringStart, ringEnd)
			// The ring SVG leaves a small transparent inset inside its layout bounds.
			cellRight := float32(i+1)*cellWidth + float32(i*tc.gap)
			require.InDelta(t, cellRight, ringEnd+1, 3)
			if i > 0 {
				require.GreaterOrEqual(t, textStart-previousRingEnd-1, tc.gap)
			}
			previousRingEnd = ringEnd
		}
	}
}

// Both surfaces use card-specific chrome, while pointer and keyboard selection follow the results.
func TestWidgetCardThemeStates(t *testing.T) {
	props := WidgetCardProps{Width: 180, Height: 68,
		Background: ui.Color{R: 77, A: 64}, Border: ui.Color{},
		HoverBackground: ui.Color{G: 44, A: 32},
		Theme:           component.ControlTheme{Surface: ui.Color{B: 99, A: 255}, Border: ui.Color{A: 255}, SelectionBackground: ui.Color{B: 88, A: 192}},
	}
	for _, tc := range []struct {
		name                       string
		preview, hovered, selected bool
		want                       ui.Color
	}{
		{"launcher", false, false, false, props.Background},
		{"layout preview", true, false, false, props.Background},
		{"hover", false, true, false, props.HoverBackground},
		{"selection wins over hover", false, true, true, props.Theme.SelectionBackground},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := props
			p.Preview, p.Hovered, p.Selected = tc.preview, tc.hovered, tc.selected
			child := WidgetCard(p).(widget.Semantics).Child
			if !p.Preview {
				child = child.(widget.Gesture).Child
			}
			body := child.(widget.Container)
			require.Equal(t, tc.want, body.Color)
			require.Equal(t, props.Border, body.BorderColor)
		})
	}
}

// Track hover must stand out against the already-hovered card in either appearance.
func TestMediaWidgetTrackHover(t *testing.T) {
	for _, tc := range []struct {
		name             string
		background, text uint8
	}{{"dark", 44, 244}, {"light", 234, 28}} {
		t.Run(tc.name, func(t *testing.T) {
			gray := func(v uint8) ui.Color { return ui.Color{R: v, G: v, B: v, A: 255} }
			snapshot := &widgetmodel.Snapshot{InstanceId: "music",
				Media:   &widgetmodel.MediaData{PreviousActionId: "prev", NextActionId: "next", PlayPauseActionId: "toggle"},
				Actions: []widgetmodel.Action{{Id: "prev", Title: "Previous"}, {Id: "next", Title: "Next"}, {Id: "toggle", Title: "Play"}}}
			p := WidgetCardProps{Instance: widgetmodel.Instance{Id: "music", Snapshot: snapshot}, Declaration: widgetmodel.Declaration{Template: widgetmodel.Media},
				Width: 260, Height: 84, Hovered: true, HoverBackground: gray(tc.background),
				Theme: component.ControlTheme{Text: gray(tc.text), TextSecondary: gray(140), Background: gray(tc.background)}}
			host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetCard(p) })
			defer host.Dispose()
			host.AttachServices(actionSearchHostServices{})
			frame := ui.FrameInfo{Size: ui.Size{Width: p.Width, Height: p.Height}, PixelSize: ui.PixelSize{Width: 260, Height: 84}, Scale: 1}
			renderer, err := ui.NewSoftwareRenderer(260, 84)
			require.NoError(t, err)
			render := func() *image.RGBA {
				list := &ui.DisplayList{}
				host.Frame(list, frame)
				require.NoError(t, renderer.Render(list))
				return renderer.RGBA()
			}
			idle := render()
			for _, id := range []string{"prev", "next"} {
				bounds, ok := host.BoundsForKey(widget.Key("widget-music-" + id))
				require.True(t, ok)
				center := ui.Point{X: bounds.X + bounds.Width/2, Y: bounds.Y + bounds.Height/2}
				// Sample inside the circle but outside the transport glyph.
				x, y := int(center.X), int(bounds.Y+2)
				host.Pointer(ui.PointerEvent{Kind: ui.PointerMove, Position: center})
				active := render().RGBAAt(x, y).R
				base := idle.RGBAAt(x, y).R
				require.Greater(t, int(max(active, base))-int(min(active, base)), 40, id)
				host.Pointer(ui.PointerEvent{Kind: ui.PointerMove, Position: ui.Point{X: 20, Y: 20}})
				require.Equal(t, base, render().RGBAAt(x, y).R, id)
			}
		})
	}
}

// Check the painted icon and label against the hint's frame at different interface sizes.
func TestWidgetDragHintCentersContent(t *testing.T) {
	for _, tc := range []struct {
		label, glyph string
		density      float32
	}{{"Release to remove", icons.ActionDelete, 1}, {"松开以移除小组件", icons.ActionDelete, 0.9}, {"Stock chart", icons.ControlAdd, 1.2}} {
		t.Run(tc.label, func(t *testing.T) {
			theme := component.ControlTheme{DensityScale: tc.density, Text: ui.Color{G: 255, A: 255}}
			width, height := theme.Scaled(164), theme.Scaled(component.SettingsControlHeight)
			host := widget.NewHost(func(ui.FrameInfo) widget.Widget {
				return widgetDragHint(theme, width, height, tc.label, tc.glyph, ui.Color{R: 255, A: 255})
			})
			defer host.Dispose()
			host.AttachServices(actionSearchHostServices{})
			frame := ui.FrameInfo{Size: ui.Size{Width: width, Height: height}, PixelSize: ui.PixelSize{Width: int(width + .5), Height: int(height + .5)}, Scale: 1}
			list := &ui.DisplayList{}
			host.Frame(list, frame)
			renderer, err := ui.NewSoftwareRenderer(frame.PixelSize.Width, frame.PixelSize.Height)
			require.NoError(t, err)
			require.NoError(t, renderer.Render(list))
			pixels := renderer.RGBA()
			var icon, label image.Rectangle
			for y := 2; y < pixels.Bounds().Dy()-2; y++ {
				for x := int(theme.Scaled(8)); x < int(width-theme.Scaled(8)); x++ {
					pixel := pixels.RGBAAt(x, y)
					if pixel.R > 128 {
						icon = icon.Union(image.Rect(x, y, x+1, y+1))
					}
					if pixel.G > 128 {
						label = label.Union(image.Rect(x, y, x+1, y+1))
					}
				}
			}
			for _, bounds := range []image.Rectangle{icon, label} {
				require.False(t, bounds.Empty())
				require.InDelta(t, height/2, float32(bounds.Min.Y+bounds.Max.Y)/2, 1)
			}
		})
	}
}

// The editor follows the preview page, including when a refresh removes the page being edited.
func TestWidgetManagerSelectedHeading(t *testing.T) {
	chart := widgetmodel.Chart{Type: widgetmodel.BarChart, Props: json.RawMessage(`{"values":[1]}`)}
	snapshot := &widgetmodel.Snapshot{InstanceId: "stock", ChartPages: []widgetmodel.ChartPage{
		{Title: "BTC", TitleIcon: "bitcoin", Chart: chart}, {Title: "TSLA", TitleIcon: "tesla", Chart: chart},
	}}
	artwork, err := ui.NewImage(image.NewRGBA(image.Rect(0, 0, 1, 1)))
	require.NoError(t, err)
	instance := widgetmodel.Instance{Id: snapshot.InstanceId, Width: 12, Snapshot: snapshot}
	for _, density := range []float32{0.9, 1, 1.1, 1.2} {
		theme := component.ControlTheme{DensityScale: density}
		var icon string
		card := WidgetCardProps{Instance: instance, Theme: theme, Preview: true, PageLabel: "Page %d of %d",
			Declaration: widgetmodel.Declaration{Template: widgetmodel.Charts, Name: "Stock chart"},
			Image:       func(src string, _ float32) *ui.Image { icon = src; return artwork },
		}
		p := WidgetManagerProps{Width: 440, Height: 720, Theme: theme, SettingsLabel: "Widget Settings", Fields: []widget.Widget{widget.Container{Height: 56}},
			Back: "Back", Remove: "Remove", SearchLabel: "Search", DesktopEnableLabel: "Enable",
			Row:    widgetmodel.Layout{Instances: []widgetmodel.Instance{instance}},
			Pinned: []WidgetManagerEntry{{ID: "slot-stock", InstanceID: instance.Id, Name: "Stock chart", Card: card}},
		}
		host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetManagerPage(p) })
		host.AttachServices(actionSearchHostServices{})
		check := func(name string) {
			t.Helper()
			host.Frame(&ui.DisplayList{}, ui.FrameInfo{Size: ui.Size{Width: p.Width, Height: p.Height}, Scale: 1.5, PixelSize: ui.PixelSize{Width: 660, Height: 1080}})
			require.Empty(t, host.Snapshot().Diagnostics)
			group, ok := findAccessibilityNode(host.Snapshot().Tree, "widget-instance-settings")
			require.True(t, ok)
			require.Equal(t, name, group.Description)
			label, ok := host.BoundsForKey("widget-instance-name/trigger")
			require.True(t, ok)
			require.Greater(t, label.Width, float32(0))
			require.LessOrEqual(t, label.X+label.Width, group.Bounds.X+group.Bounds.Width+0.01)
		}
		check("BTC")
		require.Equal(t, "bitcoin", icon)
		dot, ok := host.BoundsForKey("widget-page-stock-2")
		require.True(t, ok)
		point := ui.Point{X: dot.X + dot.Width/2, Y: dot.Y + dot.Height/2}
		host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: point})
		host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: point})
		check("TSLA")
		require.Equal(t, "tesla", icon)
		updated := *snapshot
		updated.ChartPages = updated.ChartPages[:1]
		p.Pinned[0].Card.Instance.Snapshot = &updated
		check("BTC")
		p.Pinned[0].Card.Instance.Snapshot = &widgetmodel.Snapshot{InstanceId: instance.Id, Title: "Enter stock codes"}
		check("Stock chart")
		p.Pinned[0].Card.Instance.Snapshot = nil
		check("Stock chart")
		p.DesktopMode = true
		p.DesktopItems = []WidgetManagerDesktopItem{{Name: "World clock", Selected: true, ID: "clock", DuplicateTip: "Duplicate", RemoveTip: "Remove"}}
		check("World clock")
		host.Dispose()
	}
}

// The catalog reflows by logical width and keeps the thumbnail and add button aligned.
func TestWidgetCatalogColumns(t *testing.T) {
	for _, tc := range []struct {
		width, scale, density float32
		twoColumns            bool
	}{{440, 1, 1, false}, {440, 2, 1, false}, {800, 1.5, 1, true}, {800, 2, 1.2, false}} {
		theme := component.ControlTheme{DensityScale: tc.density}
		added := 0
		p := WidgetManagerProps{Width: tc.width, Height: 680, Theme: theme, Back: "Back", Add: "Add widget", SearchLabel: "Search widgets", Available: []WidgetManagerEntry{
			{ID: "first", Name: "Now playing · 正在播放的歌曲和专辑", Provider: "Media Player", Description: "Control playback", AddedCount: 1, Activate: func() { added++ }, Card: WidgetCardProps{Declaration: widgetmodel.Declaration{Template: widgetmodel.Media}}},
			{ID: "second", Name: "Memory", Provider: "System Glance", Description: "Live memory usage", Card: WidgetCardProps{Declaration: widgetmodel.Declaration{Template: widgetmodel.Stats}}},
			{ID: "third", Name: "Recent Notes", Provider: "Notes", Description: "Quickly reopen notes", Card: WidgetCardProps{Declaration: widgetmodel.Declaration{Template: widgetmodel.List}}},
		}}
		host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetManagerPage(p) })
		host.AttachServices(actionSearchHostServices{})
		frame := ui.FrameInfo{Size: ui.Size{Width: p.Width, Height: p.Height}, Scale: tc.scale,
			PixelSize: ui.PixelSize{Width: int(p.Width * tc.scale), Height: int(p.Height * tc.scale)}}
		host.Frame(&ui.DisplayList{}, frame)
		require.Empty(t, host.Snapshot().Diagnostics)
		first, ok := host.BoundsForKey("first/card")
		require.True(t, ok)
		second, ok := host.BoundsForKey("second/card")
		require.True(t, ok)
		heading, ok := host.BoundsForKey("widget-library-heading")
		require.True(t, ok)
		search, ok := host.BoundsForKey("widget-library-search")
		require.True(t, ok)
		require.Equal(t, min(max(0, SettingsPageContentWidth(p.Width)), theme.Scaled(component.SettingsChoiceControlWidth)), search.Width)
		require.InDelta(t, heading.X+heading.Width, search.X+search.Width, 0.01)
		require.Greater(t, search.Y, heading.Y+heading.Height)
		require.GreaterOrEqual(t, first.Y, search.Y+search.Height+theme.Scaled(8)-0.01)
		if tc.twoColumns {
			require.Equal(t, first.Y, second.Y)
			require.Greater(t, second.X, first.X+first.Width)
		} else {
			require.Equal(t, first.X, second.X)
			require.Greater(t, second.Y, first.Y+first.Height)
		}
		for _, item := range p.Available {
			tile, _ := host.BoundsForKey(widget.Key(item.ID + "/card"))
			thumb, ok := host.BoundsForKey(widget.Key(item.ID + "-thumbnail"))
			require.True(t, ok)
			require.Equal(t, theme.Scaled(104), thumb.Width)
			require.Equal(t, tile.Y+tile.Height/2, thumb.Y+thumb.Height/2)
			require.Equal(t, tile.X+tile.Width-theme.Scaled(12)-theme.Scaled(component.SettingsCompactControlHeight)-theme.Scaled(8), thumb.X+thumb.Width)
		}
		_, hasAdded := host.BoundsForKey("first-added")
		require.True(t, hasAdded)
		_, secondAdded := host.BoundsForKey("second-added")
		require.False(t, secondAdded)
		click := func(key widget.Key) {
			t.Helper()
			b, ok := host.BoundsForKey(key)
			require.True(t, ok)
			at := ui.Point{X: b.X + b.Width/2, Y: b.Y + b.Height/2}
			host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: at})
			host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: at})
			host.Frame(&ui.DisplayList{}, frame)
			require.Empty(t, host.Snapshot().Diagnostics)
		}
		checkSelection := func(id string) {
			t.Helper()
			var selected []string
			for _, n := range host.Snapshot().Tree.Nodes {
				if n.Role == ui.AccessibilityRoleListItem && n.Selected {
					selected = append(selected, n.AutomationID)
				}
			}
			require.Equal(t, []string{id}, selected)
		}
		click("first-thumbnail")
		checkSelection("first/card")
		click("second/card")
		checkSelection("second/card")
		require.Zero(t, added)
		click("first")
		require.Equal(t, 1, added)

		// Category filters narrow the visible cards and compose with search.
		click("widget-library-filter-media")
		_, visFirst := host.BoundsForKey("first/card")
		_, visSecond := host.BoundsForKey("second/card")
		_, visThird := host.BoundsForKey("third/card")
		require.True(t, visFirst)
		require.False(t, visSecond)
		require.False(t, visThird)

		click("widget-library-filter-metrics")
		_, visFirst = host.BoundsForKey("first/card")
		_, visSecond = host.BoundsForKey("second/card")
		require.False(t, visFirst)
		require.True(t, visSecond)

		click("widget-library-filter-all")
		_, visFirst = host.BoundsForKey("first/card")
		_, visSecond = host.BoundsForKey("second/card")
		_, visThird = host.BoundsForKey("third/card")
		require.True(t, visFirst && visSecond && visThird)
		host.Dispose()
	}
}

// Widget descriptions wrap above the thumbnail when a side-by-side layout is too narrow.
func TestPluginWidgetListLayout(t *testing.T) {
	items := []widgetmodel.Declaration{
		{Name: "Summary", Template: widgetmodel.Stats, PreviewMetrics: []widgetmodel.Metric{{Value: "12"}}},
		{Name: "List", Template: widgetmodel.List, Description: "Tasks that are running or queued, followed by the tasks that will run soonest. 任务列表支持多行说明。"},
		{Name: "Unknown", Template: "future"},
	}
	for _, density := range []float32{0.9, 1, 1.1, 1.2} {
		theme := component.ControlTheme{DensityScale: density}
		for _, width := range []float32{248, 540} {
			host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return PluginWidgetList(items, "Manage widgets", width, theme) })
			host.AttachServices(translatedLabelHostServices{})
			for _, scale := range []float32{1, 1.5, 2} {
				host.Frame(&ui.DisplayList{}, ui.FrameInfo{Size: ui.Size{Width: width, Height: 720}, PixelSize: ui.PixelSize{Width: int(width * scale), Height: int(720 * scale)}, Scale: scale})
				require.Empty(t, host.Snapshot().Diagnostics)
				list, ok := host.BoundsForKey("plugin-widgets-row-0-thumbnail")
				require.True(t, ok)
				require.Equal(t, theme.Scaled(104), list.Width)
				summary, ok := host.BoundsForKey("plugin-widgets-row-1-thumbnail")
				require.True(t, ok)
				require.Greater(t, summary.Y, list.Y+list.Height)
				_, ok = host.BoundsForKey("plugin-widgets-row-2-thumbnail")
				require.False(t, ok)
				var desc ui.Rect
				for _, node := range host.Snapshot().Tree.Nodes {
					if node.AutomationID == "plugin-widgets-row-0-cell-1" {
						require.Equal(t, string(items[1].Description), node.Value)
						desc = node.Bounds
					}
				}
				require.GreaterOrEqual(t, desc.Height, 2*theme.Scaled(18))
				if width == 248 {
					require.GreaterOrEqual(t, list.Y, desc.Y+desc.Height)
				} else {
					require.GreaterOrEqual(t, list.X, desc.X+desc.Width)
				}
			}
			host.Dispose()
		}
	}
	require.Equal(t, "Summary", string(items[0].Name))
}

// Every declared template must paint a distinct schematic, including plugins
// that supply no example data. Sample readings should change only the metrics.
func TestWidgetCatalogThumbnailTemplates(t *testing.T) {
	theme := component.ControlTheme{TextSecondary: ui.Color{R: 168, G: 168, B: 179, A: 255}, Border: ui.Color{A: 40}}
	render := func(d widgetmodel.Declaration) [sha256.Size]byte {
		t.Helper()
		host := widget.NewHost(func(ui.FrameInfo) widget.Widget {
			return widgetCatalogThumbnail(theme, WidgetCardProps{Declaration: d})
		})
		defer host.Dispose()
		host.AttachServices(actionSearchHostServices{})
		frame := ui.FrameInfo{Size: ui.Size{Width: 104, Height: 40}, PixelSize: ui.PixelSize{Width: 208, Height: 80}, Scale: 2}
		list := &ui.DisplayList{}
		host.Frame(list, frame)
		require.Empty(t, host.Snapshot().Diagnostics)
		renderer, err := ui.NewSoftwareRenderer(frame.PixelSize.Width, frame.PixelSize.Height)
		require.NoError(t, err)
		require.NoError(t, renderer.Render(list))
		return sha256.Sum256(renderer.RGBA().Pix)
	}
	seen := map[[sha256.Size]byte]widgetmodel.Template{render(widgetmodel.Declaration{}): ""}
	for _, template := range []widgetmodel.Template{widgetmodel.Stats, widgetmodel.Gauges, widgetmodel.Charts, widgetmodel.List, widgetmodel.Status, widgetmodel.Timer, widgetmodel.Media} {
		pixels := render(widgetmodel.Declaration{Template: template})
		other, duplicate := seen[pixels]
		require.False(t, duplicate, "%q matches %q", template, other)
		seen[pixels] = template
	}
	clock := widgetmodel.Declaration{Template: widgetmodel.Stats, PreviewMetrics: []widgetmodel.Metric{{Value: "09:41", Label: "UTC"}, {Value: "17:41", Label: "UTC+8"}}}
	preview := render(clock)
	require.NotContains(t, seen, preview)
	clock.PreviewMetrics = append(clock.PreviewMetrics, widgetmodel.Metric{Value: "03:41"})
	require.Equal(t, preview, render(clock))
}

// Localized catalog entries remain searchable by English names and by pinyin when enabled.
func TestWidgetCatalogSearch(t *testing.T) {
	p := WidgetManagerProps{Width: 800, Height: 720, Back: "Back", SearchLabel: "Search widgets", Add: "Add", Library: "Available widgets",
		Available: []WidgetManagerEntry{
			{ID: "chart", Name: "个股走势", NameEn: "Stock chart", Provider: "股票", ProviderEn: "Stock", Description: "Track market trend"},
			{ID: "watch", Name: "自选股", NameEn: "Watchlist", Provider: "股票", ProviderEn: "Stock"},
			{ID: "clock", Name: "世界时钟", NameEn: "World clock", Provider: "转换器", ProviderEn: "Converter"},
		}}
	host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetManagerPage(p) })
	defer host.Dispose()
	host.AttachServices(actionSearchHostServices{})
	frame := func() {
		host.Frame(&ui.DisplayList{}, ui.FrameInfo{Size: ui.Size{Width: p.Width, Height: p.Height}, PixelSize: ui.PixelSize{Width: 800, Height: 720}, Scale: 1})
		require.Empty(t, host.Snapshot().Diagnostics)
	}
	checkCount := func(want string) {
		t.Helper()
		count, ok := findAccessibilityNode(host.Snapshot().Tree, "widget-library-count")
		require.True(t, ok)
		require.Equal(t, want, count.Label)
		heading, ok := host.BoundsForKey("widget-library-heading")
		require.True(t, ok)
		require.Greater(t, count.Bounds.X, heading.X)
		require.Less(t, count.Bounds.X+count.Bounds.Width, heading.X+heading.Width/2)
	}
	frame()
	checkCount("3")
	for _, test := range []struct {
		query   string
		pinyin  bool
		visible []string
	}{
		{" sToCk ", false, []string{"chart", "watch"}},
		{"stck", false, []string{"chart", "watch"}},
		{"wtlst", false, []string{"watch"}},
		{"股票", false, []string{"chart", "watch"}},
		{"世钟", false, []string{"clock"}},
		{"market", false, []string{"chart"}},
		{"gupiao", true, []string{"chart", "watch"}},
		{"gupiao", false, nil},
		{"zxg", true, []string{"watch"}},
		{"zxg", false, nil},
		{"missing", false, nil},
	} {
		p.UsePinYin = test.pinyin
		require.True(t, host.RequestFocus("widget-library-search"))
		require.True(t, host.TextInput(ui.TextInputEvent{Kind: ui.TextInputCommit, Text: test.query}))
		frame()
		checkCount(fmt.Sprintf("%d / 3", len(test.visible)))
		for _, item := range p.Available {
			_, visible := host.BoundsForKey(widget.Key(item.ID + "/card"))
			require.Equal(t, slices.Contains(test.visible, item.ID), visible, "%s, query %q, pinyin %t", item.ID, test.query, test.pinyin)
		}
		require.True(t, host.RequestFocus("widget-library-search-clear"))
		require.True(t, host.Key(ui.KeyEvent{Key: ui.KeyEnter, Down: true}))
		frame()
		for _, item := range p.Available {
			_, visible := host.BoundsForKey(widget.Key(item.ID + "/card"))
			require.True(t, visible, item.ID)
		}
	}
}

// TestWidgetCardTemplates lays out the narrowest normal card at fractional display scale.
func TestWidgetCardTemplates(t *testing.T) {
	cases := map[widgetmodel.Template]string{
		widgetmodel.Stats:  `{"Stats":[{"Label":"CPU","Value":"24%"},{"Label":"RAM","Value":"4G"}]}`,
		widgetmodel.Gauges: `{"Gauges":[{"Fraction":0.9,"Style":"dial"},{"Fraction":0.2,"Style":"ring"}]}`,
		widgetmodel.Charts: `{"Chart":{"type":"pie-chart","props":{"values":[3,7],"chart":{"innerRadius":0.5}}}}`,
		widgetmodel.List:   `{"Items":[{"Id":"a","Title":"Review","Accessory":"Open"}]}`,
		widgetmodel.Status: `{"Status":{"Title":"Ready","Description":"Build complete"}}`,
		widgetmodel.Timer:  `{"Timer":{"EndsAtMs":90000,"PausedAtMs":3000,"DurationMs":90000,"Subtitle":"Writing","Color":"$accent"}}`,
		widgetmodel.Media:  `{"Media":{"Title":"示例曲目","Subtitle":"演奏者","Cover":"cover","Position":{"ElapsedMs":3000,"DurationMs":70000},"PlayPauseActionId":"toggle","PreviousActionId":"prev","NextActionId":"next"},"Actions":[{"Id":"toggle","Title":"Wiedergabe fortsetzen"},{"Id":"prev","Title":"Vorheriger Titel"},{"Id":"next","Title":"Nächster Titel"}]}`,
	}
	for template, input := range cases {
		t.Run(string(template), func(t *testing.T) {
			var snapshot widgetmodel.Snapshot
			if err := json.Unmarshal([]byte(input), &snapshot); err != nil {
				t.Fatal(err)
			}
			snapshot.InstanceId = "daily"
			p := WidgetCardProps{Instance: widgetmodel.Instance{Id: "daily", Snapshot: &snapshot}, Declaration: widgetmodel.Declaration{Name: "Overview", Template: template}, Width: 160}
			p.Height = WidgetCardHeight(p.Declaration)
			p.Image = func(string, float32) *ui.Image { return nil }
			p.Pages = widgetview.Paginate(template, &snapshot, 3, 0)
			p.PageLabel = "Page %d of %d"
			if snapshot.Chart != nil {
				tree, err := widgetview.ParseChart(snapshot.Chart)
				if err != nil {
					t.Fatal(err)
				}
				v := woxview.NewView()
				v.SetTree(tree)
				p.Chart = func(_ int, w, h float32, onHover func(*woxview.ChartHover)) widget.Widget {
					return v.Build(woxview.BuildProps{Width: w, Height: h, Theme: p.Theme, IDPrefix: "test", OnChartHover: onHover, SuppressChartTooltip: true})
				}
			}
			host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetCard(p) })
			defer host.Dispose()
			host.AttachServices(actionSearchHostServices{})
			host.Frame(&ui.DisplayList{}, ui.FrameInfo{Size: ui.Size{Width: 160, Height: p.Height}, PixelSize: ui.PixelSize{Width: 240, Height: int(p.Height * 1.5)}, Scale: 1.5})
			frame := host.Snapshot()
			if len(frame.Diagnostics) > 0 {
				t.Fatal(frame.Diagnostics)
			}
			if bounds, ok := host.BoundsForKey("widget-card-daily"); !ok || bounds.Width != 160 || bounds.Height != p.Height {
				t.Fatalf("card bounds: %+v", bounds)
			}
			if template == widgetmodel.Media {
				for _, action := range snapshot.Actions {
					bounds, ok := host.BoundsForKey(widget.Key("widget-daily-" + action.Id))
					require.True(t, ok, action.Id)
					require.Greater(t, bounds.Width, float32(0))
					require.LessOrEqual(t, bounds.X+bounds.Width, p.Width)
					require.LessOrEqual(t, bounds.Y+bounds.Height, p.Height)
				}
				next, ok := host.BoundsForKey("widget-daily-next")
				require.True(t, ok)
				clock, ok := host.BoundsForKey("widget-clock-daily")
				require.True(t, ok)
				require.LessOrEqual(t, next.Y+next.Height, clock.Y)
				require.LessOrEqual(t, clock.Y+clock.Height, p.Height)

				p.Width = 720
				host.Frame(&ui.DisplayList{}, ui.FrameInfo{Size: ui.Size{Width: p.Width, Height: p.Height}, PixelSize: ui.PixelSize{Width: 1440, Height: int(p.Height * 2)}, Scale: 2})
				prev, ok := host.BoundsForKey("widget-daily-prev")
				require.True(t, ok)
				require.Greater(t, prev.X, p.Width*.75)
				require.Empty(t, host.Snapshot().Diagnostics)

				p.Width = 144
				p.Theme.DensityScale = 1.2
				p.Height = p.Theme.Scaled(WidgetCardHeight(p.Declaration))
				host.Frame(&ui.DisplayList{}, ui.FrameInfo{Size: ui.Size{Width: p.Width, Height: p.Height}, Scale: 2,
					PixelSize: ui.PixelSize{Width: int(p.Width * 2), Height: int(p.Height * 2)}})
				require.Empty(t, host.Snapshot().Diagnostics)
				next, ok = host.BoundsForKey("widget-daily-next")
				require.True(t, ok)
				require.LessOrEqual(t, next.X+next.Width, p.Width)
			}
		})
	}
}

// Only explicit header fields may draw above a list. Snapshot titles can still explain an empty list.
func TestListHeading(t *testing.T) {
	items := []widgetmodel.Item{{Id: "a", Title: "第一条"}}
	for _, preview := range []bool{false, true} {
		for _, tc := range []struct {
			declaration                string
			items                      []widgetmodel.Item
			snapshotTitle, label, icon string
			draws                      int
		}{
			{`{}`, items, "", "收藏夹", "", 1},
			{`{"Title":"置顶"}`, items, "", "置顶", "", 2},
			{`{"TitleIcon":"emoji:⭐"}`, items, "", "收藏夹", "emoji:⭐", 1},
			{`{"Title":"置顶","TitleIcon":"emoji:⭐"}`, items, "", "置顶", "emoji:⭐", 2},
			{`{}`, []widgetmodel.Item{}, "", "收藏夹", "emoji:📁", 1},
			{`{}`, []widgetmodel.Item{}, "暂无收藏", "暂无收藏", "", 1},
			{`{"Title":"置顶"}`, []widgetmodel.Item{}, "暂无收藏", "置顶", "", 2},
		} {
			d := widgetmodel.Declaration{Name: "收藏夹", Icon: "emoji:📁", Template: widgetmodel.List}
			require.NoError(t, json.Unmarshal([]byte(tc.declaration), &d))
			s := &widgetmodel.Snapshot{InstanceId: "list", Title: tc.snapshotTitle, Items: tc.items}
			var icons []string
			p := WidgetCardProps{Instance: widgetmodel.Instance{Id: "list", Snapshot: s}, Declaration: d, Pages: widgetview.Paginate(d.Template, s, 3, 0),
				Width: 160, Height: WidgetCardHeight(d), Preview: preview, Image: func(src string, _ float32) *ui.Image { icons = append(icons, src); return nil }}
			host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetCard(p) })
			host.AttachServices(actionSearchHostServices{})
			list := &ui.DisplayList{}
			host.Frame(list, ui.FrameInfo{Size: ui.Size{Width: p.Width, Height: p.Height}, PixelSize: ui.PixelSize{Width: 320, Height: int(p.Height * 2)}, Scale: 2})
			require.Equal(t, tc.draws, list.TextDrawCount())
			if tc.icon == "" {
				require.Empty(t, icons)
			} else {
				require.Equal(t, []string{tc.icon}, icons)
			}
			require.True(t, slices.ContainsFunc(host.Snapshot().Tree.Nodes, func(n ui.AccessibilityNode) bool { return n.Label == tc.label }))
			require.Empty(t, host.Snapshot().Diagnostics)
			host.Dispose()
		}
	}
}

// List cards with a declared header render TitleAccessory at the trailing edge across widths and states.
func TestListHeaderTitleAccessory(t *testing.T) {
	for _, tc := range []struct {
		name      string
		width     float32
		scale     float32
		preview   bool
		selected  bool
		items     []widgetmodel.Item
		accessory []widgetmodel.TextSpan
		wantValue string
	}{
		{
			name:      "narrow with tooltip and items",
			width:     160,
			scale:     1.5,
			items:     []widgetmodel.Item{{Id: "p1", Title: "LocalSend"}},
			accessory: []widgetmodel.TextSpan{{Text: "Running 2 · Standby 0 · Total 33.7 MB", Tooltip: "Running 2 · Standby 0 · Total 33.7 MB"}},
			wantValue: "Running 2 · Standby 0 · Total 33.7 MB, LocalSend",
		},
		{
			name:      "wide selected rich spans",
			width:     360,
			scale:     2,
			selected:  true,
			items:     []widgetmodel.Item{{Id: "p1", Title: "LocalSend"}, {Id: "p2", Title: "Git"}},
			accessory: []widgetmodel.TextSpan{{Text: "2 running"}, {Text: "33.7 MB", Tone: widgetmodel.Positive}},
			wantValue: "2 running 33.7 MB, LocalSend, Git",
		},
		{
			name:      "empty list with header keeps summary",
			width:     260,
			scale:     2,
			preview:   true,
			items:     []widgetmodel.Item{},
			accessory: []widgetmodel.TextSpan{{Text: "Running 0 · Standby 0 · Total 0.0 MB"}},
			wantValue: "Running 0 · Standby 0 · Total 0.0 MB, No running plugins",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := widgetmodel.Declaration{Name: "Plugin Processes", Title: "Plugin Processes", TitleIcon: "chip", Template: widgetmodel.List}
			s := &widgetmodel.Snapshot{InstanceId: "proc", Title: "No running plugins", TitleAccessory: tc.accessory, Items: tc.items}
			require.NoError(t, s.Validate(widgetmodel.List))
			p := WidgetCardProps{
				Instance:    widgetmodel.Instance{Id: "proc", Snapshot: s},
				Declaration: d,
				Pages:       widgetview.Paginate(widgetmodel.List, s, 6, 0),
				Width:       tc.width,
				Height:      WidgetCardHeight(d),
				Preview:     tc.preview,
				Selected:    tc.selected,
				Theme:       component.ControlTheme{DensityScale: 1},
				Image:       func(string, float32) *ui.Image { return nil },
			}
			host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetCard(p) })
			defer host.Dispose()
			host.AttachServices(actionSearchHostServices{})
			frame := ui.FrameInfo{Size: ui.Size{Width: p.Width, Height: p.Height}, PixelSize: ui.PixelSize{Width: int(tc.width * tc.scale), Height: int(p.Height * tc.scale)}, Scale: tc.scale}
			list := &ui.DisplayList{}
			host.Frame(list, frame)
			require.Empty(t, host.Snapshot().Diagnostics)
			require.GreaterOrEqual(t, list.TextDrawCount(), 2)
			require.True(t, slices.ContainsFunc(host.Snapshot().Tree.Nodes, func(n ui.AccessibilityNode) bool {
				return n.Label == "Plugin Processes" && n.Value == tc.wantValue
			}))
			if len(tc.accessory) > 0 && tc.accessory[0].Tooltip == "" {
				first, ok := host.BoundsForKey("widget-proc-title-accessory-0")
				require.True(t, ok)
				require.LessOrEqual(t, first.X+first.Width, tc.width-p.Theme.Scaled(10)+1)
				require.Equal(t, p.Theme.Scaled(widgetCardVerticalInset), first.Y)
				require.Equal(t, p.Theme.Scaled(widgetCardHeaderHeight), first.Height)
			}
			if len(tc.accessory) > 0 && tc.accessory[0].Tooltip != "" && !tc.preview {
				trigger, ok := host.BoundsForKey("widget-proc-header-0/trigger")
				require.True(t, ok)
				require.InDelta(t, tc.width-p.Theme.Scaled(10), trigger.X+trigger.Width, 1)
				require.LessOrEqual(t, trigger.Width, (tc.width-p.Theme.Scaled(20))*2/3+1)
			}
		})
	}
	// Lists without a declared header do not reserve header height or render TitleAccessory.
	noHeaderDecl := widgetmodel.Declaration{Name: "Plain List", Template: widgetmodel.List}
	noHeaderSnap := &widgetmodel.Snapshot{InstanceId: "plain", TitleAccessory: []widgetmodel.TextSpan{{Text: "hidden"}}, Items: []widgetmodel.Item{{Id: "a", Title: "Item"}}}
	p := WidgetCardProps{Instance: widgetmodel.Instance{Id: "plain", Snapshot: noHeaderSnap}, Declaration: noHeaderDecl, Pages: widgetview.Paginate(widgetmodel.List, noHeaderSnap, 3, 0), Width: 160, Height: WidgetCardHeight(noHeaderDecl)}
	host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetCard(p) })
	defer host.Dispose()
	host.AttachServices(actionSearchHostServices{})
	dl := &ui.DisplayList{}
	host.Frame(dl, ui.FrameInfo{Size: ui.Size{Width: p.Width, Height: p.Height}, PixelSize: ui.PixelSize{Width: 160, Height: int(p.Height)}, Scale: 1})
	require.Empty(t, host.Snapshot().Diagnostics)
	require.Equal(t, 1, dl.TextDrawCount())
	_, ok := host.BoundsForKey("widget-plain-title-accessory-0")
	require.False(t, ok)
}

// Native text draws from the top of its paint rect even when its layout slot is taller.
func TestWidgetHeadingCentersMeasuredTextWithIcon(t *testing.T) {
	icon, err := ui.NewImage(image.NewRGBA(image.Rect(0, 0, 1, 1)))
	require.NoError(t, err)
	p := WidgetCardProps{Declaration: widgetmodel.Declaration{Icon: "calendar"},
		Image: func(string, float32) *ui.Image { return icon }}
	const width = 100
	accessory, _ := widgetTitleAccessory(p, []widgetmodel.TextSpan{{Text: "$60"}}, width)
	host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return widgetview.Heading(p, "过年", width, "", accessory) })
	defer host.Dispose()
	host.AttachServices(actionSearchHostServices{})
	actual := &ui.DisplayList{}
	host.Frame(actual, ui.FrameInfo{Size: ui.Size{Width: width, Height: 18}, PixelSize: ui.PixelSize{Width: 200, Height: 36}, Scale: 2})

	// The 14-unit icon and the two 12-unit font boxes share a center at y=9.
	style := ui.TextStyle{Size: 12}
	expected := &ui.DisplayList{}
	expected.DrawImage(icon, ui.Rect{Y: 2, Width: 14, Height: 14})
	expected.DrawText("过年", ui.Rect{X: 18, Y: 3, Width: 60, Height: 12}, style, p.Theme.TextSecondary)
	expected.PushClipRect(ui.Rect{X: 82, Width: 18, Height: 18})
	expected.DrawText("$60", ui.Rect{X: 82, Y: 3, Width: 18, Height: 12}, style, p.Theme.TextSecondary)
	expected.PopClipRect()
	require.NoError(t, actual.Compare(expected))
}

func TestMetricCardTitleIcon(t *testing.T) {
	metrics := []widgetmodel.Metric{{Label: "Disk", Value: "50%"}}
	for _, template := range []widgetmodel.Template{widgetmodel.Stats, widgetmodel.Gauges} {
		snapshot := &widgetmodel.Snapshot{InstanceId: "disk", Title: "Disk", TitleIcon: "relative:disk.svg"}
		if template == widgetmodel.Stats {
			snapshot.Stats = metrics
		} else {
			snapshot.Gauges = metrics
		}
		p := WidgetCardProps{Instance: widgetmodel.Instance{Id: "disk", Snapshot: snapshot},
			Declaration: widgetmodel.Declaration{Template: template, Icon: "relative:app.svg"}, Width: 180, Height: 68,
			Pages: widgetview.Paginate(template, snapshot, 3, 0)}
		var requested []string
		var artwork *ui.Image
		p.Image = func(source string, _ float32) *ui.Image {
			requested = append(requested, source)
			return artwork
		}
		WidgetCard(p)
		require.Equal(t, []string{snapshot.TitleIcon, p.Declaration.Icon}, requested)
		requested, artwork = nil, &ui.Image{}
		WidgetCard(p)
		require.Equal(t, []string{snapshot.TitleIcon}, requested)
	}
}

// Paging and resizing use the visible stats from the same cached snapshot.
func TestWidgetStatIconsFollowVisibleReadings(t *testing.T) {
	snapshot := &widgetmodel.Snapshot{InstanceId: "cities", Title: "World clock", TitleIcon: "world", Stats: []widgetmodel.Metric{
		{Label: "Tokyo", Value: "09:41", Icon: "japan"},
		{Label: "Paris", Value: "02:41", Icon: "france", IconTint: widgetmodel.Color{Light: "#000000", Dark: "#ffffff"}},
		{Label: "UTC", Value: "00:41"},
	}}
	p := WidgetCardProps{Instance: widgetmodel.Instance{Id: snapshot.InstanceId, Snapshot: snapshot},
		Declaration: widgetmodel.Declaration{Template: widgetmodel.Stats, Icon: "clock"},
		Theme:       component.ControlTheme{Dark: true, DensityScale: 1.2}, PageLabel: "%d/%d"}
	img, err := ui.NewImage(image.NewRGBA(image.Rect(0, 0, 1, 1)))
	require.NoError(t, err)
	var sources []string
	p.Image = func(src string, size float32) *ui.Image {
		sources = append(sources, src)
		return img
	}
	p.TintedImage = func(src string, size float32, tint ui.Color) *ui.Image {
		require.Equal(t, ui.Color{R: 255, G: 255, B: 255, A: 255}, tint)
		sources = append(sources, src)
		return img
	}
	host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetCard(p) })
	defer host.Dispose()
	host.AttachServices(actionSearchHostServices{})
	render := func(columns, first int) []string {
		t.Helper()
		sources = nil
		p.Pages = widgetview.Paginate(widgetmodel.Stats, snapshot, columns, first)
		p.Width, p.Height = float32(columns*60), p.Theme.Scaled(WidgetCardHeight(p.Declaration))
		host.Frame(&ui.DisplayList{}, ui.FrameInfo{Size: ui.Size{Width: p.Width, Height: p.Height},
			PixelSize: ui.PixelSize{Width: int(p.Width * 1.5), Height: int(p.Height * 1.5)}, Scale: 1.5})
		require.Empty(t, host.Snapshot().Diagnostics)
		return sources
	}
	require.Equal(t, []string{"japan"}, render(3, 0))
	require.Equal(t, []string{"france"}, render(3, 1))
	require.Equal(t, []string{"world"}, render(3, 2))
	require.ElementsMatch(t, []string{"world", "japan", "france"}, render(6, 0))
	p.Preview = true
	require.Equal(t, []string{"france"}, render(3, 1))
	p.TintedImage = func(string, float32, ui.Color) *ui.Image { return nil }
	require.Equal(t, []string{"world"}, render(3, 1))
}

// Cards in a mixed row must paint the same leading header regardless of body height or page.
func TestWidgetCardHeaderAlignment(t *testing.T) {
	icon, err := ui.NewImage(&image.RGBA{Pix: []byte{255, 0, 0, 255}, Stride: 4, Rect: image.Rect(0, 0, 1, 1)})
	require.NoError(t, err)
	fraction := .5
	metrics := []widgetmodel.Metric{{Label: "CPU", Fraction: &fraction}, {Label: "Memory", Fraction: &fraction}, {Label: "Disk", Fraction: &fraction}}
	for _, density := range []float32{.9, 1, 1.2} {
		for _, preview := range []bool{false, true} {
			theme := component.ControlTheme{DensityScale: density, TextSecondary: ui.Color{G: 255, A: 255}}
			var reference *image.RGBA
			for _, tc := range []struct {
				template widgetmodel.Template
				snapshot widgetmodel.Snapshot
				first    int
			}{
				{widgetmodel.Charts, widgetmodel.Snapshot{Chart: &widgetmodel.Chart{Type: widgetmodel.LineChart, Props: json.RawMessage(`{"values":[1,2]}`)}, TitleAccessory: []widgetmodel.TextSpan{{Text: "$12"}}}, 0},
				{widgetmodel.Stats, widgetmodel.Snapshot{Stats: metrics}, 0},
				{widgetmodel.Stats, widgetmodel.Snapshot{Stats: metrics}, 2},
				{widgetmodel.Gauges, widgetmodel.Snapshot{Gauges: metrics}, 0},
				{widgetmodel.Gauges, widgetmodel.Snapshot{Gauges: append(slices.Clone(metrics), metrics[0])}, 3},
				{widgetmodel.Gauges, widgetmodel.Snapshot{Gauges: metrics[:1]}, 0},
				{widgetmodel.Timer, widgetmodel.Snapshot{Timer: &widgetmodel.Clock{}}, 0},
				{widgetmodel.List, widgetmodel.Snapshot{Items: []widgetmodel.Item{}}, 0},
				{widgetmodel.List, widgetmodel.Snapshot{EmptyState: &widgetmodel.EmptyState{Title: "No unread notifications"}}, 0},
				{widgetmodel.List, widgetmodel.Snapshot{EmptyState: &widgetmodel.EmptyState{Title: "No unread notifications", Icon: "inbox"}}, 0},
			} {
				tc.snapshot.InstanceId = "sample"
				require.NoError(t, tc.snapshot.Validate(tc.template))
				p := WidgetCardProps{Instance: widgetmodel.Instance{Id: "sample", Snapshot: &tc.snapshot},
					Declaration: widgetmodel.Declaration{Name: "概览 Overview", Template: tc.template, Icon: "chip"},
					Width:       260, Height: theme.Scaled(84), Theme: theme, Preview: preview, PageLabel: "Page %d of %d",
					Pages: widgetview.Paginate(tc.template, &tc.snapshot, 6, tc.first), Image: func(string, float32) *ui.Image { return icon }}
				if tc.template == widgetmodel.List {
					p.Declaration.Title, p.Declaration.TitleIcon = p.Declaration.Name, p.Declaration.Icon
				}
				host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetCard(p) })
				host.AttachServices(actionSearchHostServices{})
				dl := &ui.DisplayList{}
				host.Frame(dl, ui.FrameInfo{Size: ui.Size{Width: p.Width, Height: p.Height}, Scale: 1.5,
					PixelSize: ui.PixelSize{Width: int(p.Width * 1.5), Height: int(p.Height * 1.5)}})
				require.Empty(t, host.Snapshot().Diagnostics)
				host.Dispose()
				renderer, err := ui.NewSoftwareRenderer(int(p.Width), int(p.Height))
				require.NoError(t, err)
				require.NoError(t, renderer.Render(dl))
				header := image.NewRGBA(image.Rect(0, 0, int(theme.Scaled(110)), int(theme.Scaled(widgetCardVerticalInset)+theme.Scaled(widgetCardHeaderHeight))))
				draw.Draw(header, header.Bounds(), renderer.RGBA(), image.Point{}, draw.Src)
				if reference == nil {
					reference = header
					y := header.Bounds().Dy() / 2
					require.Equal(t, uint8(255), header.RGBAAt(int(theme.Scaled(12)), y).R)
					require.Equal(t, uint8(255), header.RGBAAt(int(theme.Scaled(30)), y).G)
				} else {
					require.Equal(t, sha256.Sum256(reference.Pix), sha256.Sum256(header.Pix), "template=%s preview=%t first=%d density=%v", tc.template, preview, tc.first, density)
				}
			}
		}
	}
}

// Both the settings preview and launcher share chart header alignment and icon fallback.
func TestChartHeaderReadings(t *testing.T) {
	for _, tc := range []struct {
		name                            string
		width, scale                    float32
		preview, selected, artworkReady bool
	}{
		{"narrow preview", 160, 1.5, true, false, false},
		{"selected launcher", 360, 2, false, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &widgetmodel.Snapshot{InstanceId: "market", Title: "AAPL", TitleIcon: "url:instrument",
				TitleAccessory: []widgetmodel.TextSpan{{Text: "$341.43"}, {Text: "-3.08%", Tone: widgetmodel.Negative}},
				Chart:          &widgetmodel.Chart{Type: widgetmodel.LineChart, Props: json.RawMessage(`{"values":[2,1]}`)}}
			p := WidgetCardProps{Instance: widgetmodel.Instance{Id: s.InstanceId, Snapshot: s}, Declaration: widgetmodel.Declaration{Template: widgetmodel.Charts, Icon: "relative:app.png"},
				Width: tc.width, Height: WidgetCardHeight(widgetmodel.Declaration{Template: widgetmodel.Charts}), Preview: tc.preview, Selected: tc.selected,
				Theme: component.ControlTheme{DensityScale: 1}, Pages: widgetview.Paginate(widgetmodel.Charts, s, 3, 0)}
			var sources []string
			p.Image = func(source string, size float32) *ui.Image {
				sources = append(sources, source)
				require.Equal(t, float32(14), size)
				if tc.artworkReady && source == s.TitleIcon {
					return &ui.Image{}
				}
				return nil
			}
			host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetCard(p) })
			defer host.Dispose()
			host.AttachServices(actionSearchHostServices{})
			frame := ui.FrameInfo{Size: ui.Size{Width: p.Width, Height: p.Height}, PixelSize: ui.PixelSize{Width: int(tc.scale * p.Width), Height: int(tc.scale * p.Height)}, Scale: tc.scale}
			host.Frame(&ui.DisplayList{}, frame)
			expected := []string{s.TitleIcon}
			if !tc.artworkReady {
				expected = append(expected, p.Declaration.Icon)
			}
			require.Equal(t, expected, sources)
			tree := host.Snapshot().Tree
			require.True(t, slices.ContainsFunc(tree.Nodes, func(n ui.AccessibilityNode) bool { return n.Label == "AAPL" && n.Value == "$341.43 -3.08%" }))
			price, ok := host.BoundsForKey("widget-market-title-accessory-0")
			require.True(t, ok)
			change, ok := host.BoundsForKey("widget-market-title-accessory-1")
			require.True(t, ok)
			require.Equal(t, p.Theme.Scaled(widgetCardVerticalInset), price.Y)
			require.Equal(t, p.Theme.Scaled(widgetCardHeaderHeight), price.Height)
			require.GreaterOrEqual(t, change.X, price.X+price.Width-.1)
			require.InDelta(t, tc.width-p.Theme.Scaled(10), change.X+change.Width, 1)
			require.Empty(t, host.Snapshot().Diagnostics)

			// A long service name and a single neutral rate use the same layout.
			s.Title, s.TitleIcon = "International service throughput", ""
			s.TitleAccessory = []widgetmodel.TextSpan{{Text: "240/s"}}
			sources = nil
			host.Frame(&ui.DisplayList{}, frame)
			require.Equal(t, []string{p.Declaration.Icon}, sources)
			rate, ok := host.BoundsForKey("widget-market-title-accessory-0")
			require.True(t, ok)
			require.InDelta(t, tc.width-p.Theme.Scaled(10), rate.X+rate.Width, 1)
			s.TitleAccessory = nil
			host.Frame(&ui.DisplayList{}, frame)
			_, ok = host.BoundsForKey("widget-market-title-accessory-0")
			require.False(t, ok)
		})
	}
}

// A chart tracks the pointer for data readouts while its card owns clicks anywhere on the plot.
func TestWidgetChartPointerSelection(t *testing.T) {
	for _, tc := range []struct {
		name  string
		chart widgetmodel.Chart
	}{
		{"line", widgetmodel.Chart{Type: widgetmodel.LineChart, Props: json.RawMessage(`{"values":[2,1]}`)}},
		{"line without hover", widgetmodel.Chart{Type: widgetmodel.LineChart, Props: json.RawMessage(`{"values":[2,1],"chart":{"hover":false}}`)}},
		{"bar", widgetmodel.Chart{Type: widgetmodel.BarChart, Props: json.RawMessage(`{"values":[2,1]}`)}},
		{"scatter", widgetmodel.Chart{Type: widgetmodel.ScatterChart, Props: json.RawMessage(`{"points":[{"x":1,"y":2}]}`)}},
		{"pie", widgetmodel.Chart{Type: widgetmodel.PieChart, Props: json.RawMessage(`{"values":[2,1]}`)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tree, err := widgetview.ParseChart(&tc.chart)
			require.NoError(t, err)
			chart := woxview.NewView()
			chart.SetTree(tree)
			s := &widgetmodel.Snapshot{InstanceId: "market", Title: "Market", Chart: &tc.chart}
			require.NoError(t, s.Validate(widgetmodel.Charts))
			selected, activated, menus := 0, 0, 0
			p := WidgetCardProps{
				Instance: widgetmodel.Instance{Id: "market", Snapshot: s}, Declaration: widgetmodel.Declaration{Template: widgetmodel.Charts},
				Width: 320, Height: WidgetCardHeight(widgetmodel.Declaration{Template: widgetmodel.Charts}), Pages: widgetview.Paginate(widgetmodel.Charts, s, 6, 0),
				OnSelect: func() { selected++ }, OnActivate: func() { activated++ }, OnMenu: func(ui.Point) { menus++ },
				Chart: func(_ int, w, h float32, onHover func(*woxview.ChartHover)) widget.Widget {
					return chart.Build(woxview.BuildProps{Width: w, Height: h, OnChartHover: onHover, SuppressChartTooltip: true})
				},
			}
			frame := ui.FrameInfo{Size: ui.Size{Width: p.Width, Height: p.Height}, Scale: 1.5, PixelSize: ui.PixelSize{Width: 480, Height: 126}}
			host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetCard(p) })
			host.AttachServices(actionSearchHostServices{})
			defer host.Dispose()
			draw := func() { host.Frame(&ui.DisplayList{}, frame) }
			draw()
			click := func(at ui.Point, button ui.PointerButton) {
				host.Pointer(ui.PointerEvent{Kind: ui.PointerMove, Position: at})
				host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: button, Position: at})
				draw()
				host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: button, Position: at})
			}
			header, plot := ui.Point{X: 16, Y: 10}, ui.Point{X: 160, Y: 48}
			click(header, ui.PointerButtonPrimary)
			require.Equal(t, 1, selected)
			click(plot, ui.PointerButtonPrimary)
			require.Equal(t, 2, selected, "click inside the plot")
			require.Zero(t, activated)
			click(plot, ui.PointerButtonPrimary)
			require.Equal(t, 1, activated, "double click inside the plot")
			click(plot, ui.PointerButtonSecondary)
			require.Equal(t, 1, menus, "context menu inside the plot")
			host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: plot})
			host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: ui.Point{X: p.Width + 1, Y: plot.Y}})
			require.Equal(t, 2, selected, "releasing outside cancels the click")
			require.Equal(t, 1, activated)
		})
	}
}

// Verify chart collection indices across pages, including a partial last page.
func TestWidgetChartPageBuildsVisibleCharts(t *testing.T) {
	s := &widgetmodel.Snapshot{InstanceId: "charts"}
	for range 5 {
		s.Charts = append(s.Charts, widgetmodel.Chart{Type: widgetmodel.BarChart, Props: json.RawMessage(`{"values":[1]}`)})
	}
	p := WidgetCardProps{Instance: widgetmodel.Instance{Id: "charts", Snapshot: s}, Declaration: widgetmodel.Declaration{Template: widgetmodel.Charts}, Width: 360, Height: 124, PageLabel: "Page %d of %d"}
	p.Pages = widgetview.Paginate(widgetmodel.Charts, s, 6, 0)
	var shown []int
	p.Chart = func(i int, w, h float32, _ func(*woxview.ChartHover)) widget.Widget {
		shown = append(shown, i)
		return widget.Container{Width: w, Height: h}
	}
	host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetCard(p) })
	host.AttachServices(actionSearchHostServices{})
	defer host.Dispose()
	frame := ui.FrameInfo{Size: ui.Size{Width: p.Width, Height: p.Height}, Scale: 1, PixelSize: ui.PixelSize{Width: int(p.Width), Height: int(p.Height)}}
	for i, want := range [][]int{{0, 1}, {2, 3}, {4}} {
		p.Pages.Select(i)
		shown = nil
		host.Frame(&ui.DisplayList{}, frame)
		require.Equal(t, want, shown)
	}
}

// Verify hovering a chart replaces the card header accessory with the hovered point readout without painting an in-plot tooltip.
func TestWidgetChartHoverHeaderReadout(t *testing.T) {
	chartSpec := widgetmodel.Chart{
		Type:  widgetmodel.LineChart,
		Props: json.RawMessage(`{"values":[800,1287,922],"pointLabels":["2026-11-21","2026-11-22","2026-11-23"],"chart":{"hover":true,"crosshair":true,"hoverPoint":true,"valueDecimals":0,"valuePrefix":"DAU "}}`),
	}
	tree, err := widgetview.ParseChart(&chartSpec)
	require.NoError(t, err)
	chart := woxview.NewView()
	chart.SetTree(tree)
	s := &widgetmodel.Snapshot{
		InstanceId:     "dau",
		Title:          "Wox DAU Trend",
		TitleAccessory: []widgetmodel.TextSpan{{Text: "DAU 922"}, {Text: "+9.1%", Tone: widgetmodel.Positive}},
		Chart:          &chartSpec,
	}
	require.NoError(t, s.Validate(widgetmodel.Charts))
	cardTheme := component.ControlTheme{DensityScale: 1, Text: ui.Color{R: 255, G: 255, B: 255, A: 255}, TextSecondary: ui.Color{R: 160, G: 160, B: 160, A: 255}, Surface: ui.Color{B: 255, A: 255}, Success: ui.Color{G: 200, A: 255}}
	p := WidgetCardProps{
		Instance:    widgetmodel.Instance{Id: "dau", Snapshot: s},
		Declaration: widgetmodel.Declaration{Template: widgetmodel.Charts},
		Width:       320,
		Height:      WidgetCardHeight(widgetmodel.Declaration{Template: widgetmodel.Charts}),
		Theme:       cardTheme,
		Pages:       widgetview.Paginate(widgetmodel.Charts, s, 6, 0),
		Chart: func(_ int, w, h float32, onHover func(*woxview.ChartHover)) widget.Widget {
			return chart.Build(woxview.BuildProps{Width: w, Height: h, Theme: cardTheme, IDPrefix: "dau-chart", OnChartHover: onHover, SuppressChartTooltip: true})
		},
	}
	host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetCard(p) })
	host.AttachServices(actionSearchHostServices{})
	defer host.Dispose()
	frame := ui.FrameInfo{Size: ui.Size{Width: p.Width, Height: p.Height}, Scale: 1, PixelSize: ui.PixelSize{Width: int(p.Width), Height: int(p.Height)}}
	host.Frame(&ui.DisplayList{}, frame)
	require.Empty(t, host.Snapshot().Diagnostics)
	_, ok := host.BoundsForKey("widget-dau-title-accessory-0")
	require.True(t, ok)

	// Hover the middle point of the chart plot.
	host.Pointer(ui.PointerEvent{Kind: ui.PointerMove, Position: ui.Point{X: 160, Y: 54}})
	host.Frame(&ui.DisplayList{}, frame)
	require.Empty(t, host.Snapshot().Diagnostics)
	_, ok = host.BoundsForKey("widget-dau-title-accessory-0")
	require.False(t, ok, "default title accessory should be replaced while hovering a chart point")

	// Leaving the card/plot restores the default title accessory.
	host.Pointer(ui.PointerEvent{Kind: ui.PointerLeave})
	host.Frame(&ui.DisplayList{}, frame)
	require.Empty(t, host.Snapshot().Diagnostics)
	_, ok = host.BoundsForKey("widget-dau-title-accessory-0")
	require.True(t, ok, "default title accessory should restore after pointer leave")
}

// The full shortcut and the area it occupies when hidden are both part of the click target.
func TestWidgetItemShortcutBadge(t *testing.T) {
	shortcut := "Ctrl+1"
	if runtime.GOOS == "darwin" {
		shortcut = "Cmd+1"
	}
	for _, hide := range []bool{false, true} {
		var selected, action string
		p := WidgetCardProps{Selected: true, Declaration: widgetmodel.Declaration{HideShortcutBadges: hide},
			OnSelectItem: func(id string) { selected = id }, OnActivateItem: func(_ string, id string) { action = id }}
		host := widget.NewHost(func(ui.FrameInfo) widget.Widget {
			return widgetItemAction(p, "mix", "Rain", "toggle", 1, widget.Container{Width: 150, Height: 24})
		})
		host.AttachServices(actionSearchHostServices{})
		dl := &ui.DisplayList{}
		host.Frame(dl, ui.FrameInfo{Size: ui.Size{Width: 150, Height: 24}, PixelSize: ui.PixelSize{Width: 150, Height: 24}, Scale: 1})
		require.Equal(t, !hide, dl.TextDrawCount() > 0)
		require.True(t, slices.ContainsFunc(host.Snapshot().Tree.Nodes, func(n ui.AccessibilityNode) bool {
			return n.Role == ui.AccessibilityRoleButton && n.Label == "Rain" && n.Description == shortcut
		}))
		pos := ui.Point{X: 140, Y: 12}
		click := func() {
			host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: pos})
			host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: pos})
		}
		click()
		require.Equal(t, "mix", selected)
		require.Empty(t, action, "single click must select without executing")
		click()
		require.Equal(t, "toggle", action, "double click must execute item action")
		host.Dispose()
	}
}

// The whole cell reveals clipped text, including after the card resizes under a still pointer.
func TestWidgetListTruncatedTooltip(t *testing.T) {
	const title = "美股正式开启 23 小时交易！我从币圈看到的变化"
	for _, tc := range []struct {
		name   string
		layout widgetmodel.ListLayout
		item   widgetmodel.Item
		want   string
	}{
		{"article", widgetmodel.ListRows, widgetmodel.Item{Title: title, Id: "story", ActionId: "open"}, title},
		{"subtitle", widgetmodel.ListRows, widgetmodel.Item{Title: "News", Subtitle: title}, "News · " + title},
		{"colored subtitle", widgetmodel.ListRows, widgetmodel.Item{Title: "News", Subtitle: title, SubtitleColor: widgetmodel.Color{Value: "#ff0000"}}, "News · " + title},
		{"accessory", widgetmodel.ListRows, widgetmodel.Item{Title: "CI", Accessory: "Awaiting approval"}, "CI · Awaiting approval"},
		{"text span", widgetmodel.ListRows, widgetmodel.Item{Title: "CI", Accessories: []widgetmodel.TextSpan{{Text: "Pending checks"}}}, "CI · Pending checks"},
		{"tile", widgetmodel.ListTiles, widgetmodel.Item{Title: title}, title},
		{"literal ellipsis", widgetmodel.ListRows, widgetmodel.Item{Title: "More…"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := &widgetmodel.Snapshot{InstanceId: "list", ListLayout: tc.layout, Items: []widgetmodel.Item{tc.item}, Actions: []widgetmodel.Action{{Id: "open", Title: "Open"}}}
				var selected, action string
				p := WidgetCardProps{Instance: widgetmodel.Instance{Id: "list", Snapshot: s}, Declaration: widgetmodel.Declaration{Name: "List", Template: widgetmodel.List},
					Width: 90, Height: 68, Pages: widgetview.Paginate(widgetmodel.List, s, 3, 0),
					OnSelect: func() { selected = "card" }, OnSelectItem: func(id string) { selected = id }, OnActivateItem: func(_ string, id string) { action = id }}
				p.OnHover = func(inside bool) { p.Hovered = inside }
				host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetCard(p) })
				defer host.Dispose()
				host.AttachServices(actionSearchHostServices{})
				render := func() {
					host.Frame(&ui.DisplayList{}, ui.FrameInfo{Size: ui.Size{Width: 400, Height: 200}, PixelSize: ui.PixelSize{Width: 600, Height: 300}, Scale: 1.5})
				}
				render()
				pos := ui.Point{X: 11, Y: 14} // Inside the row padding, outside the text.
				host.Pointer(ui.PointerEvent{Kind: ui.PointerMove, Position: ui.Point{X: 5, Y: 14}})
				require.True(t, p.Hovered)
				host.Pointer(ui.PointerEvent{Kind: ui.PointerMove, Position: pos})
				render()
				require.Equal(t, tc.item.ActionId == "", p.Hovered)
				require.False(t, host.HasOverlay())
				time.Sleep(component.HoverTooltipDelay)
				render()
				require.False(t, host.HasOverlay(), "widget tooltip must wait longer than the default control dwell")
				time.Sleep(widgetHoverTooltipDelay - component.HoverTooltipDelay)
				render()
				render()
				require.Equal(t, tc.want != "", host.HasOverlay())
				require.False(t, host.HasInteractiveOverlay(), "hover tooltip must not be treated as an interactive overlay")
				if tc.want != "" {
					require.True(t, slices.ContainsFunc(host.Snapshot().Tree.Nodes, func(n ui.AccessibilityNode) bool {
						return n.AutomationID == "widget-list-list-0/hint" && n.Label == tc.want
					}))
				}
				host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: pos})
				host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: pos})
				if tc.item.ActionId != "" {
					require.Equal(t, tc.item.Id, selected)
					require.Empty(t, action)
					host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: pos})
					host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: pos})
					require.Equal(t, tc.item.ActionId, action)
				} else {
					require.Equal(t, "card", selected)
					require.Empty(t, action)
				}
				p.Width = 400
				render()
				require.False(t, host.HasOverlay())
			})
		})
	}
}

// Explicit icon hints take priority over the row hint without breaking row activation.
func TestWidgetListNestedTooltip(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		item := widgetmodel.Item{Id: "article", Title: "A long title for a narrow article card", Icon: "feed", IconTooltip: "Source", ActionId: "open"}
		s := &widgetmodel.Snapshot{InstanceId: "feed", Items: []widgetmodel.Item{item}, Actions: []widgetmodel.Action{{Id: "open", Title: "Open"}}}
		var selected, action string
		p := WidgetCardProps{Instance: widgetmodel.Instance{Id: "feed", Snapshot: s}, Declaration: widgetmodel.Declaration{Name: "News", Template: widgetmodel.List},
			Width: 160, Height: 68, Pages: widgetview.Paginate(widgetmodel.List, s, 3, 0), Selected: true,
			Image:        func(string, float32) *ui.Image { return nil },
			OnSelectItem: func(id string) { selected = id }, OnActivateItem: func(_ string, id string) { action = id }}
		host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetCard(p) })
		defer host.Dispose()
		host.AttachServices(actionSearchHostServices{})
		render := func() {
			host.Frame(&ui.DisplayList{}, ui.FrameInfo{Size: ui.Size{Width: 400, Height: 200}, Scale: 2, PixelSize: ui.PixelSize{Width: 800, Height: 400}})
		}
		render()
		icon, ok := host.BoundsForKey("widget-feed-list-0-icon/trigger")
		require.True(t, ok)
		iconPos := ui.Point{X: icon.X + 1, Y: icon.Y + 1}
		hover := func(pos ui.Point, want widget.Key) {
			t.Helper()
			host.Pointer(ui.PointerEvent{Kind: ui.PointerMove, Position: pos})
			require.False(t, host.HasOverlay())
			time.Sleep(component.HoverTooltipDelay)
			render()
			require.False(t, host.HasOverlay())
			time.Sleep(widgetHoverTooltipDelay - component.HoverTooltipDelay)
			render()
			require.Equal(t, want, host.OverlayOwner())
			require.True(t, slices.ContainsFunc(host.Snapshot().Tree.Nodes, func(n ui.AccessibilityNode) bool {
				return n.AutomationID == "widget-item-feed-article" && n.Hovered
			}))
		}
		hover(iconPos, "widget-feed-list-0-icon/trigger")
		host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: iconPos})
		host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: iconPos})
		require.Equal(t, "article", selected)
		require.Empty(t, action)
		host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: iconPos})
		host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: iconPos})
		require.Equal(t, "open", action)
		hover(ui.Point{X: 80, Y: 14}, "widget-feed-list-0/trigger")
		hover(iconPos, "widget-feed-list-0-icon/trigger")
		host.Pointer(ui.PointerEvent{Kind: ui.PointerLeave})
		require.False(t, host.HasOverlay())
		p.Preview = true
		render()
		host.Pointer(ui.PointerEvent{Kind: ui.PointerMove, Position: iconPos})
		time.Sleep(widgetHoverTooltipDelay)
		render()
		require.False(t, host.HasOverlay())
	})
}

// Row and tile layouts must expose and hit-test each action on the selected page.
func TestWidgetListPageAtFractionalScale(t *testing.T) {
	s := &widgetmodel.Snapshot{InstanceId: "list"}
	for n := 1; n <= 10; n++ {
		name := fmt.Sprintf("Build %d", n)
		s.Items = append(s.Items, widgetmodel.Item{Id: name, Title: name, Accessory: "Passed", ActionId: name})
		s.Actions = append(s.Actions, widgetmodel.Action{Id: name, Title: name})
	}
	for _, layout := range []widgetmodel.ListLayout{widgetmodel.ListRows, widgetmodel.ListTiles} {
		for _, heading := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/title=%t", layout, heading), func(t *testing.T) {
				s.ListLayout = layout
				p := WidgetCardProps{Instance: widgetmodel.Instance{Id: "list", Snapshot: s}, Declaration: widgetmodel.Declaration{Name: "Builds", Template: widgetmodel.List}, Width: 360, PageLabel: "Page %d of %d"}
				if heading {
					p.Declaration.Title = "Active builds"
				}
				p.Height = WidgetCardHeight(p.Declaration)
				p.Pages = widgetview.Paginate(widgetmodel.List, s, 6, 0)
				p.OnPage = p.Pages.Select
				var selectedItems, actions []string
				p.OnSelectItem = func(id string) { selectedItems = append(selectedItems, id) }
				p.OnActivateItem = func(_ string, id string) { actions = append(actions, id) }
				p.OnHover = func(inside bool) { p.Hovered = inside }
				var menuItem string
				var menuAt ui.Point
				p.OnItemMenu = func(id string, pos ui.Point) { menuItem, menuAt = id, pos }
				host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetCard(p) })
				defer host.Dispose()
				host.AttachServices(actionSearchHostServices{})
				frame := ui.FrameInfo{Size: ui.Size{Width: p.Width, Height: p.Height}, PixelSize: ui.PixelSize{Width: 540, Height: int(p.Height * 1.5)}, Scale: 1.5}
				host.Frame(&ui.DisplayList{}, frame)
				firstCell, ok := host.BoundsForKey("widget-item-list-Build 1")
				require.True(t, ok)
				top := float32(widgetCardVerticalInset)
				if heading {
					top += widgetCardHeaderHeight + widgetCardContentGap
				}
				require.Equal(t, top, firstCell.Y)
				require.GreaterOrEqual(t, firstCell.Height, float32(20))
				bounds, ok := host.BoundsForKey("widget-page-list-2")
				require.True(t, ok)
				require.Equal(t, float32(18), bounds.Width)
				require.InDelta(t, p.Width, bounds.X+bounds.Width, 0.01)
				if p.Pages.Count() == 2 {
					require.Equal(t, float32(18), bounds.Height)
				} else {
					require.Equal(t, float32(7), bounds.Height)
				}
				pos := ui.Point{X: bounds.X + bounds.Width - 1, Y: bounds.Y + bounds.Height - 1}
				host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: pos})
				host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: pos})
				p.Selected = true
				host.Frame(&ui.DisplayList{}, frame)
				got := host.Snapshot()
				require.Empty(t, got.Diagnostics)
				card := slices.IndexFunc(got.Tree.Nodes, func(n ui.AccessibilityNode) bool { return n.AutomationID == "widget-card-list" })
				require.NotEqual(t, -1, card)
				if layout == widgetmodel.ListRows {
					require.Equal(t, "Build 7, Build 8, Build 9, Build 10", got.Tree.Nodes[card].Value)
				} else {
					require.Equal(t, "Build 3, Build 4", got.Tree.Nodes[card].Value)
				}
				dot := slices.IndexFunc(got.Tree.Nodes, func(n ui.AccessibilityNode) bool { return n.AutomationID == "widget-page-list-2" })
				require.NotEqual(t, -1, dot)
				require.True(t, got.Tree.Nodes[dot].Selected)
				require.Equal(t, got.Tree.Nodes[dot].Label, got.Tree.Nodes[card].Description)

				first, _ := p.Pages.Range()
				for index, item := range s.Items[first : first+2] {
					id := "widget-item-list-" + item.Id
					shortcut := strings.Join(component.FormatHotkeyLabels(WidgetItemHotkey(index+1)), "+")
					require.True(t, slices.ContainsFunc(got.Tree.Nodes, func(n ui.AccessibilityNode) bool {
						return n.AutomationID == id && n.Description == shortcut
					}))
					bounds, ok := host.BoundsForKey(widget.Key(id))
					require.True(t, ok)
					pos := ui.Point{X: bounds.X + bounds.Width - 1, Y: bounds.Y + bounds.Height - 1}
					host.Pointer(ui.PointerEvent{Kind: ui.PointerMove, Position: pos})
					host.Frame(&ui.DisplayList{}, frame)
					var hovered []string
					for _, n := range host.Snapshot().Tree.Nodes {
						if n.Hovered {
							hovered = append(hovered, n.AutomationID)
						}
					}
					require.Equal(t, []string{id}, hovered)
					host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonSecondary, Position: pos})
					host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonSecondary, Position: pos})
					require.Equal(t, item.Id, menuItem)
					require.Equal(t, pos, menuAt)
					require.Empty(t, actions)
					host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: pos})
					host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: pos})
					require.Equal(t, []string{item.Id}, selectedItems)
					require.Empty(t, actions)
					host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: pos})
					host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: pos})
					require.Equal(t, []string{item.ActionId}, actions)
					selectedItems, actions = nil, nil
				}
			})
		}
	}
}

// On devices without gesture phases, smooth input re-arms after 80 ms of quiet.
// Ordinary mouse notches remain independent of this timeout.
func TestCardWheelPaging(t *testing.T) {
	p := cardPagerProps{pages: 4}
	p.step = func(delta int) { p.index += delta }
	var state cardPagerState
	now := time.Now()
	scroll := func(x, y float32, gap time.Duration) bool {
		now = now.Add(gap)
		return state.scroll(p, ui.PointerEvent{Scroll: ui.Point{X: x, Y: y}}, now)
	}
	require.False(t, scroll(0, 40, 0))
	for range 16 {
		require.True(t, scroll(0, -5, 8*time.Millisecond))
	}
	require.Equal(t, 1, p.index)
	require.True(t, scroll(0, -40, 79*time.Millisecond))
	require.Equal(t, 1, p.index)
	require.True(t, scroll(0, -5, 80*time.Millisecond))
	require.True(t, scroll(0, -35, 8*time.Millisecond))
	require.Equal(t, 2, p.index)
	require.False(t, scroll(-40, 0, time.Second))
	require.False(t, scroll(-40, -10, time.Second))
	require.Equal(t, 2, p.index)
	require.True(t, scroll(10, -40, time.Second))
	require.Equal(t, 3, p.index)
	require.False(t, scroll(0, -40, time.Second))
	require.True(t, scroll(0, 40, 20*time.Millisecond))
	require.Equal(t, 2, p.index)
	require.True(t, scroll(0, 40, 8*time.Millisecond))
	require.Equal(t, 1, p.index)
}

func TestCardDiscreteWheelPaging(t *testing.T) {
	p := cardPagerProps{pages: 6}
	p.step = func(delta int) { p.index += delta }
	var state cardPagerState
	now := time.Now()
	scroll := func(ticks float64, gap time.Duration) bool {
		now = now.Add(gap)
		return state.scroll(p, ui.PointerEvent{WheelTicks: ticks}, now)
	}
	require.False(t, scroll(.25, 0))
	for range 4 {
		require.True(t, scroll(-.25, time.Second))
	}
	require.Equal(t, 1, p.index)
	require.True(t, scroll(-2, time.Millisecond))
	require.Equal(t, 3, p.index)
	require.True(t, scroll(-.75, time.Millisecond))
	require.True(t, scroll(.5, time.Millisecond))
	require.True(t, scroll(.5, time.Millisecond))
	require.Equal(t, 2, p.index)
	require.False(t, state.scroll(p, ui.PointerEvent{Scroll: ui.Point{X: -40}, WheelTicks: -1}, now.Add(time.Second)))
	require.Equal(t, 2, p.index)
}

// A long stroke and its momentum turn once. Another stroke can begin at once,
// or the fingers can briefly pause on the pad before continuing.
func TestCardTouchpadPaging(t *testing.T) {
	p := cardPagerProps{pages: 4}
	p.step = func(delta int) { p.index += delta }
	var state cardPagerState
	now := time.Now()
	scroll := func(phase ui.ScrollPhase, y float32) bool {
		now = now.Add(8 * time.Millisecond)
		return state.scroll(p, ui.PointerEvent{Scroll: ui.Point{Y: y}, ScrollPhase: phase}, now)
	}
	require.True(t, scroll(ui.ScrollPhaseBegan, -15))
	require.True(t, scroll(ui.ScrollPhaseDirect, -30))
	require.Equal(t, 1, p.index)
	require.True(t, scroll(ui.ScrollPhaseDirect, 3))
	require.True(t, scroll(ui.ScrollPhaseDirect, -60))
	require.Equal(t, 1, p.index)
	require.True(t, scroll(ui.ScrollPhaseMomentum, -100))
	require.Equal(t, 1, p.index)

	scroll(ui.ScrollPhaseBegan, 0)
	require.True(t, scroll(ui.ScrollPhaseDirect, -35))
	require.Equal(t, 1, p.index)
	require.True(t, scroll(ui.ScrollPhaseDirect, -11))
	require.Equal(t, 2, p.index)
	require.True(t, scroll(ui.ScrollPhaseDirect, -45))
	require.Equal(t, 2, p.index)
	now = now.Add(72 * time.Millisecond) // plus the next 8 ms event interval
	require.True(t, scroll(ui.ScrollPhaseDirect, -40))
	require.Equal(t, 3, p.index)
	require.True(t, scroll(ui.ScrollPhaseDirect, -15))
	require.True(t, scroll(ui.ScrollPhaseMomentum, -48))
	require.False(t, scroll(ui.ScrollPhaseBegan, -20))
	require.False(t, scroll(ui.ScrollPhaseMomentum, -40))
	require.Equal(t, 3, p.index)

	require.True(t, scroll(ui.ScrollPhaseBegan, 40))
	require.True(t, scroll(ui.ScrollPhaseDirect, 30))
	require.True(t, scroll(ui.ScrollPhaseDirect, -10))
	require.Equal(t, 2, p.index)
	require.True(t, scroll(ui.ScrollPhaseDirect, -30))
	require.Equal(t, 3, p.index)

	require.False(t, state.scroll(p, ui.PointerEvent{Scroll: ui.Point{X: 40}, ScrollPhase: ui.ScrollPhaseBegan}, now.Add(8*time.Millisecond)))
	require.False(t, state.scroll(p, ui.PointerEvent{Scroll: ui.Point{X: 40}, ScrollPhase: ui.ScrollPhaseDirect}, now.Add(16*time.Millisecond)))
	require.False(t, state.scroll(p, ui.PointerEvent{Scroll: ui.Point{X: 40}, ScrollPhase: ui.ScrollPhaseMomentum}, now.Add(24*time.Millisecond)))
	require.Equal(t, 3, p.index)
}

// Empty, loaded and failed must remain distinct in both the manager and the launcher, at the same card width.
func TestWidgetEmptyStateTransitions(t *testing.T) {
	for _, preview := range []bool{false, true} {
		s := widgetmodel.Snapshot{InstanceId: "focus", EmptyState: &widgetmodel.EmptyState{Title: "Ready?", Subtitle: "Start session"}, Actions: []widgetmodel.Action{{Id: "start", Title: "Start"}}}
		p := WidgetCardProps{Instance: widgetmodel.Instance{Id: "focus", Snapshot: &s}, Declaration: widgetmodel.Declaration{Name: "Focus", Icon: "app", Template: widgetmodel.Timer}, Width: 160, Height: 68, Preview: preview, NoData: "No data", Unavailable: "Unavailable"}
		selects, calls := 0, 0
		p.OnSelect = func() { selects++ }
		p.OnActivate = func() { calls++ }
		var icons []string
		p.Image = func(src string, _ float32) *ui.Image { icons = append(icons, src); return nil }
		host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetCard(p) })
		host.AttachServices(actionSearchHostServices{})
		frame := ui.FrameInfo{Size: ui.Size{Width: p.Width, Height: p.Height}, PixelSize: ui.PixelSize{Width: 240, Height: 102}, Scale: 1.5}
		host.Frame(&ui.DisplayList{}, frame)
		require.Empty(t, host.Snapshot().Diagnostics)
		require.Equal(t, []string{"app"}, icons)
		require.True(t, slices.ContainsFunc(host.Snapshot().Tree.Nodes, func(n ui.AccessibilityNode) bool { return n.Value == "Ready? Start session" }))
		pos := ui.Point{X: 45, Y: 35}
		host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: pos})
		host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: pos})
		if preview {
			require.Zero(t, selects)
			require.Zero(t, calls)
		} else {
			require.Equal(t, 1, selects)
			require.Zero(t, calls, "empty state single click must select instead of executing")
			host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: pos})
			host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: pos})
			require.Equal(t, 1, calls, "empty state double click must execute")
		}
		s.Timer = &widgetmodel.Clock{EndsAtMs: 12000, PausedAtMs: 2000, DurationMs: 12000}
		host.Frame(&ui.DisplayList{}, frame)
		_, ok := host.BoundsForKey("widget-clock-focus")
		require.True(t, ok)
		s.Timer = nil
		s.EmptyState = nil
		host.Frame(&ui.DisplayList{}, frame)
		require.True(t, slices.ContainsFunc(host.Snapshot().Tree.Nodes, func(n ui.AccessibilityNode) bool { return n.Value == "Focus No data" }))
		host.Dispose()
	}
}

// Message cards anchor their manifest icon in the top-left header slot to match
// every other widget card, and horizontally center empty-state body copy.
func TestWidgetMessageCorner(t *testing.T) {
	icon, err := ui.NewImage(&image.RGBA{Pix: []byte{255, 0, 0, 255}, Stride: 4, Rect: image.Rect(0, 0, 1, 1)})
	require.NoError(t, err)
	var findText func(widget.Widget, string) (widget.TextBlock, bool)
	findText = func(w widget.Widget, value string) (widget.TextBlock, bool) {
		switch node := w.(type) {
		case widget.TextBlock:
			return node, node.Value == value
		case widget.Semantics:
			return findText(node.Child, value)
		case widget.Gesture:
			return findText(node.Child, value)
		case widget.Container:
			return findText(node.Child, value)
		case widget.Clip:
			return findText(node.Child, value)
		case widget.Align:
			return findText(node.Child, value)
		case widget.Expanded:
			return findText(node.Child, value)
		case widget.Flex:
			for _, child := range node.Children {
				if found, ok := findText(child, value); ok {
					return found, true
				}
			}
		}
		return widget.TextBlock{}, false
	}
	for _, tc := range []struct {
		name         string
		kind         widgetmodel.Template
		decl         widgetmodel.Declaration
		snapshot     *widgetmodel.Snapshot
		height       float32
		headerText   string
		bodyText     string
		wantCentered bool
	}{
		{
			name:         "list-empty-subtitle",
			kind:         widgetmodel.List,
			decl:         widgetmodel.Declaration{Name: "Widget", Template: widgetmodel.List, Icon: "app"},
			snapshot:     &widgetmodel.Snapshot{InstanceId: "sample", EmptyState: &widgetmodel.EmptyState{Title: "Ready?", Subtitle: "Start session"}},
			height:       68,
			headerText:   "Ready?",
			bodyText:     "Start session",
			wantCentered: true,
		},
		{
			name:         "list-single-line-empty",
			kind:         widgetmodel.List,
			decl:         widgetmodel.Declaration{Name: "Unread notifications", Title: "Unread notifications", Template: widgetmodel.List, Icon: "app"},
			snapshot:     &widgetmodel.Snapshot{InstanceId: "sample", EmptyState: &widgetmodel.EmptyState{Title: "No unread notifications"}},
			height:       90,
			headerText:   "Unread notifications",
			bodyText:     "No unread notifications",
			wantCentered: true,
		},
		{
			name:         "list-empty-title",
			kind:         widgetmodel.List,
			decl:         widgetmodel.Declaration{Name: "Plugin Processes", Title: "Plugin Processes", TitleIcon: "app", Template: widgetmodel.List, Icon: "app"},
			snapshot:     &widgetmodel.Snapshot{InstanceId: "sample", Title: "No running plugins", Items: []widgetmodel.Item{}},
			height:       90,
			headerText:   "Plugin Processes",
			bodyText:     "No running plugins",
			wantCentered: true,
		},
		{
			name:         "timer-empty",
			kind:         widgetmodel.Timer,
			decl:         widgetmodel.Declaration{Name: "Widget", Template: widgetmodel.Timer, Icon: "app"},
			snapshot:     &widgetmodel.Snapshot{InstanceId: "sample", EmptyState: &widgetmodel.EmptyState{Title: "Ready?", Subtitle: "Start session"}},
			height:       68,
			headerText:   "Ready?",
			bodyText:     "Start session",
			wantCentered: true,
		},
		{
			name:         "status",
			kind:         widgetmodel.Status,
			decl:         widgetmodel.Declaration{Name: "Widget", Template: widgetmodel.Status, Icon: "app"},
			snapshot:     &widgetmodel.Snapshot{InstanceId: "sample", Status: &widgetmodel.StatusData{Title: "Ready", Description: "Operational"}},
			height:       68,
			bodyText:     "Operational",
			wantCentered: false,
		},
	} {
		p := WidgetCardProps{Instance: widgetmodel.Instance{Id: "sample", Snapshot: tc.snapshot}, Declaration: tc.decl, Width: 160, Height: tc.height, Preview: true, Image: func(string, float32) *ui.Image { return icon }}
		card := WidgetCard(p)
		if tc.headerText != "" {
			header, ok := findText(card, tc.headerText)
			require.True(t, ok, tc.name)
			require.False(t, header.Centered, tc.name)
		}
		body, ok := findText(card, tc.bodyText)
		require.True(t, ok, tc.name)
		require.Equal(t, tc.wantCentered, body.Centered, tc.name)
		require.Equal(t, float32(140), body.Width, tc.name)

		host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return card })
		host.AttachServices(actionSearchHostServices{})
		dl := &ui.DisplayList{}
		host.Frame(dl, ui.FrameInfo{Size: ui.Size{Width: 160, Height: tc.height}, PixelSize: ui.PixelSize{Width: 240, Height: int(tc.height * 1.5)}, Scale: 1.5})
		require.Empty(t, host.Snapshot().Diagnostics, tc.name)
		r, err := ui.NewSoftwareRenderer(160, int(tc.height))
		require.NoError(t, err)
		require.NoError(t, r.Render(dl))
		require.Equal(t, uint8(255), r.RGBA().RGBAAt(16, 12).R, tc.name)
		require.Zero(t, r.RGBA().RGBAAt(141, 12).R, tc.name)
		if tc.name == "list-single-line-empty" {
			require.True(t, slices.ContainsFunc(host.Snapshot().Tree.Nodes, func(n ui.AccessibilityNode) bool { return n.Value == "No unread notifications" }))
		}
		host.Dispose()
	}
}

// EmptyState.Icon paints centered above the empty-state copy while keeping the card icon in the header.
func TestWidgetEmptyStateIconCentered(t *testing.T) {
	headerIcon, err := ui.NewImage(&image.RGBA{Pix: []byte{255, 0, 0, 255}, Stride: 4, Rect: image.Rect(0, 0, 1, 1)})
	require.NoError(t, err)
	emptyIcon, err := ui.NewImage(&image.RGBA{Pix: []byte{0, 0, 255, 255}, Stride: 4, Rect: image.Rect(0, 0, 1, 1)})
	require.NoError(t, err)
	secondary := ui.Color{R: 120, G: 130, B: 140, A: 255}
	selectedSub := ui.Color{R: 210, G: 220, B: 230, A: 255}

	for _, tc := range []struct {
		name     string
		decl     widgetmodel.Declaration
		height   float32
		selected bool
		wantTint ui.Color
	}{
		{
			name:     "headered-list-unselected",
			decl:     widgetmodel.Declaration{Name: "Unread notifications", Title: "Unread notifications", TitleIcon: "app", Template: widgetmodel.List, Icon: "app"},
			height:   90,
			selected: false,
			wantTint: secondary,
		},
		{
			name:     "headered-list-selected",
			decl:     widgetmodel.Declaration{Name: "Unread notifications", Title: "Unread notifications", TitleIcon: "app", Template: widgetmodel.List, Icon: "app"},
			height:   90,
			selected: true,
			wantTint: selectedSub,
		},
		{
			name:     "compact-timer",
			decl:     widgetmodel.Declaration{Name: "Focus", Template: widgetmodel.Timer, Icon: "app"},
			height:   68,
			selected: false,
			wantTint: secondary,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var gotTint ui.Color
			snapshot := &widgetmodel.Snapshot{
				InstanceId: "empty-icon",
				EmptyState: &widgetmodel.EmptyState{
					Title:    "No unread notifications",
					Icon:     "inbox",
					IconTint: widgetmodel.Color{Value: "$textSecondary"},
				},
			}
			for _, density := range []float32{0.9, 1.0, 1.2} {
				gotTint = ui.Color{}
				p := WidgetCardProps{
					Instance:         widgetmodel.Instance{Id: "empty-icon", Snapshot: snapshot},
					Declaration:      tc.decl,
					Width:            160,
					Height:           tc.height * density,
					Selected:         tc.selected,
					SelectedSubtitle: selectedSub,
					Theme:            component.ControlTheme{DensityScale: density, Text: ui.Color{R: 255, G: 255, B: 255, A: 255}, TextSecondary: secondary, SelectionText: ui.Color{R: 255, G: 255, B: 255, A: 255}},
					Preview:          true,
					Image: func(src string, _ float32) *ui.Image {
						if src == "inbox" {
							return emptyIcon
						}
						return headerIcon
					},
					TintedImage: func(src string, _ float32, tint ui.Color) *ui.Image {
						require.Equal(t, "inbox", src)
						gotTint = tint
						return emptyIcon
					},
				}
				host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetCard(p) })
				host.AttachServices(actionSearchHostServices{})
				dl := &ui.DisplayList{}
				host.Frame(dl, ui.FrameInfo{Size: ui.Size{Width: 160, Height: p.Height}, PixelSize: ui.PixelSize{Width: 160, Height: int(p.Height)}, Scale: 1})
				require.Empty(t, host.Snapshot().Diagnostics)
				require.Equal(t, tc.wantTint, gotTint)
				if density == 1.0 && tc.height == 90 {
					r, err := ui.NewSoftwareRenderer(160, int(p.Height))
					require.NoError(t, err)
					require.NoError(t, r.Render(dl))
					require.Equal(t, uint8(255), r.RGBA().RGBAAt(16, 12).R)
					require.Equal(t, uint8(255), r.RGBA().RGBAAt(80, 44).B)
					require.Zero(t, r.RGBA().RGBAAt(20, 44).B)
					require.Zero(t, r.RGBA().RGBAAt(140, 44).B)
				}
				host.Dispose()
			}
		})
	}
}

// A null sample must leave the background untouched between the two visible line segments.
func TestWidgetSeriesDrawsGaps(t *testing.T) {
	v := float64(50)
	low, high := float64(0), float64(100)
	series := widgetmodel.LineSeries{Color: widgetmodel.Color{Light: "#ff0000", Dark: "#0000ff"}, Min: &low, Max: &high, Values: []*float64{&v, &v, nil, &v, &v}}
	for _, dark := range []bool{false, true} {
		dl := &ui.DisplayList{}
		p := WidgetCardProps{Theme: component.ControlTheme{Dark: dark}}
		widget.PaintStateless(nil, widgetSeries(p, &series, 100, 40), dl, ui.Rect{Width: 100, Height: 40})
		r, err := ui.NewSoftwareRenderer(100, 40)
		require.NoError(t, err)
		require.NoError(t, r.Render(dl))
		for _, x := range []int{10, 90} {
			pixel := r.RGBA().RGBAAt(x, 20)
			if dark {
				require.Equal(t, uint8(255), pixel.B)
			} else {
				require.Equal(t, uint8(255), pixel.R)
			}
		}
		require.Zero(t, r.RGBA().RGBAAt(50, 20).A)
	}
}

// A single chart uses the card width while preserving space above the line for its heading.
func TestWidgetSingleSeriesReachesCardEdges(t *testing.T) {
	value := float64(3)
	s := &widgetmodel.Snapshot{InstanceId: "series", Charts: []widgetmodel.Chart{{
		Type: widgetmodel.LineChart, Title: "Latency",
		Series: &widgetmodel.LineSeries{Color: widgetmodel.Color{Value: "#ff0000"}, Values: []*float64{&value, &value}},
	}}}
	p := WidgetCardProps{Width: 160, Height: 68, Preview: true, Declaration: widgetmodel.Declaration{Template: widgetmodel.Charts},
		Instance: widgetmodel.Instance{Id: s.InstanceId, Snapshot: s}, Pages: widgetview.Paginate(widgetmodel.Charts, s, 12, 0)}
	host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetCard(p) })
	defer host.Dispose()
	host.AttachServices(actionSearchHostServices{})
	dl := &ui.DisplayList{}
	host.Frame(dl, ui.FrameInfo{Size: ui.Size{Width: 160, Height: 68}, PixelSize: ui.PixelSize{Width: 160, Height: 68}, Scale: 1})
	r, err := ui.NewSoftwareRenderer(160, 68)
	require.NoError(t, err)
	require.NoError(t, r.Render(dl))
	for _, x := range []int{1, 158} {
		hasLine := false
		for y := 20; y < 67; y++ {
			if r.RGBA().RGBAAt(x, y).R == 255 {
				hasLine = true
				break
			}
		}
		require.True(t, hasLine, "missing line at x=%d", x)
	}
}

func TestWidgetSeriesDecimatesDenseRunAndPreservesGaps(t *testing.T) {
	low, high := float64(0), float64(100)
	values := make([]*float64, 401)
	for i := range values {
		if i >= 190 && i <= 210 {
			continue
		}
		v := float64(50)
		if i == 100 {
			v = 100
		}
		values[i] = &v
	}
	series := widgetmodel.LineSeries{Color: widgetmodel.Color{Value: "#ff0000"}, Min: &low, Max: &high, Values: values}
	dl := &ui.DisplayList{}
	widget.PaintStateless(nil, widgetSeries(WidgetCardProps{}, &series, 170, 40), dl, ui.Rect{Width: 170, Height: 40})
	require.Less(t, dl.CommandCount(), 160, "dense widgetSeries must decimate sub-pixel segments")

	r, err := ui.NewSoftwareRenderer(170, 40)
	require.NoError(t, err)
	require.NoError(t, r.Render(dl))
	require.Zero(t, r.RGBA().RGBAAt(85, 20).A, "gap at midpoint must stay transparent")
	hasSpike := false
	for x := 40; x <= 45; x++ {
		for y := 0; y <= 4; y++ {
			if r.RGBA().RGBAAt(x, y).R > 200 {
				hasSpike = true
				break
			}
		}
	}
	require.True(t, hasSpike, "decimated widgetSeries must preserve peak extrema")
}

// Cards with explicit CardActionIds and media card bodies select on single click and activate on double click,
// while inline transport buttons and pagination dots stay single-click.
func TestWidgetCardExplicitActionRequiresDoubleClick(t *testing.T) {
	t.Run("explicit card action", func(t *testing.T) {
		s := &widgetmodel.Snapshot{
			InstanceId:    "weather",
			Stats:         []widgetmodel.Metric{{Id: "temp", Value: "11°C", Label: "Soochow", Tooltip: "Light rain · Feels like 8°C", ActionIds: []string{"open"}}},
			CardActionIds: []string{"open"},
			Actions:       []widgetmodel.Action{{Id: "open", Title: "Open weather"}},
		}
		selects, activates, menus := 0, 0, 0
		p := WidgetCardProps{
			Instance: widgetmodel.Instance{Id: "weather", Snapshot: s},
			Declaration: widgetmodel.Declaration{
				Name: "Soochow", Template: widgetmodel.Stats,
			},
			Width: 180, Height: 68, Pages: widgetview.Paginate(widgetmodel.Stats, s, 4, 0),
			OnSelect:   func() { selects++ },
			OnActivate: func() { activates++ },
			OnMenu:     func(ui.Point) { menus++ },
		}
		host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetCard(p) })
		defer host.Dispose()
		host.AttachServices(actionSearchHostServices{})
		frame := ui.FrameInfo{Size: ui.Size{Width: p.Width, Height: p.Height}, PixelSize: ui.PixelSize{Width: 180, Height: 68}, Scale: 1}
		host.Frame(&ui.DisplayList{}, frame)
		metricBounds, ok := host.BoundsForKey("widget-weather-metric-0/trigger")
		require.True(t, ok, "metric tooltip trigger must exist")
		pos := ui.Point{X: metricBounds.X + metricBounds.Width/2, Y: metricBounds.Y + metricBounds.Height/2}
		host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: pos})
		host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: pos})
		require.Equal(t, 1, selects, "clicking a stats metric with a tooltip must select the card")
		require.Zero(t, activates)
		host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: pos})
		host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: pos})
		require.Equal(t, 1, activates, "double-clicking a stats metric with a tooltip must activate the card")
		host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonSecondary, Position: pos})
		host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonSecondary, Position: pos})
		require.Equal(t, 1, menus, "right-clicking a stats metric with a tooltip must open the card menu")
	})

	t.Run("multi-ring stats without item actions defer clicks to card", func(t *testing.T) {
		f1, f2 := 0.4, 0.7
		s := &widgetmodel.Snapshot{
			InstanceId: "load",
			Stats: []widgetmodel.Metric{
				{Label: "CPU", Value: "40%", Fraction: &f1, Tooltip: "CPU usage"},
				{Label: "RAM", Value: "70%", Fraction: &f2, Tooltip: "RAM usage"},
			},
			CardActionIds: []string{"open"},
			Actions:       []widgetmodel.Action{{Id: "open", Title: "Open monitor"}},
		}
		selects, activates := 0, 0
		p := WidgetCardProps{
			Instance: widgetmodel.Instance{Id: "load", Snapshot: s}, Declaration: widgetmodel.Declaration{Name: "System", Template: widgetmodel.Stats},
			Width: 260, Height: 68, Pages: widgetview.Paginate(widgetmodel.Stats, s, 6, 0),
			OnSelect: func() { selects++ }, OnActivate: func() { activates++ },
		}
		host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetCard(p) })
		defer host.Dispose()
		host.AttachServices(actionSearchHostServices{})
		host.Frame(&ui.DisplayList{}, ui.FrameInfo{Size: ui.Size{Width: p.Width, Height: p.Height}, PixelSize: ui.PixelSize{Width: 260, Height: 68}, Scale: 1})
		b, ok := host.BoundsForKey("widget-load-metric-0/trigger")
		require.True(t, ok)
		pos := ui.Point{X: b.X + b.Width/2, Y: b.Y + b.Height/2}
		host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: pos})
		host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: pos})
		require.Equal(t, 1, selects)
		require.Zero(t, activates)
		host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: pos})
		host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: pos})
		require.Equal(t, 1, activates)
	})

	t.Run("media card body vs transport buttons", func(t *testing.T) {
		s := &widgetmodel.Snapshot{
			InstanceId:    "music",
			Media:         &widgetmodel.MediaData{Title: "Song", Subtitle: "Artist", PlayPauseActionId: "toggle", NextActionId: "next"},
			CardActionIds: []string{},
			Actions:       []widgetmodel.Action{{Id: "toggle", Title: "Play"}, {Id: "next", Title: "Next"}},
		}
		selects, activates := 0, 0
		var inlineActions []string
		p := WidgetCardProps{
			Instance:    widgetmodel.Instance{Id: "music", Snapshot: s},
			Declaration: widgetmodel.Declaration{Name: "Media", Template: widgetmodel.Media},
			Width:       260, Height: 84,
			OnSelect:   func() { selects++ },
			OnActivate: func() { activates++ },
			OnAction:   func(id string) { inlineActions = append(inlineActions, id) },
		}
		host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetCard(p) })
		defer host.Dispose()
		host.AttachServices(actionSearchHostServices{})
		frame := ui.FrameInfo{Size: ui.Size{Width: p.Width, Height: p.Height}, PixelSize: ui.PixelSize{Width: 260, Height: 84}, Scale: 1}
		host.Frame(&ui.DisplayList{}, frame)

		// Single-clicking the media card body selects; double-clicking activates.
		bodyPos := ui.Point{X: 20, Y: 20}
		host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: bodyPos})
		host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: bodyPos})
		require.Equal(t, 1, selects)
		require.Zero(t, activates)
		require.Empty(t, inlineActions)
		host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: bodyPos})
		host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: bodyPos})
		require.Equal(t, 1, activates)

		// Explicit transport button still triggers on a single click.
		toggleBounds, ok := host.BoundsForKey("widget-music-toggle")
		require.True(t, ok)
		togglePos := ui.Point{X: toggleBounds.X + toggleBounds.Width/2, Y: toggleBounds.Y + toggleBounds.Height/2}
		host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: togglePos})
		host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: togglePos})
		require.Equal(t, []string{"toggle"}, inlineActions)
	})
}

// Single-clicking a list item highlights only that item, retains double-tap identity across the rebuild,
// and clicking the card header switches back to card-level selection.
func TestWidgetListItemSelectionVisualAndDoubleClick(t *testing.T) {
	s := &widgetmodel.Snapshot{
		InstanceId:    "procs",
		CardActionIds: []string{"open-all"},
		Items: []widgetmodel.Item{
			{Id: "local", Title: "LocalSend", ActionIds: []string{"open-local"}},
			{Id: "github", Title: "GitHub", ActionIds: []string{"open-github"}},
		},
		Actions: []widgetmodel.Action{
			{Id: "open-all", Title: "Open processes"},
			{Id: "open-local", Title: "LocalSend settings"},
			{Id: "open-github", Title: "GitHub settings"},
		},
	}
	selBg := ui.Color{R: 30, G: 110, B: 240, A: 255}
	cardBg := ui.Color{R: 32, G: 36, B: 40, A: 255}
	var activatedItem, activatedAction string
	p := WidgetCardProps{
		Instance:    widgetmodel.Instance{Id: "procs", Snapshot: s},
		Declaration: widgetmodel.Declaration{Name: "Processes", Title: "Processes", Template: widgetmodel.List},
		Width:       260, Height: WidgetCardHeight(widgetmodel.Declaration{Template: widgetmodel.List, Title: "Processes"}),
		Pages:      widgetview.Paginate(widgetmodel.List, s, 6, 0),
		Background: cardBg,
		Theme: component.ControlTheme{
			Text:                ui.Color{R: 230, G: 230, B: 230, A: 255},
			TextSecondary:       ui.Color{R: 150, G: 150, B: 150, A: 255},
			SelectionBackground: selBg,
			SelectionText:       ui.Color{R: 255, G: 255, B: 255, A: 255},
		},
		SelectedSubtitle: ui.Color{R: 220, G: 220, B: 220, A: 255},
	}
	p.OnSelect = func() { p.Selected, p.SelectedItemID = true, "" }
	p.OnSelectItem = func(id string) { p.Selected, p.SelectedItemID = true, id }
	p.OnActivateItem = func(id, act string) { activatedItem, activatedAction = id, act }

	host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetCard(p) })
	defer host.Dispose()
	host.AttachServices(actionSearchHostServices{})
	frame := ui.FrameInfo{Size: ui.Size{Width: p.Width, Height: p.Height}, PixelSize: ui.PixelSize{Width: int(p.Width), Height: int(p.Height)}, Scale: 1}
	render := func() *image.RGBA {
		dl := &ui.DisplayList{}
		host.Frame(dl, frame)
		r, err := ui.NewSoftwareRenderer(frame.PixelSize.Width, frame.PixelSize.Height)
		require.NoError(t, err)
		require.NoError(t, r.Render(dl))
		return r.RGBA()
	}
	render()

	itemBounds, ok := host.BoundsForKey("widget-item-procs-github")
	require.True(t, ok)
	itemPos := ui.Point{X: itemBounds.X + itemBounds.Width/2, Y: itemBounds.Y + itemBounds.Height/2}

	// Click 1 selects only GitHub; card itself stays unselected while shortcut badges appear on all items.
	host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: itemPos})
	host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: itemPos})
	img := render()
	require.Empty(t, activatedAction)
	var selectedNodes []string
	shortcuts := map[string]string{}
	for _, n := range host.Snapshot().Tree.Nodes {
		if n.Selected {
			selectedNodes = append(selectedNodes, n.AutomationID)
		}
		if strings.HasPrefix(n.AutomationID, "widget-item-procs-") {
			shortcuts[n.AutomationID] = n.Description
		}
	}
	require.Equal(t, []string{"widget-item-procs-github"}, selectedNodes)
	require.Equal(t, strings.Join(component.FormatHotkeyLabels(WidgetItemHotkey(1)), "+"), shortcuts["widget-item-procs-local"])
	require.Equal(t, strings.Join(component.FormatHotkeyLabels(WidgetItemHotkey(2)), "+"), shortcuts["widget-item-procs-github"])
	// The selected item paints SelectionBackground while the header keeps the card background.
	require.Equal(t, uint8(selBg.B), img.RGBAAt(int(itemBounds.X+itemBounds.Width-2), int(itemBounds.Y+itemBounds.Height/2)).B)
	require.Equal(t, uint8(cardBg.B), img.RGBAAt(int(p.Width-6), 8).B)

	// Click 2 right after the selection rebuild completes the double-click and activates GitHub.
	host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: itemPos})
	host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: itemPos})
	require.Equal(t, "github", activatedItem)
	require.Equal(t, "open-github", activatedAction)

	// Clicking the card header switches to whole-card selection.
	headerPos := ui.Point{X: 20, Y: 10}
	host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: headerPos})
	host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: headerPos})
	render()
	selectedNodes = nil
	for _, n := range host.Snapshot().Tree.Nodes {
		if n.Selected {
			selectedNodes = append(selectedNodes, n.AutomationID)
		}
	}
	require.Equal(t, []string{"widget-card-procs"}, selectedNodes)
}

// Multi-metric stats and multi-chart pages support item-level selection and double-click execution,
// whereas single-chart full-bleed cards keep selection at the card level.
func TestWidgetMultiItemMetricsAndChartsSelection(t *testing.T) {
	t.Run("multi-metric stats", func(t *testing.T) {
		s := &widgetmodel.Snapshot{
			InstanceId: "sys",
			Stats: []widgetmodel.Metric{
				{Id: "cpu", Label: "CPU", Value: "24%", ActionIds: []string{"open-cpu"}},
				{Id: "ram", Label: "RAM", Value: "4G", ActionIds: []string{"open-ram"}},
			},
			Actions: []widgetmodel.Action{{Id: "open-cpu", Title: "CPU"}, {Id: "open-ram", Title: "RAM"}},
		}
		var selected, activated string
		p := WidgetCardProps{
			Instance: widgetmodel.Instance{Id: "sys", Snapshot: s}, Declaration: widgetmodel.Declaration{Name: "System", Template: widgetmodel.Stats},
			Width: 320, Height: 68, Pages: widgetview.Paginate(widgetmodel.Stats, s, 6, 0),
			OnSelectItem: func(id string) { selected = id }, OnActivateItem: func(_, act string) { activated = act },
		}
		host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetCard(p) })
		defer host.Dispose()
		host.AttachServices(actionSearchHostServices{})
		host.Frame(&ui.DisplayList{}, ui.FrameInfo{Size: ui.Size{Width: p.Width, Height: p.Height}, PixelSize: ui.PixelSize{Width: 320, Height: 68}, Scale: 1})
		b, ok := host.BoundsForKey("widget-item-sys-ram")
		require.True(t, ok)
		pos := ui.Point{X: b.X + b.Width/2, Y: b.Y + b.Height/2}
		host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: pos})
		host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: pos})
		require.Equal(t, "ram", selected)
		require.Empty(t, activated)
		host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: pos})
		host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: pos})
		require.Equal(t, "open-ram", activated)
	})

	t.Run("single-chart keeps card selection", func(t *testing.T) {
		v := float64(5)
		s := &widgetmodel.Snapshot{
			InstanceId: "btc",
			Charts: []widgetmodel.Chart{{
				Id: "btc", Title: "BTC", ActionIds: []string{"open-btc"},
				Series: &widgetmodel.LineSeries{Values: []*float64{&v, &v}},
			}},
			Actions: []widgetmodel.Action{{Id: "open-btc", Title: "Open BTC"}},
		}
		selects, activates := 0, 0
		p := WidgetCardProps{
			Instance: widgetmodel.Instance{Id: "btc", Snapshot: s}, Declaration: widgetmodel.Declaration{Name: "BTC", Template: widgetmodel.Charts},
			Width: 180, Height: 84, Pages: widgetview.Paginate(widgetmodel.Charts, s, 3, 0),
			OnSelect: func() { selects++ }, OnActivate: func() { activates++ },
		}
		host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetCard(p) })
		defer host.Dispose()
		host.AttachServices(actionSearchHostServices{})
		host.Frame(&ui.DisplayList{}, ui.FrameInfo{Size: ui.Size{Width: p.Width, Height: p.Height}, PixelSize: ui.PixelSize{Width: 180, Height: 84}, Scale: 1})
		_, hasItem := host.BoundsForKey("widget-item-btc-btc")
		require.False(t, hasItem, "single-chart card must keep whole-card selection")
		pos := ui.Point{X: 90, Y: 50}
		host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: pos})
		host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: pos})
		require.Equal(t, 1, selects)
		require.Zero(t, activates)
		host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: pos})
		host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: pos})
		require.Equal(t, 1, activates)
	})
}

// A hidden description remains accessible without stealing clicks from its row.
func TestWidgetLibraryDescription(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		item := WidgetManagerEntry{ID: "stock", Name: "Stock chart", Provider: "Stock", Description: "View market data"}
		p := WidgetManagerProps{Width: 720, Height: 640, Back: "Back", SearchLabel: "Search", Add: "Add", Available: []WidgetManagerEntry{item}}
		host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetManagerPage(p) })
		defer host.Dispose()
		host.AttachServices(actionSearchHostServices{})
		draw := func() {
			host.Frame(&ui.DisplayList{}, ui.FrameInfo{Size: ui.Size{Width: p.Width, Height: p.Height}, PixelSize: ui.PixelSize{Width: 720, Height: 640}, Scale: 1})
			require.Empty(t, host.Snapshot().Diagnostics)
		}
		draw()
		row, ok := findAccessibilityNode(host.Snapshot().Tree, "stock/card")
		require.True(t, ok)
		require.Equal(t, item.Description, row.Description)
		trigger, ok := host.BoundsForKey("stock-description/trigger")
		require.True(t, ok)
		pos := ui.Point{X: trigger.X + trigger.Width/2, Y: trigger.Y + trigger.Height/2}
		host.Pointer(ui.PointerEvent{Kind: ui.PointerMove, Position: pos})
		time.Sleep(component.HoverTooltipDelay)
		draw()
		draw()
		hint, ok := findAccessibilityNode(host.Snapshot().Tree, "stock-description/hint")
		require.True(t, ok)
		require.Equal(t, item.Description, hint.Label)
		require.False(t, host.HasInteractiveOverlay())
		host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: pos})
		host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: pos})
		draw()
		row, ok = findAccessibilityNode(host.Snapshot().Tree, "stock/card")
		require.True(t, ok && row.Selected)
	})
}

// Only presses outside the add button can drag a library card into the preview.
func TestWidgetLibraryDragStart(t *testing.T) {
	var added, dropped int
	p := WidgetManagerProps{Width: 720, Height: 640, Back: "Back", SearchLabel: "Search", Add: "Add", Available: []WidgetManagerEntry{{
		ID: "stock", Name: "Stock chart", Provider: "Stock", Description: "View market data",
		Activate: func() { added++ },
		Place:    func(string, bool) { dropped++ },
	}}}
	host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetManagerPage(p) })
	defer host.Dispose()
	host.AttachServices(actionSearchHostServices{})
	frame := ui.FrameInfo{Size: ui.Size{Width: p.Width, Height: p.Height}, PixelSize: ui.PixelSize{Width: 1440, Height: 1280}, Scale: 2}
	host.Frame(&ui.DisplayList{}, frame)
	center := func(key widget.Key) ui.Point {
		t.Helper()
		b, ok := host.BoundsForKey(key)
		require.True(t, ok)
		return ui.Point{X: b.X + b.Width/2, Y: b.Y + b.Height/2}
	}
	drag := func(from, to ui.Point) {
		host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: from})
		host.Frame(&ui.DisplayList{}, frame)
		host.Pointer(ui.PointerEvent{Kind: ui.PointerMove, Button: ui.PointerButtonPrimary, Position: to})
		host.Frame(&ui.DisplayList{}, frame)
		host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: to})
		host.Frame(&ui.DisplayList{}, frame)
	}
	plus, preview := center("stock"), center(widgetPreviewRow)
	drag(plus, preview)
	require.Zero(t, dropped)
	require.Zero(t, added)
	drag(center("stock-description/trigger"), preview)
	require.Equal(t, 1, dropped)
	require.Zero(t, added)
	drag(plus, ui.Point{X: plus.X + 6, Y: plus.Y})
	require.Equal(t, 1, added)
	require.Equal(t, 1, dropped)
}

// Hovering the library add button shows a high-contrast circle, and clicking it
// launches a flying card overlay from the clicked card up to the newly added slot.
func TestWidgetLibraryAddHoverAndFlyAnimation(t *testing.T) {
	theme := component.ControlTheme{
		Dark:                true,
		Background:          ui.Color{R: 22, G: 22, B: 26, A: 255},
		Surface:             ui.Color{R: 22, G: 22, B: 26, A: 88},
		Text:                ui.Color{R: 245, G: 245, B: 247, A: 255},
		TextSecondary:       ui.Color{R: 168, G: 168, B: 179, A: 255},
		InputBackground:     ui.Color{R: 255, G: 255, B: 255, A: 10},
		Hover:               ui.Color{R: 255, G: 255, B: 255, A: 20},
		SelectionBackground: ui.Color{R: 255, G: 255, B: 255, A: 32},
		Focus:               ui.Color{R: 245, G: 245, B: 247, A: 255},
		Accent:              ui.Color{R: 245, G: 245, B: 247, A: 255},
		AccentText:          ui.Color{R: 22, G: 22, B: 26, A: 255},
		Border:              ui.Color{R: 255, G: 255, B: 255, A: 40},
	}
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	var pinned []WidgetManagerEntry
	var layout widgetmodel.Layout
	buildProps := func() WidgetManagerProps {
		var p WidgetManagerProps
		p = WidgetManagerProps{
			Width: 720, Height: 640, Theme: theme, Title: "Widgets", Back: "Back",
			Layout: "Layout", Library: "Available Widgets", Add: "Add", SearchLabel: "Search",
			Pinned: pinned, Row: layout, Selected: max(0, len(pinned)-1),
			Available: []WidgetManagerEntry{{
				ID: "add-shell", Name: "Shell Commands", Provider: "Shell",
				Card: WidgetCardProps{Declaration: widgetmodel.Declaration{Name: "Shell Commands", Template: widgetmodel.List}},
				Activate: func() {
					inst := widgetmodel.Instance{Id: "inst-shell", PluginId: "shell", WidgetId: "commands"}
					layout.Insert(inst, "", false)
					pinned = append(pinned, WidgetManagerEntry{
						ID: "widget-select-inst-shell", InstanceID: inst.Id, Name: "Shell Commands",
						Card: WidgetCardProps{Instance: inst, Declaration: widgetmodel.Declaration{Name: "Shell Commands", Template: widgetmodel.List}, Theme: theme, Preview: true},
					})
				},
			}},
		}
		return p
	}
	host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetManagerPage(buildProps()) })
	defer host.Dispose()
	host.AttachServices(actionSearchHostServices{})
	host.SetAnimationClock(func() time.Time { return now })
	frame := ui.FrameInfo{Size: ui.Size{Width: 720, Height: 640}, PixelSize: ui.PixelSize{Width: 720, Height: 640}, Scale: 1}
	renderer, err := ui.NewSoftwareRenderer(720, 640)
	require.NoError(t, err)
	render := func() *image.RGBA {
		dl := &ui.DisplayList{}
		host.Frame(dl, frame)
		require.NoError(t, renderer.Render(dl))
		return renderer.RGBA()
	}

	idlePixels := render()
	plusBounds, ok := host.BoundsForKey("add-shell")
	require.True(t, ok)
	cardBounds, ok := host.BoundsForKey("add-shell/card")
	require.True(t, ok)

	// Hovering the plus button fills it with the bright Accent circle.
	center := ui.Point{X: plusBounds.X + plusBounds.Width/2, Y: plusBounds.Y + plusBounds.Height/2}
	sampleX, sampleY := int(center.X), int(plusBounds.Y+3)
	require.Equal(t, idlePixels.RGBAAt(int(plusBounds.X-3), sampleY), idlePixels.RGBAAt(sampleX, sampleY))
	host.Pointer(ui.PointerEvent{Kind: ui.PointerMove, Position: center})
	hoverPixels := render()
	require.Greater(t, int(hoverPixels.RGBAAt(sampleX, sampleY).R)-int(idlePixels.RGBAAt(sampleX, sampleY).R), 100)

	// Clicking adds the widget and starts the fly-up overlay from the library card.
	host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: center})
	host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: center})
	render()
	require.Len(t, pinned, 1)
	startFly, ok := host.BoundsForKey(widgetAddFlyCardKey)
	require.True(t, ok)
	require.InDelta(t, cardBounds.Y, startFly.Y, 2)

	// Halfway through the animation, the flying card has moved clearly upward toward the new layout slot.
	slotBounds, ok := host.BoundsForKey("widget-select-inst-shell")
	require.True(t, ok)
	require.Less(t, slotBounds.Y, cardBounds.Y)
	now = now.Add(widgetAddFlyDuration / 2)
	render()
	midFly, ok := host.BoundsForKey(widgetAddFlyCardKey)
	require.True(t, ok)
	require.Less(t, midFly.Y, startFly.Y-20)

	// Once the duration elapses, the overlay unmounts cleanly.
	now = now.Add(widgetAddFlyDuration)
	render()
	_, stillFlying := host.BoundsForKey(widgetAddFlyCardKey)
	require.False(t, stillFlying)
}

// The layout preview must not paint a backdrop behind its rows, so the gaps between
// cards reveal the Settings window instead of a darker strip.
func TestWidgetLayoutPreviewGapsRevealWindowBackground(t *testing.T) {
	theme := component.ControlTheme{Text: ui.Color{R: 245, G: 245, B: 247, A: 255}, TextSecondary: ui.Color{R: 168, G: 168, B: 179, A: 255}, Focus: ui.Color{R: 245, G: 245, B: 247, A: 255}}
	preview := component.Theme{Background: ui.Color{R: 18, G: 18, B: 22, A: 191}, AppContentBackground: ui.Color{R: 18, G: 18, B: 22, A: 120}}
	cardBackground := ui.Color{R: 200, G: 200, B: 200, A: 255}
	layout := widgetmodel.Layout{Enabled: true, Instances: []widgetmodel.Instance{
		{Id: "a", Width: 6}, {Id: "b", Width: 6},
	}}
	var pinned []WidgetManagerEntry
	for _, instance := range layout.Instances {
		pinned = append(pinned, WidgetManagerEntry{
			ID: "slot-" + instance.Id, InstanceID: instance.Id, Name: instance.Id,
			Card: WidgetCardProps{Instance: instance, Theme: theme, Background: cardBackground, Preview: true, Declaration: widgetmodel.Declaration{Template: widgetmodel.Status}},
		})
	}
	p := WidgetManagerProps{Width: 720, Height: 640, Theme: theme, PreviewTheme: preview, Title: "Widgets", Back: "Back", Layout: "Layout", Library: "Library", Add: "Add", SearchLabel: "Search", Left: "Left", Right: "Right", Remove: "Remove", WidthLabel: "Width", Pinned: pinned, Row: layout}
	host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetManagerPage(p) })
	defer host.Dispose()
	host.AttachServices(actionSearchHostServices{})
	frame := ui.FrameInfo{Size: ui.Size{Width: 720, Height: 640}, PixelSize: ui.PixelSize{Width: 720, Height: 640}, Scale: 1}
	renderer, err := ui.NewSoftwareRenderer(720, 640)
	require.NoError(t, err)
	list := &ui.DisplayList{}
	host.Frame(list, frame)
	require.Empty(t, host.Snapshot().Diagnostics)
	require.NoError(t, renderer.Render(list))
	left, ok := host.BoundsForKey("slot-a")
	require.True(t, ok)
	right, ok := host.BoundsForKey("slot-b")
	require.True(t, ok)
	require.Greater(t, right.X, left.X+left.Width)
	pixels := renderer.RGBA()
	y := int(left.Y + 4)
	require.NotZero(t, pixels.RGBAAt(int(left.X+left.Width/2), y).A, "card body should paint")
	gapX := int((left.X + left.Width + right.X) / 2)
	require.Zero(t, pixels.RGBAAt(gapX, y).A, "the gap between cards should stay transparent")
}

func TestWidgetCardFailedStateExposesUnavailableValue(t *testing.T) {
	p := WidgetCardProps{
		Instance:    widgetmodel.Instance{Id: "media-1"},
		Declaration: widgetmodel.Declaration{Name: "Now playing", Template: widgetmodel.Media},
		Width:       240,
		Height:      84,
		Failed:      true,
		Unavailable: "Couldn't refresh widget",
	}
	host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetCard(p) })
	defer host.Dispose()
	host.AttachServices(actionSearchHostServices{})
	host.Frame(&ui.DisplayList{}, ui.FrameInfo{Size: ui.Size{Width: p.Width, Height: p.Height}, PixelSize: ui.PixelSize{Width: 240, Height: 84}, Scale: 1})
	card := slices.IndexFunc(host.Snapshot().Tree.Nodes, func(n ui.AccessibilityNode) bool {
		return n.AutomationID == "widget-card-media-1"
	})
	require.NotEqual(t, -1, card)
	require.Equal(t, "Couldn't refresh widget", host.Snapshot().Tree.Nodes[card].Value)
}

type tallMetricFontServices struct{ actionSearchHostServices }

func (s tallMetricFontServices) MeasureText(text string, style ui.TextStyle) (ui.TextMetrics, error) {
	metrics, err := s.actionSearchHostServices.MeasureText(text, style)
	metrics.Size.Height = style.Size * 1.5
	return metrics, err
}

func TestCompactMetricCardsAvoidOverflowWithTallFontMetrics(t *testing.T) {
	fraction := 0.6
	cases := []struct {
		name     string
		template widgetmodel.Template
		metrics  []widgetmodel.Metric
		pageSize int
		width    float32
	}{
		{
			name:     "gauges single ring paged",
			template: widgetmodel.Gauges,
			metrics:  []widgetmodel.Metric{{Label: "CPU", Value: "60%", Fraction: &fraction}, {Label: "Memory", Value: "50%", Fraction: &fraction}},
			pageSize: 1,
			width:    178,
		},
		{
			name:     "gauges multi actionable ring",
			template: widgetmodel.Gauges,
			metrics: []widgetmodel.Metric{
				{Id: "cpu", Label: "CPU", Value: "60%", Fraction: &fraction, ActionIds: []string{"open"}},
				{Id: "mem", Label: "Memory", Value: "50%", Fraction: &fraction, ActionIds: []string{"open"}},
			},
			pageSize: 2,
			width:    360,
		},
		{
			name:     "gauges single dial",
			template: widgetmodel.Gauges,
			metrics:  []widgetmodel.Metric{{Label: "CPU", Value: "60%", Fraction: &fraction, Style: widgetmodel.Dial}},
			pageSize: 1,
			width:    178,
		},
		{
			name:     "gauges multi dial",
			template: widgetmodel.Gauges,
			metrics: []widgetmodel.Metric{
				{Id: "cpu", Label: "CPU", Value: "60%", Fraction: &fraction, Style: widgetmodel.Dial, ActionIds: []string{"open"}},
				{Id: "mem", Label: "Memory", Value: "50%", Fraction: &fraction, Style: widgetmodel.Dial, ActionIds: []string{"open"}},
			},
			pageSize: 2,
			width:    360,
		},
		{
			name:     "stats single metric",
			template: widgetmodel.Stats,
			metrics:  []widgetmodel.Metric{{Label: "Memory", Value: "67%", Fraction: &fraction}},
			pageSize: 1,
			width:    178,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snapshot := &widgetmodel.Snapshot{InstanceId: "m-1", Title: "System load"}
			if tc.template == widgetmodel.Gauges {
				snapshot.Gauges = tc.metrics
			} else {
				snapshot.Stats = tc.metrics
			}
			p := WidgetCardProps{
				Instance:     widgetmodel.Instance{Id: "m-1", Snapshot: snapshot},
				Declaration:  widgetmodel.Declaration{Name: "System load", Template: tc.template},
				Width:        tc.width,
				Height:       68,
				Theme:        component.ControlTheme{Text: ui.Color{A: 255}, TextSecondary: ui.Color{A: 200}},
				Pages:        widgetview.Paginate(tc.template, snapshot, tc.pageSize, 0),
				OnScrollPage: func(int) {},
			}
			host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetCard(p) })
			defer host.Dispose()
			host.AttachServices(tallMetricFontServices{})
			host.Frame(&ui.DisplayList{}, ui.FrameInfo{
				Size:      ui.Size{Width: tc.width, Height: 68},
				PixelSize: ui.PixelSize{Width: int(tc.width), Height: 68},
				Scale:     1,
			})
			require.Empty(t, host.Snapshot().Diagnostics)
		})
	}
}
