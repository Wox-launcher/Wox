package quickjump

import (
	"strings"
	"sync/atomic"
	"wox/util"
	"wox/util/keyboard"
	"wox/util/window"
)

const explorerOpenSearchEventKey = "open-search"

// isExplorerOpenSearchShortcut matches the platform-specific dialog keyboard equivalent of clicking the Wox hint.
func isExplorerOpenSearchShortcut(event keyboard.RawKeyEvent) bool {
	requiredModifier := keyboard.ModifierCtrl
	blockedModifiers := keyboard.ModifierShift | keyboard.ModifierAlt | keyboard.ModifierSuper
	if util.IsMacOS() {
		requiredModifier = keyboard.ModifierSuper
		blockedModifiers = keyboard.ModifierShift | keyboard.ModifierAlt | keyboard.ModifierCtrl
	}

	return event.Type == keyboard.EventTypeKeyDown &&
		(event.Key == keyboard.KeyG || strings.EqualFold(event.Character, "g")) &&
		event.Modifiers&requiredModifier != 0 &&
		event.Modifiers&blockedModifiers == 0
}

// ExplorerRawKeyListener observes raw keys while the native file explorer or an
// open/save dialog is the active file-selection surface. Returning true consumes
// the key when the platform raw-key backend supports consumption.
type ExplorerRawKeyListener func(event keyboard.RawKeyEvent) bool

// ExplorerRawKeySubscription removes a raw-key listener registered with the
// explorer monitor.
type ExplorerRawKeySubscription interface {
	Close() error
}

var monitorLogger atomic.Value      // func(msg string)
var ignoreMonitoredApp atomic.Value // func(int) bool
var typeToSearchDisabled atomic.Bool

// setTypeToSearchEnabled controls whether printable keys in active file managers
// or dialog file lists trigger Quick Jump type-to-search.
func setTypeToSearchEnabled(enabled bool) {
	typeToSearchDisabled.Store(!enabled)
}

// isTypeToSearchEnabled reports whether type-to-search interception is enabled.
func isTypeToSearchEnabled() bool {
	return !typeToSearchDisabled.Load()
}

// setIgnoreMonitoredApp installs the Quick Jump ignore check used by raw-key dispatch.
func setIgnoreMonitoredApp(fn func(int) bool) {
	if fn == nil {
		ignoreMonitoredApp.Store((func(int) bool)(nil))
		return
	}
	ignoreMonitoredApp.Store(fn)
}

// isMonitoredAppIgnored reports whether the current foreground process is on the ignore list.
func isMonitoredAppIgnored() bool {
	v := ignoreMonitoredApp.Load()
	if v == nil {
		return false
	}
	fn, ok := v.(func(int) bool)
	if !ok || fn == nil {
		return false
	}
	pid := window.GetActiveWindowPid()
	if pid <= 0 {
		return false
	}
	return fn(pid)
}

func setExplorerMonitorLogger(logger func(msg string)) {
	if logger == nil {
		monitorLogger.Store((func(string))(nil))
		return
	}
	monitorLogger.Store(logger)
}

func logFromMonitor(msg string) {
	if v := monitorLogger.Load(); v != nil {
		if fn, ok := v.(func(string)); ok && fn != nil {
			fn(msg)
		}
	}
}
