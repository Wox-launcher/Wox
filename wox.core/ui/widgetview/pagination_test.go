package widgetview

import (
	"testing"

	"wox/common/widget"

	"github.com/stretchr/testify/require"
)

func TestPaginationByWidth(t *testing.T) {
	s := widget.Snapshot{Stats: make([]widget.Metric, 18), Gauges: make([]widget.Metric, 18), Charts: make([]widget.Chart, 18), Items: make([]widget.Item, 18)}
	for _, test := range []struct {
		kind   widget.Template
		layout widget.ListLayout
		sizes  []int
	}{
		{widget.Stats, "", []int{1, 1, 2, 2, 3, 3, 4}},
		{widget.Gauges, "", []int{1, 1, 1, 2, 3, 3, 4}},
		{widget.Charts, "", []int{1, 1, 1, 2, 2, 3, 4}},
		{widget.List, widget.ListTiles, []int{1, 1, 1, 2, 2, 3, 4}},
		{widget.List, "", []int{3, 3, 3, 6, 6, 9, 9}},
	} {
		s.ListLayout = test.layout
		for i, width := range []int{3, 4, 5, 6, 8, 9, 12} {
			size := test.sizes[i]
			p := Paginate(test.kind, &s, width, 0)
			require.Equal(t, size, p.Size, "template=%s width=%d", test.kind, width)
			p.Select(99)
			require.Equal(t, 17/size, p.Index)
			_, end := p.Range()
			require.Equal(t, 18, end)
			p.Select(-1)
			require.Zero(t, p.Index)
		}
	}
	p := Paginate(widget.Charts, &widget.Snapshot{Chart: &widget.Chart{}}, 3, 10)
	require.Equal(t, 1, p.Count())
	first, end := p.Range()
	require.Zero(t, first)
	require.Equal(t, 1, end)
	for _, kind := range []widget.Template{widget.Status, widget.Timer, widget.Media} {
		require.Equal(t, 1, Paginate(kind, &s, 3, 5).Count())
	}
	require.Equal(t, 1, Paginate(widget.List, nil, 3, 0).Count())
}

func TestLongPager(t *testing.T) {
	s := widget.Snapshot{Items: make([]widget.Item, 27)}
	tall := PaginatePreset(widget.List, &s, widget.DesktopSizeExtraLargeTall, false, 26)
	require.Equal(t, 3, tall.Count())
	first, end := tall.Range()
	require.Equal(t, 24, first)
	require.Equal(t, 27, end)
	require.Equal(t, float32(.4), tall.dotOpacity(0))
	p := PaginatePreset(widget.List, &s, widget.DesktopSizeSmall, true, 0)
	require.Equal(t, 14, p.Count())
	for i := range p.Count() {
		p.Select(i)
		start, end := p.dotRange()
		require.Equal(t, 7, end-start)
		require.LessOrEqual(t, start, i)
		require.Less(t, i, end)
		require.Equal(t, float32(1), p.dotOpacity(i))
		if start > 0 {
			require.Less(t, p.dotOpacity(start), p.dotOpacity(start+1))
		}
		if end < p.Count() {
			require.Less(t, p.dotOpacity(end-1), p.dotOpacity(end-2))
		}
	}
	p.Select(0)
	require.Equal(t, float32(.4), p.dotOpacity(1))
	p.Select(13)
	require.Equal(t, float32(.4), p.dotOpacity(12))
}

