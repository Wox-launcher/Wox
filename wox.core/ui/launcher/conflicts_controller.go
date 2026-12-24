package launcher

import (
	"context"

	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// triggerConflictController owns its preview form, validation, and asynchronous save generation.
type triggerConflictController struct {
	services              pluginSettingsWriter
	sessionID             string
	lifecycleCtx          context.Context
	runOnUI               func(string, func()) error
	window                func() *woxui.Window
	host                  func() *woxwidget.Host
	language              *languageCatalog
	updateFormTextInput   func(bool)
	restoreQueryTextInput func()
	restartQueryOnUI      func()
	imageForSurface       func(woxImage, int, woxui.Color) *woxui.Image
	triggerConflict       *triggerConflictPreviewState
}

// bindConflicts connects query restart and form input capabilities.
func (a *App) bindConflicts() {
	c := &a.conflicts
	c.services = a.services
	c.sessionID = a.sessionID
	c.lifecycleCtx = a.lifecycleCtx
	c.runOnUI = a.runOnUI
	c.window = func() *woxui.Window { return a.window }
	c.host = func() *woxwidget.Host { return a.host }
	c.language = &a.language
	c.updateFormTextInput = a.updateFormTextInput
	c.restoreQueryTextInput = a.restoreQueryTextInput
	c.restartQueryOnUI = a.restartGuidanceQueryOnUI
	c.imageForSurface = a.imageForSurface
}
