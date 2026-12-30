package launcher

import (
	"fmt"
	"testing"
	"time"

	"wox/plugin"
	woxui "wox/ui/runtime"
	"wox/util/screen"
)

// Partial batches keep updating selection and rows. Only their native geometry
// is coalesced, and a final response may overtake an already queued callback.
func TestAnimatedAccessoryResultBatches(t *testing.T) {
	a := newQuerySelectionTestApp(t)
	a.visible = true
	a.decoration.nativeAccessory = true
	a.motion = &themeMotion{}
	a.motion.accessory.timer = time.NewTimer(time.Hour)
	defer a.motion.accessory.stop()
	defer a.cancelResultResize()
	queue := make(chan func(), 4)
	a.uiPost = func(f func()) error { queue <- f; return nil }
	// Both preview reconciliation and sizing use the UI dispatcher. Count
	// only the bounds calls made by a deferred callback, outside applyResults.
	var deferredResizes []int
	var applying bool
	a.uiCall = func(func()) error {
		if !applying {
			deferredResizes = append(deferredResizes, len(a.resultList.results))
		}
		return nil
	}
	id := a.querySession.query.QueryID
	apply := func(n int, final bool) {
		t.Helper()
		rows := make([]queryResult, n)
		for i := range rows {
			rows[i].ID = fmt.Sprint(i)
		}
		applying = true
		a.applyResults(id, rows, nil, nil, nil, 0, final)
		applying = false
		if len(a.resultList.results) != n {
			t.Fatalf("expected %d rows before the next frame", n)
		}
	}
	next := func() func() {
		t.Helper()
		select {
		case f := <-queue:
			return f
		case <-time.After(time.Second):
			t.Fatal("no resize scheduled")
			return nil
		}
	}
	apply(1, false)
	first := a.resultResizeTimer
	apply(4, false)
	if first == nil || first != a.resultResizeTimer {
		t.Fatal("partial batches did not share a deadline")
	}
	next()()
	if len(deferredResizes) != 1 || deferredResizes[0] != 4 || a.resultResizeTimer != nil {
		t.Fatal("expected a single resize for the latest rows")
	}
	apply(3, false)
	stale := next()
	apply(5, true)
	if a.resultResizeTimer != nil {
		t.Fatal("final results waited for an intermediate resize")
	}
	stale()
	apply(2, false)
	stale = next()
	a.querySession.query = newInputQuery("next")
	stale()
	a.motion.accessory.stop()
	id = a.querySession.query.QueryID
	apply(1, false)
	if len(deferredResizes) != 1 || a.resultResizeTimer != nil {
		t.Fatal("stale callback resized the window or a static scene deferred results")
	}
}

