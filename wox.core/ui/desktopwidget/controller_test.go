package desktopwidget

import (
	"context"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	widgetmodel "wox/common/widget"
	"wox/plugin"
	component "wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/util/screen"
)

type fakeWidgetsService struct {
	desktop widgetmodel.DesktopLayout
	catalog []plugin.WidgetCandidate
	cb      func()
}

func (f *fakeWidgetsService) Layout() widgetmodel.Layout               { return widgetmodel.Layout{} }
func (f *fakeWidgetsService) DesktopLayout() widgetmodel.DesktopLayout { return f.desktop }
func (f *fakeWidgetsService) Catalog(context.Context) []plugin.WidgetCandidate {
	return f.catalog
}
func (f *fakeWidgetsService) Failed(string) bool                         { return false }
func (f *fakeWidgetsService) LastError(string) string                    { return "" }
func (f *fakeWidgetsService) Edit(func(*widgetmodel.Layout) error) error { return nil }
func (f *fakeWidgetsService) EditDesktop(fn func(*widgetmodel.DesktopLayout) error) error {
	if err := fn(&f.desktop); err != nil {
		return err
	}
	if f.cb != nil {
		f.cb()
	}
	return nil
}
func (f *fakeWidgetsService) Observe(bool, func())                            {}
func (f *fakeWidgetsService) ObservePreview(func())                           {}
func (f *fakeWidgetsService) ObserveDesktop(cb func())                        { f.cb = cb }
func (f *fakeWidgetsService) Refresh(widgetmodel.Reason, string)              {}
func (f *fakeWidgetsService) RunAction(context.Context, string, string) error { return nil }

func TestControllerZeroCardsNoTimersAndFlushOnDispose(t *testing.T) {
	svc := &fakeWidgetsService{desktop: widgetmodel.DesktopLayout{Enabled: true}}
	c := NewController(Deps{
		Widgets:   svc,
		Windows:   ui.NewWindowManager(),
		RunOnUI:   func(_ string, fn func()) error { fn(); return nil },
		Theme:     func() ThemeSnapshot { return ThemeSnapshot{Theme: component.Theme{}, DensityScale: 1} },
		Translate: func(s string) string { return s },
	})
	c.Start()
	require.Equal(t, 0, c.WindowCount())
	require.Nil(t, c.autoPageTimer)

	// Pinning and duplicating clone settings without leaking snapshots.
	require.NoError(t, c.PinFromHomepage(widgetmodel.Instance{
		Id: "home-1", PluginId: "p1", WidgetId: "w1",
		Settings: map[string]string{"city": "Tokyo"},
		Snapshot: &widgetmodel.Snapshot{InstanceId: "home-1"},
	}, true))
	require.Len(t, svc.desktop.Instances, 1)
	id1 := svc.desktop.Instances[0].Id
	require.NotEqual(t, "home-1", id1)
	require.Nil(t, svc.desktop.Instances[0].Snapshot)
	require.True(t, svc.desktop.Instances[0].AutoRefresh)

	require.NoError(t, c.Duplicate(id1))
	require.Len(t, svc.desktop.Instances, 2)
	id2 := svc.desktop.Instances[1].Id
	require.NotEqual(t, id1, id2)

	// Pending debounced position flushes synchronously on window close / dispose.
	w := &desktopWindow{
		controller:      c,
		id:              id1,
		pendingPos:      &widgetmodel.DesktopPosition{X: 222, Y: 333, DisplayID: "d1"},
		pendingPosTimer: time.NewTimer(time.Hour),
	}
	c.windows[id1] = w
	c.Dispose()
	require.Equal(t, 0, c.WindowCount())
	require.Nil(t, svc.cb)
	require.NotNil(t, svc.desktop.Instances[0].Position)
	require.Equal(t, 222.0, svc.desktop.Instances[0].Position.X)
	require.Equal(t, 333.0, svc.desktop.Instances[0].Position.Y)
}

