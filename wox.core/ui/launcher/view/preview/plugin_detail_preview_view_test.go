package preview

import (
	"testing"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"

	"github.com/stretchr/testify/require"
)

func collectGestures(root woxwidget.Widget) map[string]woxwidget.Gesture {
	found := map[string]woxwidget.Gesture{}
	var walk func(woxwidget.Widget)
	walk = func(w woxwidget.Widget) {
		switch node := w.(type) {
		case woxwidget.Gesture:
			if node.ID != "" {
				found[node.ID] = node
			}
			walk(node.Child)
		case woxwidget.Container:
			walk(node.Child)
		case woxwidget.Align:
			walk(node.Child)
		case woxwidget.Expanded:
			walk(node.Child)
		case woxwidget.Flexible:
			walk(node.Child)
		case woxwidget.Flex:
			for _, child := range node.Children {
				walk(child)
			}
		case woxwidget.Stack:
			for _, child := range node.Children {
				walk(child.Child)
			}
		case woxwidget.Semantics:
			walk(node.Child)
		case woxwidget.Focusable:
			walk(node.Child)
		case woxwidget.Keyed:
			walk(node.Child)
		case woxwidget.Stateful:
			if node.CreateState != nil {
				walk(node.CreateState().Build(woxwidget.StateContext{}, node.Widget))
			}
		}
	}
	walk(root)
	return found
}

func TestPluginDetailPreviewViewRendersBadgesAndCallbacks(t *testing.T) {
	dummyImage := &woxui.Image{Width: 16, Height: 16}
	var statHover, runtimeHover, widgetsHover, sandboxedHover, websiteTapped bool

	view := PluginDetailPreviewView(PluginDetailPreviewProps{
		Width:        560,
		Height:       480,
		DensityScale: 1,
		Theme:        woxcomponent.Theme{},
		Name:         "Notebook",
		Description:  "Wox plugin to manage notebook vault notes",
		Author:       "example-owner",
		Version:      "1.1.0",
		Statistics: []PluginDetailStatistic{
			{ID: "stars", Value: "12", Icon: dummyImage, OnHover: func(inside bool, _ woxui.Rect) { statHover = inside }},
			{ID: "downloads", Value: "2522", Icon: dummyImage},
		},
		Runtime:          "Wox WASM",
		RuntimeIcon:      dummyImage,
		OnRuntimeHover:   func(inside bool, _ woxui.Rect) { runtimeHover = inside },
		WidgetsIcon:      dummyImage,
		OnWidgetsHover:   func(inside bool, _ woxui.Rect) { widgetsHover = inside },
		SandboxedIcon:    dummyImage,
		OnSandboxedHover: func(inside bool, _ woxui.Rect) { sandboxedHover = inside },
		WebsiteLabel:     "GitHub",
		WebsiteIcon:      dummyImage,
		OnWebsite:        func() { websiteTapped = true },
		HasIcon:          true,
		Icon:             dummyImage,
		Screenshot:       woxwidget.Container{Width: 560, Height: 300},
	})

	gestures := collectGestures(view)
	for _, id := range []string{
		"plugin-preview-stat-stars",
		"plugin-preview-stat-downloads",
		"plugin-preview-runtime",
		"plugin-preview-widgets",
		"plugin-preview-sandboxed",
		"plugin-preview-website",
	} {
		require.Contains(t, gestures, id)
	}

	gestures["plugin-preview-stat-stars"].OnHoverAt(true, woxui.Rect{})
	gestures["plugin-preview-runtime"].OnHoverAt(true, woxui.Rect{})
	gestures["plugin-preview-widgets"].OnHoverAt(true, woxui.Rect{})
	gestures["plugin-preview-sandboxed"].OnHoverAt(true, woxui.Rect{})
	gestures["plugin-preview-website"].OnTap()

	require.True(t, statHover)
	require.True(t, runtimeHover)
	require.True(t, widgetsHover)
	require.True(t, sandboxedHover)
	require.True(t, websiteTapped)
}

func TestPluginDetailPreviewHeaderHeightNarrowAndDensityScaling(t *testing.T) {
	wide := PluginDetailPreviewHeaderHeight(560, 480, 1, true)
	narrow := PluginDetailPreviewHeaderHeight(380, 480, 1, true)
	require.Equal(t, float32(108), wide)
	require.Equal(t, float32(136), narrow)
	require.Equal(t, float32(108), PluginDetailPreviewHeaderHeight(380, 480, 1, false))

	scaledWide := PluginDetailPreviewHeaderHeight(560, 480, 1.1, true)
	scaledNarrow := PluginDetailPreviewHeaderHeight(380, 480, 1.1, true)
	require.Greater(t, scaledWide, wide)
	require.Greater(t, scaledNarrow, narrow)
}

