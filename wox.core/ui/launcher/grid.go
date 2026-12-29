package launcher

import (
	"math"

	launcherview "wox/ui/launcher/view"
	woxwidget "wox/ui/widget"
)

func normalizedGridLayout(layout *gridLayout) gridLayout {
	if layout == nil {
		return gridLayout{}
	}
	result := *layout
	if result.Columns <= 0 {
		result.Columns = 8
	}
	result.Columns = min(result.Columns, 16)
	result.ItemPadding = max(0, result.ItemPadding)
	result.ItemMargin = max(0, result.ItemMargin)
	if result.AspectRatio <= 0 {
		result.AspectRatio = 1
	}
	return result
}

// gridLayoutProps keeps sizing, scrolling and painting on the same logical grid.
func gridLayoutProps(width float32, raw *gridLayout, density launcherDensityMetrics) launcherview.LauncherGridProps {
	layout := normalizedGridLayout(raw)
	if layout.Columns == 0 {
		return launcherview.LauncherGridProps{}
	}
	density = density.normalized()
	props := launcherview.LauncherGridProps{
		Width: width, Columns: layout.Columns, ShowTitle: layout.ShowTitle, FullBleed: layout.ItemPadding == 0,
		DensityScale: density.scale, SidePadding: density.scaled(14), GroupHeaderHeight: density.groupHeaderHeight(),
		FrameWidth: density.scaled(2),
	}
	props.CellWidth = max(1, width-2*props.SidePadding) / float32(layout.Columns)

	// Borrow room from the plugin's margin first. Even edge-to-edge photos
	// need a permanent gutter for the outline and a gap, in every state.
	clearance := props.FrameWidth + density.scaled(1)
	maxInset := max(0, (props.CellWidth-1)/2)
	inset := min(maxInset, max(clearance, float32(layout.ItemPadding)+float32(layout.ItemMargin)))
	props.ItemPadding = min(inset, max(clearance, float32(layout.ItemPadding)))
	props.ItemMargin = inset - props.ItemPadding
	props.VisualWidth = max(1, props.CellWidth-2*inset)
	props.VisualHeight = props.VisualWidth / float32(layout.AspectRatio)
	if layout.ShowTitle {
		props.TitleHeight = density.scaled(22)
	}
	props.CellHeight = props.VisualHeight + 2*inset + props.TitleHeight
	return props
}

// gridResultsHeight counts a partial row once at each group boundary.
func gridResultsHeight(results []queryResult, props launcherview.LauncherGridProps) int {
	if props.Columns == 0 || len(results) == 0 {
		return 0
	}
	height := float32(0)
	for index := 0; index < len(results); {
		if results[index].IsGroup {
			height += props.GroupHeaderHeight
			index++
			continue
		}
		count := 0
		for index < len(results) && !results[index].IsGroup && count < props.Columns {
			index++
			count++
		}
		height += props.CellHeight
	}
	return int(math.Ceil(float64(height)))
}

func (a *App) buildGridResults(snapshot viewSnapshot, width, height, imageScale, underlayHeight float32) woxwidget.Widget {
	props := gridLayoutProps(width, snapshot.layout.GridLayout, snapshot.densityMetrics)
	contentHeight := float32(gridResultsHeight(snapshot.results, props))
	scroll := resolveResultScroll(snapshot.results, snapshot.layout.GridLayout, snapshot.selected, width, height, contentHeight, snapshot.resultScroll, snapshot.resultScrollDetached, snapshot.palette, snapshot.densityMetrics)
	a.quickSelect.rememberQuickSelectViewport(quickSelectViewport{
		grid: true, offset: scroll.offset, height: height, columns: props.Columns, cellHeight: props.CellHeight, groupHeight: props.GroupHeaderHeight,
	})
	visible := visibleGridResults(snapshot.results, props.Columns, props.CellHeight, props.GroupHeaderHeight, scroll.offset, height+underlayHeight)
	quickSelectVisible := []bool(nil)
	if snapshot.quickSelectMode {
		quickSelectVisible = a.quickSelect.quickSelectVisibleLocked()
	}
	results := make([]launcherview.LauncherGridResult, 0, len(snapshot.results))
	var groupSignature uint64
	for index, result := range snapshot.results {
		if result.IsGroup {
			groupSignature = groupSignature*16777619 ^ uint64(index+1)
		}
		item := launcherview.LauncherGridResult{
			ID: result.ID, Title: result.Title, Group: result.IsGroup, Selected: index == snapshot.selected, SelectionInactive: snapshot.actionPanel, Hovered: index == snapshot.hoveredResult,
			QuickSelectNumber: quickSelectNumberFor(snapshot.results, quickSelectVisible, index),
		}
		if !result.IsGroup {
			// Grid selection uses an outline, not the list's full-width highlight.
			// Keep that default unless this plugin supplies a result style.
			if v := snapshot.palette.v3; v != nil && v.HasPluginResultStyle(result.SourcePluginID) {
				item.ThemeTitle, _, item.ThemeBackground = resultThemeColors(v, result.SourcePluginID, item.Hovered, item.ActiveSelection())
			}
			if isLoadingIcon(result.Icon) {
				item.Loading = true
			} else if visible[index] {
				item.Icon = a.imageForResultRow(result.ID, result.Icon, physicalImageSize(int(math.Ceil(float64(max(props.VisualWidth, props.VisualHeight)))), imageScale), snapshot.palette, item.ActiveSelection())
			}
			item.OnHover = func(inside bool) { a.hoverResult(index, inside) }
			item.OnSelect = func() { a.selectManualResult(index) }
			item.OnSecondaryTapDown = func() { a.openResultActionPanel(index) }
			item.OnActivate = func() { a.activateResult(index) }
			item.OnDragStart = func() { a.resultDrag.startResultDrag(index) }
		}
		results = append(results, item)
	}
	a.resultList.rememberResolvedResultScroll(snapshot, scroll)
	props.Height, props.UnderlayHeight, props.ContentHeight, props.Offset = height, underlayHeight, contentHeight, scroll.offset
	props.Theme = snapshot.palette.componentTheme()
	props.TailColor, props.SelectedTailColor = snapshot.palette.resultTail, snapshot.palette.selectedTail
	props.ScrollDetached, props.Complete = snapshot.resultScrollDetached, snapshot.queryComplete
	props.ExtentRevision = launcherGridExtentRevision(props.CellHeight, props.GroupHeaderHeight, width, props.Columns, len(snapshot.results), groupSignature)
	props.Results = results
	props.OnScroll = func(delta float32) { a.resultList.scrollResultsFrom(snapshot.resultScrollDetached, scroll, delta) }
	return launcherview.LauncherGridView(props)
}