func TestDesktopWindowDirtyTrackingAndOcclusionPausesAutoPage(t *testing.T) {
	c := NewController(Deps{
		RunOnUI:   func(_ string, fn func()) error { fn(); return nil },
		Theme:     func() ThemeSnapshot { return ThemeSnapshot{DensityScale: 1} },
		Translate: func(s string) string { return s },
	})
	snap1 := &widgetmodel.Snapshot{InstanceId: "a", Items: make([]widgetmodel.Item, 10)}
	w1 := &desktopWindow{
		controller:   c,
		id:           "a",
		densityScale: 1,
		instance: widgetmodel.DesktopInstance{
			Instance:   widgetmodel.Instance{Id: "a", Snapshot: snap1, AutoPage: widgetmodel.AutoPage5s},
			SizePreset: widgetmodel.DesktopSizeMedium,
			Layer:      widgetmodel.DesktopLayerDesktop,
		},
		decl: widgetmodel.Declaration{Template: widgetmodel.List},
	}
	w1.repaginate()
	c.windows["a"] = w1
	c.reconcileAutoPageSchedule()
	require.NotNil(t, c.autoPageTimer)

	// Occluding the only timed card must leave zero active auto-page timers.
	w1.onOcclusionChanged(true)
	require.Nil(t, c.autoPageTimer)

	// Un-occluding rearms the timer.
	w1.onOcclusionChanged(false)
	require.NotNil(t, c.autoPageTimer)

	// Identical snapshot/props are not reported dirty.
	require.False(t, w1.update(w1.instance, w1.decl, nil, false, 0, 0, ThemeSnapshot{DensityScale: 1}))

	// Changing a snapshot marks only this window dirty.
	updated := w1.instance
	updated.Snapshot = &widgetmodel.Snapshot{InstanceId: "a", Items: make([]widgetmodel.Item, 10)}
	require.True(t, w1.update(updated, w1.decl, nil, false, 0, 0, ThemeSnapshot{DensityScale: 1}))

	c.stopAutoPageTimer()
}

func TestResetPositionCancelsPendingDragAndMovesWindow(t *testing.T) {
	svc := &fakeWidgetsService{
		desktop: widgetmodel.DesktopLayout{
			Enabled: true,
			Instances: []widgetmodel.DesktopInstance{{
				Instance:   widgetmodel.Instance{Id: "desk-1", PluginId: "p1", WidgetId: "w1"},
				SizePreset: widgetmodel.DesktopSizeMedium,
				Position:   &widgetmodel.DesktopPosition{X: 100, Y: 100, DisplayID: "d1"},
			}},
		},
	}
	c := NewController(Deps{
		Widgets:   svc,
		Windows:   ui.NewWindowManager(),
		RunOnUI:   func(_ string, fn func()) error { fn(); return nil },
		Theme:     func() ThemeSnapshot { return ThemeSnapshot{DensityScale: 1} },
		Translate: func(s string) string { return s },
	})
	moved := 0
	invalidated := 0
	w := &desktopWindow{
		controller:      c,
		id:              "desk-1",
		instance:        svc.desktop.Instances[0],
		pendingPos:      &widgetmodel.DesktopPosition{X: 999, Y: 999, DisplayID: "stale"},
		pendingPosTimer: time.NewTimer(time.Hour),
		setBoundsFn:     func(ui.Rect, screen.Display) { moved++ },
		invalidateFn:    func() { invalidated++ },
	}
	c.windows["desk-1"] = w

	require.NoError(t, c.ResetPosition("desk-1"))
	require.Nil(t, svc.desktop.Instances[0].Position)
	require.Nil(t, w.pendingPos)
	require.Nil(t, w.pendingPosTimer)
	require.Equal(t, 1, moved)
	require.Equal(t, 1, invalidated)
}

