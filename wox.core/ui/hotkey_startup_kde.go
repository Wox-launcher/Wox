package ui

import (
	"context"
	"time"
	"wox/plugin"
	"wox/util"
)

// A partial first BindShortcuts drops existing approvals on older KDE portals.
// Never block the UI thread on plugin Init or let a stuck host disable the launcher.
func (m *Manager) registerKDEStartupHotkeys(ctx context.Context) {
	util.Go(ctx, "collect KDE startup hotkeys", func() {
		waitCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		waitErr := plugin.GetPluginManager().WaitForStartupHotkeys(waitCtx)
		if err := m.RegisterAllHotkeys(ctx); err != nil {
			util.GetLogger().Error(ctx, "failed to register hotkeys: "+err.Error())
			return
		}
		// Temporary plugin absence must not revoke an existing approval.
		if waitErr != nil {
			util.GetLogger().Debug(ctx, "skipping KDE shortcut cleanup: "+waitErr.Error())
			return
		}
		if err := m.hotkeyService.PruneStaleShortcuts(ctx); err != nil {
			util.GetLogger().Warn(ctx, "failed to clean up KDE shortcuts: "+err.Error())
		}
	})
}
