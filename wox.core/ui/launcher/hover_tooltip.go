package launcher

import (
	"context"
	"strings"
	"sync/atomic"
	"time"

	"wox/ui/contract"
	"wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	"wox/util"
	"wox/util/diagnostic"
	"wox/util/mouse"
)

const nativeHoverTooltipDelay = component.HoverTooltipDelay

// nativeHoverTooltipExplicitDismiss reports a caller-owned hide, such as window
// close. Ordinary pointer-leave is not a dismiss: showing the topmost tooltip
// HWND generates WM_MOUSELEAVE on the owner window, which would flash-dismiss
// the tooltip while the cursor is still on the trigger. util/tooltip tracking
// closes the overlay once the cursor leaves both the anchor and the panel.
func nativeHoverTooltipExplicitDismiss(inside bool, text string, anchor woxui.Rect) bool {
	return !inside && (strings.TrimSpace(text) == "" || anchor.Width <= 0 || anchor.Height <= 0)
}

func nativeHoverTooltipArmed(inside bool, text string, anchor woxui.Rect) bool {
	return inside && strings.TrimSpace(text) != "" && anchor.Width > 0 && anchor.Height > 0
}

// nativeHoverTooltipOSCursorOnAnchor reports whether the real OS pointer is on
// the trigger. Sample at hover-arm time: leftover user hovers have already
// left the anchor by show time, and must still use leftover-owner dismiss.
func nativeHoverTooltipOSCursorOnAnchor(windowFn func() *woxui.Window, anchor woxui.Rect) bool {
	if windowFn == nil {
		return false
	}
	window := windowFn()
	if window == nil || window.PopupParentID() != "" {
		return false
	}
	windowBounds, err := window.Bounds()
	if err != nil {
		return false
	}
	point, ok := mouse.CurrentPosition()
	if !ok {
		return false
	}
	return nativeHoverTooltipPointOnAnchor(point.X, point.Y, windowBounds, anchor)
}

func nativeHoverTooltipPointOnAnchor(x, y float64, windowBounds woxui.Rect, anchor woxui.Rect) bool {
	left := float64(windowBounds.X + anchor.X)
	top := float64(windowBounds.Y + anchor.Y)
	return x >= left && x < left+float64(anchor.Width) && y >= top && y < top+float64(anchor.Height)
}

// nativeHoverTooltipIdentity remembers the last shown trigger for one overlay name.
type nativeHoverTooltipIdentity struct {
	text   string
	anchor woxui.Rect
}

// nativeHoverTooltipShouldReplace reports whether a new hover target should
// dismiss an already visible tooltip for the same overlay name. The same
// trigger can re-enter after the show-induced owner leave; hiding that would
// flash the hint while the pointer is still on it.
func nativeHoverTooltipShouldReplace(shown bool, shownText string, shownAnchor woxui.Rect, nextText string, nextAnchor woxui.Rect) bool {
	if !shown {
		return false
	}
	return shownText != nextText || shownAnchor != nextAnchor
}

// waitHoverTooltipDelay waits for the shared dwell unless a newer hover revision cancelled it.
func (a *tooltipController) waitHoverTooltipDelay(revision *atomic.Uint64, revisionID uint64) bool {
	timer := time.NewTimer(nativeHoverTooltipDelay)
	defer timer.Stop()
	select {
	case <-a.lifecycleCtx.Done():
		return false
	case <-timer.C:
	}
	return !a.isDestroyed() && revisionID == revision.Load()
}

// linuxInlineTooltipTarget is the owner-window paint path used when native
// overlay windows cannot be positioned. Linux cannot control tooltip window
// placement, so the same hover dwell paints SettingsInlineTooltipOverlay inside the owner.
type linuxInlineTooltipTarget struct {
	revision   *atomic.Uint64
	state      **settingsInlineTooltipState
	open       bool
	invalidate func()
	job        string
}