func TestInvalidatePendingImagesTargetsOnlyUnresolvedWindows(t *testing.T) {
	c := NewController(Deps{
		RunOnUI:   func(_ string, fn func()) error { fn(); return nil },
		Theme:     func() ThemeSnapshot { return ThemeSnapshot{DensityScale: 1} },
		Translate: func(s string) string { return s },
		Image: func(src string, _ int, _ ui.Color) *ui.Image {
			if src == "pending.png" {
				return nil
			}
			return &ui.Image{}
		},
	})
	c.started = true

	var loadedInv, pendingInv int
	wLoaded := &desktopWindow{
		controller: c, id: "loaded",
		decl:         widgetmodel.Declaration{Template: widgetmodel.Status, Icon: "ready.png"},
		instance:     widgetmodel.DesktopInstance{Instance: widgetmodel.Instance{Id: "loaded", Snapshot: &widgetmodel.Snapshot{InstanceId: "loaded", Status: &widgetmodel.StatusData{Title: "OK"}}}},
		invalidateFn: func() { loadedInv++ },
	}
	wPending := &desktopWindow{
		controller: c, id: "pending",
		decl:         widgetmodel.Declaration{Template: widgetmodel.Status, Icon: "pending.png"},
		instance:     widgetmodel.DesktopInstance{Instance: widgetmodel.Instance{Id: "pending", Snapshot: &widgetmodel.Snapshot{InstanceId: "pending", Status: &widgetmodel.StatusData{Title: "OK"}}}},
		invalidateFn: func() { pendingInv++ },
	}
	c.windows["loaded"] = wLoaded
	c.windows["pending"] = wPending

	frame := ui.FrameInfo{Size: ui.Size{Width: 360, Height: 180}, PixelSize: ui.PixelSize{Width: 720, Height: 360}, Scale: 2}
	_ = wLoaded.build(frame)
	_ = wPending.build(frame)
	require.False(t, wLoaded.pendingImages)
	require.True(t, wPending.pendingImages)

	c.InvalidatePendingImages()
	require.Equal(t, 0, loadedInv, "window with all images loaded must not be invalidated")
	require.Equal(t, 1, pendingInv, "window with pending image must be invalidated")
}

// Only one layer should draw the outline, and the snap preview must follow that layer.
func TestDesktopCardWindowOutline(t *testing.T) {
	snap := ThemeSnapshot{Dark: true, DensityScale: 1.1, CornerRadius: 30.8}
	c := NewController(Deps{
		Theme:     func() ThemeSnapshot { return snap },
		Translate: func(s string) string { return s },
	})
	w := desktopWindow{controller: c, decl: widgetmodel.Declaration{Template: widgetmodel.List}}
	frame := ui.FrameInfo{Size: ui.Size{Width: 264, Height: 132}, PixelSize: ui.PixelSize{Width: 528, Height: 264}, Scale: 2}
	guide := newGuideOverlay(nil)
	for _, radius := range []float32{30.8, 8} {
		snap.CornerRadius = radius
		card := w.build(frame).(widget.Semantics).Child.(widget.Gesture).Child.(widget.Container)
		guide.Update(screen.Rect{}, screen.Display{}, SnapResult{SnappedX: true}, radius, ui.Color{}, snap.DensityScale)
		require.NotZero(t, card.Color.A)
		if runtime.GOOS == "darwin" {
			require.Zero(t, card.Radius)
			require.Zero(t, card.BorderWidth)
			require.Equal(t, ui.DefaultWindowCornerRadius, guide.radius)
		} else {
			require.Equal(t, radius, card.Radius)
			require.NotZero(t, card.BorderWidth)
			require.Equal(t, radius, guide.radius)
		}
	}
}

