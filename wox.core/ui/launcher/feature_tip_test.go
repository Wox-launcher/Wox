package launcher

import (
	"context"
	"testing"
	"time"
	"wox/plugin"
	"wox/ui/contract"
	"wox/ui/launcher/view"
	"wox/ui/widget"

	widgetmodel "wox/common/widget"
	ui "wox/ui/runtime"

	"github.com/stretchr/testify/require"
)

func TestFeatureTipKeyboardNavigationWithWidgets(t *testing.T) {
	fixture := &paginatedWidgetFixture{
		layout: widgetmodel.Layout{
			Enabled: true,
			Instances: []widgetmodel.Instance{
				{Id: "w1", PluginId: "usage", WidgetId: "metrics", Width: 6},
			},
		},
	}
	app := New(false, widgetPreviewTestServices{widgets: fixture})
	t.Cleanup(app.cancel)
	app.uiCall = nil
	app.visible = true
	app.mediaIndicator.cancel = func() {}
	app.show.StartPage = "homepage"
	app.readWidgetCards(fixture)
	showTestTip(app)

	results := []queryResult{
		{ID: "frequent-1", Title: "Frequent 1"},
	}
	app.resultList.publishRows("home-1", results)
	app.resultList.restoreSelection("home-1", true)

	require.Equal(t, 0, app.resultList.selected)
	require.Empty(t, app.widgets.focused)
	require.True(t, app.navigateWidgetCards(ui.KeyArrowUp))
	require.Equal(t, "w1", app.widgets.focused)

	// ArrowDown from the widget strip returns focus to the first result (index 0).
	require.True(t, app.navigateWidgetCards(ui.KeyArrowDown))
	require.Empty(t, app.widgets.focused)
	require.Equal(t, 0, app.resultList.selected)
}

type featureTipTestServices struct {
	contract.Services
	closed    chan plugin.FeatureTipRef
	presented chan plugin.FeatureTipRef
}

func (s featureTipTestServices) QueryStartPage(context.Context, plugin.StartPageRequest) (plugin.StartPageResponse, error) {
	return plugin.StartPageResponse{Tip: &plugin.FeatureTipView{ID: "universal", Message: "Tip"}}, nil
}

func (s featureTipTestServices) FinishFeatureTip(_ context.Context, ref plugin.FeatureTipRef, _ string) error {
	s.closed <- ref
	return nil
}
func (s featureTipTestServices) FeatureTipPresented(_ context.Context, ref plugin.FeatureTipRef) error {
	s.presented <- ref
	return nil
}

func showTestTip(app *App) {
	app.visible = true
	app.featureTip.showID = "wake"
	app.featureTip.ref = plugin.FeatureTipRef{StartPageRequest: plugin.StartPageRequest{QueryID: app.querySession.query.QueryID, ShowID: "wake", Page: app.show.StartPage}, TipID: "tip"}
	app.featureTip.view = &plugin.FeatureTipView{ID: "tip", Message: "Test", Actions: []plugin.FeatureTipActionView{{ID: "manage", Label: "Manage"}}}
}

func TestFeatureTipKeyboard(t *testing.T) {
	for _, page := range []string{"homepage", "blank"} {
		s := featureTipTestServices{closed: make(chan plugin.FeatureTipRef, 2)}
		app := New(false, s)
		t.Cleanup(app.cancel)
		app.uiCall = nil
		app.show.StartPage = page
		showTestTip(app)
		require.True(t, app.featureTipVisible())
		app.resultList.selected = -1
		require.True(t, app.onKey(ui.KeyEvent{Down: true, Key: ui.KeyEnter}))
		require.NotNil(t, app.featureTip.view)
		chord := ui.KeyEvent{Down: true, Key: ui.KeyEscape, Modifiers: ui.KeyModifierShift}
		chord.Composing = true
		require.False(t, app.onKey(chord))
		chord.Composing = false
		chord.Repeat = true
		app.onKey(chord)
		require.NotNil(t, app.featureTip.view)
		chord.Repeat = false
		ref := app.featureTip.ref
		require.True(t, app.onKey(chord))
		require.Nil(t, app.featureTip.view)
		require.True(t, app.visible)
		require.Equal(t, ref.QueryID, app.querySession.query.QueryID)
		select {
		case got := <-s.closed:
			require.Equal(t, ref, got)
		case <-time.After(time.Second):
			t.Fatal("missing dismissal")
		}
	}
}

