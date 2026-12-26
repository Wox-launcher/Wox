package setting

import (
	"context"
	"fmt"
	"testing"
	"wox/cloudsync"
	"wox/util"
	"wox/util/autostart"
)

// PreservePendingAutostart keeps the original opt-in available for the next
// migration attempt, even if Settings is opened after a registration failure.
func (m *Manager) PreservePendingAutostart() {
	m.preserveAutostart.Store(true)
}

// AutostartStatus mirrors system changes locally without sending another
// device a request to add or remove its own login item.
func (m *Manager) AutostartStatus(ctx context.Context) autostart.Status {
	value := m.woxSetting.EnableAutostart
	// Isolated smoke profiles must never inspect the host's login items.
	if util.IsTestMode() || testing.Testing() {
		if value.Get() {
			return autostart.Enabled
		}
		return autostart.Disabled
	}
	var status autostart.Status
	err := cloudsync.WithLocalSyncMutation(func() error {
		var err error
		status, err = autostart.ReadStatus()
		if err != nil || !util.IsProd() {
			return err
		}
		return m.mirrorAutostart(status)
	})
	if err != nil {
		util.GetLogger().Warn(ctx, fmt.Sprintf("failed to sync autostart: %v", err))
	}
	return status
}

// Only a definite system choice supersedes a stored preference. Invalid
// entries and pending migrations still need the original opt-in for repair.
func (m *Manager) mirrorAutostart(status autostart.Status) error {
	if m.preserveAutostart.Load() {
		return nil
	}
	switch status {
	case autostart.Enabled, autostart.Disabled, autostart.NotFound, autostart.RequiresApproval:
		value := m.woxSetting.EnableAutostart
		if enabled := status == autostart.Enabled; value.Get() != enabled {
			return value.SetLocal(enabled)
		}
	}
	return nil
}

// SetAutostart serializes native verification and preference persistence with
// passive refreshes and incoming cloud writes.
func (m *Manager) SetAutostart(ctx context.Context, enabled bool) error {
	if util.IsTestMode() || testing.Testing() {
		return m.woxSetting.EnableAutostart.Set(enabled)
	}
	return cloudsync.WithLocalSyncMutation(func() error {
		err := autostart.Update(enabled, func() error {
			return m.woxSetting.EnableAutostart.Set(enabled)
		})
		if err != nil {
			util.GetLogger().Warn(ctx, fmt.Sprintf("failed to update autostart: %v", err))
			return err
		}
		m.preserveAutostart.Store(false)
		return nil
	})
}
