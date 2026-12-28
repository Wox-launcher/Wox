package launcher

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
)

// settingsWindowController owns the Settings window and the session state shared by
// every Settings page: the active route, saving status, hover overlays and
// the search highlight. Page content lives in the settings domain controllers.
type settingsWindowController struct {
	windows                           *woxui.WindowManager
	runOnUI                           func(string, func()) error
	isDestroyed                       func() bool
	fontFamily                        func() string
	primaryOwner                      func() *settingsWindowController
	window                            func() *woxui.Window
	buildSettings                     func(woxui.FrameInfo) woxwidget.Widget
	settingsWindowTitle               func() string
	finishSettingsPointer             func(woxui.PointerEvent)
	hotkeyRecordingUsesSettingsWindow func() bool
	onSettingsWindowKey               func(woxui.KeyEvent) bool
	onSettingsWindowFocus             func(bool)
	dispatchWindowKey                 func(woxui.KeyEvent, *woxwidget.Host, string, func(), func(woxui.KeyEvent) bool) bool
	requestSettingsClose              func()
	onSettingsWindowTextInput         func(woxui.TextInputEvent)
	onSettingsWindowClosed            func()
	tooltips                          *tooltipController

	pendingSaves    sync.WaitGroup
	openingShortcut atomic.Bool
	view            *woxui.ManagedWindow
	host            *woxwidget.Host
	open            bool
	reducedMotion   bool
	tab             string
	row             int
	saving          bool
	// pendingBuiltInText is a text value whose field already lost focus. It is held
	// until the pointer click that caused the blur either saves another setting or releases.
	pendingBuiltInText *pendingBuiltInText
	// flash names the row highlighted after search navigation until flashTimer clears it.
	flash                 string
	flashTimer            *time.Timer
	inlineTooltip         *settingsInlineTooltipState
	inlineTooltipRevision atomic.Uint64
	demo                  *settingsDemoState
	demoRevision          atomic.Uint64
	choiceTooltipRevision atomic.Uint64
}

// bindSettingsWindow supplies rendering and feature handoffs to the native window owner.
func (a *App) bindSettingsWindow() {
	c := &a.settingsWindow
	c.windows = a.windows
	c.runOnUI = a.runOnUI
	c.isDestroyed = a.isDestroyed
	c.fontFamily = func() string { return a.generalSettings.Data().AppFontFamily }
	c.primaryOwner = func() *settingsWindowController {
		if !a.isPrimary && a.primary != nil {
			return &a.primary.settingsWindow
		}
		return nil
	}
	c.window = func() *woxui.Window { return a.window }
	c.buildSettings = a.buildSettings
	c.settingsWindowTitle = a.settingsWindowTitle
	c.finishSettingsPointer = func(event woxui.PointerEvent) {
		a.formTables.hotkeySuggestionPointer(event)
		a.generalSettings.finishSettingsPointer(event)
	}
	c.hotkeyRecordingUsesSettingsWindow = a.hotkeyRecordingUsesSettingsWindow
	c.onSettingsWindowKey = a.onSettingsWindowKey
	c.onSettingsWindowFocus = func(active bool) {
		if !active {
			a.formTables.closeHotkeySuggestions()
			a.generalSettings.showDeveloperToken(false)
		} else {
			a.generalSettings.refreshAutostart(false)
		}
	}
	c.dispatchWindowKey = a.dispatchWindowKey
	c.requestSettingsClose = a.requestSettingsClose
	c.onSettingsWindowTextInput = a.onSettingsWindowTextInput
	c.onSettingsWindowClosed = a.onSettingsWindowClosed
	c.tooltips = &a.tooltips
}

// onKey gives dialogs and page editors ownership of Escape before closing Settings.
func (c *settingsWindowController) onKey(event woxui.KeyEvent) bool {
	// Recording captures combos before focused buttons can consume Space or Enter.
	if c.hotkeyRecordingUsesSettingsWindow() && c.onSettingsWindowKey(event) {
		return true
	}
	escape := event.Down && !event.Composing && event.Key == woxui.KeyEscape && event.Modifiers == 0
	// Holding Escape must not dismiss successive dialogs or close their settings window.
	if escape && event.Repeat {
		return true
	}
	if c.dispatchWindowKey(event, c.host, "", c.requestSettingsClose, c.onSettingsWindowKey) {
		return true
	}
	if escape {
		c.requestSettingsClose()
		return true
	}
	return false
}

func (c *settingsWindowController) setSettingChoiceTooltip(inside bool, text string, anchor woxui.Rect) {
	c.setSettingsHoverTooltip(inside, text, anchor, "top")
}

