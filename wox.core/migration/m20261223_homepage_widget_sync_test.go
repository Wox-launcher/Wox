package migration

import (
	"testing"
	"wox/database"
	"wox/setting"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// Upgrading an existing installation must never publish its cached provider response.
func TestHomepageWidgetSyncMigration(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&database.WoxSetting{}, &database.Oplog{}))
	store := setting.NewWoxSettingStore(db)
	const raw = `{"Enabled":true,"Instances":[{"Id":"one","PluginId":"meter","WidgetId":"watch","Width":12,"Snapshot":{"Title":"sensitive"},"UpdatedAt":"2026-12-10T10:00:00Z"}]}`
	require.NoError(t, store.Set("DesktopWidgetLayout", raw))
	m := &homepageWidgetSyncMigration{}
	require.NoError(t, m.Up(t.Context(), db))
	require.NoError(t, store.Set("HomepageWidgetLayout", raw))
	for range 2 {
		require.NoError(t, db.Transaction(func(tx *gorm.DB) error { return m.Up(t.Context(), tx) }))
	}
	var rows []database.Oplog
	require.NoError(t, db.Find(&rows).Error)
	require.Len(t, rows, 1)
	require.Equal(t, "HomepageWidgetLayout", rows[0].Key)
	require.Contains(t, rows[0].Value, "watch")
	require.NotContains(t, rows[0].Value, "Snapshot")
	require.NotContains(t, rows[0].Value, "UpdatedAt")
	var saved database.WoxSetting
	require.NoError(t, db.Where("key = ?", rows[0].Key).First(&saved).Error)
	require.Equal(t, raw, saved.Value)
}
