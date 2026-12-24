package launcher

import (
	"math"

	launcherview "wox/ui/launcher/view"
	woxwidget "wox/ui/widget"
)

const (
	gridGroupHeaderHeight = 32
	gridTitleHeight       = 22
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

func gridCellMetrics(width float32, layout gridLayout) (float32, float32, float32, float32) {
	contentWidth := max(float32(1), width-28)
	cellWidth := contentWidth / float32(layout.Columns)
	inset := float32(layout.ItemPadding + layout.ItemMargin)
	visualWidth := max(float32(1), cellWidth-inset*2)
	visualHeight := visualWidth / float32(layout.AspectRatio)
	cellHeight := visualHeight + inset*2
	if layout.ShowTitle {
		cellHeight += gridTitleHeight
	}
	return cellWidth, cellHeight, visualWidth, visualHeight
}

func gridResultsHeight(results []queryResult, width float32, raw *gridLayout) int {
	layout := normalizedGridLayout(raw)
	if layout.Columns == 0 || len(results) == 0 {
		return 0
	}
	_, cellHeight, _, _ := gridCellMetrics(width, layout)
	height := float32(0)
	for index := 0; index < len(results); {
		if results[index].IsGroup {
			height += gridGroupHeaderHeight
			index++
			continue
		}
		count := 0
		for index < len(results) && !results[index].IsGroup && count < layout.Columns {
			index++
			count++
		}
		height += cellHeight
	}
	return int(math.Ceil(float64(height)))
}

func (a *App) buildGridResults(snapshot viewSnapshot, width, height, imageScale, underlayHeight float32) woxwidget.Widget {
	layout := normalizedGridLayout(snapshot.layout.GridLayout)
	cellWidth, cellHeight, visualWidth, visualHeight := gridCellMetrics(width, layout)
	contentHeight := float32(gridResultsHeight(snapshot.results, width, snapshot.layout.GridLayout))
	scroll := resolveResultScroll(snapshot.results, snapshot.layout.GridLayout, snapshot.selected, width, height, contentHeight, snapshot.resultScroll, snapshot.resultScrollDetached, snapshot.palette, snapshot.densityMetrics)
	a.quickSelect.rememberQuickSelectViewport(quickSelectViewport{
		grid: true, offset: scroll.offset, height: height, columns: layout.Columns, cellHeight: cellHeight,
	})
	visible := visibleGridResults(snapshot.results, layout.Columns, cellHeight, scroll.offset, height+underlayHeight)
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
			if isLoadingIcon(result.Icon) {
				item.Loading = true
			} else if visible[index] {
				item.Icon = a.imageForResultRow(result.ID, result.Icon, physicalImageSize(int(math.Ceil(float64(max(visualWidth, visualHeight)))), imageScale), snapshot.palette, item.ActiveSelection())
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
	return launcherview.LauncherGridView(launcherview.LauncherGridProps{
		Width: width, Height: height, UnderlayHeight: underlayHeight, ContentHeight: contentHeight, Offset: scroll.offset, Columns: layout.Columns,
		ItemPadding: float32(layout.ItemPadding), ItemMargin: float32(layout.ItemMargin), ShowTitle: layout.ShowTitle,
		CellWidth: cellWidth, CellHeight: cellHeight, VisualWidth: visualWidth, VisualHeight: visualHeight,
		GroupHeaderHeight: gridGroupHeaderHeight, TitleHeight: gridTitleHeight, DensityScale: snapshot.densityMetrics.scale,
		Theme: snapshot.palette.componentTheme(), TailColor: snapshot.palette.resultTail, SelectedTailColor: snapshot.palette.selectedTail,
		ScrollDetached: snapshot.resultScrollDetached, Complete: snapshot.queryComplete,
		ExtentRevision: launcherGridExtentRevision(cellHeight, gridGroupHeaderHeight, width, layout.Columns, len(snapshot.results), groupSignature), Results: results,
		OnScroll: func(delta float32) { a.resultList.scrollResultsFrom(snapshot.resultScrollDetached, scroll, delta) },
	})
}

// visibleGridResults limits image resolution to the viewport plus one row of overscan.
func visibleGridResults(results []queryResult, columns int, rowHeight, offset, viewport float32) []bool {
	visible := make([]bool, len(results))
	if columns <= 0 || rowHeight <= 0 || viewport <= 0 {
		return visible
	}
	top := max(float32(0), offset-rowHeight)
	bottom := offset + viewport + rowHeight
	y := float32(0)
	for index := 0; index < len(results); {
		if results[index].IsGroup {
			y += gridGroupHeaderHeight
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
func gridResultVerticalBounds(results []queryResult, target int, width float32, raw *gridLayout) (float32, float32) {
	layout := normalizedGridLayout(raw)
	_, cellHeight, _, _ := gridCellMetrics(width, layout)
	y := float32(0)
	for index := 0; index < len(results); {
		if results[index].IsGroup {
			if index == target {
				return y, y + gridGroupHeaderHeight
			}
			y += gridGroupHeaderHeight
			index++
			continue
		}
		rowStart := index
		for index < len(results) && !results[index].IsGroup && index-rowStart < layout.Columns {
			index++
		}
		if target >= rowStart && target < index {
			if rowStart > 0 && results[rowStart-1].IsGroup {
				return y - gridGroupHeaderHeight, y + cellHeight
			}
			return y, y + cellHeight
		}
		y += cellHeight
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
