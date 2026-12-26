package launcher

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"wox/common/icons"
	widgetmodel "wox/common/widget"
	"wox/i18n"
	"wox/plugin"
	"wox/setting"
	"wox/ui/contract"
	"wox/ui/launcher/view"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/ui/widgetview"

	"github.com/stretchr/testify/require"
)

type paginatedWidgetFixture struct {
	contract.Widgets
	layout                 widgetmodel.Layout
	refreshIntervalSeconds int
}

func (f *paginatedWidgetFixture) Layout() widgetmodel.Layout { return f.layout }
func (f *paginatedWidgetFixture) Failed(string) bool         { return false }
func (*paginatedWidgetFixture) Observe(bool, func())         {}
func (f *paginatedWidgetFixture) Catalog(context.Context) []plugin.WidgetCandidate {
	return []plugin.WidgetCandidate{{PluginId: "usage", Declaration: widgetmodel.Declaration{Id: "metrics", Template: widgetmodel.Gauges, RefreshIntervalSeconds: f.refreshIntervalSeconds}}}
}

func (f *paginatedWidgetFixture) Edit(edit func(*widgetmodel.Layout) error) error {
	return edit(&f.layout)
}

type widgetPreviewTestServices struct {
	contract.Services
	widgets contract.Widgets
}

func (s widgetPreviewTestServices) Widgets() contract.Widgets { return s.widgets }

// Both surfaces must lift the actual rendered contents, preserve the grab point and edit the same layout on drop.
func TestWidgetCardDragReorder(t *testing.T) {
	for _, tc := range []struct {
		name          string
		settings, gap bool
		scale         float32
	}{
		{"homepage after card", false, false, 1.5}, {"homepage gap", false, true, 2},
		{"settings after card", true, false, 1.5}, {"settings gap", true, true, 1.25},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := &paginatedWidgetFixture{layout: widgetmodel.Layout{Enabled: true}}
			for i, id := range []string{"east", "west", "north"} {
				fixture.layout.Instances = append(fixture.layout.Instances, widgetmodel.Instance{
					Id: id, PluginId: "usage", WidgetId: "metrics", Width: []int{6, 3, 3}[i],
					Snapshot: &widgetmodel.Snapshot{InstanceId: id, Title: id, Gauges: []widgetmodel.Metric{{Value: "42%", Label: "Memory"}}},
				})
			}
			app := New(false, widgetPreviewTestServices{widgets: fixture})
			t.Cleanup(app.cancel)
			app.uiCall = nil
			app.visible = true
			app.mediaIndicator.cancel = func() {}
			app.readWidgetCards(fixture)
			build := app.buildLauncher
			cardKey := "widget-card-"
			if tc.settings {
				cardKey = "preview-" + cardKey
				build = func(f ui.FrameInfo) widget.Widget {
					return app.widgetManagerPage(settingsSnapshot{palette: settingsPalette()}, f.Size.Width, f.Size.Height, f.Scale)
				}
			}
			host := widget.NewHost(build)
			host.AttachServices(&chatEditorHostServices{})
			t.Cleanup(host.Dispose)
			now := time.Unix(1, 0)
			host.SetAnimationClock(func() time.Time { return now })
			frame := ui.FrameInfo{Size: ui.Size{Width: 800, Height: 540}, PixelSize: ui.PixelSize{Width: int(800 * tc.scale), Height: int(540 * tc.scale)}, Scale: tc.scale}
			advance := func(dt time.Duration) {
				now = now.Add(dt)
				host.Frame(&ui.DisplayList{}, frame)
			}
			render := func() *image.RGBA {
				list := &ui.DisplayList{}
				host.Frame(list, frame)
				list.TransformScene(frame.Scale, ui.Point{})
				renderer, err := ui.NewSoftwareRenderer(frame.PixelSize.Width, frame.PixelSize.Height)
				require.NoError(t, err)
				require.NoError(t, renderer.Render(list))
				return renderer.RGBA()
			}
			before := render()
			bounds := func(id string) ui.Rect {
				t.Helper()
				b, ok := host.BoundsForKey(widget.Key(cardKey + id))
				require.True(t, ok)
				return b
			}
			source, middle, target := bounds("east"), bounds("west"), bounds("north")
			press := ui.Point{X: source.X + 23, Y: source.Y + 15}
			pointer := func(kind ui.PointerEventKind, at ui.Point) {
				host.Pointer(ui.PointerEvent{Kind: kind, Button: ui.PointerButtonPrimary, Position: at})
			}
			pointer(ui.PointerDown, press)
			pointer(ui.PointerMove, ui.Point{X: press.X + 40, Y: press.Y + 120})
			lifted := render()
			// Match bright text pixels across the card interior, in physical pixels. The
			// snapshot must escape the strip and leave the original slot empty.
			matched := 0
			for y := int((source.Y + 5) * frame.Scale); y < int((source.Y+source.Height-5)*frame.Scale); y++ {
				for x := int((source.X + 5) * frame.Scale); x < int((source.X+source.Width-5)*frame.Scale); x++ {
					if before.RGBAAt(x, y).R > 180 && lifted.RGBAAt(x, y).R < 100 && lifted.RGBAAt(x+int(40*tc.scale), y+int(120*tc.scale)).R > 180 {
						matched++
					}
				}
			}
			require.Greater(t, matched, 50)
			require.Equal(t, 0, fixture.layout.Index("east"))
			require.True(t, host.Key(ui.KeyEvent{Key: ui.KeyEscape, Down: true}))
			pointer(ui.PointerUp, press)
			render()
			require.Equal(t, 0, fixture.layout.Index("east"))
			pointer(ui.PointerDown, press)
			// Just inside the next card, it must already yield its place.
			drop := ui.Point{X: target.X + 3, Y: target.Y + 20}
			expectedIndex := 2
			if tc.gap {
				drop.X = target.X - 2
				expectedIndex = 1
			}
			pointer(ui.PointerMove, drop)
			advance(0)
			advance(80 * time.Millisecond)
			require.Greater(t, bounds("west").X, source.X)
			require.Less(t, bounds("west").X, middle.X)
			advance(160 * time.Millisecond)
			require.InDelta(t, source.X, bounds("west").X, .01)
			require.Equal(t, middle.Width, bounds("west").Width)
			if tc.gap {
				require.InDelta(t, target.X, bounds("north").X, .01)
			} else {
				require.InDelta(t, target.X-(middle.X-source.X), bounds("north").X, .01)
			}
			pointer(ui.PointerMove, drop)
			advance(0)
			require.Equal(t, 0, fixture.layout.Index("east"))
			// Reversing direction closes the gap even before the pointer is released.
			pointer(ui.PointerMove, press)
			advance(0)
			advance(200 * time.Millisecond)
			require.InDelta(t, middle.X, bounds("west").X, .01)
			pointer(ui.PointerMove, drop)
			advance(0)
			advance(200 * time.Millisecond)
			pointer(ui.PointerUp, drop)
			require.Equal(t, expectedIndex, fixture.layout.Index("east"))
			require.Equal(t, 0, fixture.layout.Index("west"))
			app.readWidgetCards(fixture)
			advance(0)
			require.InDelta(t, source.X, bounds("west").X, .01)

			east := bounds("east")
			pointer(ui.PointerDown, ui.Point{X: east.X + 12, Y: east.Y + 12})
			pointer(ui.PointerMove, press)
			advance(0)
			advance(200 * time.Millisecond)
			require.InDelta(t, middle.X, bounds("west").X, .01)
			require.True(t, host.Key(ui.KeyEvent{Key: ui.KeyEscape, Down: true}))
			pointer(ui.PointerUp, press)
			advance(0)
			advance(200 * time.Millisecond)
			require.InDelta(t, source.X, bounds("west").X, .01)
			require.Equal(t, expectedIndex, fixture.layout.Index("east"))
		})
	}
}

// Library entries identify the provider even when its widgets declare different card artwork.
func TestWidgetLibraryUsesPluginIcon(t *testing.T) {
	app := New(false, widgetPreviewTestServices{widgets: &paginatedWidgetFixture{}})
	app.uiCall = nil
	t.Cleanup(app.cancel)
	provider := icons.Get(icons.PluginConverter)
	app.widgets.managerData = &widgetManagerData{catalog: []plugin.WidgetCandidate{
		{PluginId: "converter", PluginIcon: provider, Declaration: widgetmodel.Declaration{Id: "clock", Icon: icons.Get(icons.ControlClock).String()}},
		{PluginId: "converter", PluginIcon: provider, Declaration: widgetmodel.Declaration{Id: "rates"}},
	}}
	settings := settingsSnapshot{palette: settingsPalette()}
	key, _, _ := imageAppearanceCacheKey(fromCoreImage(provider), nil, 64, 64, themeColorIsDark(settings.palette.Background), nil)
	logo := &ui.Image{Width: 64, Height: 64}
	app.imageStore.images[key] = logo
	page := app.widgetManagerPage(settings, 800, 600, 2).(widget.Stateful).Widget.(view.WidgetManagerProps)
	require.Len(t, page.Available, 2)
	for _, item := range page.Available {
		require.Same(t, logo, item.Icon)
	}
}

func TestWidgetManagerEntryMetadataAndLabels(t *testing.T) {
	chinese, err := i18n.GetI18nManager().GetLangMap(t.Context(), i18n.LangCodeZhCn)
	require.NoError(t, err)
	app := New(false, widgetPreviewTestServices{widgets: &paginatedWidgetFixture{}})
	app.uiCall = nil
	app.language.translations = chinese
	t.Cleanup(app.cancel)
	app.widgets.managerData = &widgetManagerData{
		layout: widgetmodel.Layout{
			Instances: []widgetmodel.Instance{
				{Id: "a1", PluginId: "converter", WidgetId: "clock"},
				{Id: "a2", PluginId: "converter", WidgetId: "clock"},
				{Id: "b1", PluginId: "converter", WidgetId: "rates"},
			},
		},
		cards: []widgetCard{
			{Instance: widgetmodel.Instance{Id: "a1", PluginId: "converter", WidgetId: "clock"}},
			{Instance: widgetmodel.Instance{Id: "a2", PluginId: "converter", WidgetId: "clock"}},
			{Instance: widgetmodel.Instance{Id: "b1", PluginId: "converter", WidgetId: "rates"}},
		},
		catalog: []plugin.WidgetCandidate{
			{PluginId: "converter", Declaration: widgetmodel.Declaration{Id: "clock", Name: "Clock", Description: "Compare timezones", Template: widgetmodel.Stats}},
			{PluginId: "converter", Declaration: widgetmodel.Declaration{Id: "rates", Name: "Rates", Description: "Exchange rates", Template: widgetmodel.Stats}},
			{PluginId: "notes", Declaration: widgetmodel.Declaration{Id: "recent", Name: "Notes", Description: "Recent notes", Template: widgetmodel.List}},
		},
	}
	page := app.widgetManagerPage(settingsSnapshot{palette: settingsPalette()}, 800, 600, 1).(widget.Stateful).Widget.(view.WidgetManagerProps)
	require.Len(t, page.Available, 3)
	require.Equal(t, "Compare timezones", page.Available[0].Description)
	require.Equal(t, 2, page.Available[0].AddedCount)
	require.Equal(t, 1, page.Available[1].AddedCount)
	require.Equal(t, 0, page.Available[2].AddedCount)
	require.Equal(t, chinese["ui_widget_filter_all"], page.LibraryLabels.FilterAll)
	require.Equal(t, chinese["ui_widget_added"], page.LibraryLabels.Added)
	require.Equal(t, chinese["ui_widget_added_count"], page.LibraryLabels.AddedCount)
}

