package preview

import (
	woxwidget "wox/ui/widget"
)

// TerminalOutputKey keeps output selection, copy, and the context menu on one retained identity.
func TerminalOutputKey(sessionID string) woxwidget.Key {
	return woxwidget.Key("terminal-preview-output-" + sessionID)
}