func TestDesktopCardSurfaceHighOpacityThemeBacking(t *testing.T) {
	theme := component.Theme{
		Background:       ui.Color{R: 0x20, G: 0x24, B: 0x30, A: 100},
		WidgetBackground: ui.Color{R: 0x40, G: 0x48, B: 0x60, A: 20},
	}
	bg, hoverBg, border := desktopCardSurface(theme, true)
	require.Equal(t, uint8(255), bg.A)
	require.Equal(t, uint8(255), hoverBg.A)
	require.NotEqual(t, bg, hoverBg)
	require.Equal(t, ui.Color{R: 255, G: 255, B: 255, A: 28}, border)
	// Theme blue channel stays stronger than red channel after compositing.
	require.Greater(t, bg.B, bg.R)

	lightBg, lightHoverBg, lightBorder := desktopCardSurface(theme, false)
	require.Equal(t, uint8(255), lightBg.A)
	require.Equal(t, uint8(255), lightHoverBg.A)
	require.NotEqual(t, lightBg, lightHoverBg)
	require.Equal(t, ui.Color{R: 0, G: 0, B: 0, A: 24}, lightBorder)
}

func TestMenuMetricsExactHeightAndScrollCap(t *testing.T) {
	theme := component.ControlTheme{DensityScale: 1}
	padY := theme.Scaled(menuPad)
	rowH := theme.Scaled(component.SettingsControlHeight)

	h, scrollable := menuMetrics(10, theme, 900)
	require.False(t, scrollable)
	require.Equal(t, 2*padY+10*rowH, h)

	h, scrollable = menuMetrics(20, theme, 900)
	require.True(t, scrollable)
	require.Equal(t, theme.Scaled(menuMaxH), h)

	h, scrollable = menuMetrics(10, theme, 260)
	require.True(t, scrollable)
	require.Equal(t, float32(260-32), h)
}

func TestDragSnapAppliesOnDropAndAltBypasses(t *testing.T) {
	svc := &fakeWidgetsService{
		desktop: widgetmodel.DesktopLayout{
			Enabled: true,
			Instances: []widgetmodel.DesktopInstance{
				{Instance: widgetmodel.Instance{Id: "anchor", PluginId: "p1", WidgetId: "w1"}, SizePreset: widgetmodel.DesktopSizeSmall},
				{Instance: widgetmodel.Instance{Id: "moving", PluginId: "p1", WidgetId: "w1"}, SizePreset: widgetmodel.DesktopSizeSmall},
			},
		},
	}
	c := NewController(Deps{
		Widgets:   svc,
		Windows:   ui.NewWindowManager(),
		RunOnUI:   func(_ string, fn func()) error { fn(); return nil },
		Theme:     func() ThemeSnapshot { return ThemeSnapshot{DensityScale: 1} },
		Translate: func(s string) string { return s },
	})
	// Disable native overlay creation in headless unit tests.
	c.openWindowFn = func(*desktopWindow, ui.Rect, screen.Display, ThemeSnapshot) error { return nil }

	anchorRect := ui.Rect{X: 100, Y: 100, Width: 240, Height: 120}
	movingRect := ui.Rect{X: 108, Y: 238, Width: 240, Height: 120} // 8px from left align, 6px from 12px gap (232)
	var snappedTo ui.Rect
	setCalls := 0

	wAnchor := &desktopWindow{
		controller: c,
		id:         "anchor",
		instance:   svc.desktop.Instances[0],
		boundsFn:   func() (ui.Rect, error) { return anchorRect, nil },
	}
	wMoving := &desktopWindow{
		controller: c,
		id:         "moving",
		instance:   svc.desktop.Instances[1],
		boundsFn:   func() (ui.Rect, error) { return movingRect, nil },
		setBoundsFn: func(r ui.Rect, _ screen.Display) {
			snappedTo = r
			movingRect = r
			setCalls++
		},
	}
	c.windows["anchor"] = wAnchor
	c.windows["moving"] = wMoving

	// Normal drag snaps on drop to left-aligned (100) with 12px vertical gap (232) and persists immediately.
	c.beginDrag(wMoving, false)
	require.True(t, wMoving.dragging)
	c.updateDrag(wMoving, movingRect)
	c.endDrag(wMoving)
	require.False(t, wMoving.dragging)
	require.Nil(t, c.drag)
	require.Equal(t, 1, setCalls)
	require.Equal(t, float32(100), snappedTo.X)
	require.Equal(t, float32(232), snappedTo.Y)
	require.NotNil(t, svc.desktop.Instances[1].Position)
	require.Equal(t, 100.0, svc.desktop.Instances[1].Position.X)
	require.Equal(t, 232.0, svc.desktop.Instances[1].Position.Y)

	// Alt/Option bypass disables snapping and saves raw dropped position.
	movingRect = ui.Rect{X: 108, Y: 238, Width: 240, Height: 120}
	c.beginDrag(wMoving, true)
	c.updateDrag(wMoving, movingRect)
	c.endDrag(wMoving)
	require.Equal(t, 1, setCalls, "bypass drag must not snap window bounds")
	require.Equal(t, 108.0, svc.desktop.Instances[1].Position.X)
	require.Equal(t, 238.0, svc.desktop.Instances[1].Position.Y)
}