// Adding and removing the last widget must update both headings and the library action together.
func TestWidgetManagerCapacity(t *testing.T) {
	chinese, err := i18n.GetI18nManager().GetLangMap(t.Context(), i18n.LangCodeZhCn)
	require.NoError(t, err)
	fixture := &paginatedWidgetFixture{}
	app := New(false, widgetPreviewTestServices{widgets: fixture})
	app.uiCall = nil
	app.language.translations = chinese
	t.Cleanup(app.cancel)
	frame := ui.FrameInfo{Size: ui.Size{Width: 800, Height: 600}, PixelSize: ui.PixelSize{Width: 1200, Height: 900}, Scale: 1.5}
	host := widget.NewHost(func(ui.FrameInfo) widget.Widget {
		return app.widgetManagerPage(settingsSnapshot{palette: settingsPalette()}, frame.Size.Width, frame.Size.Height, frame.Scale)
	})
	host.AttachServices(&chatEditorHostServices{})
	defer host.Dispose()
	const add widget.Key = "widget-settings-add-usage-metrics"
	for _, count := range []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 19} {
		if count != len(fixture.layout.Instances) {
			action := add
			if count < len(fixture.layout.Instances) {
				action = "widget-settings-remove"
			}
			require.True(t, host.RequestFocus(action))
			require.True(t, host.Key(ui.KeyEvent{Key: ui.KeyEnter, Down: true}))
		}
		host.Frame(&ui.DisplayList{}, frame)
		full := count == 20
		want := map[string]string{"首页布局": fmt.Sprintf("%d / 20", count)}
		if full {
			want["首页布局"] = "已添加 20 个，已满"
			want["可添加的小组件"] = chinese["ui_widget_library_full_hint"]
		}
		descriptions := map[string]string{}
		for _, n := range host.Snapshot().Tree.Nodes {
			if n.Role == ui.AccessibilityRoleHeading && n.Description != "" {
				descriptions[n.Label] = n.Description
			}
		}
		require.Equal(t, want, descriptions)
		require.Equal(t, !full, host.RequestFocus(add))
		require.True(t, host.RequestFocus(add+"/card"))
		require.True(t, host.Key(ui.KeyEvent{Key: ui.KeyEnter, Down: true}))
		require.Len(t, fixture.layout.Instances, count)
	}
}

// Adding or removing the fifth card changes the height of both the homepage and the layout preview.
func TestWidgetAutomaticRows(t *testing.T) {
	fixture := &paginatedWidgetFixture{layout: widgetmodel.Layout{Enabled: true}}
	app := New(false, widgetPreviewTestServices{widgets: fixture})
	t.Cleanup(app.cancel)
	app.uiCall = nil
	app.visible = true
	app.mediaIndicator.cancel = func() {}
	app.appearance.palette.resultContainerPadding.Top = 9
	app.appearance.palette.resultContainerPadding.Bottom = 13
	frame := ui.FrameInfo{Size: ui.Size{Width: 800, Height: 640}, PixelSize: ui.PixelSize{Width: 1200, Height: 960}, Scale: 1.5}
	settings := settingsSnapshot{tab: "general", palette: settingsPalette()}
	settingsItems := settingItemsForSnapshot(settings)
	editor := widget.NewHost(func(ui.FrameInfo) widget.Widget {
		return app.buildSettingsPage(settings, settingsItems, frame.Size.Width, frame.Size.Height, frame.Scale)
	})
	home := widget.NewHost(app.buildLauncher)
	now := time.Unix(1, 0)
	for _, host := range []*widget.Host{editor, home} {
		host.SetAnimationClock(func() time.Time { return now })
		host.AttachServices(&chatEditorHostServices{})
		t.Cleanup(host.Dispose)
	}
	activate := func(host *widget.Host, key widget.Key) {
		t.Helper()
		host.Frame(&ui.DisplayList{}, frame)
		require.True(t, host.RequestFocus(key), key)
		require.True(t, host.Key(ui.KeyEvent{Key: ui.KeyEnter, Down: true}))
	}
	activate(editor, "widget-settings-manage")
	const add = "widget-settings-add-usage-metrics"
	for range 4 {
		activate(editor, add)
	}
	heights := func() (float32, float32) {
		t.Helper()
		app.readWidgetCards(fixture)
		editor.Frame(&ui.DisplayList{}, frame)
		preview, ok := editor.BoundsForKey("widget-layout-preview")
		require.True(t, ok)
		return app.widgetRowHeight(), preview.Height
	}
	oneRowHeight, oneRowPreview := heights()
	activate(editor, add)
	twoRowHeight, twoRowPreview := heights()
	require.Greater(t, twoRowHeight, oneRowHeight)
	require.Greater(t, twoRowPreview, oneRowPreview)
	for range 3 {
		activate(editor, add)
	}
	editor.Frame(&ui.DisplayList{}, frame)
	require.True(t, editor.RequestFocus(add))
	ids := fixture.layout.Instances
	require.Len(t, ids, 8)
	first, fifth := ids[0].Id, ids[4].Id
	app.readWidgetCards(fixture)
	home.Frame(&ui.DisplayList{}, frame)
	for _, tc := range []struct {
		host   *widget.Host
		prefix string
	}{{home, "widget-card-"}, {editor, "preview-widget-card-"}} {
		firstBounds, ok := tc.host.BoundsForKey(widget.Key(tc.prefix + first))
		require.True(t, ok)
		fifthBounds, ok := tc.host.BoundsForKey(widget.Key(tc.prefix + fifth))
		require.True(t, ok)
		require.Greater(t, fifthBounds.Y, firstBounds.Y+firstBounds.Height)
		require.InDelta(t, firstBounds.X, fifthBounds.X, .01)
		require.InDelta(t, firstBounds.Width, fifthBounds.Width, .01)
		if tc.host == home {
			second, ok := home.BoundsForKey(widget.Key(tc.prefix + ids[1].Id))
			require.True(t, ok)
			require.InDelta(t, 6, second.X-(firstBounds.X+firstBounds.Width), .01)
			require.InDelta(t, 6, fifthBounds.Y-(firstBounds.Y+firstBounds.Height), .01)
			require.InDelta(t, 9+firstBounds.Height+13, oneRowHeight, .01)
			require.InDelta(t, oneRowHeight+6+fifthBounds.Height, twoRowHeight, .01)
		}
	}
	app.widgets.focused = first
	require.True(t, app.navigateWidgetCards(ui.KeyArrowDown))
	require.Equal(t, fifth, app.widgets.focused)

	// Move the fifth card to the start in Settings, then put it back using the homepage.
	drop := func(host *widget.Host, prefix, target string, after bool) {
		t.Helper()
		host.Frame(&ui.DisplayList{}, frame)
		now = now.Add(time.Second)
		host.Frame(&ui.DisplayList{}, frame)
		src, ok := host.BoundsForKey(widget.Key(prefix + fifth))
		require.True(t, ok)
		dest, ok := host.BoundsForKey(widget.Key(prefix + target))
		require.True(t, ok)
		x := dest.X + 4
		if after {
			x = dest.X + dest.Width - 4
		}
		at := ui.Point{X: x, Y: dest.Y + dest.Height/2}
		host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: ui.Point{X: src.X + 10, Y: src.Y + 12}})
		host.Pointer(ui.PointerEvent{Kind: ui.PointerMove, Button: ui.PointerButtonPrimary, Position: at})
		host.Frame(&ui.DisplayList{}, frame)
		if host == home {
			require.Equal(t, fifth, app.widgets.drag.SourceKey)
			require.Equal(t, widget.Key("widget-drop/"+target), app.widgets.drag.TargetKey)
		}
		host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: at})
	}
	drop(editor, "preview-widget-card-", first, false)
	require.Equal(t, 0, fixture.layout.Index(fifth))
	app.readWidgetCards(fixture)
	drop(home, "widget-card-", fixture.layout.Instances[4].Id, true)
	require.Equal(t, 4, fixture.layout.Index(fifth))
	for range 4 {
		app.widgets.editing = fixture.layout.Instances[len(fixture.layout.Instances)-1].Id
		activate(editor, "widget-settings-remove")
	}
	homeHeight, previewHeight := heights()
	require.Len(t, app.widgets.cards, 4)
	require.Equal(t, oneRowHeight, homeHeight)
	require.Equal(t, oneRowPreview, previewHeight)
}