func TestPluginDetailPreviewLayoutBoundsKeepAllBadgesVisible(t *testing.T) {
	dummyImage := &woxui.Image{Width: 16, Height: 16}

	for _, width := range []float32{500, 380} {
		host := woxwidget.NewHost(func(frame woxui.FrameInfo) woxwidget.Widget {
			return PluginDetailPreviewView(PluginDetailPreviewProps{
				Width:        frame.Size.Width,
				Height:       frame.Size.Height,
				DensityScale: 1,
				Theme:        woxcomponent.Theme{},
				Name:         "Notebook",
				Description:  "Wox plugin to manage notebook vault notes",
				Author:       "example-owner",
				Version:      "1.1.0",
				Statistics: []PluginDetailStatistic{
					{ID: "stars", Value: "12", Icon: dummyImage},
					{ID: "downloads", Value: "2522", Icon: dummyImage},
				},
				Runtime:       "Wox WASM",
				RuntimeIcon:   dummyImage,
				WidgetsIcon:   dummyImage,
				SandboxedIcon: dummyImage,
				WebsiteLabel:  "GitHub",
				WebsiteIcon:   dummyImage,
				HasIcon:       true,
				Icon:          dummyImage,
			})
		})
		host.AttachServices(terminalPreviewHostServices{})
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: width, Height: 480}, Scale: 1})
		defer host.Dispose()

		badgeKeys := []woxwidget.Key{
			"plugin-preview-runtime",
			"plugin-preview-widgets",
			"plugin-preview-sandboxed",
			"plugin-preview-website",
		}
		var prev woxui.Rect
		headerHeight := PluginDetailPreviewHeaderHeight(width, 480, 1, true)
		for i, key := range badgeKeys {
			bounds, ok := host.BoundsForKey(key)
			require.True(t, ok, "missing bounds for %s at width %.0f", key, width)
			require.Greater(t, bounds.Width, float32(0), "zero width for %s", key)
			require.Greater(t, bounds.Height, float32(0), "zero height for %s", key)
			require.GreaterOrEqual(t, bounds.X, float32(0), "%s overflows left", key)
			require.LessOrEqual(t, bounds.X+bounds.Width, width, "%s overflows right at width %.0f", key, width)
			require.LessOrEqual(t, bounds.Y+bounds.Height, headerHeight, "%s exceeds header height", key)
			if i > 0 {
				require.LessOrEqual(t, prev.X+prev.Width, bounds.X, "%s overlaps previous badge", key)
			}
			prev = bounds
		}

		runtimeBounds, _ := host.BoundsForKey("plugin-preview-runtime")
		require.Less(t, runtimeBounds.Width, float32(160), "runtime badge must shrink-wrap instead of expanding")

		starsBounds, ok := host.BoundsForKey("plugin-preview-stat-stars")
		require.True(t, ok)
		downloadsBounds, ok := host.BoundsForKey("plugin-preview-stat-downloads")
		require.True(t, ok)
		require.LessOrEqual(t, starsBounds.X+starsBounds.Width, downloadsBounds.X)
		require.LessOrEqual(t, downloadsBounds.X+downloadsBounds.Width, width)

		titleBounds, ok := host.BoundsForKey("plugin-preview-title")
		require.True(t, ok, "missing bounds for plugin-preview-title at width %.0f", width)
		descBounds, ok := host.BoundsForKey("plugin-preview-description")
		require.True(t, ok, "missing bounds for plugin-preview-description at width %.0f", width)
		require.Equal(t, titleBounds.X, descBounds.X, "description must align with title left edge at width %.0f", width)
		require.Equal(t, float32(60), descBounds.X, "description must indent past icon at width %.0f", width)
		require.Equal(t, width-28-46, descBounds.Width, "description must reserve icon indent width at width %.0f", width)

		runtimeBounds, _ = host.BoundsForKey("plugin-preview-runtime")
		if width >= 450 {
			require.LessOrEqual(t, downloadsBounds.X+downloadsBounds.Width, runtimeBounds.X, "badges must sit to the right of author/stats at wide width")
			require.LessOrEqual(t, runtimeBounds.Y+runtimeBounds.Height, descBounds.Y, "badges must sit above description at wide width")
		} else {
			require.GreaterOrEqual(t, runtimeBounds.X, descBounds.X, "stacked badges must align with description at narrow width")
			require.LessOrEqual(t, downloadsBounds.Y+downloadsBounds.Height, runtimeBounds.Y, "badges must stack below author/stats at narrow width")
			require.LessOrEqual(t, runtimeBounds.Y+runtimeBounds.Height, descBounds.Y, "badges must sit above description at narrow width")
		}
	}
}

func TestPluginDetailPreviewDescriptionWithoutIconUsesFullInnerWidth(t *testing.T) {
	host := woxwidget.NewHost(func(frame woxui.FrameInfo) woxwidget.Widget {
		return PluginDetailPreviewView(PluginDetailPreviewProps{
			Width:        frame.Size.Width,
			Height:       frame.Size.Height,
			DensityScale: 1,
			Theme:        woxcomponent.Theme{},
			Name:         "Notebook",
			Description:  "Wox plugin to manage notebook vault notes",
			Author:       "example-owner",
			Version:      "1.1.0",
			HasIcon:      false,
		})
	})
	host.AttachServices(terminalPreviewHostServices{})
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 500, Height: 480}, Scale: 1})
	defer host.Dispose()

	titleBounds, ok := host.BoundsForKey("plugin-preview-title")
	require.True(t, ok)
	descBounds, ok := host.BoundsForKey("plugin-preview-description")
	require.True(t, ok)
	require.Equal(t, float32(14), titleBounds.X)
	require.Equal(t, float32(14), descBounds.X)
	require.Equal(t, float32(500-28), descBounds.Width)
}
