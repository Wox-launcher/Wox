//go:build wox_automation

package pluginwindow

import (
	"sync/atomic"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

var lastActiveWindow atomic.Pointer[session]

func trackAutomationWindow(s *session) { lastActiveWindow.Store(s) }
func clearAutomationWindow(s *session) { lastActiveWindow.CompareAndSwap(s, nil) }

// AutomationSurface returns the most recently activated plugin window for a black-box UI test.
func AutomationSurface() (*widget.Host, *ui.Window, *ui.ManagedWindow, bool) {
	s := lastActiveWindow.Load()
	if s == nil {
		return nil, nil, nil, false
	}
	return s.host, s.window, s.managed, true
}
