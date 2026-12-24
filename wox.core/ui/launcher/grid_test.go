package launcher

import (
	"fmt"
	"testing"
)

func TestFullGridWindowMatchesFullListWindow(t *testing.T) {
	palette := defaultPalette()
	density := launcherDensityMetricsFor("")
	rowHeight := int(density.resultRowHeight(palette))
	paddingTop := int(palette.resultContainerPadding.Top)
	paddingBottom := int(palette.resultContainerPadding.Bottom)
	maxResults := defaultMaxResult
	width := float32(defaultWidth)
	fullBudget := paddingTop + paddingBottom + maxResults*rowHeight

	listResults := make([]queryResult, maxResults)
	for index := range listResults {
		listResults[index] = queryResult{ID: fmt.Sprintf("list-%d", index), Title: "item"}
	}
	gridResults := []queryResult{{ID: "group", Title: "Frequently Used", IsGroup: true}}
	for index := 0; index < maxResults*8; index++ {
		gridResults = append(gridResults, queryResult{ID: fmt.Sprintf("grid-%d", index), Title: "emoji"})
	}

	listHeight := launcherResultAreaHeight(listResults, queryLayout{}, width, maxResults, rowHeight, paddingTop, paddingBottom, density)
	gridHeight := launcherResultAreaHeight(gridResults, queryLayout{GridLayout: &gridLayout{Columns: 8, AspectRatio: 1}}, width, maxResults, rowHeight, paddingTop, paddingBottom, density)
	if listHeight != fullBudget {
		t.Fatalf("full list height = %d, want %d", listHeight, fullBudget)
	}
	if gridHeight != fullBudget {
		t.Fatalf("full grid height = %d, want %d", gridHeight, fullBudget)
	}
}

func TestListWindowReservesBottomPaddingBeforeScroll(t *testing.T) {
	results := make([]queryResult, 9)
	for index := range results {
		results[index] = queryResult{ID: fmt.Sprintf("result-%d", index), Title: "item"}
	}

	height := launcherResultAreaHeight(results, queryLayout{}, 760, 8, 50, 8, 20, launcherDensityMetricsFor(""))
	if height != 428 {
		t.Fatalf("overflowing list height = %d, want 428 including bottom padding", height)
	}
}

// TestGroupedListWindowCountsResults checks header height and viewport padding together.
func TestGroupedListWindowCountsResults(t *testing.T) {
	for _, count := range []int{0, 4, 8, 9} {
		for _, scale := range []int{1, 2} {
			results := make([]queryResult, 0, count*2)
			for range count {
				results = append(results, queryResult{IsGroup: true}, queryResult{})
			}
			visible := min(count, 8)
			want := 0
			if count > 0 {
				want = 8*scale + visible*(50+28)*scale + max(0, visible*2-1)*resultRowGap
				want += 20 * scale
			}
			got := launcherResultAreaHeight(results, queryLayout{}, 760, 8, 50*scale, 8*scale, 20*scale, launcherDensityMetrics{resultGroupHeaderHeight: float32(28 * scale)})
			if got != want {
				t.Fatalf("%d grouped results at scale %d: height = %d, want %d", count, scale, got, want)
			}
			if rows := listVisibleRowCount(results, 8); rows != visible*2 {
				t.Fatalf("visible rows = %d, want %d", rows, visible*2)
			}
		}
	}
}

func TestGridSelectionIndexFollowsVisualRows(t *testing.T) {
	results := []queryResult{{IsGroup: true}}
	for range 16 {
		results = append(results, queryResult{})
	}
	results = append(results, queryResult{IsGroup: true})
	for range 10 {
		results = append(results, queryResult{})
	}

	tests := []struct {
		name      string
		current   int
		direction int
		want      int
	}{
		{name: "down clamps to short row", current: 10, direction: 1, want: 16},
		{name: "down crosses group at same column", current: 11, direction: 1, want: 18},
		{name: "up wraps to last row", current: 1, direction: -1, want: 18},
		{name: "down wraps to first row", current: 27, direction: 1, want: 10},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := gridSelectionIndex(results, test.current, 10, test.direction); got != test.want {
				t.Fatalf("gridSelectionIndex() = %d, want %d", got, test.want)
			}
		})
	}
}

func TestVisibleGridResultsIncludesViewportOverscan(t *testing.T) {
	results := []queryResult{{IsGroup: true}}
	for range 50 {
		results = append(results, queryResult{})
	}

	visible := visibleGridResults(results, 10, 40, 28, 68, 40)
	for index := 1; index <= 50; index++ {
		want := index <= 40
		if visible[index] != want {
			t.Fatalf("visible[%d] = %t, want %t", index, visible[index], want)
		}
	}
}

func TestGridResultVerticalBoundsIncludesHeaderForFirstGroupRow(t *testing.T) {
	results := []queryResult{{IsGroup: true}, {}, {}, {}, {}, {}, {}}
	layout := &gridLayout{Columns: 3, AspectRatio: 1}

	for _, name := range []string{"compact", "normal", "comfortable", "large"} {
		density := launcherDensityMetricsFor(name)
		width := 300 + 2*density.scaled(14)
		layout.ShowTitle = true
		props := gridLayoutProps(width, layout, density)
		firstTop, firstBottom := gridResultVerticalBounds(results, 3, props)
		secondTop, secondBottom := gridResultVerticalBounds(results, 4, props)
		row := 100 + density.scaled(22)
		firstEnd := density.groupHeaderHeight() + row
		if firstTop != 0 || firstBottom != firstEnd || secondTop != firstEnd || secondBottom != firstEnd+row {
			t.Fatalf("%s: row bounds = (%v,%v) (%v,%v), want header and two rows of height %v", name, firstTop, firstBottom, secondTop, secondBottom, row)
		}
		if height := launcherResultAreaHeight(results, queryLayout{GridLayout: layout}, width, 8, 50, 0, 0, density); height != int(secondBottom) {
			t.Fatalf("%s: window height = %v, want %v", name, height, secondBottom)
		}
		visible := quickSelectVisibleGridResults(results, props.Columns, props.CellHeight, props.GroupHeaderHeight, firstEnd, row)
		if visible[3] || !visible[4] {
			t.Fatalf("%s: quick select did not start on the second row: %v", name, visible)
		}
	}
}

// TestGridImageClearance checks that small plugin margins never put the focus ring over the photo.
func TestGridImageClearance(t *testing.T) {
	for _, margin := range []int{0, 1, 3, 5, 8} {
		props := gridLayoutProps(828, &gridLayout{Columns: 4, AspectRatio: 16.0 / 9, ItemMargin: margin}, launcherDensityMetricsFor(""))
		inset := float32(max(3, margin))
		if !props.FullBleed || props.ItemPadding != props.FrameWidth+1 || props.ItemPadding+props.ItemMargin != inset ||
			props.VisualWidth != 200-2*inset || props.VisualHeight != props.VisualWidth*9/16 {
			t.Fatalf("margin %d: incorrect image geometry: %+v", margin, props)
		}
	}
}
