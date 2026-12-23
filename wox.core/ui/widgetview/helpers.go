package widgetview

import (
	"context"
	"fmt"
	"time"

	widgetmodel "wox/common/widget"
	"wox/i18n"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// CardSurface selects the presentation and interaction policy for a rendered widget card.
type CardSurface string

const (
	CardSurfaceHomepage CardSurface = "homepage"
	CardSurfaceDesktop  CardSurface = "desktop"
	CardSurfacePreview  CardSurface = "preview"
)

const (
	CardHeaderHeight  = widgetCardHeaderHeight
	CardVerticalInset = widgetCardVerticalInset
	CardContentGap    = widgetCardContentGap
	CardPagerWidth    = widgetCardPagerWidth
	HoverTooltipDelay = widgetHoverTooltipDelay
)

// Metrics renders a page of stats or gauges for callers such as Settings catalog thumbnails.
func Metrics(p WidgetCardProps, metricsWidth, metricsHeight float32, metrics []widgetmodel.Metric) (widget.Widget, string) {
	return widgetMetrics(p, metrics, metricsWidth, metricsHeight)
}

func TitleAccessory(p WidgetCardProps, spans []widgetmodel.TextSpan, width float32) (widget.Widget, string) {
	return widgetTitleAccessory(p, spans, width)
}

func PageDots(p WidgetCardProps, target float32) widget.Widget {
	return widgetPageDots(p, target)
}

func ScrollPager(p WidgetCardProps, child widget.Widget) widget.Widget {
	return widgetScrollPager(p, child)
}

func Series(p WidgetCardProps, series *widgetmodel.LineSeries, width, height float32) widget.Widget {
	return widgetSeries(p, series, width, height)
}

func NextAgeChange(age time.Duration) time.Duration {
	return nextWidgetAgeChange(age)
}

func Heading(p WidgetCardProps, title string, width float32, icon string, accessory widget.Widget) widget.Widget {
	return p.heading(title, width, icon, accessory)
}

func ItemAction(p WidgetCardProps, itemID, title, action string, number int, content widget.Widget) widget.Widget {
	return widgetItemAction(p, itemID, title, action, number, content)
}

// hoverEnterOnPointerMove keeps layout refresh from highlighting a still pointer.
// Host re-hit-tests after rebuild; that OnHover(true) must not become a card hover.
func hoverEnterOnPointerMove(onHover func(bool)) (func(ui.PointerEvent) bool, func(bool)) {
	if onHover == nil {
		return nil, nil
	}
	return func(event ui.PointerEvent) bool {
			if event.Kind == ui.PointerMove {
				onHover(true)
			}
			return false
		}, func(inside bool) {
			if !inside {
				onHover(false)
			}
		}
}

// snapshotAgeText uses the largest applicable unit to keep relative timestamps compact.
func snapshotAgeText(age time.Duration) string {
	const day = 24 * time.Hour
	translations := i18n.GetI18nManager()
	ctx := context.Background()
	switch {
	case age < time.Second:
		return translations.TranslateWox(ctx, "i18n:snapshot_age_now")
	case age < time.Minute:
		return fmt.Sprintf(translations.TranslateWox(ctx, "i18n:snapshot_age_seconds"), age/time.Second)
	case age < time.Hour:
		return fmt.Sprintf(translations.TranslateWox(ctx, "i18n:snapshot_age_minutes"), age/time.Minute)
	case age < day:
		return fmt.Sprintf(translations.TranslateWox(ctx, "i18n:snapshot_age_hours"), age/time.Hour)
	default:
		return fmt.Sprintf(translations.TranslateWox(ctx, "i18n:snapshot_age_days"), age/day)
	}
}