// Compare live card bounds before, during and after a cross-row drag on both surfaces.
func TestWidgetCrossRowDragPreview(t *testing.T) {
	for _, settings := range []bool{false, true} {
		for _, full := range []bool{false, true} {
			t.Run(fmt.Sprintf("settings=%t/full=%t", settings, full), func(t *testing.T) {
				fixture := &paginatedWidgetFixture{layout: widgetmodel.Layout{Enabled: true}}
				ids := "abcdefg"
				if full {
					ids += "h"
				}
				for _, id := range ids {
					fixture.layout.Instances = append(fixture.layout.Instances, widgetmodel.Instance{Id: string(id), PluginId: "usage", WidgetId: "metrics"})
				}
				fixture.layout.BalanceWidths()
				app := New(false, widgetPreviewTestServices{widgets: fixture})
				t.Cleanup(app.cancel)
				app.visible = true
				app.uiCall = nil
				app.mediaIndicator.cancel = func() {}
				app.readWidgetCards(fixture)
				build, prefix := app.buildLauncher, "widget-card-"
				if settings {
					prefix = "preview-" + prefix
					build = func(f ui.FrameInfo) widget.Widget {
						return app.widgetManagerPage(settingsSnapshot{palette: settingsPalette()}, f.Size.Width, f.Size.Height, f.Scale)
					}
				}
				host := widget.NewHost(build)
				host.AttachServices(&chatEditorHostServices{})
				t.Cleanup(host.Dispose)
				now := time.Unix(1, 0)
				host.SetAnimationClock(func() time.Time { return now })
				frame := ui.FrameInfo{Size: ui.Size{Width: 800, Height: 640}, PixelSize: ui.PixelSize{Width: 1200, Height: 960}, Scale: 1.5}
				advance := func(dt time.Duration) { now = now.Add(dt); host.Frame(&ui.DisplayList{}, frame) }
				bounds := func(id string) ui.Rect {
					t.Helper()
					b, ok := host.BoundsForKey(widget.Key(prefix + id))
					require.True(t, ok, id)
					return b
				}
				pointer := func(kind ui.PointerEventKind, at ui.Point) {
					host.Pointer(ui.PointerEvent{Kind: kind, Button: ui.PointerButtonPrimary, Position: at})
				}
				advance(0)
				src, dest, next := bounds("b"), bounds("e"), bounds("f")
				press := ui.Point{X: src.X + 12, Y: src.Y + 12}
				gap := ui.Point{X: dest.X + 10, Y: (src.Y + src.Height + dest.Y) / 2}
				at := ui.Point{X: dest.X + dest.Width*.8, Y: dest.Y + dest.Height/2}
				// Sample the far edge away from the lifted card to catch a whole-preview hover outline.
				edgePixel := func() color.RGBA {
					edge := bounds("d")
					list := &ui.DisplayList{}
					host.Frame(list, frame)
					list.TransformScene(frame.Scale, ui.Point{})
					renderer, err := ui.NewSoftwareRenderer(frame.PixelSize.Width, frame.PixelSize.Height)
					require.NoError(t, err)
					require.NoError(t, renderer.Render(list))
					return renderer.RGBA().RGBAAt(int((edge.X+edge.Width-1)*frame.Scale), int((edge.Y+edge.Height/2)*frame.Scale))
				}
				var idleEdge color.RGBA
				if settings {
					idleEdge = edgePixel()
				}
				pointer(ui.PointerDown, press)
				pointer(ui.PointerMove, gap)
				advance(0)
				if settings {
					require.Equal(t, idleEdge, edgePixel())
				}
				pointer(ui.PointerUp, gap)
				require.Len(t, fixture.layout.Instances, len(ids))
				require.Equal(t, 1, fixture.layout.Index("b"))
				advance(0)
				pointer(ui.PointerDown, press)
				pointer(ui.PointerMove, at)
				advance(0)
				advance(80 * time.Millisecond)
				if full {
					require.Less(t, bounds("e").Y, dest.Y)
					require.Greater(t, bounds("e").Y, src.Y)
				} else {
					require.Greater(t, bounds("f").X, next.X)
					require.Less(t, bounds("e").Width, dest.Width)
				}
				advance(time.Second)
				if full {
					require.Equal(t, src, bounds("e"))
					require.Equal(t, dest, bounds("b"))
				} else {
					require.Equal(t, dest.Y, bounds("b").Y)
					require.Less(t, bounds("e").X, bounds("b").X)
					require.Less(t, bounds("b").X, bounds("f").X)
					// Crossing the midpoint of the same saved target changes the insertion side.
					at.X = dest.X + dest.Width*.2
					pointer(ui.PointerMove, at)
					advance(0)
					advance(time.Second)
					require.Less(t, bounds("b").X, bounds("e").X)
				}
				_, firstEnd := fixture.layout.RowBounds(0)
				require.Equal(t, 4, firstEnd)
				require.Equal(t, 1, fixture.layout.Index("b"))
				preview := map[string]ui.Rect{}
				for _, id := range ids {
					preview[string(id)] = bounds(string(id))
				}
				pointer(ui.PointerUp, at)
				app.readWidgetCards(fixture)
				advance(0)
				advance(time.Second)
				for id, want := range preview {
					require.Equal(t, want, bounds(id), id)
				}
				if full {
					require.Equal(t, 1, fixture.layout.Index("e"))
					require.Equal(t, 4, fixture.layout.Index("b"))
				} else {
					require.Equal(t, []int{3}, fixture.layout.RowBreaks)
					require.Equal(t, 3, fixture.layout.Index("b"))
				}
			})
		}
	}
}

// New instances follow the declaration; moving an existing instance keeps its saved choice.
func TestWidgetManagerBackgroundRefreshDefault(t *testing.T) {
	for _, interval := range []int{0, 60} {
		fixture := &paginatedWidgetFixture{refreshIntervalSeconds: interval, layout: widgetmodel.Layout{Enabled: true}}
		app := New(false, widgetPreviewTestServices{widgets: fixture})
		app.uiCall = nil
		t.Cleanup(app.cancel)
		page := func() view.WidgetManagerProps {
			return app.widgetManagerPage(settingsSnapshot{palette: settingsPalette()}, 800, 600, 1).(widget.Stateful).Widget.(view.WidgetManagerProps)
		}
		page().Available[0].Activate()
		first := fixture.layout.Instances[0].Id
		require.Equal(t, interval > 0, fixture.layout.Instances[0].Background)
		fixture.layout.Instances[0].Background = false
		page().Available[0].Place(first, false)
		require.Equal(t, interval > 0, fixture.layout.Instances[0].Background)
		page().Pinned[1].Place(fixture.layout.Instances[0].Id, false)
		require.Equal(t, first, fixture.layout.Instances[0].Id)
		require.False(t, fixture.layout.Instances[0].Background)
	}
}

func TestWidgetManagerPreviewKeepsGlassWhenLauncherThemeChanges(t *testing.T) {
	fraction := 0.42
	snapshot := &widgetmodel.Snapshot{Gauges: []widgetmodel.Metric{{Value: "42%", Fraction: &fraction}}}
	fixture := &paginatedWidgetFixture{layout: widgetmodel.Layout{Enabled: true, Instances: []widgetmodel.Instance{
		{Id: "meter", PluginId: "usage", WidgetId: "metrics", Width: widgetmodel.RowColumns, Snapshot: snapshot},
	}}}
	app := New(false, widgetPreviewTestServices{widgets: fixture})
	app.uiCall = nil
	t.Cleanup(app.cancel)
	settings := settingsSnapshot{palette: settingsPalette()}
	settings.palette.DensityScale = 1.2
	want := glassPreviewTheme()
	want.Controls.DensityScale = settings.palette.DensityScale

	for _, background := range []string{"#fafafa", "#302040"} {
		app.appearance.palette = paletteForTheme(themeData{WidgetBackgroundColor: background})
		page := app.widgetManagerPage(settings, 800, 600, 1).(widget.Stateful).Widget.(view.WidgetManagerProps)
		require.Equal(t, want, page.PreviewTheme)
		require.Len(t, page.Pinned, 1)
		card := page.Pinned[0].Card
		require.Equal(t, want.WidgetBackground, card.Background)
		require.Equal(t, want.WidgetBorder, card.Border)
		require.Equal(t, want.Controls, card.Theme)
		require.Same(t, snapshot, card.Instance.Snapshot)
	}
}

// Page selection follows each instance through snapshot deliveries, hiding and resize.
func TestWidgetPagesFollowInstance(t *testing.T) {
	app := bindTestApp(&App{isPrimary: true, visible: true, show: showAppParams{StartPage: setting.StartPageHomepage}})
	snapshot := &widgetmodel.Snapshot{Gauges: make([]widgetmodel.Metric, 10)}
	f := &paginatedWidgetFixture{layout: widgetmodel.Layout{Enabled: true, Instances: []widgetmodel.Instance{
		{Id: "east", PluginId: "usage", WidgetId: "metrics", Width: 3, Snapshot: snapshot},
		{Id: "west", PluginId: "usage", WidgetId: "metrics", Width: 9, Snapshot: snapshot},
	}}}
	app.services = widgetPreviewTestServices{widgets: f}
	app.setLauncherVisible(true)
	app.selectWidgetCardPage("east", 3)
	app.selectWidgetCardPage("west", 2)
	app.readWidgetCards(f)
	require.Equal(t, 3, app.widgets.cards[0].pages.Index)
	require.Equal(t, 2, app.widgets.cards[1].pages.Index)
	// The east card's old fourth item now belongs to page two.
	f.layout.Instances[0].Width, f.layout.Instances[1].Width = 6, 6
	f.layout.Instances[0], f.layout.Instances[1] = f.layout.Instances[1], f.layout.Instances[0]
	app.readWidgetCards(f)
	require.Equal(t, "east", app.widgets.cards[1].Id)
	require.Equal(t, 1, app.widgets.cards[1].pages.Index)
	require.Equal(t, "west", app.widgets.focused)
	// The west card keeps its seventh item visible when its page size drops from three to two.
	require.Equal(t, 3, app.widgets.cards[0].pages.Index)
	app.setLauncherVisible(false)
	require.Empty(t, app.widgets.cards)
	app.setLauncherVisible(true)
	require.Equal(t, 3, app.widgets.cards[0].pages.Index)
	require.Equal(t, 1, app.widgets.cards[1].pages.Index)
	require.Empty(t, app.widgets.focused)
	app.setLauncherVisible(false)
	f.layout.Instances[1].Snapshot = &widgetmodel.Snapshot{Gauges: make([]widgetmodel.Metric, 2)}
	app.setLauncherVisible(true)
	require.Zero(t, app.widgets.cards[1].pages.Index)
	require.Equal(t, 1, app.widgets.cards[1].pages.Count())
	require.Equal(t, 3, app.widgets.cards[0].pages.Index)
}

func TestWidgetCardsWrapBetweenSelectableRows(t *testing.T) {
	app := bindTestApp(&App{
		isPrimary: true, visible: true,
		show: showAppParams{StartPage: setting.StartPageHomepage},
		resultList: resultController{
			selected: 1,
			results: []queryResult{{IsGroup: true}, {ID: "first", Actions: []resultAction{{ID: "open", Name: "Open first"}}},
				{ID: "last", Actions: []resultAction{{ID: "open", Name: "Open last"}}}, {IsGroup: true}},
		},
		widgets: widgetState{cards: []widgetCard{
			{Instance: widgetmodel.Instance{Id: "a"}},
			{Instance: widgetmodel.Instance{Id: "b"}},
		}},
	})
	for _, step := range []struct {
		key   ui.Key
		focus string
		row   int
	}{
		{ui.KeyArrowUp, "a", 1},
		{ui.KeyArrowRight, "b", 1},
		{ui.KeyArrowUp, "", 2},
		{ui.KeyArrowDown, "a", 2},
		{ui.KeyArrowDown, "", 1},
	} {
		require.True(t, app.navigateWidgetCards(step.key))
		require.Equal(t, step.focus, app.widgets.focused)
		require.Equal(t, step.row, app.resultList.selected)
		entries := app.actions.currentActionPanelEntries()
		if step.focus == "" {
			require.Len(t, entries, 1)
			require.Equal(t, actionPanelSourceResult, entries[0].Source)
			require.Equal(t, step.row, entries[0].ResultIndex)
		} else {
			require.Equal(t, actionPanelSourceWidget, entries[0].Source)
			require.Equal(t, step.focus, entries[0].WidgetInstanceID)
		}
	}
	app.querySession.query.QueryText = "search"
	require.False(t, app.navigateWidgetCards(ui.KeyArrowUp))
}