func TestPointerDragMagneticSnapAndMidDragAltToggle(t *testing.T) {
	svc := &fakeWidgetsService{
		desktop: widgetmodel.DesktopLayout{
			Enabled: true,
			Instances: []widgetmodel.DesktopInstance{
				{Instance: widgetmodel.Instance{Id: "anchor", PluginId: "p1", WidgetId: "w1"}, SizePreset: widgetmodel.DesktopSizeSmall},
				{Instance: widgetmodel.Instance{Id: "moving", PluginId: "p1", WidgetId: "w1"}, SizePreset: widgetmodel.DesktopSizeSmall},
			},
		},
	}
	c := NewController(Deps{
		Widgets:   svc,
		Windows:   ui.NewWindowManager(),
		RunOnUI:   func(_ string, fn func()) error { fn(); return nil },
		Theme:     func() ThemeSnapshot { return ThemeSnapshot{DensityScale: 1} },
		Translate: func(s string) string { return s },
	})
	// Disable native overlay creation in headless unit tests.
	c.openWindowFn = func(*desktopWindow, ui.Rect, screen.Display, ThemeSnapshot) error { return nil }

	anchorRect := ui.Rect{X: 100, Y: 100, Width: 240, Height: 120}
	movingRect := ui.Rect{X: 400, Y: 400, Width: 240, Height: 120}

	wAnchor := &desktopWindow{
		controller: c,
		id:         "anchor",
		instance:   svc.desktop.Instances[0],
		boundsFn:   func() (ui.Rect, error) { return anchorRect, nil },
	}
	wMoving := &desktopWindow{
		controller: c,
		id:         "moving",
		instance:   svc.desktop.Instances[1],
		boundsFn:   func() (ui.Rect, error) { return movingRect, nil },
		setBoundsFn: func(r ui.Rect, _ screen.Display) {
			movingRect = r
		},
	}
	c.windows["anchor"] = wAnchor
	c.windows["moving"] = wMoving

	// Grab at (50, 40) inside moving card (cursor at 450, 440).
	c.beginPointerDrag(wMoving, ui.Point{X: 450, Y: 440}, false)
	require.True(t, wMoving.dragging)
	require.True(t, wMoving.pointerDragging)
	require.NotNil(t, c.drag)

	// Move raw origin to (108, 238) -> cursor at (158, 278).
	// Within threshold of anchor left edge (100) and 12px vertical gap (232).
	c.updatePointerDrag(wMoving, ui.Point{X: 158, Y: 278}, false)
	require.Equal(t, float32(100), movingRect.X)
	require.Equal(t, float32(232), movingRect.Y)
	require.NotEmpty(t, c.drag.lastResult.Guides)

	// Hold Alt/Option mid-drag -> jumps to raw unsnapped frame and clears guides.
	c.updatePointerDrag(wMoving, ui.Point{X: 158, Y: 278}, true)
	require.Equal(t, float32(108), movingRect.X)
	require.Equal(t, float32(238), movingRect.Y)
	require.Empty(t, c.drag.lastResult.Guides)

	// Release Alt/Option mid-drag -> snaps back magnetically.
	c.updatePointerDrag(wMoving, ui.Point{X: 158, Y: 278}, false)
	require.Equal(t, float32(100), movingRect.X)
	require.Equal(t, float32(232), movingRect.Y)
	require.NotEmpty(t, c.drag.lastResult.Guides)

	// Drop persists the snapped position immediately and resets drag flags.
	c.endDrag(wMoving)
	require.False(t, wMoving.dragging)
	require.False(t, wMoving.pointerDragging)
	require.Nil(t, c.drag)
	require.NotNil(t, svc.desktop.Instances[1].Position)
	require.Equal(t, 100.0, svc.desktop.Instances[1].Position.X)
	require.Equal(t, 232.0, svc.desktop.Instances[1].Position.Y)
}

