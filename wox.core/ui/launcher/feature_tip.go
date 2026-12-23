package launcher

import (
	"sync/atomic"
	"wox/common"
	"wox/common/icons"
	"wox/plugin"
	"wox/setting"
	"wox/ui/launcher/component"
	"wox/ui/launcher/view"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/util"
)

const featureTipTooltipName = "go-ui-feature-tip-dismiss"

// Only pending crosses from the UI thread to the renderer. Its reference is
// immutable, so delayed presentation cannot acknowledge a newer query.
type featureTipState struct {
	showID          string
	view            *plugin.FeatureTipView
	ref             plugin.FeatureTipRef
	tooltipRevision atomic.Uint64
	tooltipActive   bool
	pending         atomic.Pointer[featureTipFrame]
	tracked         bool
}

type featureTipFrame struct {
	id  uint64
	ref plugin.FeatureTipRef
}

func (a *App) globalInputEmpty() bool {
	q := a.querySession.query
	return q.QueryType != "selection" && q.QueryText == "" && len(q.QueryScope.Plugins) == 0
}

// Injected payloads may have no text. Only return to tips once the user edits them.
func (a *App) canShowFeatureTip() bool {
	source := common.ShowSource(a.show.ShowSource)
	if source != "" && source != common.ShowSourceDefault && source != common.ShowSourceMainHotkey && !a.querySession.editedSinceShow {
		return false
	}
	q := a.querySession.query
	return a.isPrimary && a.visible && !a.show.HideQueryBox && !a.show.QueryBoxAtBottom &&
		a.globalInputEmpty() && q.QueryHint == nil && len(q.ContextData) == 0 && len(q.QueryRefinements) == 0
}

// featureTipHeight reserves logical units only for the current empty-query generation.
func (a *App) featureTipHeight() float32 {
	f := &a.featureTip
	if f.view == nil || !a.canShowFeatureTip() || f.ref.QueryID != a.querySession.query.QueryID ||
		f.ref.ShowID != f.showID || f.ref.Page != setting.NormalizeStartPage(a.show.StartPage) {
		return 0
	}
	return a.appearance.densityMetrics.normalized().scaled(34)
}

// A scrolled-away tip must not consume Escape or a limited impression.
func (a *App) featureTipVisible() bool {
	h := a.featureTipHeight()
	return h > 0 && (a.widgets.homeScroll == nil || a.widgets.homeScroll.Offset() < h/2) &&
		!a.shellPreview.fullscreen && !a.chat.chatFullscreen && !a.webView.webViewFullscreen
}

// clearFeatureTip also revokes any queued acknowledgement or hover callback.
func (a *App) clearFeatureTip() {
	f := &a.featureTip
	if f.view == nil {
		return
	}
	f.view = nil
	f.ref = plugin.FeatureTipRef{}
	f.tracked = false
	f.pending.Store(nil)
	if f.tooltipActive {
		f.tooltipActive = false
		f.tooltipRevision.Add(1)
		a.tooltips.hideNativeHoverTooltip(featureTipTooltipName, "hide feature tip tooltip")
	}
}

// Wait for the target-size frame. The first frame after a resize may still
// contain only the query box even though the response already has a tip.
func (a *App) trackFeatureTipFrame(host *widget.Host, id uint64, height float32) {
	f := &a.featureTip
	if f.view == nil {
		return
	}
	if !a.featureTipVisible() || a.actions.actionPanel || a.forms.form != nil {
		if f.pending.Swap(nil) != nil {
			f.tracked = false
		}
		return
	}
	if f.tracked {
		return
	}
	bounds, ok := host.BoundsForKey(view.FeatureTipCloseID)
	if !ok || bounds.Height <= 0 || bounds.Y < 0 || bounds.Y+bounds.Height > height {
		return
	}
	f.pending.Store(&featureTipFrame{id: id, ref: f.ref})
	f.tracked = true
}

// The compositor can skip a queued frame and present the next one instead.
func (a *App) onFeatureTipPresented(id uint64) {
	pending := &a.featureTip.pending
	frame := pending.Load()
	if frame == nil || id < frame.id || !pending.CompareAndSwap(frame, nil) {
		return
	}
	util.Go(a.lifecycleCtx, "record feature tip impression", func() {
		if err := a.services.FeatureTipPresented(a.lifecycleCtx, frame.ref); err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, "record feature tip impression: "+err.Error())
		}
	})
}

// Remove only the strip. Refreshing the query here would reset result selection
// and could immediately substitute a lower-priority tip.
func (a *App) finishFeatureTip(ref plugin.FeatureTipRef, actionID string) {
	if ref != a.featureTip.ref || !a.featureTipVisible() {
		return
	}
	a.clearFeatureTip()
	if a.window != nil {
		a.restoreQueryFocusAfterShow()
		_ = a.window.InvalidateInteractive()
		_ = a.applyWindowBoundsOnUI(false)
	}
	util.Go(a.lifecycleCtx, "finish feature tip", func() {
		if err := a.services.FinishFeatureTip(a.lifecycleCtx, ref, actionID); err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, "finish feature tip: "+err.Error())
		}
	})
}

// buildFeatureTip resolves theme assets at the current display scale.
func (a *App) buildFeatureTip(s viewSnapshot, width, height, scale float32) widget.Widget {
	tip, ref := a.featureTip.view, a.featureTip.ref
	t := s.palette.componentTheme().Controls
	// Link defaults to the action selection fill, which can match the background
	// on Jade and Glass. The query caret provides a legible foreground accent.
	t.Link = t.Focus
	t.DensityScale = s.densityMetrics.normalized().scale
	dismiss := a.language.translate("i18n:homepage_highlight_action_dismiss")
	p := view.FeatureTipProps{
		Width: width, Height: height, Theme: t, Message: tip.Message, DismissLabel: dismiss,
		Bulb:      a.imageForTint(fromCoreImage(icons.Get(icons.ControlLightbulb)), &t.TextSecondary, physicalImageSize(int(t.Scaled(16)), scale)),
		Close:     a.imageForTint(fromCoreImage(icons.Get(icons.ControlClose)), &t.TextSecondary, physicalImageSize(int(t.Scaled(14)), scale)),
		OnDismiss: func() { a.finishFeatureTip(ref, "") },
		OnHover: func(inside bool, bounds ui.Rect) {
			if a.featureTip.ref != ref {
				return
			}
			a.featureTip.tooltipActive = inside
			a.tooltips.setNativeHoverTooltipWithHotkeys(&a.featureTip.tooltipRevision, featureTipTooltipName, "feature tip shortcut", inside, dismiss, formatHotkeyLabels("shift+esc"), bounds, "top", func() *ui.Window { return a.window })
		},
	}
	for _, action := range tip.Actions {
		p.Actions = append(p.Actions, component.ButtonProps{ID: "feature-tip-" + action.ID, Label: action.Label, OnTap: func() { a.finishFeatureTip(ref, action.ID) }})
	}
	return view.FeatureTip(p)
}
