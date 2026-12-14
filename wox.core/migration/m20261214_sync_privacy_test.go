package migration

import (
	"testing"
	"wox/cloudsync"
	"wox/database"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestSyncPrivacyMigration(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&database.Oplog{}))
	rows := []database.Oplog{
		{Key: "AIProviders", Value: `[{"Executable":"/local","FutureField":42}]`},
		{Key: "CustomNodejsPath@windows", Value: "local"},
		{Key: "AIMCPServers", Value: "local"},
		{Key: "ThemeId", Value: "dark"},
		{Key: "HttpProxyUrl@linux", Value: "local"},
		{Key: "AIProviders", Value: "invalid"},
		{Key: "HttpProxyUrl@darwin", Value: "already-sent", SyncedToCloud: true},
	}
	for i := range rows {
		rows[i].Operation = cloudsync.OpUpsert
		rows[i].EntityType = cloudsync.EntityWoxSetting
		rows[i].EntityID = rows[i].Key
	}
	require.NoError(t, db.Create(&rows).Error)
	for range 2 {
		require.NoError(t, db.Transaction(func(tx *gorm.DB) error { return (&syncPrivacyMigration{}).Up(t.Context(), tx) }))
		var got []database.Oplog
		require.NoError(t, db.Order("id").Find(&got).Error)
		require.Len(t, got, len(rows))
		require.JSONEq(t, `[{"FutureField":42}]`, got[0].Value)
		for _, i := range []int{1, 2, 4, 5} {
			require.True(t, got[i].CloudSyncDiscarded)
			require.Empty(t, got[i].Value)
		}
		require.Equal(t, "dark", got[3].Value)
		require.Equal(t, "already-sent", got[6].Value)
	}
}