func TestSyncDisplaysRescalesAndClampsOnDisplayAndDPIChange(t *testing.T) {
	svc := &fakeWidgetsService{
		desktop: widgetmodel.DesktopLayout{
			Enabled: true,
			Instances: []widgetmodel.DesktopInstance{
				{
					Instance:   widgetmodel.Instance{Id: "w1", PluginId: "p1", WidgetId: "w1"},
					SizePreset: widgetmodel.DesktopSizeSmall,
					Position:   &widgetmodel.DesktopPosition{X: 1600, Y: 900, DisplayID: "DISPLAY2"},
				},
				{
					Instance:   widgetmodel.Instance{Id: "w2", PluginId: "p1", WidgetId: "w1"},
					SizePreset: widgetmodel.DesktopSizeMedium,
					Position:   &widgetmodel.DesktopPosition{X: -1800, Y: 100, DisplayID: "LEFT"},
				},
			},
		},
	}

	currentDisplays := []screen.Display{
		{ID: "DISPLAY2", Primary: true, Scale: 2.5, WorkArea: screen.Rect{X: 0, Y: 0, Width: 2048, Height: 1104}},
		{ID: "LEFT", Primary: false, Scale: 1.5, WorkArea: screen.Rect{X: -1920, Y: -200, Width: 1920, Height: 1080}},
	}
	c := NewController(Deps{
		Widgets:   svc,
		Windows:   ui.NewWindowManager(),
		RunOnUI:   func(_ string, fn func()) error { fn(); return nil },
		Theme:     func() ThemeSnapshot { return ThemeSnapshot{DensityScale: 1} },
		Translate: func(s string) string { return s },
	})
	c.started = true
	c.listDisplaysFn = func() ([]screen.Display, error) { return currentDisplays, nil }

	rect1 := ui.Rect{X: 1600, Y: 900, Width: 240, Height: 120}
	rect2 := ui.Rect{X: -1800, Y: 100, Width: 360, Height: 180}
	var setCalls1, setCalls2, inv1, inv2 int
	var lastDisplay1, lastDisplay2 screen.Display

	w1 := &desktopWindow{
		controller:       c,
		id:               "w1",
		instance:         svc.desktop.Instances[0],
		lastDisplayID:    "DISPLAY225",
		lastDisplayScale: 1.0,
		boundsFn:         func() (ui.Rect, error) { return ui.Rect{X: 1600, Y: 900, Width: 96, Height: 48}, nil },
		setBoundsFn: func(r ui.Rect, d screen.Display) {
			rect1 = r
			lastDisplay1 = d
			setCalls1++
		},
		invalidateFn: func() { inv1++ },
	}
	w2 := &desktopWindow{
		controller:       c,
		id:               "w2",
		instance:         svc.desktop.Instances[1],
		lastDisplayID:    "LEFT",
		lastDisplayScale: 1.5,
		boundsFn:         func() (ui.Rect, error) { return rect2, nil },
		setBoundsFn: func(r ui.Rect, d screen.Display) {
			rect2 = r
			lastDisplay2 = d
			setCalls2++
		},
		invalidateFn: func() { inv2++ },
	}
	c.windows["w1"] = w1
	c.windows["w2"] = w2

	// Transient empty display list is a safe no-op.
	savedDisplays := currentDisplays
	currentDisplays = nil
	c.SyncDisplays()
	require.Equal(t, 0, setCalls1)
	require.Equal(t, 0, setCalls2)

	// Transition from 1.0 RDP to 2.5 5K restores w1 to 240x120 logical on DISPLAY2;
	// w2 on negative-origin LEFT already matches and is not touched.
	currentDisplays = savedDisplays
	c.SyncDisplays()
	require.Equal(t, 1, setCalls1)
	require.Equal(t, 1, inv1)
	require.Equal(t, ui.Rect{X: 1600, Y: 900, Width: 240, Height: 120}, rect1)
	require.Equal(t, "DISPLAY2", lastDisplay1.ID)
	require.Equal(t, 2.5, lastDisplay1.Scale)
	require.Equal(t, 0, setCalls2)
	require.Equal(t, 0, inv2)

	// Subsequent SyncDisplays with identical display state is a no-op once bounds match.
	w1.boundsFn = func() (ui.Rect, error) { return rect1, nil }
	c.SyncDisplays()
	require.Equal(t, 1, setCalls1)

	// Switching to a smaller single RDP monitor clamps w1 and w2 without overwriting saved positions.
	currentDisplays = []screen.Display{
		{ID: "DISPLAY225", Primary: true, Scale: 1.0, WorkArea: screen.Rect{X: 0, Y: 0, Width: 1728, Height: 1036}},
	}
	c.SyncDisplays()
	require.Equal(t, 2, setCalls1)
	require.Equal(t, 1, setCalls2)
	require.Equal(t, ui.Rect{X: 1728 - 240, Y: 900, Width: 240, Height: 120}, rect1)
	require.Equal(t, ui.Rect{X: 0, Y: 100, Width: 360, Height: 180}, rect2)
	require.Equal(t, 1600.0, svc.desktop.Instances[0].Position.X)
	require.Equal(t, -1800.0, svc.desktop.Instances[1].Position.X)

	// Returning to the original multi-monitor setup restores original persisted coordinates.
	currentDisplays = savedDisplays
	w2.boundsFn = func() (ui.Rect, error) { return rect2, nil }
	c.SyncDisplays()
	require.Equal(t, ui.Rect{X: 1600, Y: 900, Width: 240, Height: 120}, rect1)
	require.Equal(t, ui.Rect{X: -1800, Y: 100, Width: 360, Height: 180}, rect2)
	require.Equal(t, "LEFT", lastDisplay2.ID)
}

