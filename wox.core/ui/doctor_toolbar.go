package ui

import (
	"context"

	"wox/plugin"
	"wox/util"
)

// shouldRefreshDoctorToolbar gates Doctor toolbar probes to the primary launcher
// once deferred startup hotkey registration has finished.
func (m *Manager) shouldRefreshDoctorToolbar(ctx context.Context) bool {
	if m.startupHotkeysPending.Load() {
		return false
	}
	primary := m.getViewForSession("")
	sessionID := util.GetContextSessionId(ctx)
	return primary != nil && (sessionID == "" || sessionID == primary.SessionID())
}

// refreshDoctorToolbar avoids probing from secondary launcher windows or before
// deferred startup hotkey registration has bound Wayland portal shortcuts.
func (m *Manager) refreshDoctorToolbar(ctx context.Context) {
	if !m.shouldRefreshDoctorToolbar(ctx) {
		return
	}
	plugin.GetPluginManager().RefreshDoctorToolbar(ctx)
}
