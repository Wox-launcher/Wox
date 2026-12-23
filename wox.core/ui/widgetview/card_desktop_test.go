package widgetview

import (
	"testing"

	"github.com/stretchr/testify/require"
	widgetmodel "wox/common/widget"
	component "wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

type testHostServices struct {
	widget.HostServices
}

func (testHostServices) MeasureText(text string, style ui.TextStyle) (ui.TextMetrics, error) {
	return ui.TextMetrics{
		Size:     ui.Size{Width: float32(len(text)) * style.Size * 0.55, Height: max(12, style.Size*1.2)},
		Baseline: max(10, style.Size),
	}, nil
}
func (testHostServices) Invalidate() error                                     { return nil }
func (testHostServices) InvalidateRect(ui.Rect) error                          { return nil }
func (testHostServices) RequestAnimationFrame() error                          { return nil }
func (testHostServices) StopAnimationFrames() error                            { return nil }
func (testHostServices) SetTextInputState(ui.TextInputState) error             { return nil }
func (testHostServices) SetPointerCursor(ui.PointerCursor) error               { return nil }
func (testHostServices) PublishAccessibilityTree([]ui.AccessibilityNode) error { return nil }
func (testHostServices) UpdateAccessibility(ui.AccessibilityTree, ui.AccessibilityActionHandler) error {
	return nil
}

func TestDesktopCardDragAndClickPriority(t *testing.T) {
	makeCard := func(dragged *int, activated *string, locked bool) *widget.Host {
		snap := &widgetmodel.Snapshot{
			InstanceId: "desk-drag",
			Title:      "Watchlist",
			Items: []widgetmodel.Item{
				{Id: "row-1", Title: "AAPL", ActionId: "open"},
			},
			Actions: []widgetmodel.Action{{Id: "open", Title: "Open"}},
		}
		var onDrag func()
		if !locked {
			onDrag = func() { *dragged++ }
		}
		props := WidgetCardProps{
			Instance:    widgetmodel.Instance{Id: "desk-drag", Snapshot: snap},
			Declaration: widgetmodel.Declaration{Id: "watch", Name: "Watchlist", Template: widgetmodel.List, Title: "Watchlist"},
			Width:       360,
			Height:      180,
			Theme:       component.ControlTheme{DensityScale: 1},
			Surface:     CardSurfaceDesktop,
			Pages:       PaginatePreset(widgetmodel.List, snap, widgetmodel.DesktopSizeMedium, true, 0),
			OnDragStart: onDrag,
			OnHover:     func(bool) {},
			OnActivateItem: func(itemID, actionID string) {
				*activated = itemID + ":" + actionID
			},
		}
		host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return WidgetCard(props) })
		host.AttachServices(testHostServices{})
		host.Frame(&ui.DisplayList{}, ui.FrameInfo{Size: ui.Size{Width: 360, Height: 180}, PixelSize: ui.PixelSize{Width: 360, Height: 180}, Scale: 1})
		return host
	}

	dragTestPoints := []struct {
		name string
		pos  ui.Point
	}{
		{"edge", ui.Point{X: 4, Y: 4}},
		{"header", ui.Point{X: 80, Y: 12}},
		{"body", ui.Point{X: 180, Y: 150}},
		{"actionable item", ui.Point{X: 100, Y: 45}},
	}
	for _, tc := range dragTestPoints {
		t.Run("drag_"+tc.name, func(t *testing.T) {
			dragged := 0
			activated := ""
			host := makeCard(&dragged, &activated, false)
			defer host.Dispose()

			host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: tc.pos})
			host.Pointer(ui.PointerEvent{Kind: ui.PointerMove, Button: ui.PointerButtonPrimary, Position: ui.Point{X: tc.pos.X + 20, Y: tc.pos.Y + 20}})
			host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: ui.Point{X: tc.pos.X + 20, Y: tc.pos.Y + 20}})

			require.Equal(t, 1, dragged, "expected drag to start at %s (%+v)", tc.name, tc.pos)
			require.Empty(t, activated, "drag must suppress tap activation")
		})
	}

	t.Run("clean_click_on_item", func(t *testing.T) {
		dragged := 0
		activated := ""
		host := makeCard(&dragged, &activated, false)
		defer host.Dispose()

		pos := ui.Point{X: 100, Y: 45}
		host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: pos})
		host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: pos})

		require.Equal(t, 0, dragged)
		require.Equal(t, "row-1:open", activated)
	})

	t.Run("locked_card_no_drag_keeps_click", func(t *testing.T) {
		dragged := 0
		activated := ""
		host := makeCard(&dragged, &activated, true)
		defer host.Dispose()

		pos := ui.Point{X: 100, Y: 45}
		host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: pos})
		host.Pointer(ui.PointerEvent{Kind: ui.PointerMove, Button: ui.PointerButtonPrimary, Position: ui.Point{X: pos.X + 20, Y: pos.Y + 20}})
		host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: ui.Point{X: pos.X + 20, Y: pos.Y + 20}})
		require.Equal(t, 0, dragged)

		host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: pos})
		host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: pos})
		require.Equal(t, "row-1:open", activated)
	})
}

func TestLongPagerClickUsesAbsolutePage(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		selected := -1
		props := WidgetCardProps{
			Instance: widgetmodel.Instance{Id: "long"},
			Theme:    component.ControlTheme{DensityScale: 1},
			Height:   120, Pages: Pages{Index: 7, Size: 2, items: 27},
			PageLabel: "%d / %d", OnPage: func(i int) { selected = i },
		}
		host := widget.NewHost(func(ui.FrameInfo) widget.Widget { return widgetPageDots(props, 18) })
		host.AttachServices(testHostServices{})
		host.Frame(&ui.DisplayList{}, ui.FrameInfo{Size: ui.Size{Width: 18, Height: 120}, PixelSize: ui.PixelSize{Width: int(18 * scale), Height: int(120 * scale)}, Scale: scale})
		_, ok := host.BoundsForKey("widget-page-long-1")
		require.False(t, ok)
		b, ok := host.BoundsForKey("widget-page-long-11")
		require.True(t, ok)
		pos := ui.Point{X: b.X + b.Width/2, Y: b.Y + b.Height/2}
		host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: pos})
		host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: pos})
		require.Equal(t, 10, selected)
		host.Dispose()
	}
}