func TestDisplayChangeCancelsPendingPositionAndSizeDriftTriggersResync(t *testing.T) {
	svc := &fakeWidgetsService{
		desktop: widgetmodel.DesktopLayout{
			Enabled: true,
			Instances: []widgetmodel.DesktopInstance{{
				Instance:   widgetmodel.Instance{Id: "desk-1", PluginId: "p1", WidgetId: "w1"},
				SizePreset: widgetmodel.DesktopSizeSmall,
				Position:   &widgetmodel.DesktopPosition{X: 500, Y: 400, DisplayID: "DISPLAY2"},
			}},
		},
	}
	c := NewController(Deps{
		Widgets:   svc,
		Windows:   ui.NewWindowManager(),
		RunOnUI:   func(_ string, fn func()) error { fn(); return nil },
		Theme:     func() ThemeSnapshot { return ThemeSnapshot{DensityScale: 1} },
		Translate: func(s string) string { return s },
	})
	c.started = true
	c.listDisplaysFn = func() ([]screen.Display, error) {
		return []screen.Display{{ID: "DISPLAY2", Primary: true, Scale: 2.5, WorkArea: screen.Rect{Width: 2048, Height: 1104}}}, nil
	}

	driftedBounds := ui.Rect{X: 200, Y: 160, Width: 96, Height: 48}
	w := &desktopWindow{
		controller:      c,
		id:              "desk-1",
		instance:        svc.desktop.Instances[0],
		pendingPos:      &widgetmodel.DesktopPosition{X: 123, Y: 456, DisplayID: "stale"},
		pendingPosTimer: time.NewTimer(time.Hour),
		boundsFn:        func() (ui.Rect, error) { return driftedBounds, nil },
		setBoundsFn:     func(r ui.Rect, _ screen.Display) { driftedBounds = r },
		invalidateFn:    func() {},
	}
	c.windows["desk-1"] = w

	// Size drift during non-drag onBoundsChanged must not overwrite persisted Position and must schedule sync.
	w.onBoundsChanged()
	require.Nil(t, w.pendingPos)
	require.Nil(t, w.pendingPosTimer)
	require.NotNil(t, c.displaySyncTimer)
	require.Equal(t, 500.0, svc.desktop.Instances[0].Position.X)
	c.Dispose()
}