func TestWidgetContextMenuPreservesOpenForm(t *testing.T) {
	fixture := &paginatedWidgetFixture{layout: widgetmodel.Layout{Enabled: true, Instances: []widgetmodel.Instance{{
		Id: "usage", PluginId: "usage", WidgetId: "metrics", Width: 12,
	}}}}
	app := New(false, widgetPreviewTestServices{widgets: fixture})
	defer app.cancel()
	app.readWidgetCards(fixture)
	host := widget.NewHost(func(frame ui.FrameInfo) widget.Widget {
		return app.widgetRow(viewSnapshot{palette: defaultPalette()}, frame.Size.Width, 100, 1)
	})
	defer host.Dispose()
	host.AttachServices(&chatEditorHostServices{})
	host.Frame(&ui.DisplayList{}, ui.FrameInfo{Size: ui.Size{Width: 400, Height: 100}, Scale: 1})
	bounds, ok := host.BoundsForKey("widget-card-usage")
	require.True(t, ok)
	draft := &formState{}
	app.forms.form = draft
	host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonSecondary, Position: ui.Point{X: bounds.X + 20, Y: bounds.Y + 20}})
	require.Same(t, draft, app.forms.form)
	require.Empty(t, app.widgets.focused)
}

func TestQueryClickClearsWidgetSelection(t *testing.T) {
	app := New(false, widgetPreviewTestServices{})
	defer app.cancel()
	props := app.queryViewProps(viewSnapshot{palette: defaultPalette(), queryEnabled: true}, 400, 40, 34)
	for _, click := range []func(ui.Point){props.OnTapAt, props.OnDoubleTapAt, props.OnTripleTapAt} {
		app.widgets.focused = "media"
		click(ui.Point{X: 8, Y: 8})
		require.Empty(t, app.widgets.focused)
	}
}

func TestPaginatedWidgetEnterUsesVisibleItem(t *testing.T) {
	s := &widgetmodel.Snapshot{
		Items:      []widgetmodel.Item{{Id: "a", ActionId: "open-a"}, {Id: "b", ActionId: "open-b"}, {Id: "c"}},
		Actions:    []widgetmodel.Action{{Id: "open-all", Title: "Open all"}, {Id: "open-a", Title: "Open A"}, {Id: "open-b", Title: "Open B", ToolbarTitle: "Open"}},
		ListLayout: widgetmodel.ListTiles,
	}
	c := widgetCard{Instance: widgetmodel.Instance{Snapshot: s}, declaration: widgetmodel.Declaration{Template: widgetmodel.List}}
	c.pages = widgetview.Paginate(widgetmodel.List, s, 3, 1)
	require.Equal(t, "open-b", c.primaryAction(""))
	panel := c.actionPanelEntries("")
	defaults := toolbarActionEntries(panel, false)
	require.Len(t, defaults, 1)
	require.Equal(t, "open-b", defaults[0].WidgetActionID)
	require.Equal(t, "Open", defaults[0].Name)
	require.Equal(t, "enter", defaults[0].Hotkey)
	require.Equal(t, "Open B", panel[0].Name)
	require.True(t, hotkeyMatches(panel[0].panelHotkey(), ui.KeyEvent{Key: "1", Modifiers: queryPrimaryModifier(), Down: true}))
	c.pages.Select(2)
	require.Equal(t, "open-all", c.primaryAction(""))
	require.Equal(t, "Open all", toolbarActionEntries(c.actionPanelEntries(""), false)[0].Name)
	c.pages = widgetview.Paginate(widgetmodel.List, s, 6, 0)
	require.Equal(t, "open-all", c.primaryAction(""))
}

// A shortcut follows the visible item, even when the panel orders or filters actions differently.
func TestWidgetListPanelShortcuts(t *testing.T) {
	s := &widgetmodel.Snapshot{
		InstanceId: "news",
		Items: []widgetmodel.Item{
			{Id: "a", Title: "A", ActionId: "open-a"}, {Title: "Read only"},
			{Id: "b", Title: "B", ActionIds: []string{"open-b", "copy-b"}},
			{Id: "c", Title: "C", ActionId: "open-c"}, {Id: "d", Title: "D", ActionId: "open-c"},
		},
		Actions: []widgetmodel.Action{
			{Id: "open-c", Title: "Third story"}, {Id: "copy-b", Title: "Copy"},
			{Id: "open-b", Title: "Second story"}, {Id: "open-a", Title: "First story"},
		},
		CardActionIds: []string{},
	}
	app := bindTestApp(&App{isPrimary: true, visible: true, show: showAppParams{StartPage: setting.StartPageHomepage}})
	app.widgets.cards = []widgetCard{{
		Instance: widgetmodel.Instance{Id: s.InstanceId, Snapshot: s}, declaration: widgetmodel.Declaration{Template: widgetmodel.List},
		pages: widgetview.Paginate(widgetmodel.List, s, 3, 0),
	}}
	app.widgets.focused = s.InstanceId
	var activated string
	app.actions.activateActionPanelEntry = func(entry actionPanelEntry) { activated = entry.WidgetActionID }
	app.actions.toggleActionPanel()
	key := func(digit ui.Key) ui.KeyEvent {
		return ui.KeyEvent{Key: digit, Down: true, Modifiers: queryPrimaryModifier()}
	}
	entries := app.actions.currentActionPanelEntries()
	for i := range entries {
		entries[i].Icon = woxImage{}
	}
	panel, _, _ := app.buildActionPanel(viewSnapshot{
		palette: defaultPalette(), actionPanelPurpose: actionPanelPurposeWidget,
		actionEntries: entries, actionIndices: actionPanelUnfilteredIndices(entries),
	}, 600, 600, 60, 40, 1)
	items := panel.(widget.Stateful).Widget.(view.ActionsProps).Items
	require.Equal(t, formatHotkeyLabels(primaryHotkey("1")), items[0].HotkeyLabels)
	require.Equal(t, formatHotkeyLabels(primaryHotkey("3")), items[1].HotkeyLabels)
	require.Empty(t, items[2].HotkeyLabels)
	require.Equal(t, "enter", entries[3].panelHotkey())
	require.False(t, app.actions.onActionKey(key("2")))
	app.actions.setActionFilterValue("Second")
	require.False(t, app.actions.onActionKey(key("1")))
	require.True(t, app.onKey(key("3")))
	require.Equal(t, "open-b", activated)

	// Legacy snapshots expose every descriptor. Only actions on this page get digits.
	s.CardActionIds = nil
	app.widgets.cards[0].declaration.HideShortcutBadges = true
	app.widgets.cards[0].pages.Select(1)
	app.actions.setActionFilterValue("")
	require.True(t, hotkeyMatches(app.actions.currentActionPanelEntries()[0].panelHotkey(), key("1")))
	require.False(t, app.actions.onActionKey(key("3")))
	require.True(t, app.onKey(key("2")))
	require.Equal(t, "open-c", activated)

	// A closed panel must not bypass the widget shortcut handler's interactive overlay guard,
	// while a passive hover tooltip must still allow numbered shortcuts and paging.
	app.actions.hideActionPanel()
	fixture := &recordingWidgetFixture{actions: make(chan string, 2)}
	app.services = widgetPreviewTestServices{widgets: fixture}
	app.host = widget.NewHost(func(ui.FrameInfo) widget.Widget { return widget.Container{} })
	defer app.host.Dispose()
	app.querySession.editor = ui.NewTextEditor("")
	pageKey := func(arrow ui.Key) ui.KeyEvent {
		return ui.KeyEvent{Key: arrow, Down: true, Modifiers: queryPrimaryModifier() | ui.KeyModifierShift}
	}

	app.widgets.cards[0].pages.Select(1)
	app.host.SetOverlay("menu", widget.Container{})
	require.False(t, app.onKey(key("1")))
	select {
	case got := <-fixture.actions:
		t.Fatalf("interactive overlay must block widget shortcut, got %q", got)
	default:
	}
	// Query editor or result-list fallback may still consume arrow keys; the card must stay on page 1.
	app.onKey(pageKey(ui.KeyArrowUp))
	require.Equal(t, 1, app.widgets.cards[0].pages.Index)

	app.host.SetPassiveOverlay("tooltip", widget.Container{})
	require.True(t, app.onKey(key("1")))
	select {
	case got := <-fixture.actions:
		require.Equal(t, "news:open-c", got)
	case <-time.After(time.Second):
		t.Fatal("passive tooltip overlay must not block widget shortcut")
	}
	require.True(t, app.onKey(pageKey(ui.KeyArrowUp)))
	require.Equal(t, 0, app.widgets.cards[0].pages.Index)
	require.True(t, app.onKey(pageKey(ui.KeyArrowDown)))
	require.Equal(t, 1, app.widgets.cards[0].pages.Index)
}

func TestFullWidthChartPagesUseVisibleAction(t *testing.T) {
	s := &widgetmodel.Snapshot{
		InstanceId: "regions",
		ChartPages: []widgetmodel.ChartPage{{ActionId: "east"}, {ActionId: "west"}},
		Actions:    []widgetmodel.Action{{Id: "east", Title: "Open East"}, {Id: "west", Title: "Open West"}},
	}
	c := widgetCard{Instance: widgetmodel.Instance{Snapshot: s}, declaration: widgetmodel.Declaration{Template: widgetmodel.Charts}}
	for _, width := range []int{3, 6, 12} {
		c.pages = widgetview.Paginate(widgetmodel.Charts, s, width, 0)
		require.Equal(t, 2, c.pages.Count())
		require.Equal(t, "east", c.primaryAction(""))
		c.pages.Select(1)
		require.Equal(t, "west", c.primaryAction(""))
		require.Equal(t, "Open West", toolbarActionEntries(c.actionPanelEntries(""), false)[0].Name)
	}
}

// A widget may name one of its plugin actions "refresh" alongside Wox's manual refresh.
func TestWidgetCardPanelKeepsInstanceAndActionIdentity(t *testing.T) {
	app := bindTestApp(&App{isPrimary: true, visible: true, show: showAppParams{StartPage: setting.StartPageHomepage},
		resultList: resultController{results: []queryResult{{Actions: []resultAction{{ID: "other", Name: "Result action"}}}}},
	})
	settingsAction := &plugin.QueryResultAction{
		Name: "打开媒体播放器设置", SearchAliases: []string{"Open Media Player settings"},
		Icon: icons.Get(icons.ActionSettings), TailIcon: icons.Get(icons.PluginMediaPlayer), IsSystemAction: true,
	}
	card := widgetCard{rowCardCount: 1, pluginSettings: settingsAction, Instance: widgetmodel.Instance{Id: "player", Width: 12, Snapshot: &widgetmodel.Snapshot{
		Actions: []widgetmodel.Action{{Id: "play", Title: "Play"}, {Id: "refresh", Title: "Reload media library"}},
	}}}
	app.widgets.cards = []widgetCard{card}
	app.widgets.focused = card.Id
	app.actions.toggleActionPanel()
	require.Equal(t, actionPanelPurposeWidget, app.actions.actionPanelPurpose)
	entries := app.actions.currentActionPanelEntries()
	require.Len(t, entries, 7)
	settingsEntry := entries[5]
	require.Equal(t, widgetConfigurePlugin, settingsEntry.WidgetCommand)
	require.Equal(t, settingsAction.Name, settingsEntry.Name)
	require.Equal(t, settingsAction.SearchAliases, settingsEntry.SearchAliases)
	require.Equal(t, fromCoreImage(settingsAction.Icon), settingsEntry.Icon)
	require.Equal(t, fromCoreImage(settingsAction.TailIcon), settingsEntry.TailIcon)
	require.NotEqual(t, entries[1].Key, entries[2].Key)
	require.Equal(t, "play", entries[0].WidgetActionID)
	require.Equal(t, "enter", entries[0].Hotkey)
	app.actions.selectAction(1)
	app.widgets.cards[0].Snapshot = &widgetmodel.Snapshot{Actions: []widgetmodel.Action{{Id: "refresh", Title: "Reload media library"}}}
	app.reconcileWidgetCardActionPanel()
	require.Equal(t, 0, app.actions.actionSelected)
	require.Equal(t, entries[1].Key, app.actions.actionSelectionKey)
	app.widgets.cards = nil
	app.reconcileWidgetCardActionPanel()
	require.False(t, app.actions.actionPanel)
	require.Equal(t, "Result action", app.actions.currentActionPanelEntries()[0].Name)
}