// visibleGridResults limits image resolution to the viewport plus one row of overscan.
func visibleGridResults(results []queryResult, columns int, rowHeight, groupHeight, offset, viewport float32) []bool {
	visible := make([]bool, len(results))
	if columns <= 0 || rowHeight <= 0 || viewport <= 0 {
		return visible
	}
	top := max(float32(0), offset-rowHeight)
	bottom := offset + viewport + rowHeight
	y := float32(0)
	for index := 0; index < len(results); {
		if results[index].IsGroup {
			y += groupHeight
			index++
			continue
		}
		rowStart := index
		for index < len(results) && !results[index].IsGroup && index-rowStart < columns {
			index++
		}
		if y+rowHeight >= top && y <= bottom {
			for itemIndex := rowStart; itemIndex < index; itemIndex++ {
				visible[itemIndex] = true
			}
		}
		y += rowHeight
	}
	return visible
}

// gridSelectionIndex moves vertically through visual rows while preserving the current column.
func gridSelectionIndex(results []queryResult, current, columns, direction int) int {
	if columns <= 0 || direction == 0 {
		return current
	}
	rows := make([][]int, 0)
	for index := 0; index < len(results); {
		if results[index].IsGroup {
			index++
			continue
		}
		row := make([]int, 0, columns)
		for index < len(results) && !results[index].IsGroup && len(row) < columns {
			row = append(row, index)
			index++
		}
		if len(row) > 0 {
			rows = append(rows, row)
		}
	}
	for rowIndex, row := range rows {
		for columnIndex, resultIndex := range row {
			if resultIndex != current {
				continue
			}
			targetRow := (rowIndex + direction + len(rows)) % len(rows)
			targetColumn := min(columnIndex, len(rows[targetRow])-1)
			return rows[targetRow][targetColumn]
		}
	}
	return current
}

// gridResultVerticalBounds maps a source index through group headers and wrapped grid rows.
func gridResultVerticalBounds(results []queryResult, target int, props launcherview.LauncherGridProps) (float32, float32) {
	if props.Columns <= 0 {
		return 0, 0
	}
	y := float32(0)
	for index := 0; index < len(results); {
		if results[index].IsGroup {
			if index == target {
				return y, y + props.GroupHeaderHeight
			}
			y += props.GroupHeaderHeight
			index++
			continue
		}
		rowStart := index
		for index < len(results) && !results[index].IsGroup && index-rowStart < props.Columns {
			index++
		}
		if target >= rowStart && target < index {
			if rowStart > 0 && results[rowStart-1].IsGroup {
				return y - props.GroupHeaderHeight, y + props.CellHeight
			}
			return y, y + props.CellHeight
		}
		y += props.CellHeight
	}
	return y, y
}

func launcherGridExtentRevision(cellHeight, headerHeight, width float32, columns, resultCount int, groupSignature uint64) uint64 {
	revision := uint64(resultCount) + 1
	revision = revision*16777619 ^ uint64(math.Float32bits(cellHeight))
	revision = revision*16777619 ^ uint64(math.Float32bits(headerHeight))
	revision = revision*16777619 ^ uint64(math.Float32bits(width))
	revision = revision*16777619 ^ uint64(columns)
	return revision ^ groupSignature
}
