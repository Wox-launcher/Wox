package launcher

import (
	"sync/atomic"

	woxui "wox/ui/runtime"
	"wox/util"
	"wox/util/diagnostic"
)

type offlineIndicatorState struct {
	tooltipRevision atomic.Uint64
	tooltipShown    atomic.Bool
}

const offlineIndicatorTooltip = "go-ui-offline-indicator"

func (a *App) dismissOfflineIndicatorTooltip() {
	if !a.offlineIndicator.tooltipShown.Swap(false) {
		return
	}
	a.offlineIndicator.tooltipRevision.Add(1)
	a.tooltips.dismissOnUI([]string{offlineIndicatorTooltip})
}

func (a *App) setOfflineIndicatorHover(inside bool, bounds woxui.Rect) {
	a.offlineIndicator.tooltipShown.Store(inside)
	a.tooltips.setNativeHoverTooltip(&a.offlineIndicator.tooltipRevision, offlineIndicatorTooltip, "update offline indicator tooltip", inside,
		a.language.translate("i18n:ui_offline_enabled_tooltip"), bounds, "top", func() *woxui.Window { return a.window })
}

func (a *App) openOfflineSettings() {
	a.dismissOfflineIndicatorTooltip()
	util.Go(a.lifecycleCtx, "open offline settings", func() {
		if err := a.openSettings(settingWindowContext{Path: "/privacy"}); err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, "open offline settings failed: "+diagnostic.ErrorKind(err))
		}
	})
}