// Typing either language in the widget panel must select the same visible command.
func TestWidgetActionFilterInChinese(t *testing.T) {
	chinese, err := i18n.GetI18nManager().GetLangMap(t.Context(), i18n.LangCodeZhCn)
	require.NoError(t, err)
	app := bindTestApp(&App{isPrimary: true, visible: true, show: showAppParams{StartPage: setting.StartPageHomepage},
		language: languageCatalog{translations: chinese}})
	card := widgetCard{Instance: widgetmodel.Instance{Id: "load", Width: 6}, rowCardCount: 2, rightID: "next"}
	app.widgets.cards, app.widgets.focused = []widgetCard{card}, card.Id
	app.actions.toggleActionPanel()
	require.Equal(t, actionPanelPurposeWidget, app.actions.actionPanelPurpose)
	for _, tc := range []struct {
		query, label string
		command      widgetCommand
	}{
		{"remove", "从首页移除小组件", widgetRemove},
		{"移除", "从首页移除小组件", widgetRemove},
		{"refresh", "刷新", widgetRefresh},
		{"smaller", "调窄小组件", widgetShrink},
	} {
		app.actions.setActionFilterValue(tc.query)
		entries := app.actions.currentActionPanelEntries()
		require.NotEqual(t, -1, app.actions.actionSelected, tc.query)
		selected := entries[app.actions.actionSelected]
		require.Equal(t, tc.command, selected.WidgetCommand, tc.query)
		require.Equal(t, tc.label, app.language.translate(selected.Name))
	}
}

// Filtering a localized transport action follows the current snapshot's playback state.
func TestWidgetPlaybackActionFilterInChinese(t *testing.T) {
	card := widgetCard{Instance: widgetmodel.Instance{Id: "player", Snapshot: &widgetmodel.Snapshot{}}}
	for _, tc := range []struct{ label, alias, query, unavailable string }{
		{"播放", "Play", "play", "pause"},
		{"暂停", "Pause", "pause", "play"},
	} {
		card.Snapshot.Actions = []widgetmodel.Action{{Id: "transport", Title: tc.label, SearchAliases: []string{tc.alias}}}
		entries := card.actionPanelEntries("")
		for _, query := range []string{tc.query, tc.label} {
			matches := filteredActionIndices(entries, query, nil, false)
			require.NotEmpty(t, matches, query)
			selected := entries[matches[0]]
			require.Equal(t, "transport", selected.WidgetActionID)
			require.Equal(t, tc.label, selected.Name)
		}
		for _, index := range filteredActionIndices(entries, tc.unavailable, nil, false) {
			require.NotEqual(t, "transport", entries[index].WidgetActionID)
		}
	}
}

// Offer only edits that can change the configured position or width of the selected instance.
func widgetPagingCommands(entries []actionPanelEntry) []widgetCommand {
	var commands []widgetCommand
	for _, entry := range entries {
		if entry.WidgetCommand == widgetPreviousPage || entry.WidgetCommand == widgetNextPage {
			commands = append(commands, entry.WidgetCommand)
		}
	}
	return commands
}

// Paging commands exist only for multi-page cards, hide at the boundaries, and sit between Refresh and layout edits.
func TestWidgetCardPagingActions(t *testing.T) {
	single := &widgetmodel.Snapshot{Gauges: make([]widgetmodel.Metric, 2)}
	card := widgetCard{rowCardCount: 2, leftID: "a", Instance: widgetmodel.Instance{Id: "card", Width: 12, Snapshot: single},
		declaration: widgetmodel.Declaration{Template: widgetmodel.Gauges}, pages: widgetview.Paginate(widgetmodel.Gauges, single, 12, 0)}
	require.Empty(t, widgetPagingCommands(card.actionPanelEntries("")))

	multi := &widgetmodel.Snapshot{Gauges: make([]widgetmodel.Metric, 12)}
	card.Snapshot = multi
	card.pages = widgetview.Paginate(widgetmodel.Gauges, multi, 12, 0)
	require.Equal(t, 3, card.pages.Count())
	for index, want := range [][]widgetCommand{{widgetNextPage}, {widgetPreviousPage, widgetNextPage}, {widgetPreviousPage}} {
		card.pages.Select(index)
		entries := card.actionPanelEntries("")
		require.Equal(t, want, widgetPagingCommands(entries), index)
		var order []widgetCommand
		for _, entry := range entries {
			switch entry.WidgetCommand {
			case widgetPreviousPage:
				require.Equal(t, primaryHotkey("shift+up"), entry.Hotkey)
			case widgetNextPage:
				require.Equal(t, primaryHotkey("shift+down"), entry.Hotkey)
			}
			order = append(order, entry.WidgetCommand)
		}
		require.Equal(t, widgetRefresh, order[0])
		require.Less(t, slices.Index(order, want[len(want)-1]), slices.Index(order, widgetMoveLeft))
	}
}

// The panel stays open while paging, follows the available commands, and still swallows the chord at a boundary.
func TestWidgetCardPagingActionKeepsPanelOpen(t *testing.T) {
	s := &widgetmodel.Snapshot{Gauges: make([]widgetmodel.Metric, 12)}
	app := bindTestApp(&App{isPrimary: true, visible: true, show: showAppParams{StartPage: setting.StartPageHomepage},
		resultList: resultController{results: []queryResult{{ID: "behind"}}}})
	card := widgetCard{rowCardCount: 1, Instance: widgetmodel.Instance{Id: "card", Width: 12, Snapshot: s},
		declaration: widgetmodel.Declaration{Template: widgetmodel.Gauges}, pages: widgetview.Paginate(widgetmodel.Gauges, s, 12, 0)}
	app.widgets.cards, app.widgets.focused = []widgetCard{card}, card.Id
	app.actions.toggleActionPanel()
	require.True(t, app.actions.actionPanel)

	chord := func(key ui.Key) ui.KeyEvent {
		return ui.KeyEvent{Key: key, Down: true, Modifiers: queryPrimaryModifier() | ui.KeyModifierShift}
	}
	selectedCommand := func() widgetCommand {
		return app.actions.currentActionPanelEntries()[app.actions.actionSelected].WidgetCommand
	}

	// A panel row activates the command without closing the panel.
	for i, entry := range app.actions.currentActionPanelEntries() {
		if entry.WidgetCommand == widgetNextPage {
			app.actions.selectAction(i)
		}
	}
	app.actions.activateSelectedAction()
	require.Equal(t, 1, app.widgets.cards[0].pages.Index)
	require.True(t, app.actions.actionPanel)
	require.Equal(t, widgetNextPage, selectedCommand())

	// The shortcut works while the panel is open and the selection falls back once Next disappears.
	require.True(t, app.onKey(chord(ui.KeyArrowDown)))
	require.Equal(t, 2, app.widgets.cards[0].pages.Index)
	require.True(t, app.actions.actionPanel)
	require.Equal(t, []widgetCommand{widgetPreviousPage}, widgetPagingCommands(app.actions.currentActionPanelEntries()))
	require.NotEqual(t, -1, app.actions.actionSelected)

	// Boundary chords are consumed and leave both the page and the results behind the panel alone.
	selected := app.resultList.selected
	require.True(t, app.onKey(chord(ui.KeyArrowDown)))
	require.Equal(t, 2, app.widgets.cards[0].pages.Index)
	require.Equal(t, selected, app.resultList.selected)
	require.True(t, app.onKey(chord(ui.KeyArrowUp)))
	require.Equal(t, 1, app.widgets.cards[0].pages.Index)
	require.True(t, app.onKey(chord(ui.KeyArrowUp)))
	require.Equal(t, 0, app.widgets.cards[0].pages.Index)
	require.True(t, app.onKey(chord(ui.KeyArrowUp)))
	require.Equal(t, 0, app.widgets.cards[0].pages.Index)
	require.True(t, app.actions.actionPanel)
}

func TestWidgetCardAvailableLayoutActions(t *testing.T) {
	for _, tc := range []struct {
		count, width  int
		left, right   string
		layoutActions []widgetCommand
	}{
		{1, 12, "", "", nil},
		{2, 6, "", "", nil}, // Only one provider is available.
		{2, 6, "a", "", []widgetCommand{widgetMoveLeft, widgetShrink, widgetGrow}},
		{3, 6, "", "b", []widgetCommand{widgetMoveRight, widgetShrink}},
		{4, 3, "a", "b", []widgetCommand{widgetMoveLeft, widgetMoveRight}},
	} {
		card := widgetCard{Instance: widgetmodel.Instance{Id: "card", Width: tc.width}, leftID: tc.left, rightID: tc.right, rowCardCount: tc.count, pluginSettings: &plugin.QueryResultAction{IsSystemAction: true}}
		var commands []widgetCommand
		for _, entry := range card.actionPanelEntries("") {
			require.True(t, entry.IsSystemAction)
			require.Equal(t, entry.WidgetCommand == widgetRefresh, entry.IsDefault)
			commands = append(commands, entry.WidgetCommand)
		}
		want := append([]widgetCommand{widgetRefresh}, tc.layoutActions...)
		require.Equal(t, append(want, widgetPinToDesktop, widgetManage, widgetConfigurePlugin, widgetRemove), commands)
	}
}