func TestPaginatePreset(t *testing.T) {
	s := widget.Snapshot{
		Stats:  make([]widget.Metric, 12),
		Gauges: make([]widget.Metric, 12),
		Charts: make([]widget.Chart, 4),
		Items:  make([]widget.Item, 12),
	}
	// List rows with and without headers.
	require.Equal(t, 3, PaginatePreset(widget.List, &s, widget.DesktopSizeSmall, false, 0).RowsPerColumn)
	require.Equal(t, 2, PaginatePreset(widget.List, &s, widget.DesktopSizeSmall, true, 0).RowsPerColumn)
	require.Equal(t, 5, PaginatePreset(widget.List, &s, widget.DesktopSizeMedium, false, 0).RowsPerColumn)
	require.Equal(t, 4, PaginatePreset(widget.List, &s, widget.DesktopSizeMedium, true, 0).RowsPerColumn)
	require.Equal(t, 9, PaginatePreset(widget.List, &s, widget.DesktopSizeLarge, false, 0).RowsPerColumn)
	require.Equal(t, 8, PaginatePreset(widget.List, &s, widget.DesktopSizeLarge, true, 0).RowsPerColumn)
	require.Equal(t, 12, PaginatePreset(widget.List, &s, widget.DesktopSizeExtraLargeTall, false, 0).RowsPerColumn)
	require.Equal(t, 12, PaginatePreset(widget.List, &s, widget.DesktopSizeExtraLargeTall, true, 0).RowsPerColumn)

	// Stats, Gauges, and List tiles show 2 items side-by-side on Small.
	require.Equal(t, 2, PaginatePreset(widget.Stats, &s, widget.DesktopSizeSmall, false, 0).Size)
	require.Equal(t, 2, PaginatePreset(widget.Gauges, &s, widget.DesktopSizeSmall, false, 0).Size)
	tileSnap := widget.Snapshot{ListLayout: widget.ListTiles, Items: make([]widget.Item, 12)}
	require.Equal(t, 2, PaginatePreset(widget.List, &tileSnap, widget.DesktopSizeSmall, false, 0).Size)
	xlTiles := PaginatePreset(widget.List, &tileSnap, widget.DesktopSizeExtraLargeTall, false, 0)
	require.Equal(t, 8, xlTiles.Size)
	require.Equal(t, 4, xlTiles.GridRows)
	medStats := PaginatePreset(widget.Stats, &s, widget.DesktopSizeMedium, false, 0)
	require.Equal(t, 4, medStats.Size)
	require.Equal(t, 2, medStats.GridRows)
	largeStats := PaginatePreset(widget.Stats, &s, widget.DesktopSizeLarge, false, 0)
	require.Equal(t, 6, largeStats.Size)
	require.Equal(t, 3, largeStats.GridRows)
	xlStats := PaginatePreset(widget.Stats, &s, widget.DesktopSizeExtraLargeTall, false, 0)
	require.Equal(t, 8, xlStats.Size)
	require.Equal(t, 4, xlStats.GridRows)
	xlGauges := PaginatePreset(widget.Gauges, &s, widget.DesktopSizeExtraLargeTall, false, 0)
	require.Equal(t, 8, xlGauges.Size)
	require.Equal(t, 4, xlGauges.GridRows)

	// Charts stay single on Small and stack vertically on Large/ExtraLargeTall when multiple charts exist.
	require.Equal(t, 1, PaginatePreset(widget.Charts, &s, widget.DesktopSizeSmall, false, 0).Size)
	largeCharts := PaginatePreset(widget.Charts, &s, widget.DesktopSizeLarge, false, 0)
	require.Equal(t, 2, largeCharts.Size)
	require.Equal(t, 2, largeCharts.GridRows)
	xlCharts := PaginatePreset(widget.Charts, &s, widget.DesktopSizeExtraLargeTall, false, 0)
	require.Equal(t, 3, xlCharts.Size)
	require.Equal(t, 3, xlCharts.GridRows)
	twoCharts := widget.Snapshot{Charts: make([]widget.Chart, 2)}
	xlTwoCharts := PaginatePreset(widget.Charts, &twoCharts, widget.DesktopSizeExtraLargeTall, false, 0)
	require.Equal(t, 2, xlTwoCharts.Size)
	require.Equal(t, 2, xlTwoCharts.GridRows)
	singleChart := widget.Snapshot{Chart: &widget.Chart{}}
	require.Equal(t, 1, PaginatePreset(widget.Charts, &singleChart, widget.DesktopSizeLarge, false, 0).Size)
	require.Equal(t, 1, PaginatePreset(widget.Charts, &singleChart, widget.DesktopSizeExtraLargeTall, false, 0).Size)
}
