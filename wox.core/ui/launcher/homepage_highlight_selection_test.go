package launcher

import (
	"testing"

	widgetmodel "wox/common/widget"
	ui "wox/ui/runtime"

	"github.com/stretchr/testify/require"
)

func TestSelectableIndexSkipsHighlightRowWhenOrdinaryResultsExist(t *testing.T) {
	results := []queryResult{
		{ID: "homepage-highlight:feature.homepage_widgets", Title: "Meet Homepage Widgets", SkipDefaultSelection: true},
		{ID: "frequent-1", Title: "Frequent 1"},
		{ID: "frequent-2", Title: "Frequent 2"},
	}
	require.Equal(t, 1, selectableIndex(results))

	onlyHighlight := []queryResult{
		{ID: "homepage-highlight:feature.homepage_widgets", Title: "Meet Homepage Widgets", SkipDefaultSelection: true},
	}
	require.Equal(t, 0, selectableIndex(onlyHighlight))

	withGroup := []queryResult{
		{ID: "group:pinned", Title: "Pinned", IsGroup: true},
		{ID: "homepage-highlight:feature.homepage_widgets", Title: "Meet Homepage Widgets", SkipDefaultSelection: true},
		{ID: "frequent-1", Title: "Frequent 1"},
	}
	require.Equal(t, 2, selectableIndex(withGroup))
}

func TestHomepageHighlightKeyboardNavigationWithWidgets(t *testing.T) {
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

	results := []queryResult{
		{ID: "homepage-highlight:feature.homepage_widgets", Title: "Meet Homepage Widgets", SkipDefaultSelection: true},
		{ID: "frequent-1", Title: "Frequent 1"},
	}
	app.resultList.publishRows("home-1", results)
	app.resultList.restoreSelection("home-1", true)

	// Default selection lands on the first frequent result, leaving the highlight unselected above it.
	require.Equal(t, 1, app.resultList.selected)
	require.Empty(t, app.widgets.focused)

	// First ArrowUp moves selection from frequent-1 (index 1) to the highlight (index 0) without focusing widgets.
	require.False(t, app.navigateWidgetCards(ui.KeyArrowUp))
	app.selectResult(0)
	require.Equal(t, 0, app.resultList.selected)
	require.Empty(t, app.widgets.focused)

	// Second ArrowUp from index 0 moves focus into the widget strip above.
	require.True(t, app.navigateWidgetCards(ui.KeyArrowUp))
	require.Equal(t, "w1", app.widgets.focused)

	// ArrowDown from the widget strip returns focus to the top highlight row (index 0).
	require.True(t, app.navigateWidgetCards(ui.KeyArrowDown))
	require.Empty(t, app.widgets.focused)
	require.Equal(t, 0, app.resultList.selected)
}