// A missing item action leaves its digit unused. On a one-item last page Enter and the panel use that item's ordered commands.
func TestWidgetMetricActionPositions(t *testing.T) {
	s := &widgetmodel.Snapshot{InstanceId: "cpu", CardActionIds: []string{"all"}, Actions: []widgetmodel.Action{{Id: "all", Title: "Overview"}, {Id: "open", Title: "Open", PanelIconName: icons.ActionOpen}, {Id: "copy", Title: "Copy", PanelIconName: icons.ActionCopy}}, Stats: []widgetmodel.Metric{{Label: "Read only"}, {Id: "two", Label: "Two", ActionIds: []string{"copy"}}, {Id: "three", Label: "Three", ActionIds: []string{"open", "copy"}}}}
	app := bindTestApp(&App{isPrimary: true, visible: true, show: showAppParams{StartPage: setting.StartPageHomepage}})
	c := widgetCard{Instance: widgetmodel.Instance{Id: "cpu", Width: 6, Snapshot: s}, declaration: widgetmodel.Declaration{Template: widgetmodel.Stats}, pages: widgetview.Paginate(widgetmodel.Stats, s, 6, 0)}
	app.widgets.cards = []widgetCard{c}
	app.widgets.focused = c.Id
	_, id := app.widgetShortcutAction(ui.KeyEvent{Key: "1", Modifiers: queryPrimaryModifier()})
	require.Empty(t, id)
	_, id = app.widgetShortcutAction(ui.KeyEvent{Key: "2", Modifiers: queryPrimaryModifier()})
	require.Equal(t, "copy", id)
	require.Equal(t, "all", c.primaryAction(""))
	c.pages.Select(1)
	require.Equal(t, "open", c.primaryAction(""))
	entries := c.actionPanelEntries("")
	require.Equal(t, "open", entries[0].WidgetActionID)
	require.Equal(t, "copy", entries[1].WidgetActionID)
	require.Equal(t, "all", entries[2].WidgetActionID)
	require.Equal(t, fromCoreImage(icons.Get(icons.ActionOpen)), entries[0].Icon)
	require.Equal(t, fromCoreImage(icons.Get(icons.ActionCopy)), entries[1].Icon)
	require.Equal(t, fromCoreImage(icons.Get(icons.ActionExecute)), entries[2].Icon)
}

// The wheel, page gestures and keyboard share the same logical bounds after a display or density change.
func TestHomepageWallScrollAndSelection(t *testing.T) {
	fixture := &paginatedWidgetFixture{layout: widgetmodel.Layout{Enabled: true}}
	for _, id := range []string{"a", "b", "c", "d"} {
		snapshot := &widgetmodel.Snapshot{InstanceId: id, Gauges: make([]widgetmodel.Metric, 12)}
		require.True(t, fixture.layout.InsertNewRow(widgetmodel.Instance{Id: id, PluginId: "usage", WidgetId: "metrics", Snapshot: snapshot}))
	}
	app := New(false, widgetPreviewTestServices{widgets: fixture})
	t.Cleanup(app.cancel)
	app.uiCall = nil
	app.visible = true
	app.appearance.palette.resultContainerPadding.Top = 7
	app.appearance.palette.resultContainerPadding.Bottom = 13
	app.mediaIndicator.cancel = func() {}
	app.readWidgetCards(fixture)
	app.resultList.publishRows(app.querySession.query.QueryID, []queryResult{{ID: "first", Title: "First"}, {ID: "last", Title: "Last"}})
	app.resultList.selected = 0
	host := widget.NewHost(app.buildLauncher)
	now := time.Unix(1, 0)
	host.SetAnimationClock(func() time.Time { return now })
	host.AttachServices(&chatEditorHostServices{})
	t.Cleanup(host.Dispose)
	for _, tc := range []struct {
		density                    string
		scale, listLeft, listRight float32
	}{{"compact", 1.25, 0, 0}, {"large", 2, 3, 7}} {
		app.appearance.densityMetrics = launcherDensityMetricsFor(tc.density)
		app.appearance.palette.resultContainerPadding.Left = tc.listLeft
		app.appearance.palette.resultContainerPadding.Right = tc.listRight
		frame := ui.FrameInfo{Size: ui.Size{Width: 760, Height: 240}, PixelSize: ui.PixelSize{Width: int(760 * tc.scale), Height: int(240 * tc.scale)}, Scale: tc.scale}
		draw := func() { host.Frame(&ui.DisplayList{}, frame); host.Frame(&ui.DisplayList{}, frame) }
		bounds := func(key widget.Key) ui.Rect { r, ok := host.BoundsForKey(key); require.True(t, ok, key); return r }
		app.widgets.homeReveal = ""
		app.widgets.focused = ""
		draw()
		// Measure the settled card slots after the interface density changes.
		now = now.Add(time.Second)
		app.widgets.homeScroll.JumpTo(0)
		draw()
		viewport := bounds("homepage-scroll-viewport")
		card := bounds("widget-card-a")
		pos := ui.Point{X: card.X + 12, Y: card.Y + 12}
		require.Greater(t, app.widgets.cards[0].pages.Count(), 1)
		host.Pointer(ui.PointerEvent{Kind: ui.PointerScroll, Position: pos, Scroll: ui.Point{X: -42}})
		draw()
		require.Equal(t, 0, app.widgets.cards[0].pages.Index)
		require.Zero(t, app.widgets.homeScroll.Offset())
		host.Pointer(ui.PointerEvent{Kind: ui.PointerScroll, Position: pos, Scroll: ui.Point{Y: -40}, WheelTicks: -1})
		draw()
		require.Equal(t, 1, app.widgets.cards[0].pages.Index)
		require.Zero(t, app.widgets.homeScroll.Offset())
		lastPage := app.widgets.cards[0].pages.Count() - 1
		app.widgets.cards[0].pages.Select(lastPage)
		draw()
		host.Pointer(ui.PointerEvent{Kind: ui.PointerScroll, Position: pos, Scroll: ui.Point{Y: -80}, WheelTicks: -2})
		draw()
		require.Positive(t, app.widgets.homeScroll.Offset())
		require.Equal(t, lastPage, app.widgets.cards[0].pages.Index)
		app.resultList.selected = 0
		require.True(t, app.navigateWidgetCards(ui.KeyArrowUp))
		draw()
		require.Equal(t, "d", app.widgets.focused)
		lastCard := bounds("widget-card-d")
		firstResult := bounds("launcher-result-key-first")
		require.InDelta(t, 7, firstResult.Y-(lastCard.Y+lastCard.Height), .01)
		require.GreaterOrEqual(t, lastCard.Y, viewport.Y-1)
		require.LessOrEqual(t, lastCard.Y+lastCard.Height, viewport.Y+viewport.Height+1)
		require.True(t, app.navigateWidgetCards(ui.KeyArrowDown))
		app.moveSelection(1)
		draw()
		last := bounds("launcher-result-key-last")
		require.InDelta(t, last.X, card.X, .01, "left edge of the widget wall and list")
		require.InDelta(t, last.X+last.Width, card.X+card.Width, .01, "right edge of the widget wall and list")
		require.LessOrEqual(t, last.Y+last.Height, viewport.Y+viewport.Height+1)
		require.GreaterOrEqual(t, last.Y, viewport.Y-1)
		app.widgets.cards[0].pages.Select(0)
	}
}

// Dragging two half-width cards into separate rows uses the editor's real drop target.
func TestWidgetEditorDropInNewRow(t *testing.T) {
	fixture := &paginatedWidgetFixture{layout: widgetmodel.Layout{Enabled: true}}
	for _, id := range []string{"a", "b"} {
		fixture.layout.Insert(widgetmodel.Instance{Id: id, PluginId: "usage", WidgetId: "metrics"}, "", false)
	}
	app := New(false, widgetPreviewTestServices{widgets: fixture})
	t.Cleanup(app.cancel)
	app.uiCall = nil
	frame := ui.FrameInfo{Size: ui.Size{Width: 800, Height: 640}, PixelSize: ui.PixelSize{Width: 1200, Height: 960}, Scale: 1.5}
	host := widget.NewHost(func(ui.FrameInfo) widget.Widget {
		return app.widgetManagerPage(settingsSnapshot{palette: settingsPalette()}, 800, 640, 1.5)
	})
	host.AttachServices(&chatEditorHostServices{})
	t.Cleanup(host.Dispose)
	draw := func() { host.Frame(&ui.DisplayList{}, frame) }
	draw()
	source, ok := host.BoundsForKey("preview-widget-card-b")
	require.True(t, ok)
	at := ui.Point{X: source.X + 20, Y: source.Y + 20}
	host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: at})
	at.X += 20
	host.Pointer(ui.PointerEvent{Kind: ui.PointerMove, Position: at})
	draw()
	row, ok := host.BoundsForKey("widget-drop-new-row")
	require.True(t, ok)
	at = ui.Point{X: row.X + row.Width/2, Y: row.Y + row.Height/2}
	host.Pointer(ui.PointerEvent{Kind: ui.PointerMove, Position: at})
	draw()
	host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: at})
	require.Equal(t, []int{1}, fixture.layout.RowBreaks)
	require.Len(t, fixture.layout.Instances, 2)
	require.Equal(t, 12, fixture.layout.Instances[1].Width)
}

type multiTemplateWidgetFixture struct {
	contract.Widgets
	layout  widgetmodel.Layout
	catalog []plugin.WidgetCandidate
}

func (f *multiTemplateWidgetFixture) Layout() widgetmodel.Layout { return f.layout }
func (f *multiTemplateWidgetFixture) Failed(string) bool         { return false }
func (*multiTemplateWidgetFixture) Observe(bool, func())         {}
func (f *multiTemplateWidgetFixture) Catalog(context.Context) []plugin.WidgetCandidate {
	return f.catalog
}
func (f *multiTemplateWidgetFixture) Edit(edit func(*widgetmodel.Layout) error) error {
	return edit(&f.layout)
}

// Only templates with pagination show the Auto-page dropdown, and choosing an option persists to the instance.
func TestWidgetManagerAutoPageDropdownVisibilityAndSelection(t *testing.T) {
	fixture := &multiTemplateWidgetFixture{
		layout: widgetmodel.Layout{
			Enabled: true,
			Instances: []widgetmodel.Instance{
				{Id: "news", PluginId: "p", WidgetId: "list", Width: 6},
				{Id: "player", PluginId: "p", WidgetId: "media", Width: 6},
			},
		},
		catalog: []plugin.WidgetCandidate{
			{PluginId: "p", Declaration: widgetmodel.Declaration{Id: "list", Name: "News", Template: widgetmodel.List}},
			{PluginId: "p", Declaration: widgetmodel.Declaration{Id: "media", Name: "Player", Template: widgetmodel.Media}},
		},
	}
	app := New(false, widgetPreviewTestServices{widgets: fixture})
	t.Cleanup(app.cancel)
	app.uiCall = nil

	frame := ui.FrameInfo{Size: ui.Size{Width: 800, Height: 640}, PixelSize: ui.PixelSize{Width: 1600, Height: 1280}, Scale: 2}
	host := widget.NewHost(func(ui.FrameInfo) widget.Widget {
		return app.widgetManagerPage(settingsSnapshot{palette: settingsPalette()}, frame.Size.Width, frame.Size.Height, frame.Scale)
	})
	host.AttachServices(&chatEditorHostServices{})
	t.Cleanup(host.Dispose)
	app.settingsWindow.host = host

	// Paginated list card displays Auto-page dropdown and persists choice updates.
	app.widgets.editing = "news"
	host.Frame(&ui.DisplayList{}, frame)
	bounds, hasListAutoPage := host.BoundsForKey(view.SettingChoiceAnchorKey("widget-auto-page-news"))
	require.True(t, hasListAutoPage)

	center := ui.Point{X: bounds.X + bounds.Width/2, Y: bounds.Y + bounds.Height/2}
	host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: center})
	host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: center})
	picker := app.generalSettings.ChoicePicker()
	require.NotNil(t, picker)
	require.Len(t, picker.item.choices, 6)
	idx := slices.IndexFunc(picker.item.choices, func(c settingChoice) bool { return c.value == string(widgetmodel.AutoPage5s) })
	require.GreaterOrEqual(t, idx, 0)
	app.generalSettings.chooseSettingChoice(idx)
	require.Equal(t, widgetmodel.AutoPage5s, fixture.layout.Instances[0].AutoPage)

	// Non-paginated media card omits Auto-page dropdown.
	app.widgets.editing = "player"
	host.Frame(&ui.DisplayList{}, frame)
	_, hasMediaAutoPage := host.BoundsForKey(view.SettingChoiceAnchorKey("widget-auto-page-player"))
	require.False(t, hasMediaAutoPage)
}

