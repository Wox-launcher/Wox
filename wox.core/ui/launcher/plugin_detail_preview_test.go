package launcher

import (
	"testing"

	"wox/common/icons"
	previewview "wox/ui/launcher/view/preview"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"

	"github.com/stretchr/testify/require"
)

func collectPreviewGestureIDs(root woxwidget.Widget) map[string]bool {
	found := map[string]bool{}
	var walk func(woxwidget.Widget)
	walk = func(w woxwidget.Widget) {
		switch node := w.(type) {
		case woxwidget.Gesture:
			if node.ID != "" {
				found[node.ID] = true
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

func TestBuildPluginDetailPreviewAdapterBadges(t *testing.T) {
	palette := defaultPalette()
	size := physicalImageSize(16, 1)
	dark := themeColorIsDark(palette.queryBackground)
	widgetsKey, _, _ := imageAppearanceCacheKey(fromCoreImage(icons.Get(icons.SysWidgets)), nil, size, size, dark, nil)
	sandboxedKey, _, _ := imageAppearanceCacheKey(fromCoreImage(icons.Get(icons.PluginSandboxed)), nil, size, size, dark, nil)

	app := bindTestApp(&App{
		imageStore: imageStore{
			images: map[string]*woxui.Image{
				widgetsKey:   {Width: 16, Height: 16},
				sandboxedKey: {Width: 16, Height: 16},
			},
			imageRequested:   map[string]string{},
			imageVariants:    map[string]string{},
			imageVariantKeys: map[string]string{},
			imageLastUsed:    map[string]uint64{},
			imageErrors:      map[string]string{},
		},
	})
	stars, downloads := 5, 2500

	wasmView := app.buildPluginDetailPreview(pluginDetailPreviewData{
		ID:            "obsidian",
		Name:          "Obsidian",
		Description:   "Vault notes",
		Author:        "qianlifeng",
		Version:       "1.1.0",
		Runtime:       "WASM",
		Website:       "https://github.com/qianlifeng/Wox.Plugin.Obsidian",
		StarCount:     &stars,
		DownloadCount: &downloads,
		HasWidgets:    true,
	}, palette, 560, 480, 1)

	ids := collectPreviewGestureIDs(wasmView)
	require.True(t, ids["plugin-preview-stat-stars"])
	require.True(t, ids["plugin-preview-stat-downloads"])
	require.True(t, ids["plugin-preview-runtime"])
	require.True(t, ids["plugin-preview-widgets"])
	require.True(t, ids["plugin-preview-sandboxed"])
	require.True(t, ids["plugin-preview-website"])

	label, _, _ := app.buildPluginDetailWebsiteBadge("https://github.com/qianlifeng/Wox.Plugin.Obsidian", defaultPalette(), 1)
	require.Equal(t, "GitHub", label)

	customLabel, _, _ := app.buildPluginDetailWebsiteBadge("https://example.com/docs", defaultPalette(), 1)
	require.Equal(t, app.language.translate("i18n:ui_plugin_website"), customLabel)

	goView := app.buildPluginDetailPreview(pluginDetailPreviewData{
		ID:      "native",
		Name:    "Native",
		Runtime: "Go",
	}, defaultPalette(), 560, 480, 1)
	goIDs := collectPreviewGestureIDs(goView)
	require.False(t, goIDs["plugin-preview-runtime"])
	require.False(t, goIDs["plugin-preview-sandboxed"])
	require.False(t, goIDs["plugin-preview-widgets"])
	require.False(t, goIDs["plugin-preview-website"])
	require.Equal(t, previewview.PluginDetailPreviewHeaderHeight(560, 480, 1, false), float32(108))
}
