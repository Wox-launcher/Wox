package launcher

import (
	"context"
	"sync/atomic"
	"time"

	"wox/common"
	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
	"wox/util"
)

// mediaIndicatorState tracks playback across global query edits, independently of the selected Glance.
type mediaIndicatorState struct {
	cancel          context.CancelFunc
	playing         bool
	keyword         string
	tooltipRevision atomic.Uint64
}

const mediaIndicatorTooltip = "go-ui-media-indicator"

func (a *App) mediaIndicatorEligible() bool {
	return a.visible && !a.show.HideQueryBox && !a.chat.chatFullscreen && !a.terminal.terminalFullscreen &&
		a.querySession.globalAccessoryEligible(a.querySession.previousQueryWasGlobal)
}

// syncMediaIndicator keeps one playback observer for as long as the query supports global accessories.
func (a *App) syncMediaIndicator() {
	if !a.mediaIndicatorEligible() {
		a.stopMediaIndicator()
		return
	}
	if a.mediaIndicator.cancel != nil || a.services == nil {
		return
	}
	ctx, cancel := context.WithCancel(a.lifecycleCtx)
	a.mediaIndicator.cancel = cancel
	util.Go(ctx, "observe media playback", func() {
		a.watchMediaPlayback(ctx)
	})
}

// watchMediaPlayback polls serially off the UI thread so slow players cannot overlap lookups.
func (a *App) watchMediaPlayback(ctx context.Context) {
	for ctx.Err() == nil {
		lookupCtx, finish := context.WithTimeout(ctx, 4*time.Second)
		keyword, playing := a.services.MediaPlaybackIndicator(lookupCtx)
		finish()
		if ctx.Err() != nil {
			return
		}
		if err := a.runOnUI("update media indicator", func() {
			// A native lookup can outlive the query that requested it.
			if ctx.Err() != nil || !a.mediaIndicatorEligible() {
				return
			}
			a.mediaIndicator.keyword = keyword
			if a.mediaIndicator.playing != playing {
				a.mediaIndicator.playing = playing
				if !playing {
					a.dismissMediaIndicatorTooltip()
				}
				_ = a.window.Invalidate()
			}
		}); err != nil {
			util.GetLogger().Warn(ctx, err.Error())
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
	}
}

// stopMediaIndicator drops stale playback and cancels native work on hide or query changes.
func (a *App) stopMediaIndicator() {
	if a.mediaIndicator.cancel != nil {
		a.mediaIndicator.cancel()
		a.mediaIndicator.cancel = nil
	}
	if a.mediaIndicator.playing {
		a.mediaIndicator.playing = false
		a.dismissMediaIndicatorTooltip()
	}
}

func (a *App) dismissMediaIndicatorTooltip() {
	a.mediaIndicator.tooltipRevision.Add(1)
	a.tooltips.dismissOnUI([]string{mediaIndicatorTooltip})
}

func (a *App) setMediaIndicatorHover(inside bool, bounds woxui.Rect) {
	a.tooltips.setNativeHoverTooltip(&a.mediaIndicator.tooltipRevision, mediaIndicatorTooltip, "update media indicator tooltip", inside,
		a.language.translate("i18n:plugin_mediaplayer_open"), bounds, "top", func() *woxui.Window { return a.window })
}

// openPlayingMedia follows the configured trigger, including plugins left with only a global trigger.
func (a *App) openPlayingMedia() {
	if !a.mediaIndicator.playing || a.querySession.queryLoading || !a.mediaIndicatorEligible() {
		return
	}
	query := newInputQuery("")
	if keyword := a.mediaIndicator.keyword; keyword != "" {
		query.QueryText = keyword + " "
	} else {
		query.QueryScope.Plugins = []queryScopePlugin{{PluginID: common.MediaPlayerPluginID}}
	}
	if a.host != nil {
		a.host.RequestFocus(launcherview.LauncherQueryInputKey)
	}
	a.setQuery(query)
	if err := a.sendCurrentQuery(); err != nil {
		util.GetLogger().Warn(a.lifecycleCtx, "open media player: "+err.Error())
	}
}