// scheduleLinuxInlineTooltip paints one in-window tooltip after the shared hover dwell.
func (a *tooltipController) scheduleLinuxInlineTooltip(target linuxInlineTooltipTarget, inside bool, text string, anchor woxui.Rect, side string) {
	if a.isDestroyed() || target.revision == nil || target.state == nil {
		return
	}
	job := strings.TrimSpace(target.job)
	if job == "" {
		job = "show linux inline tooltip"
	}
	if !target.open {
		target.revision.Add(1)
		a.clearLinuxInlineTooltipState(target.state, target.invalidate)
		return
	}
	message := strings.TrimSpace(text)
	if !nativeHoverTooltipArmed(inside, message, anchor) {
		target.revision.Add(1)
		a.clearLinuxInlineTooltipState(target.state, target.invalidate)
		return
	}
	next := settingsInlineTooltipState{Text: message, Side: side, Anchor: anchor}
	if current := *target.state; current != nil && current.Text == next.Text && current.Side == next.Side && current.Anchor == next.Anchor {
		return
	}
	revisionID := target.revision.Add(1)
	util.Go(a.lifecycleCtx, job+" after dwell", func() {
		if !a.waitHoverTooltipDelay(target.revision, revisionID) {
			return
		}
		apply := func() {
			if a.isDestroyed() || revisionID != target.revision.Load() {
				return
			}
			if current := *target.state; current != nil && current.Text == next.Text && current.Side == next.Side && current.Anchor == next.Anchor {
				return
			}
			*target.state = &next
			if target.invalidate != nil {
				target.invalidate()
			}
		}
		if err := a.runOnUI(job, apply); err != nil {
			// A failed dispatch must not move UI-owned state work onto this worker.
			util.GetLogger().Warn(a.lifecycleCtx, err.Error())
		}
	})
}

func (a *tooltipController) clearLinuxInlineTooltipState(state **settingsInlineTooltipState, invalidate func()) {
	if state == nil || *state == nil {
		return
	}
	*state = nil
	if invalidate != nil {
		invalidate()
	}
}

// setNativeHoverTooltip shows one named overlay tooltip after a hover dwell, or
// hides it only on an explicit dismiss such as window close. Ordinary leave
// cancels a pending dwell without closing an already visible overlay.
// Hovering a different control hides the previous hint immediately so the
// delayed show cannot leave the old tooltip stuck on the prior trigger.
func (a *tooltipController) setNativeHoverTooltip(revision *atomic.Uint64, name, job string, inside bool, text string, anchor woxui.Rect, side string, windowFn func() *woxui.Window) {
	a.setNativeHoverTooltipWithHotkeys(revision, name, job, inside, text, nil, anchor, side, windowFn)
}

func (a *tooltipController) setNativeHoverTooltipWithHotkeys(revision *atomic.Uint64, name, job string, inside bool, text string, hotkeyLabels []string, anchor woxui.Rect, side string, windowFn func() *woxui.Window) {
	if a.isDestroyed() {
		return
	}
	if nativeHoverTooltipArmed(inside, text, anchor) {
		revisionID := revision.Add(1)
		if a.nativeHoverTooltipNeedsReplace(name, text, anchor) {
			a.hideNativeHoverTooltip(name, job)
		}
		ignoreOwnerLeave := !nativeHoverTooltipOSCursorOnAnchor(windowFn, anchor)
		util.Go(a.lifecycleCtx, job, func() {
			if !a.waitHoverTooltipDelay(revision, revisionID) {
				return
			}
			a.showNativeHoverTooltip(revision, revisionID, name, text, hotkeyLabels, anchor, side, windowFn, ignoreOwnerLeave)
		})
		return
	}

	revision.Add(1)
	// Non-grabbing popups leave pointer ownership with the trigger. Its leave
	// is authoritative even when Wayland exposes no global cursor position.
	if !nativeHoverTooltipExplicitDismiss(false, text, anchor) && (windowFn == nil || windowFn().PopupParentID() == "") {
		return
	}
	a.hideNativeHoverTooltip(name, job)
}

// nativeHoverTooltipNeedsReplace reports whether this name already shows a different trigger.
func (a *tooltipController) nativeHoverTooltipNeedsReplace(name, text string, anchor woxui.Rect) bool {
	a.tooltipMu.Lock()
	defer a.tooltipMu.Unlock()
	previous, shown := a.nativeHoverTooltipShown[name]
	return nativeHoverTooltipShouldReplace(shown, previous.text, previous.anchor, text, anchor)
}

// launcherHoverTooltipNames are the overlay IDs owned by the launcher query window.
var launcherHoverTooltipNames = []string{
	"go-ui-preview-tag",
	"go-ui-glance",
	"go-ui-attention",
	"go-ui-refinement",
	"go-ui-refinement-default",
	"go-ui-titlebar-action",
	"go-ui-result-tail",
	offlineIndicatorTooltip,
	mediaIndicatorTooltip,
	aboutMenuTooltipName,
	featureTipTooltipName,
}