func TestEndDragEnforcesPresetSizeAfterDPIDrift(t *testing.T) {
	svc := &fakeWidgetsService{
		desktop: widgetmodel.DesktopLayout{
			Enabled: true,
			Instances: []widgetmodel.DesktopInstance{{
				Instance:   widgetmodel.Instance{Id: "moving", PluginId: "p1", WidgetId: "w1"},
				SizePreset: widgetmodel.DesktopSizeSmall,
			}},
		},
	}
	c := NewController(Deps{
		Widgets:   svc,
		Windows:   ui.NewWindowManager(),
		RunOnUI:   func(_ string, fn func()) error { fn(); return nil },
		Theme:     func() ThemeSnapshot { return ThemeSnapshot{DensityScale: 1} },
		Translate: func(s string) string { return s },
	})
	c.openWindowFn = func(*desktopWindow, ui.Rect, screen.Display, ThemeSnapshot) error { return nil }
	c.listDisplaysFn = func() ([]screen.Display, error) {
		return []screen.Display{{ID: "DISPLAY2", Primary: true, Scale: 2.5, WorkArea: screen.Rect{Width: 2048, Height: 1104}}}, nil
	}

	drifted := ui.Rect{X: 300, Y: 250, Width: 96, Height: 48}
	var applied ui.Rect
	setCalls := 0
	invCalls := 0
	w := &desktopWindow{
		controller:   c,
		id:           "moving",
		instance:     svc.desktop.Instances[0],
		boundsFn:     func() (ui.Rect, error) { return drifted, nil },
		setBoundsFn:  func(r ui.Rect, _ screen.Display) { applied = r; drifted = r; setCalls++ },
		invalidateFn: func() { invCalls++ },
	}
	c.windows["moving"] = w

	c.beginDrag(w, true)
	c.endDrag(w)
	require.Equal(t, 1, setCalls)
	require.Equal(t, 1, invCalls)
	require.Equal(t, ui.Rect{X: 300, Y: 250, Width: 240, Height: 120}, applied)
	require.NotNil(t, svc.desktop.Instances[0].Position)
	require.Equal(t, 300.0, svc.desktop.Instances[0].Position.X)
	require.Equal(t, 250.0, svc.desktop.Instances[0].Position.Y)
}

func TestGuideOverlayUsesWidgetBackgroundAndContrastHalo(t *testing.T) {
	lightBg, _, _ := desktopCardSurface(component.Theme{
		Background: ui.Color{R: 0xf4, G: 0xf1, B: 0xea, A: 255},
	}, false)
	darkBg, _, _ := desktopCardSurface(component.Theme{
		Background: ui.Color{R: 0x1c, G: 0x1c, B: 0x1e, A: 255},
	}, true)

	require.Equal(t, ui.Color{R: 0, G: 0, B: 0, A: 72}, guideContrastHalo(lightBg))
	require.Equal(t, ui.Color{R: 255, G: 255, B: 255, A: 72}, guideContrastHalo(darkBg))

	guide := newGuideOverlay(nil)
	guide.Update(screen.Rect{}, screen.Display{}, SnapResult{SnappedX: true}, 12, lightBg, 1)
	require.Equal(t, lightBg, guide.color)
}
