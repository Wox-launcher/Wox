package ui

import (
	"context"

	"wox/plugin"
	"wox/util"
)

// refreshDoctorToolbar avoids probing from secondary launcher windows.
func (m *Manager) refreshDoctorToolbar(ctx context.Context) {
	primary := m.getViewForSession("")
	sessionID := util.GetContextSessionId(ctx)
	if primary == nil || (sessionID != "" && sessionID != primary.SessionID()) {
		return
	}
	plugin.GetPluginManager().RefreshDoctorToolbar(ctx)
}
