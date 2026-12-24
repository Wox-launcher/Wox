package launcher

import (
	"reflect"
	"slices"
	"strings"
	"sync/atomic"

	"wox/plugin"

	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// resultController owns the published result collection and its selection and scroll state.
// Frame snapshots borrow these slices only until the current UI build completes.
type resultController struct {
	refinementTooltipRevision  atomic.Uint64
	results                    []queryResult
	resultRevision             uint64
	resultsSectionRevision     uint64
	resultsQueryID             string
	resultTailTooltipRevision  atomic.Uint64
	selected                   int
	hoveredResult              int
	pendingSelection           *pendingResultSelection
	resultScroll               scrollController
	resultScrollDetached       bool
	layout                     queryLayout
	refinements                []queryRefinement
	refinementsSectionRevision uint64
	refinementOpen             bool
	refinementScope            string
	refinementPicker           refinementPicker
	refinementFocusPending     woxwidget.Key
	refinementDefault          refinementDefaultState
	refinementDefaultBusy      bool
	refinementDefaultTooltip   atomic.Uint64
	// retainedResultIcons is the last decoded bitmap for each result row.
	// A replacement icon keeps that bitmap until its own decode finishes.
	retainedResultIcons        map[string]*woxui.Image
	retainedResultIconRevision uint64
	retainedResultIconsPruned  bool
}

func (a *resultController) resultNavigationColumns() int {
	layout := a.layout.GridLayout
	if layout == nil {
		return 1
	}
	return normalizedGridLayout(layout).Columns
}

func (a *resultController) hoverResult(index int, inside bool) (int, int, bool) {
	previous := a.hoveredResult
	next := previous
	if inside {
		if index >= 0 && index < len(a.results) && !a.results[index].IsGroup {
			next = index
		}
	} else if previous == index {
		next = -1
	}
	if next == previous {
		return previous, next, false
	}
	a.hoveredResult = next
	return previous, next, true
}

// publishRows assigns stable invalidation generations before exposing a result batch.
func (a *resultController) publishRows(queryID string, results []queryResult) {
	for index := range results {
		a.resultRevision++
		results[index].Revision = a.resultRevision
	}
	a.results = results
	a.resultsSectionRevision++
	a.resultsQueryID = queryID
	a.hoveredResult = -1
}

// resultChanges records actual mutations, including those with no visible grid cell.
type resultChanges struct {
	icon, title, subtitle, rowLayout bool
	preview, actions, dragData       bool
}

// applyUpdate advances both revisions once per changed row. Dynamic refreshes
// often send every field even when only a single label changed.
func (c *resultController) applyUpdate(index int, update plugin.UpdatableResult, preview *queryPreview) resultChanges {
	row := &c.results[index]
	var changes resultChanges
	if update.Title != nil && row.Title != *update.Title {
		row.Title = *update.Title
		changes.title = true
	}
	if update.SubTitle != nil && row.SubTitle != *update.SubTitle {
		changes.rowLayout = (strings.TrimSpace(row.SubTitle) == "") != (strings.TrimSpace(*update.SubTitle) == "")
		row.SubTitle = *update.SubTitle
		changes.subtitle = true
	}
	// A shorter label may depend on both the original title and subtitle.
	if row.listSubTitle != "" && (changes.title || changes.subtitle) {
		row.listSubTitle = ""
		changes.subtitle = true
	}
	if update.Icon != nil {
		icon := fromCoreImage(*update.Icon)
		changes.icon = row.Icon != icon
		row.Icon = icon
	}
	if preview != nil && !row.Preview.equalContent(*preview) {
		row.Preview = *preview
		changes.preview = true
	}
	if update.TitleTags != nil {
		tags := fromCoreTitleTags(*update.TitleTags)
		if !reflect.DeepEqual(row.TitleTags, tags) {
			row.TitleTags = tags
			changes.rowLayout = true
		}
	}
	if update.Tails != nil {
		tails := fromCoreTails(*update.Tails)
		if !reflect.DeepEqual(row.Tails, tails) {
			row.Tails = tails
			changes.rowLayout = true
		}
	}
	if update.Actions != nil {
		result := plugin.QueryResult{Actions: *update.Actions}
		var cache formDefinitionCache
		actions := fromCoreActions(result.ToUI().Actions, &cache)
		if !reflect.DeepEqual(row.Actions, actions) {
			row.Actions = actions
			changes.actions = true
		}
	}
	if data := update.DragData; data != nil {
		drag := &queryResultDragData{Type: data.Type, Files: slices.Clone(data.Files), PreventHideAfterDrag: data.PreventHideAfterDrag}
		if !reflect.DeepEqual(row.DragData, drag) {
			row.DragData = drag
			changes.dragData = true
		}
	}
	if changes != (resultChanges{}) {
		c.resultRevision++
		row.Revision = c.resultRevision
		c.resultsSectionRevision++
	}
	return changes
}

// clearRows drops every published row together with the selection, scroll position and
// layout that described them.
func (a *resultController) clearRows() {
	a.results = nil
	a.resultsSectionRevision++
	a.resultsQueryID = ""
	a.selected = -1
	a.hoveredResult = -1
	a.resultScroll.reset()
	a.resultScrollDetached = false
	a.layout = queryLayout{}
}

func (a *resultController) clearRefinements() {
	a.refinements = nil
	a.refinementsSectionRevision++
	a.refinementOpen = false
	a.refinementScope = ""
	a.refinementPicker = refinementPicker{}
	a.refinementFocusPending = ""
	a.refinementDefault = refinementDefaultState{}
}

// restoreSelection retains a requested row across partial refresh snapshots.
func (a *resultController) restoreSelection(queryID string, complete bool) {
	selected, preserved, pending := restoreRefreshSelection(a.results, a.pendingSelection, queryID, complete)
	a.selected = selected
	if !pending {
		a.pendingSelection = nil
	}
	if !preserved {
		a.resultScrollDetached = false
	}
}

// removeResult updates the rows and chooses a remaining selectable result.
func (a *resultController) removeResult(option plugin.RemoveResultOption) bool {
	index := resultIndexByID(a.results, option.ResultId)
	if index < 0 {
		return false
	}
	selectedID := ""
	if a.selected >= 0 && a.selected < len(a.results) {
		selectedID = a.results[a.selected].ID
	}
	a.results = slices.Delete(a.results, index, index+1)
	// A group header without a following result is no longer useful.
	for i := len(a.results) - 1; i >= 0; i-- {
		if a.results[i].IsGroup && (i+1 == len(a.results) || a.results[i+1].IsGroup) {
			a.results = slices.Delete(a.results, i, i+1)
			if i < index {
				index--
			}
		}
	}
	selected := resultIndexByID(a.results, option.SelectedResultId)
	if selected < 0 && selectedID != option.ResultId {
		selected = resultIndexByID(a.results, selectedID)
	}
	if selected < 0 {
		selected = selectableIndexFrom(a.results, index)
	}
	a.selected = selected
	a.resultsSectionRevision++
	a.hoveredResult = -1
	a.pendingSelection = nil
	return true
}
