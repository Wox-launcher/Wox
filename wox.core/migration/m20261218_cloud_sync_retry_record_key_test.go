package migration

import (
	"testing"
	"wox/database"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestM20261218CloudSyncRetryRecordKey(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&database.CloudSyncRetry{}))

	require.NoError(t, db.Create(&database.CloudSyncRetry{
		PluginID: "aaaaaaaa-0000-4000-8aaa-000000000003",
		Digest:   "d1",
		Record:   `{"entity_type":"plugin_setting","plugin_id":"AAAAAAAA-0000-4000-8AAA-000000000003","key":"saved_folders"}`,
	}).Error)
	require.NoError(t, db.Create(&database.CloudSyncRetry{
		Digest: "d2",
		Record: `{"entity_type":"wox_setting","key":"ThemeId"}`,
	}).Error)

	m := &m20261218CloudSyncRetryRecordKey{}
	needed, err := m.IsNeeded(t.Context(), db)
	require.NoError(t, err)
	require.True(t, needed)

	require.NoError(t, m.Up(t.Context(), db))

	var rows []database.CloudSyncRetry
	require.NoError(t, db.Order("digest asc").Find(&rows).Error)
	require.Len(t, rows, 2)
	require.Equal(t, "saved_folders", rows[0].RecordKey)
	require.Equal(t, "", rows[1].RecordKey)

	// Re-running Up is idempotent.
	require.NoError(t, m.Up(t.Context(), db))
}
