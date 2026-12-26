package ui

import (
	"context"
	"time"

	"wox/plugin"
	"wox/util"
)

// Clearing input between searches can fork a macOS permission helper while the
// query heap is at its peak. A new query cancels this context. Window shows and
// explicit Doctor actions still refresh immediately.
func (m *Manager) refreshDoctorToolbarForEmptyQuery(ctx context.Context) {
	if !util.IsMacOS() {
		m.refreshDoctorToolbar(ctx)
		return
	}
	if !m.shouldRefreshDoctorToolbar(ctx) {
		return
	}
	time.AfterFunc(350*time.Millisecond, func() {
		if ctx.Err() == nil && m.ui.IsVisible(ctx) {
			m.refreshDoctorToolbar(ctx)
		}
	})
}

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
