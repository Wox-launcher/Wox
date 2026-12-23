package launcher

import (
	"strings"

	"wox/ui/launcher/component"
	"wox/ui/widget"
)

// The homepage has one logical scroll range. Results use their full list height,
// while quick-select numbering, list virtualization and card gestures use the actual window viewport.
func (a *App) buildHomepageWall(s viewSnapshot, width, height, wallHeight, scale float32) widget.Widget {
	if a.widgets.homeScroll == nil {
		a.widgets.homeScroll = widget.NewScrollController(0)
	}
	scroll := a.widgets.homeScroll
	widgetHeight := wallHeight
	tipHeight := a.featureTipHeight()
	wallHeight += tipHeight
	density := s.densityMetrics.normalized()
	rowHeight, groupHeight := density.resultRowHeight(s.palette), density.groupHeaderHeight()
	padding := launcherListPadding(s.palette, s.show)
	var resultsHeight float32
	if len(s.results) > 0 {
		resultsHeight = listResultsContentHeight(s.results, padding.Top, padding.Bottom, rowHeight, groupHeight, resultRowGap)
	}
	// A result preview can request a larger window than its list alone.
	resultsHeight = max(resultsHeight, height-wallHeight)
	total := wallHeight + resultsHeight
	s.homepageViewport = &quickSelectViewport{offset: scroll.Offset(), height: height, topPadding: wallHeight + padding.Top, rowHeight: rowHeight, groupHeight: groupHeight, gap: resultRowGap}
	var keepVisible *widget.ScrollRange
	keepVisibleKey := a.widgets.homeReveal
	if id, ok := strings.CutPrefix(string(keepVisibleKey), "launcher-result-key-"); ok {
		// Virtualized inline rows outside the viewport are not materialized yet,
		// so reveal result selections by their computed scroll range instead of key lookup.
		index := -1
		if s.selected >= 0 && s.selected < len(s.results) && s.results[s.selected].ID == id {
			index = s.selected
		} else {
			for i := range s.results {
				if s.results[i].ID == id {
					index = i
					break
				}
			}
		}
		if index >= 0 {
			top := wallHeight + padding.Top + listResultsPrefixHeight(s.results, index, rowHeight, groupHeight, resultRowGap)
			keepVisible = &widget.ScrollRange{Start: top, End: top + listItemRowHeight(s.results[index], rowHeight, groupHeight)}
			keepVisibleKey = ""
		}
	}
	children := make([]widget.Widget, 0, 3)
	if tipHeight > 0 {
		children = append(children, a.buildFeatureTip(s, width, tipHeight, scale))
	}
	if widgetHeight > 0 {
		children = append(children, a.widgetRow(s, width, widgetHeight, scale))
	}
	children = append(children, a.buildContent(s, width, resultsHeight, scale, 0))
	body := widget.Flex{Axis: widget.Vertical, Children: children}
	return component.WoxScrollView(component.ScrollViewProps{Key: "homepage-scroll", AutomationID: "launcher.homepage", Label: a.language.translate("i18n:ui_start_page_homepage"),
		Width: width, Height: height, ContentHeight: total, Content: body, Controller: scroll, KeepVisible: keepVisible, KeepVisibleKey: keepVisibleKey,
		Theme: s.palette.componentTheme().Controls, OnOffsetChanged: func(float32) {
			if a.window != nil {
				_ = a.window.Invalidate()
			}
		}})
}