// TestCaptureLauncherOriginKeepsMonitor checks native monitor selection after moving between displays.
func TestCaptureLauncherOriginKeepsMonitor(t *testing.T) {
	displays, err := screen.ListDisplays()
	if err != nil {
		t.Fatal(err)
	}
	if len(displays) == 0 {
		t.Skip("no Windows desktop displays")
	}
	err = woxui.Run(func() error {
		window, err := woxui.Open(woxui.WindowOptions{Title: "Wox saved position test", Size: woxui.Size{Width: 300, Height: 100}})
		if err != nil {
			return err
		}
		defer window.Close()
		app := &App{window: window}
		for _, display := range displays {
			area := display.WorkArea
			if area.IsEmpty() {
				continue
			}
			bounds := woxui.Rect{X: float32(area.X + 20), Y: float32(area.Y + 20), Width: 300, Height: 100}
			if err := window.SetBoundsOnDisplay(bounds, display); err != nil {
				return err
			}
			position, ok := app.captureLauncherOriginLocked()
			if !ok || position.DisplayID != display.ID || position.WorkX != area.X || position.WorkY != area.Y || absFloat32(float32(position.X)-bounds.X) > 1 || absFloat32(float32(position.Y)-bounds.Y) > 1 || absFloat32(float32(position.Width)-bounds.Width) > 1 || absFloat32(float32(position.Height)-bounds.Height) > 1 {
				return fmt.Errorf("display %q: saved origin %+v (ok=%v), wanted bounds %+v and work area %+v", display.ID, position, ok, bounds, area)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestQueryPreviewWindowSize exercises automatic sizing and restoration through native window bounds.
func TestQueryPreviewWindowSize(t *testing.T) {
	err := woxui.Run(func() error {
		window, err := woxui.Open(woxui.WindowOptions{Title: "Wox preview bounds test", Size: woxui.Size{Width: 800, Height: 300}})
		if err != nil {
			return err
		}
		defer window.Close()
		app := New(false, nil)
		defer app.cancel()
		app.window = window
		app.uiCall = nil
		app.show.WindowWidth = 800
		app.querySession.query = newInputQuery("g wox")
		plain := []queryResult{{ID: "plain"}}
		app.applyResults(app.querySession.query.QueryID, plain, &queryLayout{}, nil, nil, 0, true)
		normal, err := window.Bounds()
		if err != nil {
			return err
		}
		ratio := 0.0
		layout := fromCoreQueryLayout(plugin.QueryLayout{ResultPreviewWidthRatio: &ratio, WindowWidth: 640, WindowHeight: 300})
		results := []queryResult{{ID: "page", Preview: queryPreview{PreviewType: "webview", PreviewData: `{"url":"https://example.com"}`}}}
		for _, complete := range []bool{false, true} {
			app.applyResults(app.querySession.query.QueryID, results, &layout, nil, nil, 0, complete)
			bounds, err := window.Bounds()
			if err != nil {
				return err
			}
			if absFloat32(bounds.Width-640) >= 1 || absFloat32(bounds.Height-300) >= 1 || app.webView.webViewFullscreen {
				return fmt.Errorf("automatic preview size: complete=%v bounds=%+v manual=%v", complete, bounds, app.webView.webViewFullscreen)
			}
		}
		app.applyResults(app.querySession.query.QueryID, plain, &queryLayout{}, nil, nil, 0, true)
		restored, err := window.Bounds()
		if err != nil {
			return err
		}
		if !launcherBoundsEffectivelyEqual(normal, restored) {
			return fmt.Errorf("normal size not restored: before=%+v after=%+v", normal, restored)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestLauncherSingleResultFitsAtDisplayScale checks the scroll viewport after
// autosizing a native window, including a resize from a one-pixel-short height.
func TestLauncherSingleResultFitsAtDisplayScale(t *testing.T) {
	displays, err := screen.ListDisplays()
	if err != nil {
		t.Fatal(err)
	}
	err = woxui.Run(func() error {
		window, err := woxui.Open(woxui.WindowOptions{Title: "Wox single result bounds test", Size: woxui.Size{Width: 800, Height: 177}})
		if err != nil {
			return err
		}
		defer window.Close()
		app := New(false, nil)
		defer app.cancel()
		app.window = window
		app.show.WindowWidth = 800
		app.querySession.editor = woxui.NewTextEditor("vd ")
		app.appearance.palette = defaultPalette()
		app.appearance.palette.resultContainerPadding.Bottom = 8
		app.resultList.results = []queryResult{{ID: "video", Title: "Paste a video URL"}}
		for _, display := range displays {
			area := display.WorkArea
			if area.Height < 200 || area.Width < 820 || display.Scale <= 0 {
				continue
			}
			scale := float32(display.Scale)
			// Start short enough to overflow but close enough to exercise bounds deduplication.
			height := float32(int(177*scale)) / scale
			if err := window.SetBoundsOnDisplay(woxui.Rect{X: float32(area.X + 20), Y: float32(area.Y + 20), Width: 800, Height: height}, display); err != nil {
				return err
			}
			if err := app.applyWindowBounds(); err != nil {
				return err
			}
			bounds, err := window.Bounds()
			if err != nil {
				return err
			}
			app.buildLauncher(woxui.FrameInfo{Size: woxui.Size{Width: bounds.Width, Height: bounds.Height}, Scale: scale})
			scroll := app.resultList.resultScroll
			if scroll.content == 0 || scroll.maxOffset() > 0 {
				return fmt.Errorf("display %q at %.2f: one result overflows: height=%v, scroll=%+v", display.ID, scale, bounds.Height, scroll)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestLauncherBoundsKeepsNewerPreview reproduces a result arriving before the hotkey caller resumes.
func TestLauncherBoundsKeepsNewerPreview(t *testing.T) {
	err := woxui.Run(func() error {
		window, err := woxui.Open(woxui.WindowOptions{Title: "Wox bounds test", Size: woxui.Size{Width: 800, Height: 571}})
		if err != nil {
			return err
		}
		defer window.Close()
		app := bindTestApp(&App{
			window:       window,
			querySession: queryController{editor: woxui.NewTextEditor("chat ")},
			appearance:   appearanceController{palette: defaultPalette()},
		})
		injected := false
		var previewBounds woxui.Rect
		app.uiCall = func(fn func()) error {
			fn()
			if injected {
				return nil
			}
			injected = true
			// The old implementation yielded after its empty-results snapshot, so
			// this newer preview resize was subsequently overwritten by that snapshot.
			app.resultList.results = []queryResult{{ID: "chat", Preview: queryPreview{PreviewType: "chat", PreviewData: "{}"}}}
			app.resultList.layout = queryLayout{ChatMode: true}
			if err := app.applyWindowBounds(); err != nil {
				return err
			}
			previewBounds, err = window.Bounds()
			return err
		}
		if err := app.applyWindowBoundsAtShowPosition(); err != nil {
			return err
		}
		finalBounds, err := window.Bounds()
		if err != nil {
			return err
		}
		if previewBounds.Height < 200 || !launcherBoundsEffectivelyEqual(finalBounds, previewBounds) {
			return fmt.Errorf("newer preview bounds lost: preview=%+v final=%+v", previewBounds, finalBounds)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestGridBoundsIgnoreHiddenPreview checks the same resize path used after query results arrive.
func TestGridBoundsIgnoreHiddenPreview(t *testing.T) {
	err := woxui.Run(func() error {
		window, err := woxui.Open(woxui.WindowOptions{Title: "Wox grid bounds test", Size: woxui.Size{Width: 800, Height: 599}})
		if err != nil {
			return err
		}
		defer window.Close()
		app := bindTestApp(&App{
			window:       window,
			querySession: queryController{editor: woxui.NewTextEditor("drop ")},
			appearance:   appearanceController{palette: defaultPalette()},
			resultList: resultController{
				layout:  queryLayout{GridLayout: &gridLayout{Columns: 5, ShowTitle: true}},
				results: []queryResult{{ID: "file"}},
			},
		})
		if err := app.applyWindowBounds(); err != nil {
			return err
		}
		withoutPreview, err := window.Bounds()
		if err != nil {
			return err
		}
		app.resultList.results[0].Preview = queryPreview{PreviewType: "file", PreviewData: "file.exe"}
		if err := app.applyWindowBounds(); err != nil {
			return err
		}
		withHiddenPreview, err := window.Bounds()
		if err != nil {
			return err
		}
		if !launcherBoundsEffectivelyEqual(withoutPreview, withHiddenPreview) {
			return fmt.Errorf("hidden grid preview expanded window: without=%+v with=%+v", withoutPreview, withHiddenPreview)
		}
		app.resultList.layout = queryLayout{}
		if err := app.applyWindowBounds(); err != nil {
			return err
		}
		withVisiblePreview, err := window.Bounds()
		if err != nil {
			return err
		}
		if withVisiblePreview.Height <= withHiddenPreview.Height {
			return fmt.Errorf("visible list preview lost its height: grid=%+v list=%+v", withHiddenPreview, withVisiblePreview)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
