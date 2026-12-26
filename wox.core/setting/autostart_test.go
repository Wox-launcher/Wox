package setting

import (
	"testing"
	"wox/database"
	"wox/util/autostart"

	"github.com/stretchr/testify/require"
)

// Passive changes belong to this machine. Neither failed inspection nor
// an unfinished migration may erase a stored opt-in or emit a sync event.
func TestAutostartMirror(t *testing.T) {
	db := openSettingSyncDB(t)
	m := &Manager{woxSetting: NewWoxSetting(NewWoxSettingStore(db))}
	value := m.woxSetting.EnableAutostart
	for _, tc := range []struct {
		status  autostart.Status
		enabled bool
	}{
		{autostart.Enabled, true},
		{autostart.Stale, true},
		{autostart.Invalid, true},
		{autostart.Unavailable, true},
		{autostart.RequiresApproval, false},
		{autostart.Enabled, true},
		{autostart.Disabled, false},
		{autostart.Enabled, true},
		{autostart.NotFound, false},
	} {
		require.NoError(t, m.mirrorAutostart(tc.status))
		value.Invalidate()
		require.Equal(t, tc.enabled, value.Get(), "status %v", tc.status)
	}
	require.NoError(t, m.mirrorAutostart(autostart.Enabled))
	m.PreservePendingAutostart()
	require.NoError(t, m.mirrorAutostart(autostart.NotFound))
	value.Invalidate()
	require.True(t, value.Get())
	var count int64
	require.NoError(t, db.Model(&database.Oplog{}).Count(&count).Error)
	require.Zero(t, count)
}
