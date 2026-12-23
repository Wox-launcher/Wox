package view

import (
	"time"

	widgetmodel "wox/common/widget"
	component "wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/ui/widgetview"
)

type WidgetCardProps = widgetview.WidgetCardProps
type CardSurface = widgetview.CardSurface
type cardPagerState struct{ widgetview.CardPagerState }
type cardPagerProps struct {
	pages, index int
	step         func(int)
	child        widget.Widget
}

const (
	CardSurfaceHomepage = widgetview.CardSurfaceHomepage
	CardSurfaceDesktop  = widgetview.CardSurfaceDesktop
	CardSurfacePreview  = widgetview.CardSurfacePreview

	widgetCardHeaderHeight  = widgetview.CardHeaderHeight
	widgetCardVerticalInset = widgetview.CardVerticalInset
	widgetCardContentGap    = widgetview.CardContentGap
	widgetCardPagerWidth    = widgetview.CardPagerWidth
	widgetHoverTooltipDelay = widgetview.HoverTooltipDelay
)

func WidgetCard(p WidgetCardProps) widget.Widget { return widgetview.WidgetCard(p) }
func WidgetCardHeight(d widgetmodel.Declaration) float32 {
	return widgetview.WidgetCardHeight(d)
}
func WidgetCardDragOverlay(child widget.Widget, drag widget.DragFeedback, theme component.Theme) widget.Widget {
	return widgetview.WidgetCardDragOverlay(child, drag, theme)
}
func WidgetActionIcon(media *widgetmodel.MediaData, id string) string {
	return widgetview.WidgetActionIcon(media, id)
}
func WidgetItemHotkey(number int) string { return widgetview.WidgetItemHotkey(number) }

func widgetMetrics(p WidgetCardProps, metrics []widgetmodel.Metric, width, height float32) (widget.Widget, string) {
	return widgetview.Metrics(p, width, height, metrics)
}
func widgetTitleAccessory(p WidgetCardProps, spans []widgetmodel.TextSpan, width float32) (widget.Widget, string) {
	return widgetview.TitleAccessory(p, spans, width)
}
func widgetPageDots(p WidgetCardProps, target float32) widget.Widget {
	return widgetview.PageDots(p, target)
}
func widgetScrollPager(p WidgetCardProps, child widget.Widget) widget.Widget {
	return widgetview.ScrollPager(p, child)
}
func widgetSeries(p WidgetCardProps, series *widgetmodel.LineSeries, width, height float32) widget.Widget {
	return widgetview.Series(p, series, width, height)
}
func nextWidgetAgeChange(age time.Duration) time.Duration {
	return widgetview.NextAgeChange(age)
}
func widgetItemAction(p WidgetCardProps, itemID, title, action string, number int, content widget.Widget) widget.Widget {
	return widgetview.ItemAction(p, itemID, title, action, number, content)
}
func (s *cardPagerState) scroll(p cardPagerProps, event ui.PointerEvent, now time.Time) bool {
	return s.Scroll(widgetview.CardPagerProps{Pages: p.pages, Index: p.index, Step: p.step, Child: p.child}, event, now)
}
