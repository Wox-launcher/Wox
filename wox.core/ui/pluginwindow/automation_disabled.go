//go:build !wox_automation

package pluginwindow

import (
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

func trackAutomationWindow(*session) {}
func clearAutomationWindow(*session) {}
func AutomationSurface() (*widget.Host, *ui.Window, *ui.ManagedWindow, bool) {
	return nil, nil, nil, false
}