// Exercise the real scroll viewport at fractional and Retina scale, including
// the frame handoff used by the native renderer for impression accounting.
func TestFeatureTipPresentationAndWidgetLayout(t *testing.T) {
	for _, tc := range []struct {
		density      string
		scale, width float32
	}{{"compact", 1.25, 760}, {"large", 2, 380}} {
		t.Run(tc.density, func(t *testing.T) {
			fixture := &paginatedWidgetFixture{layout: widgetmodel.Layout{Enabled: true}}
			require.True(t, fixture.layout.InsertNewRow(widgetmodel.Instance{Id: "weather", PluginId: "usage", WidgetId: "metrics", Snapshot: &widgetmodel.Snapshot{InstanceId: "weather"}}))
			services := featureTipTestServices{Services: widgetPreviewTestServices{widgets: fixture}, presented: make(chan plugin.FeatureTipRef, 2)}
			app := New(false, services)
			t.Cleanup(app.cancel)
			app.uiCall = nil
			app.mediaIndicator.cancel = func() {}
			app.appearance.densityMetrics = launcherDensityMetricsFor(tc.density)
			showTestTip(app)
			app.featureTip.view.Actions = append(app.featureTip.view.Actions, plugin.FeatureTipActionView{ID: "second", Label: "Gestionar los widgets de la página de inicio"})
			app.featureTip.view.Message = "常用项目会自动显示在首页，也可以从「操作」菜单手动添加。"
			app.readWidgetCards(fixture)
			app.resultList.publishRows(app.querySession.query.QueryID, []queryResult{{ID: "first", Title: "First"}})
			app.resultList.selected = 0
			host := widget.NewHost(app.buildLauncher)
			host.AttachServices(&chatEditorHostServices{})
			t.Cleanup(host.Dispose)
			frame := ui.FrameInfo{Size: ui.Size{Width: tc.width, Height: 460}, PixelSize: ui.PixelSize{Width: int(tc.width * tc.scale), Height: int(460 * tc.scale)}, Scale: tc.scale}
			draw := func() { host.Frame(&ui.DisplayList{}, frame); host.Frame(&ui.DisplayList{}, frame) }
			bounds := func(key widget.Key) ui.Rect { r, ok := host.BoundsForKey(key); require.True(t, ok, key); return r }
			draw()
			query := bounds(view.LauncherQueryInputKey)
			closeButton := bounds(view.FeatureTipCloseID)
			card := bounds("widget-card-weather")
			first := bounds("launcher-result-key-first")
			require.GreaterOrEqual(t, closeButton.Y, query.Y+query.Height)
			require.LessOrEqual(t, closeButton.Y+closeButton.Height, card.Y)
			require.LessOrEqual(t, card.Y+card.Height, first.Y)
			require.LessOrEqual(t, closeButton.X+closeButton.Width, tc.width)
			require.Less(t, bounds("feature-tip-second").X, closeButton.X)
			app.trackFeatureTipFrame(host, 3, query.Y+query.Height)
			require.Nil(t, app.featureTip.pending.Load())
			app.trackFeatureTipFrame(host, 4, frame.Size.Height)
			app.onFeatureTipPresented(3)
			require.NotNil(t, app.featureTip.pending.Load())
			app.onFeatureTipPresented(5)
			select {
			case ref := <-services.presented:
				require.Equal(t, app.featureTip.ref, ref)
			case <-time.After(time.Second):
				t.Fatal("missing presentation")
			}
			app.trackFeatureTipFrame(host, 6, frame.Size.Height)
			require.Nil(t, app.featureTip.pending.Load())
			tipHeight := app.featureTipHeight()
			app.clearFeatureTip()
			draw()
			require.InDelta(t, card.Y-tipHeight, bounds("widget-card-weather").Y, 1)
			require.Equal(t, 0, app.resultList.selected)
		})
	}
}

// A late start-page response must never resurrect the strip after typing or hiding.
func TestFeatureTipBlankPageLifecycle(t *testing.T) {
	services := featureTipTestServices{closed: make(chan plugin.FeatureTipRef, 1)}
	app := New(false, services)
	t.Cleanup(app.cancel)
	app.uiCall = nil
	app.mediaIndicator.cancel = func() {}
	app.show.StartPage = "blank"
	app.setLauncherVisible(true)
	req := plugin.StartPageRequest{ShowID: app.featureTip.showID, QueryID: app.querySession.query.QueryID, Page: "blank"}
	require.NotEmpty(t, req.ShowID)
	require.True(t, app.shouldRequestStartPage())
	app.loadStartPage(t.Context(), req)
	require.True(t, app.featureTipVisible())
	require.Empty(t, app.resultList.results)
	require.Equal(t, -1, app.resultList.selected)
	host := widget.NewHost(app.buildLauncher)
	host.AttachServices(&chatEditorHostServices{})
	t.Cleanup(host.Dispose)
	frame := ui.FrameInfo{Size: ui.Size{Width: 600, Height: 115}, PixelSize: ui.PixelSize{Width: 1200, Height: 230}, Scale: 2}
	host.Frame(&ui.DisplayList{}, frame)
	button, found := host.BoundsForKey(view.FeatureTipCloseID)
	require.True(t, found)
	for _, kind := range []ui.PointerEventKind{ui.PointerDown, ui.PointerUp} {
		host.Pointer(ui.PointerEvent{Kind: kind, Button: ui.PointerButtonPrimary, Position: ui.Point{X: button.X + button.Width/2, Y: button.Y + button.Height/2}})
	}
	require.Nil(t, app.featureTip.view)
	select {
	case ref := <-services.closed:
		require.Equal(t, req, ref.StartPageRequest)
	case <-time.After(time.Second):
		t.Fatal("close button did not dismiss tip")
	}
	app.setLauncherVisible(false)
	app.setLauncherVisible(true)
	require.NotEqual(t, req.ShowID, app.featureTip.showID)
	app.loadStartPage(t.Context(), req)
	require.Nil(t, app.featureTip.view)
	req.ShowID = app.featureTip.showID
	app.querySession.query = newInputQuery("qq")
	app.loadStartPage(t.Context(), req)
	require.Nil(t, app.featureTip.view)
	require.False(t, app.shouldRequestStartPage())
	app.querySession.query = newInputQuery("")
	app.querySession.query.QueryType = "selection"
	require.False(t, app.shouldRequestStartPage())
	app.querySession.query = newInputQuery("")
	app.querySession.query.QueryScope.Plugins = []queryScopePlugin{{PluginID: "plugin"}}
	require.False(t, app.shouldRequestStartPage())
	app.querySession.query = newInputQuery("")
	app.isPrimary = false
	require.False(t, app.shouldRequestStartPage())
}
