package migration

import (
	"testing"
	"wox/cloudsync"
	"wox/database"
	"wox/setting"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestSplitCrossPlatformHotkeySyncMigration(t *testing.T) {
	openDB := func(t *testing.T) *gorm.DB {
		t.Helper()
		db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
		require.NoError(t, err)
		require.NoError(t, db.AutoMigrate(&database.WoxSetting{}, &database.Oplog{}))
		return db
	}

	t.Run("fresh install", func(t *testing.T) {
		db := openDB(t)
		require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
			return (&splitCrossPlatformHotkeySyncMigration{}).Up(t.Context(), tx)
		}))
		settings := setting.NewWoxSetting(setting.NewWoxSettingStore(db))
		require.False(t, settings.CloudSyncCrossPlatformLaunchHotkeys.Get())
		require.False(t, settings.CloudSyncCrossPlatformQueryHotkeys.Get())
		require.False(t, settings.CloudSyncCrossPlatformLauncherHotkeys.Get())
		var ops int64
		require.NoError(t, db.Model(&database.Oplog{}).Count(&ops).Error)
		require.Zero(t, ops)
	})

	t.Run("legacy opt-out", func(t *testing.T) {
		db := openDB(t)
		require.NoError(t, db.Create(&database.WoxSetting{Key: cloudsync.LegacyCrossPlatformHotkeysSetting, Value: "false"}).Error)
		require.NoError(t, db.Create(&database.Oplog{
			EntityType: cloudsync.EntityWoxSetting, EntityID: cloudsync.LegacyCrossPlatformHotkeysSetting,
			Key: cloudsync.LegacyCrossPlatformHotkeysSetting, Operation: cloudsync.OpUpsert, Value: "false", SyncedToCloud: false,
		}).Error)

		require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
			return (&splitCrossPlatformHotkeySyncMigration{}).Up(t.Context(), tx)
		}))

		settings := setting.NewWoxSetting(setting.NewWoxSettingStore(db))
		require.False(t, settings.CloudSyncCrossPlatformLaunchHotkeys.Get())
		require.False(t, settings.CloudSyncCrossPlatformQueryHotkeys.Get())
		require.False(t, settings.CloudSyncCrossPlatformLauncherHotkeys.Get())

		var legacyCount, opsCount int64
		require.NoError(t, db.Model(&database.WoxSetting{}).Where("key = ?", cloudsync.LegacyCrossPlatformHotkeysSetting).Count(&legacyCount).Error)
		require.Zero(t, legacyCount)
		require.NoError(t, db.Model(&database.Oplog{}).Count(&opsCount).Error)
		require.Zero(t, opsCount)
	})

	t.Run("legacy opt-in preserves toggles without re-seeding shared hotkeys", func(t *testing.T) {
		db := openDB(t)
		require.NoError(t, db.Create(&database.WoxSetting{Key: cloudsync.LegacyCrossPlatformHotkeysSetting, Value: "true"}).Error)
		require.NoError(t, db.Create(&database.Oplog{
			EntityType: cloudsync.EntityWoxSetting, EntityID: cloudsync.LegacyCrossPlatformHotkeysSetting,
			Key: cloudsync.LegacyCrossPlatformHotkeysSetting, Operation: cloudsync.OpUpsert, Value: "true", SyncedToCloud: false,
		}).Error)
		require.NoError(t, db.Create(&database.Oplog{
			EntityType: cloudsync.EntityWoxSetting, EntityID: cloudsync.LegacyCrossPlatformHotkeysSetting,
			Key: cloudsync.LegacyCrossPlatformHotkeysSetting, Operation: cloudsync.OpUpsert, Value: "true", SyncedToCloud: true,
		}).Error)

		for range 2 {
			require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
				return (&splitCrossPlatformHotkeySyncMigration{}).Up(t.Context(), tx)
			}))
		}

		settings := setting.NewWoxSetting(setting.NewWoxSettingStore(db))
		require.True(t, settings.CloudSyncCrossPlatformLaunchHotkeys.Get())
		require.True(t, settings.CloudSyncCrossPlatformQueryHotkeys.Get())
		require.True(t, settings.CloudSyncCrossPlatformLauncherHotkeys.Get())

		var sharedOps int64
		require.NoError(t, db.Model(&database.Oplog{}).Where("key LIKE ?", "SharedHotkey.%").Count(&sharedOps).Error)
		require.Zero(t, sharedOps)

		var syncedLegacyOps int64
		require.NoError(t, db.Model(&database.Oplog{}).Where("key = ? AND synced_to_cloud = ?", cloudsync.LegacyCrossPlatformHotkeysSetting, true).Count(&syncedLegacyOps).Error)
		require.Equal(t, int64(1), syncedLegacyOps)

		var newPolicyOps int64
		require.NoError(t, db.Model(&database.Oplog{}).Where("key IN ?", cloudsync.CrossPlatformHotkeyPolicyKeys()).Count(&newPolicyOps).Error)
		require.Equal(t, int64(3), newPolicyOps)
	})

	t.Run("preserves pre-existing new toggle", func(t *testing.T) {
		db := openDB(t)
		require.NoError(t, db.Create(&database.WoxSetting{Key: cloudsync.LegacyCrossPlatformHotkeysSetting, Value: "true"}).Error)
		require.NoError(t, db.Create(&database.WoxSetting{Key: cloudsync.CrossPlatformLaunchHotkeysSetting, Value: "false"}).Error)

		require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
			return (&splitCrossPlatformHotkeySyncMigration{}).Up(t.Context(), tx)
		}))

		settings := setting.NewWoxSetting(setting.NewWoxSettingStore(db))
		require.False(t, settings.CloudSyncCrossPlatformLaunchHotkeys.Get())
		require.True(t, settings.CloudSyncCrossPlatformQueryHotkeys.Get())
		require.True(t, settings.CloudSyncCrossPlatformLauncherHotkeys.Get())
	})
}
