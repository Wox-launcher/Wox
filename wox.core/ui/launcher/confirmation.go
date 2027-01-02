package launcher

import (
	"context"
	"wox/common"
	"wox/ui/launcher/component"
	"wox/ui/runtime"
	"wox/ui/widget"
	"wox/util"
)

// Only the UI thread may settle a request. Retained callbacks must match its identity.
type launcherConfirmation struct {
	option common.ConfirmOption
	answer chan bool
	finish func(bool)
}

// Confirm blocks the plugin caller, while the window continues handling input and lifecycle events.
func (a *App) Confirm(ctx context.Context, option common.ConfirmOption) bool {
	pending := &launcherConfirmation{option: option, answer: make(chan bool, 1)}
	shown := false
	err := a.runOnUI("present confirmation", func() {
		if !a.visible || a.destroyed.Load() || a.window == nil || a.confirmation != nil || ctx.Err() != nil {
			return
		}
		if id := util.GetContextQueryId(ctx); id != "" && id != a.querySession.query.QueryID {
			return
		}
		if pending.option.ConfirmLabel == "" {
			pending.option.ConfirmLabel = a.language.translate("i18n:ui_ok")
		}
		if pending.option.CancelLabel == "" {
			pending.option.CancelLabel = a.language.translate("i18n:ui_cancel")
		}
		pending.finish = func(approved bool) {
			if a.confirmation != pending {
				return
			}
			a.confirmation = nil
			pending.answer <- approved
			if a.visible && !a.destroyed.Load() {
				a.resizeForResults()
			}
		}
		a.confirmation = pending
		shown = true
		a.actions.hideActionPanel()
		if a.host != nil && a.host.HasOverlay() {
			a.host.ClearOverlay(a.host.OverlayOwner(), 0)
		}
		a.resizeForResults()
	})
	if err != nil || !shown {
		return false
	}
	select {
	case approved := <-pending.answer:
		return approved && ctx.Err() == nil && a.lifecycleCtx.Err() == nil
	case <-ctx.Done():
		_ = a.runOnUI("cancel confirmation", func() { pending.finish(false) })
	case <-a.lifecycleCtx.Done():
	}
	return false
}

func (a *App) cancelConfirmation() {
	if a.confirmation != nil {
		a.confirmation.finish(false)
	}
}

// Keep dialog input out of launcher shortcuts, including during the first layout.
func (a *App) handleConfirmationKey(event woxui.KeyEvent) {
	if !event.Down || event.Composing || event.Repeat {
		return
	}
	switch {
	case event.Key == woxui.KeyEscape:
		a.cancelConfirmation()
	case event.Key == woxui.KeyEnter && event.Modifiers.HasPrimary():
		a.confirmation.finish(true)
	case event.Key == woxui.KeyEnter:
		a.confirmation.finish(a.host.HasFocus("plugin-confirm/confirm"))
	default:
		a.host.Key(event)
	}
}

// Use the same focus trap, backdrop and button treatment as Settings and WoxView.
func (p *launcherConfirmation) dialog(theme component.ControlTheme) widget.Widget {
	return component.WoxConfirmationDialog(component.ConfirmationDialogProps{
		ID: "plugin-confirm", Theme: theme, Title: p.option.Title, Message: p.option.Message,
		ConfirmLabel: p.option.ConfirmLabel, CancelLabel: p.option.CancelLabel, Destructive: p.option.Destructive,
		CancelHotkey: "esc", ConfirmHotkey: util.PrimaryHotkey("enter"),
		OnCancel: func() { p.finish(false) }, OnConfirm: func() { p.finish(true) },
	})
}