// dismissLauncherHoverTooltipsOnUI closes launcher overlay tooltips on the current
// UI turn. Async HideTooltip from hideWindow raced gtk_widget_hide and SIGSEGV'd
// GTK on KDE Wayland when Notes was also open.
func (a *App) dismissLauncherHoverTooltipsOnUI() {
	a.previews.previewTooltipRevision.Add(1)
	a.resultList.resultTailTooltipRevision.Add(1)
	a.glance.glanceTooltipRevision.Add(1)
	a.attention.attentionTooltipRevision.Add(1)
	a.resultList.refinementTooltipRevision.Add(1)
	a.resultList.refinementDefaultTooltip.Add(1)
	a.featureTip.tooltipRevision.Add(1)
	a.offlineIndicator.tooltipRevision.Add(1)
	a.mediaIndicator.tooltipRevision.Add(1)
	a.actions.aboutMenuTooltipRevision.Add(1)
	a.tooltips.dismissOnUI(launcherHoverTooltipNames)
}

// hideNativeHoverTooltip closes one named overlay and forgets its last shown trigger.
func (a *tooltipController) hideNativeHoverTooltip(name, job string) {
	if a.services == nil || a.isDestroyed() {
		return
	}
	util.Go(a.lifecycleCtx, job, func() {
		// Service calls can synchronously enter the native UI thread and emit
		// another hover callback. Serialize them separately from tooltip state so
		// that callback never waits on a lock owned by the calling goroutine.
		a.tooltipCallMu.Lock()
		defer a.tooltipCallMu.Unlock()
		if err := a.runOnUI(job, func() {
			if a.isDestroyed() {
				return
			}
			a.dismissOnUI([]string{name})
		}); err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, err.Error())
		}
	})
}

func (a *tooltipController) showNativeHoverTooltip(revision *atomic.Uint64, revisionID uint64, name, text string, hotkeyLabels []string, anchor woxui.Rect, side string, windowFn func() *woxui.Window, ignoreOwnerLeave bool) {
	if a.isDestroyed() || revisionID != revision.Load() {
		return
	}
	window := windowFn()
	if window == nil {
		return
	}
	// Plain Wayland toplevels have no global origin. Keep the trigger local
	// and let the parent surface determine which display to use.
	parentID := window.PopupParentID()
	var windowBounds woxui.Rect
	if parentID == "" {
		var err error
		windowBounds, err = window.Bounds()
		if err != nil {
			util.GetLogger().Warn(context.Background(), "read bounds for tooltip ("+name+") failed: "+diagnostic.ErrorKind(err))
			return
		}
	}
	a.showNativeHoverTooltipAtBounds(revision, revisionID, name, text, hotkeyLabels, anchor, side, windowBounds, parentID, ignoreOwnerLeave)
}

// showNativeHoverTooltipAtBounds presents one tooltip without holding the state lock across the synchronous UI boundary.
func (a *tooltipController) showNativeHoverTooltipAtBounds(revision *atomic.Uint64, revisionID uint64, name, text string, hotkeyLabels []string, anchor woxui.Rect, side string, windowBounds woxui.Rect, popupParentID woxui.WindowID, ignoreOwnerLeave bool) {
	a.tooltipCallMu.Lock()
	defer a.tooltipCallMu.Unlock()
	// Admission, the native call and identity publication share the UI turn with
	// final disposal. A worker must not publish an overlay after disposal missed it.
	if err := a.runOnUI("show "+name+" tooltip", func() {
		if a.isDestroyed() || revisionID != revision.Load() || a.services == nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := a.services.ShowTooltip(ctx, a.sessionID, contract.TooltipOptions{
			PopupParentID: string(popupParentID),
			Name:          name, Text: text, Side: side, HotkeyLabels: hotkeyLabels,
			AnchorX: float64(windowBounds.X + anchor.X), AnchorY: float64(windowBounds.Y + anchor.Y),
			AnchorWidth: float64(anchor.Width), AnchorHeight: float64(anchor.Height),
			OwnerX: float64(windowBounds.X), OwnerY: float64(windowBounds.Y),
			OwnerWidth: float64(windowBounds.Width), OwnerHeight: float64(windowBounds.Height),
			IgnoreOwnerLeave: ignoreOwnerLeave,
		}); err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, "show "+name+" tooltip: "+err.Error())
			return
		}
		// A native callback may reenter final destruction during ShowTooltip.
		if a.isDestroyed() {
			a.dismissOnUI([]string{name})
			return
		}
		a.tooltipMu.Lock()
		defer a.tooltipMu.Unlock()
		if a.nativeHoverTooltipShown == nil {
			a.nativeHoverTooltipShown = map[string]nativeHoverTooltipIdentity{}
		}
		a.nativeHoverTooltipShown[name] = nativeHoverTooltipIdentity{text: text, anchor: anchor}
	}); err != nil {
		util.GetLogger().Warn(a.lifecycleCtx, err.Error())
	}
}
