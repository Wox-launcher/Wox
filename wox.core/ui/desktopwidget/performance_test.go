package desktopwidget

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	widgetmodel "wox/common/widget"
	"wox/plugin"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/util/screen"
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

func TestDesktopWidgetHundredAddRemoveCyclesLeaveNoLeaks(t *testing.T) {
	svc := &fakeWidgetsService{
		desktop: widgetmodel.DesktopLayout{Enabled: true},
		catalog: []plugin.WidgetCandidate{{
			PluginId: "p1",
			Declaration: widgetmodel.Declaration{
				Id:       "w1",
				Name:     "Watchlist",
				Template: widgetmodel.List,
			},
		}},
	}
	var openedCount, closedCount, builtCount int
	c := NewController(Deps{
		Widgets:   svc,
		Windows:   ui.NewWindowManager(),
		RunOnUI:   func(_ string, fn func()) error { fn(); return nil },
		Theme:     func() ThemeSnapshot { return ThemeSnapshot{DensityScale: 1} },
		Translate: func(s string) string { return s },
	})
	c.openWindowFn = func(w *desktopWindow, rect ui.Rect, _ screen.Display, snap ThemeSnapshot) error {
		openedCount++
		w.densityScale = snap.DensityScale
		w.instance.Snapshot = &widgetmodel.Snapshot{
			InstanceId: w.id,
			Items:      make([]widgetmodel.Item, 10),
		}
		w.repaginate()
		w.host = widget.NewHost(func(f ui.FrameInfo) widget.Widget {
			builtCount++
			return w.build(f)
		})
		w.host.AttachServices(testHostServices{})
		w.host.Frame(&ui.DisplayList{}, ui.FrameInfo{
			Size:      ui.Size{Width: rect.Width, Height: rect.Height},
			PixelSize: ui.PixelSize{Width: int(rect.Width), Height: int(rect.Height)},
			Scale:     1,
		})
		w.closeFn = func() {
			closedCount++
			if w.host != nil {
				w.host.Dispose()
				w.host = nil
			}
		}
		return nil
	}
	c.Start()
	defer c.Dispose()
	require.Equal(t, 0, c.WindowCount())
	require.Nil(t, c.autoPageTimer)

	for i := range 100 {
		id := fmt.Sprintf("cycle-%d", i)
		require.NoError(t, c.PinFromHomepage(widgetmodel.Instance{
			Id:       id,
			PluginId: "p1",
			WidgetId: "w1",
			AutoPage: widgetmodel.AutoPage5s,
		}, true))
		require.Len(t, svc.desktop.Instances, 1)
		require.Equal(t, 1, c.WindowCount(), "cycle %d: expected window created", i)
		require.Equal(t, i+1, openedCount)
		require.GreaterOrEqual(t, builtCount, i+1)
		require.NotNil(t, c.autoPageTimer, "cycle %d: expected auto-page timer armed", i)

		createdID := svc.desktop.Instances[0].Id
		require.NoError(t, c.Remove(createdID))
		require.Empty(t, svc.desktop.Instances)
		require.Equal(t, 0, c.WindowCount(), "cycle %d: expected window closed", i)
		require.Equal(t, i+1, closedCount)
		require.Empty(t, c.autoPageNext)
		require.Empty(t, c.autoPageModes)
		require.Nil(t, c.autoPageTimer, "cycle %d: expected auto-page timer stopped", i)
	}
	require.Equal(t, 100, openedCount)
	require.Equal(t, 100, closedCount)
}

func TestSingleCardUpdateMarksOnlyTargetWindowDirty(t *testing.T) {
	c := NewController(Deps{
		RunOnUI:   func(_ string, fn func()) error { fn(); return nil },
		Theme:     func() ThemeSnapshot { return ThemeSnapshot{DensityScale: 1} },
		Translate: func(s string) string { return s },
	})
	const count = 10
	windows := make([]*desktopWindow, count)
	for i := range count {
		id := fmt.Sprintf("desk-%d", i)
		snap := &widgetmodel.Snapshot{InstanceId: id, Stats: []widgetmodel.Metric{{Label: "V", Value: "1"}}}
		w := &desktopWindow{
			controller:   c,
			id:           id,
			densityScale: 1,
			instance: widgetmodel.DesktopInstance{
				Instance:   widgetmodel.Instance{Id: id, Snapshot: snap},
				SizePreset: widgetmodel.DesktopSizeMedium,
				Layer:      widgetmodel.DesktopLayerDesktop,
			},
			decl: widgetmodel.Declaration{Template: widgetmodel.Stats},
		}
		windows[i] = w
		c.windows[id] = w
	}

	dirtyCount := 0
	for i, w := range windows {
		next := w.instance
		if i == 3 {
			next.Snapshot = &widgetmodel.Snapshot{InstanceId: w.id, Stats: []widgetmodel.Metric{{Label: "V", Value: "2"}}}
		}
		if w.update(next, w.decl, nil, false, 0, 0, ThemeSnapshot{DensityScale: 1}) {
			dirtyCount++
		}
	}
	require.Equal(t, 1, dirtyCount, "updating one card must mark only that single card dirty")
}
