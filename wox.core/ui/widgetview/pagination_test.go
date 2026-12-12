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
			require.Equal(t, min(4, (12+size-1)/size)-1, p.Index)
			_, end := p.Range()
			require.Equal(t, min(12, 4*size), end)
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