// On-open auto-paging keeps page 1 on first open, survives typing/refresh in the same session, and advances across hide/reopen.
func TestWidgetAutoPageOnOpenAdvancesOnlyAcrossHideAndReopen(t *testing.T) {
	app := bindTestApp(&App{isPrimary: true, visible: false, show: showAppParams{StartPage: setting.StartPageHomepage}})
	t.Cleanup(app.stopWidgetAutoPageTimer)
	listItems := make([]widgetmodel.Item, 12)
	for i := range listItems {
		listItems[i] = widgetmodel.Item{Id: fmt.Sprintf("n%d", i), Title: fmt.Sprintf("News %d", i)}
	}
	snapshot := &widgetmodel.Snapshot{InstanceId: "news", Items: listItems}
	fixture := &multiTemplateWidgetFixture{
		layout: widgetmodel.Layout{
			Enabled: true,
			Instances: []widgetmodel.Instance{
				{Id: "news", PluginId: "p", WidgetId: "list", Width: 3, AutoPage: widgetmodel.AutoPageOnOpen, Snapshot: snapshot},
				{Id: "static", PluginId: "p", WidgetId: "list", Width: 9, AutoPage: widgetmodel.AutoPageOff, Snapshot: snapshot},
			},
		},
		catalog: []plugin.WidgetCandidate{
			{PluginId: "p", Declaration: widgetmodel.Declaration{Id: "list", Name: "News", Template: widgetmodel.List}},
		},
	}
	app.services = widgetPreviewTestServices{widgets: fixture}

	// Open #1 starts at page 0.
	app.setLauncherVisible(true)
	require.Equal(t, 0, app.widgets.cards[0].pages.Index)
	require.Equal(t, 4, app.widgets.cards[0].pages.Count())
	require.Equal(t, 0, app.widgets.cards[1].pages.Index)

	// Snapshot delivery while open does not jump pages.
	app.readWidgetCards(fixture)
	require.Equal(t, 0, app.widgets.cards[0].pages.Index)

	// Typing and clearing back to Homepage without hiding the launcher keeps page 0.
	app.querySession.query.QueryText = "a"
	app.syncHomepageWidgetRow()
	app.querySession.query.QueryText = ""
	app.syncHomepageWidgetRow()
	require.Equal(t, 0, app.widgets.cards[0].pages.Index)

	// Hiding and reopening advances through pages 1 -> 2 -> 3 -> 0 while the off card stays at 0.
	for _, want := range []int{1, 2, 3, 0} {
		app.setLauncherVisible(false)
		app.setLauncherVisible(true)
		require.Equal(t, want, app.widgets.cards[0].pages.Index)
		require.Equal(t, 0, app.widgets.cards[1].pages.Index)
	}

	// Typing a query, hiding the launcher, then reopening on Homepage also advances once.
	app.querySession.query.QueryText = "chrome"
	app.syncHomepageWidgetRow()
	app.setLauncherVisible(false)
	app.querySession.query.QueryText = ""
	app.setLauncherVisible(true)
	require.Equal(t, 1, app.widgets.cards[0].pages.Index)
}

// Timed auto-paging advances independently, preserves deadlines across refreshes, pauses during interaction, and stops on hide.
func TestWidgetAutoPageTimedCyclesAndPausesDuringInteraction(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		app := bindTestApp(&App{isPrimary: true, visible: false, show: showAppParams{StartPage: setting.StartPageHomepage}})
		defer app.stopWidgetAutoPageTimer()
		snapshot := &widgetmodel.Snapshot{Gauges: make([]widgetmodel.Metric, 4)}
		fixture := &paginatedWidgetFixture{
			layout: widgetmodel.Layout{
				Enabled: true,
				Instances: []widgetmodel.Instance{
					{Id: "fast", PluginId: "usage", WidgetId: "metrics", Width: 3, AutoPage: widgetmodel.AutoPage5s, Snapshot: snapshot},
					{Id: "slow", PluginId: "usage", WidgetId: "metrics", Width: 3, AutoPage: widgetmodel.AutoPage10s, Snapshot: snapshot},
					{Id: "manual", PluginId: "usage", WidgetId: "metrics", Width: 6, AutoPage: widgetmodel.AutoPageOff, Snapshot: snapshot},
				},
			},
		}
		app.services = widgetPreviewTestServices{widgets: fixture}
		app.setLauncherVisible(true)
		require.Equal(t, 0, app.widgets.cards[0].pages.Index)
		require.Equal(t, 0, app.widgets.cards[1].pages.Index)

		// Snapshot refresh at 3s must not starve the 5s auto-page deadline.
		time.Sleep(3 * time.Second)
		app.readWidgetCards(fixture)
		require.Equal(t, 0, app.widgets.cards[0].pages.Index)

		time.Sleep(2 * time.Second)
		synctest.Wait()
		require.Equal(t, 1, app.widgets.cards[0].pages.Index)
		require.Equal(t, 0, app.widgets.cards[1].pages.Index)
		require.Empty(t, app.widgets.focused)

		// Hovering fast pauses only fast while slow still advances at 10s.
		app.setHoveredWidget("fast")
		time.Sleep(5 * time.Second)
		synctest.Wait()
		require.Equal(t, 1, app.widgets.cards[0].pages.Index)
		require.Equal(t, 1, app.widgets.cards[1].pages.Index)

		// Leaving hover grants fast a full fresh 5s window before advancing.
		app.setHoveredWidget("")
		time.Sleep(4 * time.Second)
		synctest.Wait()
		require.Equal(t, 1, app.widgets.cards[0].pages.Index)
		time.Sleep(time.Second)
		synctest.Wait()
		require.Equal(t, 2, app.widgets.cards[0].pages.Index)

		// Keyboard focus pauses fast; opening Action Panel pauses all cards until closed.
		app.setFocusedWidget("fast")
		app.actions.openActionPanel(actionPanelPurposeWidget)
		require.Nil(t, app.widgets.autoPageTimer)
		time.Sleep(15 * time.Second)
		synctest.Wait()
		require.Equal(t, 2, app.widgets.cards[0].pages.Index)
		require.Equal(t, 1, app.widgets.cards[1].pages.Index)

		app.actions.hideActionPanel()
		app.setFocusedWidget("")
		time.Sleep(5 * time.Second)
		synctest.Wait()
		require.Equal(t, 3, app.widgets.cards[0].pages.Index)

		// Wraps from last page back to page 0.
		time.Sleep(5 * time.Second)
		synctest.Wait()
		require.Equal(t, 0, app.widgets.cards[0].pages.Index)
		require.Equal(t, 2, app.widgets.cards[1].pages.Index)

		// Hiding launcher stops all timers immediately.
		app.setLauncherVisible(false)
		require.Nil(t, app.widgets.autoPageTimer)
	})
}

func TestHomepageWallVirtualizesResultsAndRevealsSelection(t *testing.T) {
	fixture := &paginatedWidgetFixture{layout: widgetmodel.Layout{Enabled: true, Instances: []widgetmodel.Instance{
		{Id: "card-a", PluginId: "usage", WidgetId: "metrics", Width: 12,
			Snapshot: &widgetmodel.Snapshot{InstanceId: "card-a", Title: "Metrics", Gauges: []widgetmodel.Metric{{Value: "42%", Label: "Memory"}}}},
	}}}
	app := New(false, widgetPreviewTestServices{widgets: fixture})
	t.Cleanup(app.cancel)
	app.uiCall = nil
	app.visible = true
	app.show.StartPage = setting.StartPageHomepage
	app.mediaIndicator.cancel = func() {}
	app.readWidgetCards(fixture)
	results := make([]queryResult, 200)
	for i := range results {
		results[i] = queryResult{ID: fmt.Sprintf("row-%d", i), Title: fmt.Sprintf("Result %d", i), SubTitle: "Subtitle"}
	}
	app.resultList.publishRows(app.querySession.query.QueryID, results)
	app.resultList.selected = 0

	host := widget.NewHost(app.buildLauncher)
	host.AttachServices(&chatEditorHostServices{})
	t.Cleanup(host.Dispose)
	frame := ui.FrameInfo{Size: ui.Size{Width: 800, Height: 540}, PixelSize: ui.PixelSize{Width: 800, Height: 540}, Scale: 1}
	dl := &ui.DisplayList{}
	host.Frame(dl, frame)

	_, hasFirst := host.BoundsForKey("launcher-result-key-row-0")
	_, hasFar := host.BoundsForKey("launcher-result-key-row-150")
	require.True(t, hasFirst)
	require.False(t, hasFar, "off-screen inline homepage rows must stay virtualized")
	require.Less(t, dl.TextDrawCount(), 80, "virtualized homepage must not lay out all 200 rows")

	app.selectResult(150)
	host.Frame(&ui.DisplayList{}, frame)
	host.Frame(&ui.DisplayList{}, frame)

	viewport, ok := host.BoundsForKey("homepage-scroll-viewport")
	require.True(t, ok)
	selected, ok := host.BoundsForKey("launcher-result-key-row-150")
	require.True(t, ok, "selected off-screen row must materialize after ScrollRange reveal")
	require.GreaterOrEqual(t, selected.Y, viewport.Y-1)
	require.LessOrEqual(t, selected.Y+selected.Height, viewport.Y+viewport.Height+1)
}

func TestQueryToHomepageWidgetsClearsStaleSearchResults(t *testing.T) {
	fixture := &paginatedWidgetFixture{layout: widgetmodel.Layout{Enabled: true, Instances: []widgetmodel.Instance{
		{Id: "card-a", PluginId: "usage", WidgetId: "metrics", Width: 12,
			Snapshot: &widgetmodel.Snapshot{InstanceId: "card-a", Title: "Metrics", Gauges: []widgetmodel.Metric{{Value: "42%", Label: "Memory"}}}},
	}}}
	app := New(false, widgetPreviewTestServices{widgets: fixture})
	t.Cleanup(app.cancel)
	app.uiCall = nil
	app.show.StartPage = setting.StartPageHomepage
	app.mediaIndicator.cancel = func() {}
	app.setLauncherVisible(true)

	app.applyQueryTextChangeLocked("a")
	require.False(t, app.widgets.observing)
	app.resultList.publishRows(app.querySession.query.QueryID, []queryResult{{ID: "search-1", Title: "Alpha"}})
	app.resultList.selected = 0

	app.applyQueryTextChangeLocked("")
	require.True(t, app.widgets.observing)
	require.Len(t, app.widgets.cards, 1)
	require.Empty(t, app.resultList.results, "stale search results must not remain glued under an active widget wall")
	require.Nil(t, app.querySession.queryTransitionTimer)

	// When homepage widgets are disabled, returning to homepage still retains results behind the grace timer.
	fixture.layout.Enabled = false
	app.applyQueryTextChangeLocked("a")
	app.resultList.publishRows(app.querySession.query.QueryID, []queryResult{{ID: "search-2", Title: "Beta"}})
	app.resultList.selected = 0

	app.applyQueryTextChangeLocked("")
	t.Cleanup(app.querySession.resetQueryTransitionLocked)
	require.Len(t, app.resultList.results, 1)
	require.NotNil(t, app.querySession.queryTransitionTimer)
}

