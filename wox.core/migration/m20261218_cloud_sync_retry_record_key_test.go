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
		PluginID: "e201dc19-34fb-4ad8-8829-bfb2b2eb25d0",
		Digest:   "d1",
		Record:   `{"entity_type":"plugin_setting","plugin_id":"E201DC19-34FB-4AD8-8829-BFB2B2EB25D0","key":"btc_addresses"}`,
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
	require.Equal(t, "btc_addresses", rows[0].RecordKey)
	require.Equal(t, "", rows[1].RecordKey)

	// Re-running Up is idempotent.
	require.NoError(t, m.Up(t.Context(), db))
}