// refreshSettingChoiceTooltip updates an already visible tooltip without another hover delay.
func (c *settingsWindowController) refreshSettingChoiceTooltip(text string, anchor woxui.Rect) {
	if util.IsLinux() {
		if c.inlineTooltip != nil && c.inlineTooltip.Anchor == anchor {
			c.inlineTooltipRevision.Add(1)
			c.inlineTooltip.Text = text
			c.invalidateSettingsWindow()
			return
		}
		c.setSettingChoiceTooltip(true, text, anchor)
		return
	}
	const name = "go-ui-setting-choice"
	c.tooltips.tooltipMu.Lock()
	previous, shown := c.tooltips.nativeHoverTooltipShown[name]
	c.tooltips.tooltipMu.Unlock()
	if !shown || previous.anchor != anchor {
		c.setSettingChoiceTooltip(true, text, anchor)
		return
	}
	revision := c.choiceTooltipRevision.Add(1)
	util.Go(c.tooltips.lifecycleCtx, "refresh settings tooltip", func() {
		c.tooltips.showNativeHoverTooltip(&c.choiceTooltipRevision, revision, name, text, nil, anchor, "top", c.settingsNativeWindow, false)
	})
}

// setSettingsHoverTooltip shows one settings-window tooltip on the requested side.
// Linux draws it inside the window; other platforms use a native tooltip window.
func (c *settingsWindowController) setSettingsHoverTooltip(inside bool, text string, anchor woxui.Rect, side string) {
	if util.IsLinux() {
		c.tooltips.scheduleLinuxInlineTooltip(linuxInlineTooltipTarget{
			revision: &c.inlineTooltipRevision, state: &c.inlineTooltip,
			open: c.open, invalidate: c.invalidateSettingsWindow, job: "show settings inline tooltip",
		}, inside, text, anchor, side)
		return
	}

	c.tooltips.setNativeHoverTooltip(&c.choiceTooltipRevision, "go-ui-setting-choice", "update setting choice tooltip", inside, text, anchor, side, c.settingsNativeWindow)
}

// beginSessionLocked opens Settings on a tab. Reopening an already open window behaves
// like a tab switch, so hover overlays anchored to the previous page are dropped.
func (c *settingsWindowController) beginSessionLocked(tab string) {
	c.open = true
	// Read once per window session. On Linux this can require a GTK settings file read.
	c.reducedMotion = woxui.PrefersReducedMotion()
	c.tab = tab
	c.row = 0
	c.saving = false
	c.clearOverlaysLocked()
}

// selectTabLocked moves the session to another tab; overlays anchored to the old page go away.
func (c *settingsWindowController) selectTabLocked(tab string) {
	c.tab = tab
	c.row = 0
	c.clearOverlaysLocked()
}

// endSessionLocked releases window-owned session state after the native window closed and
// reports whether Settings was open.
func (c *settingsWindowController) endSessionLocked() bool {
	wasOpen := c.open
	c.open = false
	c.view = nil
	c.host = nil
	c.saving = false
	c.clearFlashLocked()
	c.clearOverlaysLocked()
	return wasOpen
}

// clearOverlaysLocked hides hover overlays and bumps their revisions so pending delayed
// shows are discarded.
func (c *settingsWindowController) clearOverlaysLocked() {
	c.inlineTooltip = nil
	c.inlineTooltipRevision.Add(1)
	c.demo = nil
	c.demoRevision.Add(1)
}

// flashLocked highlights a search destination and replaces any older highlight.
func (c *settingsWindowController) flashLocked(target string) {
	if c.isDestroyed() || target == "" {
		return
	}
	if c.flashTimer != nil {
		c.flashTimer.Stop()
	}
	c.flash = target
	c.flashTimer = time.AfterFunc(settingsSearchHighlightDuration, func() {
		_ = c.runOnUI("clear settings search highlight", func() {
			if c.isDestroyed() || c.flash != target {
				return
			}
			c.flash = ""
			c.flashTimer = nil
			c.invalidateSettingsWindow()
		})
	})
	c.invalidateSettingsWindow()
}

func (c *settingsWindowController) clearFlashLocked() {
	if c.flashTimer != nil {
		c.flashTimer.Stop()
		c.flashTimer = nil
	}
	c.flash = ""
}

// Register on the UI thread before dispatch so window teardown cannot race the last write.
func (c *settingsWindowController) runSave(ctx context.Context, name string, save func()) {
	c.pendingSaves.Add(1)
	util.Go(ctx, name, func() {
		defer c.pendingSaves.Done()
		save()
	})
}