func TestWidgetChartCacheReusedWhileVisibleAndClearedOnHide(t *testing.T) {
	snapshot := &widgetmodel.Snapshot{
		InstanceId: "chart-1",
		Chart:      &widgetmodel.Chart{Type: widgetmodel.LineChart, Props: []byte(`{"values":[1,2,3]}`)},
	}
	fixture := &multiTemplateWidgetFixture{
		layout: widgetmodel.Layout{Enabled: true, Instances: []widgetmodel.Instance{
			{Id: "chart-1", PluginId: "meters", WidgetId: "meter-chart", Width: 12, Snapshot: snapshot},
		}},
		catalog: []plugin.WidgetCandidate{
			{PluginId: "meters", Declaration: widgetmodel.Declaration{Id: "meter-chart", Name: "Meter", Template: widgetmodel.Charts}},
		},
	}
	app := New(false, widgetPreviewTestServices{widgets: fixture})
	t.Cleanup(app.cancel)
	app.uiCall = nil
	app.show.StartPage = setting.StartPageHomepage
	app.mediaIndicator.cancel = func() {}

	app.setLauncherVisible(true)
	require.Len(t, app.widgets.cards, 1)
	require.Len(t, app.widgets.cards[0].charts, 1)
	firstView := app.widgets.cards[0].charts[0]
	require.NotNil(t, firstView)

	// Typing hides the widget row; deleting back to empty must reuse the parsed chart view.
	app.applyQueryTextChangeLocked("a")
	require.Empty(t, app.widgets.cards)
	app.applyQueryTextChangeLocked("")
	require.Len(t, app.widgets.cards, 1)
	require.Same(t, firstView, app.widgets.cards[0].charts[0])

	// Hiding the launcher releases cached chart views for idle memory.
	app.setLauncherVisible(false)
	require.Nil(t, app.widgets.cachedCharts)
}

type recordingWidgetFixture struct {
	multiTemplateWidgetFixture
	actions chan string
}

func (f *recordingWidgetFixture) RunAction(_ context.Context, instanceID, actionID string) error {
	f.actions <- instanceID + ":" + actionID
	return nil
}

// Clicking a list item selects only that item, updates toolbar/Action Panel/Enter to target it,
// and executes only on double click or Enter; cards with CardActionIds follow the same select-then-execute rule.
func TestWidgetItemLevelSelectionAndDoubleClickFlow(t *testing.T) {
	listSnap := &widgetmodel.Snapshot{
		InstanceId:    "procs",
		CardActionIds: []string{"open-processes"},
		Items: []widgetmodel.Item{
			{Id: "local", Title: "Relaydemo", ActionIds: []string{"settings-local", "stop-local"}},
			{Id: "tracker", Title: "Tracker", ActionIds: []string{"settings-tracker", "stop-tracker"}},
			{Id: "climate", Title: "Climate", ActionIds: []string{"settings-climate"}},
			{Id: "page2", Title: "Page 2 Item", ActionIds: []string{"settings-page2"}},
		},
		Actions: []widgetmodel.Action{
			{Id: "open-processes", Title: "Open processes"},
			{Id: "settings-local", Title: "Relaydemo settings"},
			{Id: "stop-local", Title: "Stop Relaydemo"},
			{Id: "settings-tracker", Title: "Tracker settings"},
			{Id: "stop-tracker", Title: "Stop Tracker"},
			{Id: "settings-climate", Title: "Climate settings"},
			{Id: "settings-page2", Title: "Page 2 settings"},
		},
	}
	climateSnap := &widgetmodel.Snapshot{
		InstanceId:    "climate",
		CardActionIds: []string{"open-climate"},
		Stats:         []widgetmodel.Metric{{Id: "soochow", Value: "11°C", Label: "Soochow"}},
		Actions:       []widgetmodel.Action{{Id: "open-climate", Title: "Open climate"}},
	}
	fixture := &recordingWidgetFixture{
		multiTemplateWidgetFixture: multiTemplateWidgetFixture{
			layout: widgetmodel.Layout{
				Enabled: true,
				Instances: []widgetmodel.Instance{
					{Id: "procs", PluginId: "doctor", WidgetId: "processes", Width: 6, Snapshot: listSnap},
					{Id: "climate", PluginId: "climate", WidgetId: "current", Width: 6, Snapshot: climateSnap},
				},
			},
			catalog: []plugin.WidgetCandidate{
				{PluginId: "doctor", Declaration: widgetmodel.Declaration{Id: "processes", Name: "Processes", Title: "Processes", Template: widgetmodel.List}},
				{PluginId: "climate", Declaration: widgetmodel.Declaration{Id: "current", Name: "Soochow", Template: widgetmodel.Stats}},
			},
		},
		actions: make(chan string, 8),
	}
	app := New(false, widgetPreviewTestServices{widgets: fixture})
	t.Cleanup(app.cancel)
	app.uiCall = nil
	app.show.StartPage = setting.StartPageHomepage
	app.mediaIndicator.cancel = func() {}
	app.setLauncherVisible(true)

	host := widget.NewHost(func(frame ui.FrameInfo) widget.Widget {
		return app.widgetRow(viewSnapshot{palette: defaultPalette()}, frame.Size.Width, 120, frame.Scale)
	})
	defer host.Dispose()
	host.AttachServices(&chatEditorHostServices{})
	frame := ui.FrameInfo{Size: ui.Size{Width: 720, Height: 120}, PixelSize: ui.PixelSize{Width: 720, Height: 120}, Scale: 1}
	draw := func() { host.Frame(&ui.DisplayList{}, frame) }
	click := func(pos ui.Point, button ui.PointerButton) {
		host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: button, Position: pos})
		host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: button, Position: pos})
		draw()
	}
	expectAction := func(want string) {
		t.Helper()
		select {
		case got := <-fixture.actions:
			require.Equal(t, want, got)
		case <-time.After(time.Second):
			t.Fatalf("timed out waiting for widget action %q", want)
		}
	}
	draw()

	// 1. Single-clicking a card with CardActionIds selects without running; double-clicking executes.
	climateBounds, ok := host.BoundsForKey("widget-card-climate")
	require.True(t, ok)
	climatePos := ui.Point{X: climateBounds.X + climateBounds.Width/2, Y: climateBounds.Y + climateBounds.Height/2}
	click(climatePos, ui.PointerButtonPrimary)
	require.Equal(t, "climate", app.widgets.focused)
	require.Empty(t, app.widgets.focusedItem)
	require.Empty(t, fixture.actions)
	click(climatePos, ui.PointerButtonPrimary)
	expectAction("climate:open-climate")

	// 2. Single-clicking a list item selects that item and updates footer + Action Panel + Enter.
	trackerBounds, ok := host.BoundsForKey("widget-item-procs-tracker")
	require.True(t, ok)
	trackerPos := ui.Point{X: trackerBounds.X + trackerBounds.Width/2, Y: trackerBounds.Y + trackerBounds.Height/2}
	click(trackerPos, ui.PointerButtonPrimary)
	require.Equal(t, "procs", app.widgets.focused)
	require.Equal(t, "tracker", app.widgets.focusedItem)
	require.Empty(t, fixture.actions)
	entries := app.actions.currentActionPanelEntries()
	require.Equal(t, "settings-tracker", entries[0].WidgetActionID)
	require.Equal(t, "stop-tracker", entries[1].WidgetActionID)
	require.True(t, entries[0].IsDefault)
	footer := toolbarActionEntries(entries, false)
	require.Len(t, footer, 1)
	require.Equal(t, "settings-tracker", footer[0].WidgetActionID)

	// Pressing Enter runs the selected item's primary action.
	require.True(t, app.navigateWidgetCards(ui.KeyEnter))
	expectAction("procs:settings-tracker")

	// 3. Double-clicking another list item selects it and runs its primary action.
	localBounds, ok := host.BoundsForKey("widget-item-procs-local")
	require.True(t, ok)
	localPos := ui.Point{X: localBounds.X + localBounds.Width/2, Y: localBounds.Y + localBounds.Height/2}
	click(localPos, ui.PointerButtonPrimary)
	require.Equal(t, "local", app.widgets.focusedItem)
	require.Empty(t, fixture.actions)
	click(localPos, ui.PointerButtonPrimary)
	expectAction("procs:settings-local")

	// 4. Right-clicking an item selects it and opens the Action Panel with its actions first.
	click(trackerPos, ui.PointerButtonSecondary)
	require.True(t, app.actions.actionPanel)
	require.Equal(t, actionPanelPurposeWidget, app.actions.actionPanelPurpose)
	require.Equal(t, "tracker", app.widgets.focusedItem)
	require.Equal(t, "settings-tracker", app.actions.currentActionPanelEntries()[0].WidgetActionID)

	// 5. Clicking the card header dismisses the panel, clears focusedItem, and restores card primary action.
	cardBounds, ok := host.BoundsForKey("widget-card-procs")
	require.True(t, ok)
	click(ui.Point{X: cardBounds.X + 20, Y: cardBounds.Y + 10}, ui.PointerButtonPrimary)
	require.False(t, app.actions.actionPanel)
	require.Equal(t, "procs", app.widgets.focused)
	require.Empty(t, app.widgets.focusedItem)
	require.Equal(t, "open-processes", app.actions.currentActionPanelEntries()[0].WidgetActionID)

	// 6. Snapshot refresh removing the selected item clears focusedItem while keeping card focus.
	app.setFocusedWidgetItem("procs", "tracker")
	updated := *listSnap
	updated.Items = []widgetmodel.Item{listSnap.Items[0]}
	fixture.layout.Instances[0].Snapshot = &updated
	app.readWidgetCards(fixture)
	require.Equal(t, "procs", app.widgets.focused)
	require.Empty(t, app.widgets.focusedItem)

	// 7. Arrow-key navigation clears item selection when moving to another card.
	fixture.layout.Instances[0].Snapshot = listSnap
	app.readWidgetCards(fixture)
	app.setFocusedWidgetItem("procs", "local")
	require.True(t, app.navigateWidgetCards(ui.KeyArrowRight))
	require.Equal(t, "climate", app.widgets.focused)
	require.Empty(t, app.widgets.focusedItem)
}
